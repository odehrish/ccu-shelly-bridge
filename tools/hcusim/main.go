// HCU-Simulator: spielt die Connect-API-Seite der Homematic IP Home Control Unit (wss, Port 9001)
// und prueft das Shelly-Plugin Schritt fuer Schritt (Suche, Uebernahme, Status, Steuern, Einstellungen).
package main

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha1"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"math/big"
	"net"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

const pluginID = "io.github.odehrish.shelly"
const token = "SIMTOKEN0123456789"

// erlaubte Features je Geraetetyp (Connect API 1.0.1, Kapitel 6.6.5)
var allowed = map[string][]string{
	"SWITCH":           {"switchState", "onTime", "maintenance"},
	"LIGHT":            {"switchState", "colorTemperature", "color", "onTime", "dimming", "maintenance"},
	"WINDOW_COVERING":  {"shutterLevel", "slatsLevel", "shutterDirection", "maintenance"},
	"ENERGY_METER":     {"currentPower", "maintenance", "energyCounter"},
	"CLIMATE_SENSOR":   {"storm", "sunshineDuration", "humidity", "actualTemperature", "illumination", "windSpeed", "sunshine", "maintenance", "windDirection", "co2", "raining", "rainCount"},
	"CONTACT_SENSOR":   {"contactSensorState", "maintenance"},
	"OCCUPANCY_SENSOR": {"presenceDetected", "maintenance"},
}
var required = map[string][]string{
	"SWITCH": {"switchState"}, "LIGHT": {"switchState"}, "WINDOW_COVERING": {"shutterLevel"}, "ENERGY_METER": {"currentPower"},
	"CONTACT_SENSOR": {"contactSensorState"}, "OCCUPANCY_SENSOR": {"presenceDetected"},
}

type conn struct {
	c  net.Conn
	r  *bufio.Reader
	mu sync.Mutex
}

func (c *conn) send(v any) {
	b, _ := json.Marshal(v)
	c.mu.Lock()
	defer c.mu.Unlock()
	h := []byte{0x81}
	switch {
	case len(b) < 126:
		h = append(h, byte(len(b)))
	case len(b) < 65536:
		h = append(h, 126, byte(len(b)>>8), byte(len(b)))
	default:
		h = append(h, 127)
		var x [8]byte
		binary.BigEndian.PutUint64(x[:], uint64(len(b)))
		h = append(h, x[:]...)
	}
	c.c.Write(append(h, b...))
}

func (c *conn) read() ([]byte, byte, error) {
	var h [2]byte
	if _, err := io.ReadFull(c.r, h[:]); err != nil {
		return nil, 0, err
	}
	op := h[0] & 15
	n := uint64(h[1] & 0x7f)
	if n == 126 {
		var b [2]byte
		io.ReadFull(c.r, b[:])
		n = uint64(binary.BigEndian.Uint16(b[:]))
	} else if n == 127 {
		var b [8]byte
		io.ReadFull(c.r, b[:])
		n = binary.BigEndian.Uint64(b[:])
	}
	var mask [4]byte
	if h[1]&0x80 != 0 {
		io.ReadFull(c.r, mask[:])
	}
	p := make([]byte, n)
	if _, err := io.ReadFull(c.r, p); err != nil {
		return nil, 0, err
	}
	for i := range p {
		p[i] ^= mask[i%4]
	}
	return p, op, nil
}

type msg struct {
	ID       string         `json:"id"`
	PluginID string         `json:"pluginId"`
	Type     string         `json:"type"`
	Body     map[string]any `json:"body"`
}

var inbox = make(chan msg, 1000)
var hcuIP = flag.String("ip", "192.168.178.2", "IP-Adresse, die die simulierte HCU meldet")
var cur *conn
var curMu sync.Mutex

func selfSigned() tls.Certificate {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "hcu1-sim.local"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour), DNSNames: []string{"host.containers.internal", "localhost"}}
	der, _ := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

func handler(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("authtoken") != token || r.Header.Get("plugin-id") != pluginID {
		log.Printf("ABGELEHNT: falsche Kopfzeilen authtoken=%q plugin-id=%q", r.Header.Get("authtoken"), r.Header.Get("plugin-id"))
		w.WriteHeader(401)
		return
	}
	hj := w.(http.Hijacker)
	nc, brw, _ := hj.Hijack()
	h := sha1.Sum([]byte(r.Header.Get("Sec-WebSocket-Key") + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	brw.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: " + base64.StdEncoding.EncodeToString(h[:]) + "\r\n\r\n")
	brw.Flush()
	c := &conn{c: nc, r: brw.Reader}
	curMu.Lock()
	cur = c
	curMu.Unlock()
	log.Printf("Plugin verbunden (hmip-system-events=%s)", r.Header.Get("hmip-system-events"))
	for {
		p, op, err := c.read()
		if err != nil {
			log.Printf("Plugin getrennt: %v", err)
			return
		}
		if op == 9 {
			c.mu.Lock()
			nc.Write([]byte{0x8A, 0})
			c.mu.Unlock()
			continue
		}
		if op != 1 {
			continue
		}
		var m msg
		if err := json.Unmarshal(p, &m); err != nil {
			fail("Nachricht ist kein JSON: %s", p)
			continue
		}
		if m.PluginID != pluginID || m.ID == "" {
			fail("Umschlag unvollstaendig: %s", p)
		}
		if m.Type == "SYSTEM_INFO_REQUEST" {
			c.send(map[string]any{"id": m.ID, "pluginId": pluginID, "type": "SYSTEM_INFO_RESPONSE", "body": map[string]any{"success": true, "ipAddress": *hcuIP, "isOnlineMode": true}})
			continue
		}
		inbox <- m
	}
}

var fails int

func fail(f string, a ...any) {
	fails++
	log.Printf("FEHLER: "+f, a...)
}

func ok(f string, a ...any) { log.Printf("OK: "+f, a...) }

func send(id, typ string, body map[string]any) string {
	if id == "" {
		id = fmt.Sprintf("sim-%d", time.Now().UnixNano())
	}
	curMu.Lock()
	c := cur
	curMu.Unlock()
	c.send(map[string]any{"id": id, "pluginId": pluginID, "type": typ, "body": body})
	return id
}

// auf eine Nachricht warten (optional mit passender id); andere Nachrichten werden gesammelt
var events []msg

func wait(typ, id string, timeout time.Duration) *msg {
	dl := time.After(timeout)
	for {
		select {
		case m := <-inbox:
			if m.Type == typ && (id == "" || m.ID == id) {
				return &m
			}
			events = append(events, m)
		case <-dl:
			return nil
		}
	}
}

func j(v any) string { b, _ := json.Marshal(v); return string(b) }

func validate(dev map[string]any) {
	id, typ := fmt.Sprint(dev["deviceId"]), fmt.Sprint(dev["deviceType"])
	al, known := allowed[typ]
	if !known {
		fail("%s: unbekannter Typ %s", id, typ)
		return
	}
	have := map[string]bool{}
	for _, f := range dev["features"].([]any) {
		fm := f.(map[string]any)
		t := fmt.Sprint(fm["type"])
		have[t] = true
		okT := false
		for _, a := range al {
			okT = okT || a == t
		}
		if !okT {
			fail("%s (%s): Feature %s nicht erlaubt", id, typ, t)
		}
		for k, v := range fm {
			if f, isNum := v.(float64); isNum {
				lim := map[string][2]float64{"dimLevel": {0, 1}, "shutterLevel": {0, 1.01}, "humidity": {0, 100}, "illumination": {0, 20000}, "actualTemperature": {-50, 60}, "in": {0, math.Inf(1)}}
				if l, ok := lim[k]; ok && (f < l[0] || f > l[1]) {
					fail("%s: %s=%v ausserhalb %v", id, k, f, l)
				}
			}
		}
	}
	for _, r := range required[typ] {
		if !have[r] {
			fail("%s (%s): Pflicht-Feature %s fehlt", id, typ, r)
		}
	}
	if dev["friendlyName"] == nil || dev["friendlyName"] == "" {
		fail("%s: kein Name", id)
	}
}

func featureOf(devs []any, id, typ string) map[string]any {
	for _, d := range devs {
		dm := d.(map[string]any)
		if dm["deviceId"] == id {
			for _, f := range dm["features"].([]any) {
				if f.(map[string]any)["type"] == typ {
					return f.(map[string]any)
				}
			}
		}
	}
	return nil
}

// auf ein STATUS_EVENT warten, das die Bedingung erfuellt
func waitEvent(id, typ string, cond func(map[string]any) bool, timeout time.Duration) map[string]any {
	for _, e := range events {
		if e.Type == "STATUS_EVENT" && e.Body["deviceId"] == id {
			if f := featureOf([]any{e.Body}, id, typ); f != nil && cond(f) {
				return f
			}
		}
	}
	dl := time.After(timeout)
	for {
		select {
		case m := <-inbox:
			if m.Type == "STATUS_EVENT" && m.Body["deviceId"] == id {
				if f := featureOf([]any{m.Body}, id, typ); f != nil && cond(f) {
					return f
				}
			}
			events = append(events, m)
		case <-dl:
			return nil
		}
	}
}

func byName(devs []any, name string) string {
	for _, d := range devs {
		dm := d.(map[string]any)
		if dm["friendlyName"] == name {
			return fmt.Sprint(dm["deviceId"])
		}
	}
	return ""
}

// Stehlampe direkt am Shelly schalten (JSON-RPC wie die Shelly-App)
func rpcSet(on bool) {
	body := fmt.Sprintf(`{"id":1,"method":"Switch.Set","params":{"id":1,"on":%v}}`, on)
	if r, err := http.Post("http://192.168.178.41/rpc", "application/json", strings.NewReader(body)); err == nil {
		r.Body.Close()
	}
}

func main() {
	addr := flag.String("listen", "127.0.0.1:19001", "Adresse des WebSocket-Servers")
	tokFile := flag.String("tokenfile", "/tmp/hcu-token", "Token-Datei fuer das Plugin")
	cloud := flag.String("cloud", "http://127.0.0.1:8120", "Shelly-Cloud-Simulator")
	flag.Parse()
	os.WriteFile(*tokFile, []byte(token+"\n"), 0o600)
	srv := &http.Server{Addr: *addr, Handler: http.HandlerFunc(handler), TLSConfig: &tls.Config{Certificates: []tls.Certificate{selfSigned()}}}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	go srv.ServeTLS(ln, "", "")
	log.Printf("HCU-Simulator auf wss://%s – warte auf das Plugin", *addr)

	// 1) Plugin meldet sich bereit
	m := wait("PLUGIN_STATE_RESPONSE", "", 60*time.Second)
	if m == nil || m.Body["pluginReadinessStatus"] != "READY" {
		fail("kein PLUGIN_STATE_RESPONSE READY nach dem Start")
		os.Exit(1)
	}
	ok("Plugin bereit: %s", j(m.Body))
	id := send("", "PLUGIN_STATE_REQUEST", map[string]any{})
	if r := wait("PLUGIN_STATE_RESPONSE", id, 5*time.Second); r == nil {
		fail("PLUGIN_STATE_REQUEST ohne Antwort mit gleicher id")
	} else {
		ok("PLUGIN_STATE_REQUEST beantwortet")
	}

	// 2) Einstellungen
	id = send("", "CONFIG_TEMPLATE_REQUEST", map[string]any{"languageCode": "de"})
	if r := wait("CONFIG_TEMPLATE_RESPONSE", id, 5*time.Second); r == nil {
		fail("keine CONFIG_TEMPLATE_RESPONSE")
	} else {
		props := r.Body["properties"].(map[string]any)
		var names []string
		for k, v := range props {
			p := v.(map[string]any)
			if p["dataType"] == nil || p["friendlyName"] == nil {
				fail("Eigenschaft %s ohne dataType/friendlyName", k)
			}
			if p["groupId"] != nil {
				if _, ok := r.Body["groups"].(map[string]any)[fmt.Sprint(p["groupId"])]; !ok {
					fail("Eigenschaft %s: Gruppe %v fehlt", k, p["groupId"])
				}
			}
			names = append(names, fmt.Sprintf("%s(%s)", k, p["dataType"]))
		}
		sort.Strings(names)
		ok("Einstellungen: %s", strings.Join(names, ", "))
		ok("Status: %v", props["status"].(map[string]any)["currentValue"])
	}
	id = send("", "CONFIG_UPDATE_REQUEST", map[string]any{"languageCode": "de", "properties": map[string]any{
		"autoSearch": true, "hosts": "", "devicePassword": "geheim", "pollSec": 3,
		"cloudServer": *cloud, "cloudKey": "testkey", "cloudIds": "c0ffee000001"}})
	if r := wait("CONFIG_UPDATE_RESPONSE", id, 20*time.Second); r == nil || r.Body["status"] != "APPLIED" {
		fail("Einstellungen nicht uebernommen: %v", r)
	} else {
		ok("Einstellungen gespeichert: %v", r.Body["message"])
	}

	// 3) Suche: so lange fragen, bis sich die Zahl der Geraete nicht mehr aendert
	var devs []any
	last := -1
	for i := 0; i < 12; i++ {
		time.Sleep(8 * time.Second)
		id = send("", "DISCOVER_REQUEST", map[string]any{})
		r := wait("DISCOVER_RESPONSE", id, 10*time.Second)
		if r == nil || r.Body["success"] != true {
			fail("DISCOVER_RESPONSE fehlt oder nicht erfolgreich")
			continue
		}
		devs = r.Body["devices"].([]any)
		log.Printf("Suche: %d Geraete", len(devs))
		if len(devs) == last && len(devs) > 0 {
			break
		}
		last = len(devs)
	}
	for _, d := range devs {
		dm := d.(map[string]any)
		validate(dm)
		var fs []string
		for _, f := range dm["features"].([]any) {
			fm := f.(map[string]any)
			t := fm["type"]
			delete(fm, "type")
			fs = append(fs, fmt.Sprintf("%v%s", t, j(fm)))
		}
		log.Printf("  %-22s %-17s %-28q %s", dm["deviceId"], dm["deviceType"], dm["friendlyName"], strings.Join(fs, " "))
	}
	if len(devs) < 10 {
		fail("zu wenige Geraete gefunden (%d)", len(devs))
	}

	// 4) Uebernahme in die HCU
	var ids []any
	for _, d := range devs {
		ids = append(ids, d.(map[string]any)["deviceId"])
	}
	send("", "INCLUSION_EVENT", map[string]any{"deviceIds": ids})
	if r := wait("STATUS_RESPONSE", "", 10*time.Second); r == nil {
		fail("keine STATUS_RESPONSE nach INCLUSION_EVENT")
	} else {
		ok("Status nach Uebernahme: %d Geraete", len(r.Body["devices"].([]any)))
		devs = r.Body["devices"].([]any)
	}
	id = send("", "STATUS_REQUEST", map[string]any{"deviceIds": ids[:2]})
	if r := wait("STATUS_RESPONSE", id, 5*time.Second); r == nil || len(r.Body["devices"].([]any)) != 2 {
		fail("STATUS_REQUEST mit 2 ids falsch beantwortet")
	} else {
		ok("STATUS_REQUEST beantwortet")
	}

	control := func(name string, feats ...map[string]any) bool {
		did := byName(devs, name)
		if did == "" {
			fail("Geraet %q nicht gefunden", name)
			return false
		}
		var fl []any
		for _, f := range feats {
			fl = append(fl, f)
		}
		cid := send("", "CONTROL_REQUEST", map[string]any{"deviceId": did, "features": fl})
		r := wait("CONTROL_RESPONSE", cid, 15*time.Second)
		if r == nil || r.Body["success"] != true || r.Body["deviceId"] != did {
			fail("Steuern %s: %v", name, r)
			return false
		}
		ok("Steuern %s: erfolgreich", name)
		return true
	}

	// 5) Schalten (jeweils in den anderen Zustand)
	target := !(featureOf(devs, byName(devs, "Deckenlicht"), "switchState")["on"] == true)
	if control("Deckenlicht", map[string]any{"type": "switchState", "on": target}) {
		if waitEvent(byName(devs, "Deckenlicht"), "switchState", func(f map[string]any) bool { return f["on"] == target }, 10*time.Second) == nil {
			fail("Deckenlicht: kein STATUS_EVENT on=%v", target)
		} else {
			ok("Deckenlicht meldet on=%v", target)
		}
	}
	// 6) Dimmen
	dl := 0.7
	if f := featureOf(devs, byName(devs, "Spots"), "dimming"); f != nil && math.Abs(f["dimLevel"].(float64)-0.7) < 0.05 {
		dl = 0.45
	}
	if control("Spots", map[string]any{"type": "dimming", "dimLevel": dl}, map[string]any{"type": "switchState", "on": true}) {
		if waitEvent(byName(devs, "Spots"), "dimming", func(f map[string]any) bool { return math.Abs(f["dimLevel"].(float64)-dl) < 0.011 }, 10*time.Second) == nil {
			fail("Spots: dimLevel %v nicht gemeldet", dl)
		} else {
			ok("Spots melden %v", dl)
		}
	}
	// Licht nur einschalten: letzter Helligkeitswert
	if control("Spots", map[string]any{"type": "switchState", "on": false}) {
		waitEvent(byName(devs, "Spots"), "switchState", func(f map[string]any) bool { return f["on"] == false }, 10*time.Second)
		if control("Spots", map[string]any{"type": "switchState", "on": true}) {
			if waitEvent(byName(devs, "Spots"), "dimming", func(f map[string]any) bool { return math.Abs(f["dimLevel"].(float64)-dl) < 0.011 }, 10*time.Second) == nil {
				fail("Spots: Einschalten stellt den letzten Wert nicht her")
			} else {
				ok("Spots: Einschalten mit letztem Wert")
			}
		}
	}
	// 7) Rollladen (Shelly mit Passwort)
	if control("Rollladen Kueche", map[string]any{"type": "shutterLevel", "shutterLevel": 0.25}) {
		if waitEvent(byName(devs, "Rollladen Kueche"), "shutterLevel", func(f map[string]any) bool {
			v, _ := f["shutterLevel"].(float64)
			return math.Abs(v-0.25) < 0.011
		}, 20*time.Second) == nil {
			fail("Rollladen: shutterLevel 0.25 nicht gemeldet")
		} else {
			ok("Rollladen meldet 25 %% geschlossen")
		}
	}
	// 8) Aenderung am Shelly selbst (Stehlampe umschalten)
	sl := !(featureOf(devs, byName(devs, "Stehlampe"), "switchState")["on"] == true)
	rpcSet(sl)
	if waitEvent(byName(devs, "Stehlampe"), "switchState", func(f map[string]any) bool { return f["on"] == sl }, 10*time.Second) == nil {
		fail("Stehlampe: Aenderung am Shelly nicht gemeldet")
	} else {
		ok("Aenderung am Shelly kommt als STATUS_EVENT an")
	}
	// 9) BLU-Sensor
	tv := float64(time.Now().Unix()%100)/10 + 18
	http.Get(fmt.Sprintf("http://192.168.178.43/sim/blu?sensor=201&value=%v", tv))
	if waitEvent(byName(devs, "Bad Klima"), "actualTemperature", func(f map[string]any) bool { return f["actualTemperature"] == tv }, 10*time.Second) == nil {
		fail("BLU H&T: Temperatur %v nicht gemeldet", tv)
	} else {
		ok("BLU H&T meldet %v °C", tv)
	}
	// 10) Geraet entfernen: danach keine Ereignisse mehr
	ex := byName(devs, "Stehlampe")
	send("", "EXCLUSION_EVENT", map[string]any{"deviceIds": []any{ex}})
	time.Sleep(time.Second)
	events = nil
	rpcSet(!sl)
	if waitEvent(ex, "switchState", func(f map[string]any) bool { return true }, 4*time.Second) != nil {
		fail("nach EXCLUSION_EVENT kommen weiter Ereignisse")
	} else {
		ok("entferntes Geraet meldet nichts mehr")
	}
	// 11) nicht steuerbares Geraet
	cid := send("", "CONTROL_REQUEST", map[string]any{"deviceId": byName(devs, "Bad Klima"), "features": []any{map[string]any{"type": "switchState", "on": true}}})
	if r := wait("CONTROL_RESPONSE", cid, 5*time.Second); r == nil || r.Body["success"] != false || r.Body["error"] == nil {
		fail("Sensor steuern sollte mit Fehler beantwortet werden: %v", r)
	} else {
		ok("Sensor steuern wird abgelehnt: %v", r.Body["error"])
	}

	if fails == 0 {
		log.Printf("ALLE PRUEFUNGEN BESTANDEN")
	} else {
		log.Printf("%d FEHLER", fails)
	}
	os.Exit(min(fails, 1))
}
