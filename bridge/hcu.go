//go:build hcu

package main

import (
	"crypto/rand"
	"crypto/tls"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

// Anbindung an die Homematic IP Home Control Unit (Connect API 1.0.1).
// Jeder Shelly-Kanal wird ein eigenes Plugin-Geraet der HCU (Schalter, Licht, Rollladen, Messgeraet, Sensor).
// Die Shelly-Logik schreibt ihre Werte wie bei der CCU ueber Set(); hier werden daraus HCU-Features.

const pluginID = "io.github.odehrish.shelly"

type hcuDev struct {
	ID    string
	Type  string
	Name  string
	Model string
	FW    string
	Dev   *Device
	Ch    ChanMap
	Kind  string // Hilfsgeraet eines Tasters: short, double, long
}

type HM struct {
	b         *Bridge
	mu        sync.Mutex
	values    map[string]map[string]any
	included  map[string]bool
	dirty     map[string]bool
	lastLevel map[string]float64

	connMu  sync.Mutex
	conn    *wsConn
	host    string
	token   string
	hcuIP   string
	readyAt time.Time
	kick    chan struct{}

	pulse   map[string]time.Time           // Hilfsgeraete der Taster: ausgeloest bis
	pending map[string]chan map[string]any // offene Anfragen an das Homematic-IP-System
	opts    map[string]BtnAction           // zuletzt angebotene Aktionen (Text -> Anfrage)
	optErr  string
}

func newHM(b *Bridge) *HM {
	h := &HM{b: b, values: map[string]map[string]any{}, included: map[string]bool{}, dirty: map[string]bool{},
		lastLevel: map[string]float64{}, kick: make(chan struct{}, 1), pulse: map[string]time.Time{},
		pending: map[string]chan map[string]any{}, opts: map[string]BtnAction{}}
	b.cfg.mu.Lock()
	for _, id := range b.cfg.Included {
		h.included[id] = true
	}
	b.cfg.mu.Unlock()
	return h
}

// ---------------------------------------------------------------- Schnittstelle fuer die Shelly-Logik

func (h *HM) Set(addr, key string, v any, force bool) {
	if key == "PRESS_SHORT" || key == "PRESS_LONG" {
		return // Tastendruecke kommen ueber Press()
	}
	h.mu.Lock()
	m := h.values[addr]
	if m == nil {
		m = map[string]any{}
		h.values[addr] = m
	}
	old, had := m[key]
	m[key] = v
	if key == "LEVEL" && asFloat(v) > 0.004 {
		h.lastLevel[addr] = asFloat(v)
	}
	h.mu.Unlock()
	if had && fmt.Sprint(old) == fmt.Sprint(v) && !force {
		return
	}
	dev, idx := splitAddr(addr)
	d := h.b.cfg.Find(dev)
	if d == nil {
		return
	}
	h.mu.Lock()
	for _, c := range d.Channels {
		if idx == 0 || c.Index == idx {
			if c.Role == "button" {
				for _, k := range btnKinds {
					h.dirty[helperID(d, c, k.key)] = true
				}
				continue
			}
			h.dirty[hcuID(d, c)] = true
		}
	}
	h.mu.Unlock()
}

func (h *HM) Get(addr, key string) (any, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	v, ok := h.values[addr][key]
	return v, ok
}

// neue oder geaenderte Shellys: die HCU erneut suchen lassen
func (h *HM) AnnounceDevice(d *Device) { h.rediscover() }
func (h *HM) RemoveDevice(d *Device)   {}
func (h *HM) Restore()                 {}

func (h *HM) rediscover() {
	select {
	case h.kick <- struct{}{}:
	default:
	}
}

// ---------------------------------------------------------------- Shelly-Kanaele als HCU-Geraete

func hcuID(d *Device, c ChanMap) string { return fmt.Sprintf("%s-%d", d.Address(), c.Index) }

var roleType = map[string]string{
	"switch": "SWITCH", "light": "LIGHT", "cover": "WINDOW_COVERING", "power": "ENERGY_METER",
	"climate": "CLIMATE_SENSOR", "lux": "CLIMATE_SENSOR", "contact": "CONTACT_SENSOR", "input": "CONTACT_SENSOR",
	"motion": "OCCUPANCY_SENSOR",
}

func (h *HM) devices() []hcuDev {
	var out []hcuDev
	for _, d := range h.b.cfg.List() {
		name := d.Name
		if name == "" {
			name = "Shelly " + d.Model + " " + strings.ToUpper(d.ID[max(0, len(d.ID)-4):])
		}
		roles := map[string]int{}
		for _, c := range d.Channels {
			roles[c.Role]++
		}
		suffix := map[string]string{"input": " Eingang", "lux": " Helligkeit", "power": " Verbrauch", "climate": " Klima", "motion": " Bewegung", "button": " Taster"}
		if roles["switch"]+roles["cover"]+roles["light"] == 0 {
			suffix["climate"], suffix["contact"], suffix["motion"], suffix["button"] = "", "", "", ""
		}
		if strings.Contains(strings.ToLower(name), "taster") {
			suffix["button"] = ""
		}
		for _, c := range d.Channels {
			t := roleType[c.Role]
			if t == "" && c.Role != "button" {
				continue
			}
			cn := c.Label
			if cn == "" {
				cn = name + suffix[c.Role]
				if roles[c.Role] > 1 {
					_, n := splitComp(strings.Split(c.Comp, ",")[0])
					if d.Source == "blu" {
						n = c.Index - 1
					}
					cn = fmt.Sprintf("%s %d", cn, n+1)
				}
			} else if c.Role == "power" {
				cn += suffix["power"]
			}
			model := d.Model
			if d.Source == "blu" {
				model = "BLU " + strings.TrimPrefix(model, "SBBT-")
			}
			if c.Role == "button" {
				// Taster: je Druckart ein Hilfsgeraet, das bei jedem Druck kurz ausloest (fuer Automationen)
				for _, k := range btnKinds {
					out = append(out, hcuDev{ID: helperID(d, c, k.key), Type: "CONTACT_SENSOR", Name: cn + " " + k.label, Model: model, FW: h.b.firmware(d), Dev: d, Ch: c, Kind: k.key})
				}
				continue
			}
			out = append(out, hcuDev{ID: hcuID(d, c), Type: t, Name: cn, Model: model, FW: h.b.firmware(d), Dev: d, Ch: c})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (h *HM) find(id string) *hcuDev {
	for _, x := range h.devices() {
		if x.ID == id {
			cp := x
			return &cp
		}
	}
	return nil
}

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

func feat(t string, kv ...any) map[string]any {
	f := map[string]any{"type": t}
	for i := 0; i+1 < len(kv); i += 2 {
		if kv[i+1] != nil {
			f[kv[i].(string)] = kv[i+1]
		}
	}
	return f
}

// Features eines HCU-Geraets aus den gespiegelten Shelly-Werten
func (h *HM) features(x hcuDev, discover bool) []map[string]any {
	h.mu.Lock()
	ch := map[string]any{}
	for k, v := range h.values[fmt.Sprintf("%s:%d", x.Dev.Address(), x.Ch.Index)] {
		ch[k] = v
	}
	m0 := map[string]any{}
	for k, v := range h.values[x.Dev.Address()+":0"] {
		m0[k] = v
	}
	h.mu.Unlock()
	num := func(k string) (float64, bool) {
		v, ok := ch[k]
		if !ok || v == nil {
			return 0, false
		}
		return asFloat(v), true
	}
	var fs []map[string]any
	mt := feat("maintenance", "unreach", asBool(m0["UNREACH"]))
	if x.Dev.Battery {
		if v, ok := m0["LOW_BAT"]; ok {
			mt["lowBat"] = asBool(v)
		}
	}
	fs = append(fs, mt)
	switch x.Ch.Role {
	case "switch":
		fs = append(fs, feat("switchState", "on", asBool(ch["STATE"])))
	case "light":
		lv, _ := num("LEVEL")
		fs = append(fs, feat("switchState", "on", lv > 0.004), feat("dimming", "dimLevel", math.Round(lv*1000)/1000))
	case "cover":
		f := feat("shutterLevel")
		if lv, ok := num("LEVEL"); ok {
			f["shutterLevel"] = math.Round((1-clamp(lv, 0, 1))*1000) / 1000
		}
		fs = append(fs, f)
		if dir, ok := num("DIRECTION"); ok && dir > 0 {
			fs = append(fs, feat("shutterDirection", "shutterDirection", map[bool]string{true: "LIGHTER", false: "DARKER"}[dir == 1]))
		}
	case "power":
		f := feat("currentPower", "currentPower", 0.0)
		if p, ok := num("POWER"); ok {
			f["currentPower"] = p
		}
		fs = append(fs, f)
		if e, ok := num("ENERGY_COUNTER"); ok {
			fs = append(fs, feat("energyCounter", "in", math.Round(math.Max(e, 0))/1000))
		}
	case "climate":
		f := feat("actualTemperature")
		if t, ok := num("ACTUAL_TEMPERATURE"); ok {
			f["actualTemperature"] = clamp(t, -50, 60)
		}
		fs = append(fs, f)
		if hu, ok := num("HUMIDITY"); ok {
			fs = append(fs, feat("humidity", "humidity", int(clamp(math.Round(hu), 0, 100))))
		}
		if lx, ok := num("ILLUMINATION"); ok {
			fs = append(fs, feat("illumination", "illumination", clamp(lx, 0, 20000)))
		}
	case "lux":
		f := feat("illumination")
		if lx, ok := num("CURRENT_ILLUMINATION"); ok {
			f["illumination"] = clamp(lx, 0, 20000)
		}
		fs = append(fs, f)
	case "contact", "input":
		fs = append(fs, feat("contactSensorState", "triggered", asBool(ch["STATE"])))
	case "motion":
		fs = append(fs, feat("presenceDetected", "presenceDetected", asBool(ch["MOTION"])))
	case "button":
		h.mu.Lock()
		on := time.Now().Before(h.pulse[x.ID])
		h.mu.Unlock()
		fs = append(fs, feat("contactSensorState", "triggered", on))
	}
	// Ausschaltverzoegerung nur bei der Suche als unterstuetzt melden (wie das Hue-Beispiel von eQ-3)
	if discover && (x.Ch.Role == "switch" || x.Ch.Role == "light") {
		fs = append(fs, feat("onTime"))
	}
	return fs
}

func (h *HM) deviceJSON(x hcuDev, discover bool) map[string]any {
	d := map[string]any{"deviceId": x.ID, "deviceType": x.Type, "friendlyName": x.Name, "modelType": "Shelly " + x.Model, "features": h.features(x, discover)}
	if x.FW != "" {
		d["firmwareVersion"] = x.FW
	}
	return d
}

// ---------------------------------------------------------------- Steuern aus der HCU

func (h *HM) control(id string, features []any) error {
	x := h.find(id)
	if x == nil {
		return fmt.Errorf("unbekanntes Geraet")
	}
	addr := fmt.Sprintf("%s:%d", x.Dev.Address(), x.Ch.Index)
	var on *bool
	var dim, shutter, onTime *float64
	for _, f := range features {
		fm := m(f)
		switch asString(fm["type"]) {
		case "switchState":
			if v, ok := fm["on"]; ok {
				b := asBool(v)
				on = &b
			}
		case "dimming":
			if v, ok := fm["dimLevel"]; ok && asFloat(v) <= 1 {
				f := asFloat(v)
				dim = &f
			}
		case "shutterLevel":
			if v, ok := fm["shutterLevel"]; ok && asFloat(v) <= 1 {
				f := asFloat(v)
				shutter = &f
			}
		case "onTime":
			if v, ok := fm["onTime"]; ok && asFloat(v) > 0 {
				f := asFloat(v)
				onTime = &f
			}
		}
	}
	if onTime != nil && (x.Ch.Role == "switch" || x.Ch.Role == "light") {
		h.b.Control(addr, "ON_TIME", *onTime)
	}
	switch x.Ch.Role {
	case "switch":
		if on == nil {
			return nil
		}
		return h.b.Control(addr, "STATE", *on)
	case "light":
		lv := -1.0
		switch {
		case on != nil && !*on:
			lv = 0
		case dim != nil:
			lv = *dim
		case on != nil && *on:
			h.mu.Lock()
			lv = h.lastLevel[addr]
			h.mu.Unlock()
			if lv <= 0.004 {
				lv = 1
			}
		}
		if lv < 0 {
			return nil
		}
		return h.b.Control(addr, "LEVEL", lv)
	case "cover":
		if shutter == nil {
			return nil
		}
		return h.b.Control(addr, "LEVEL", 1-clamp(*shutter, 0, 1))
	}
	return fmt.Errorf("Dieses Geraet kann nicht gesteuert werden")
}

// ---------------------------------------------------------------- Connect-API-Verbindung

func newMsgID() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func (h *HM) send(id, typ string, body any) error {
	if id == "" {
		id = newMsgID()
	}
	raw, _ := json.Marshal(map[string]any{"id": id, "pluginId": pluginID, "type": typ, "body": body})
	h.connMu.Lock()
	c := h.conn
	h.connMu.Unlock()
	if c == nil {
		return fmt.Errorf("keine Verbindung zur HCU")
	}
	return c.WriteText(raw)
}

func (h *HM) Run(host, tokenFile string) {
	go h.flusher()
	go h.kicker()
	for {
		tok, err := os.ReadFile(tokenFile)
		if err != nil {
			log.Printf("HCU: Token %s nicht lesbar: %v", tokenFile, err)
			time.Sleep(15 * time.Second)
			continue
		}
		h.token = strings.TrimSpace(string(tok))
		err = h.session(host)
		log.Printf("HCU: Verbindung getrennt (%v) – neuer Versuch in 5 s", err)
		time.Sleep(5 * time.Second)
	}
}

func (h *HM) session(host string) error {
	sni, _, _ := net.SplitHostPort(host)
	c, err := wsDialEx(host, "/", map[string]string{"authtoken": h.token, "plugin-id": pluginID, "hmip-system-events": "false"},
		&tls.Config{InsecureSkipVerify: true, ServerName: sni}, 15*time.Second)
	if err != nil {
		return err
	}
	h.connMu.Lock()
	h.conn = c
	h.connMu.Unlock()
	defer func() {
		h.connMu.Lock()
		h.conn = nil
		h.connMu.Unlock()
		c.c.Close()
	}()
	log.Printf("HCU: verbunden mit %s", host)
	h.sendState("")
	h.send("", "SYSTEM_INFO_REQUEST", map[string]any{})
	done := make(chan struct{})
	defer close(done)
	go func() {
		t := time.NewTicker(30 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				c.Ping()
			}
		}
	}()
	for {
		raw, err := c.ReadMessage(5 * time.Minute)
		if err != nil {
			return err
		}
		var msg struct {
			ID   string         `json:"id"`
			Type string         `json:"type"`
			Body map[string]any `json:"body"`
		}
		if json.Unmarshal(raw, &msg) != nil {
			continue
		}
		go h.handle(msg.ID, msg.Type, msg.Body)
	}
}

func (h *HM) sendState(id string) {
	h.send(id, "PLUGIN_STATE_RESPONSE", map[string]any{"pluginReadinessStatus": "READY",
		"friendlyName": map[string]string{"de": "Shelly", "en": "Shelly"}})
	h.mu.Lock()
	h.readyAt = time.Now()
	h.mu.Unlock()
}

func (h *HM) handle(id, typ string, body map[string]any) {
	switch typ {
	case "PLUGIN_STATE_REQUEST":
		h.sendState(id)
	case "DISCOVER_REQUEST":
		var devs []map[string]any
		for _, x := range h.devices() {
			devs = append(devs, h.deviceJSON(x, true))
		}
		log.Printf("HCU: Suche – %d Geraete gemeldet", len(devs))
		h.send(id, "DISCOVER_RESPONSE", map[string]any{"success": true, "devices": orEmpty(devs)})
	case "INCLUSION_EVENT":
		ids := arr(body["deviceIds"])
		h.mu.Lock()
		for _, v := range ids {
			h.included[asString(v)] = true
		}
		h.mu.Unlock()
		h.saveIncluded()
		log.Printf("HCU: %d Geraete uebernommen", len(ids))
		h.sendStatus("", ids)
	case "EXCLUSION_EVENT":
		h.mu.Lock()
		for _, v := range arr(body["deviceIds"]) {
			delete(h.included, asString(v))
		}
		h.mu.Unlock()
		h.saveIncluded()
	case "STATUS_REQUEST":
		h.sendStatus(id, arr(body["deviceIds"]))
	case "CONTROL_REQUEST":
		dev := asString(body["deviceId"])
		err := h.control(dev, arr(body["features"]))
		if err == nil {
			// Rueckmeldung auch dann, wenn sich der Wert nicht geaendert hat
			h.mu.Lock()
			h.dirty[dev] = true
			h.mu.Unlock()
		}
		resp := map[string]any{"deviceId": dev, "success": err == nil}
		if err != nil {
			resp["error"] = map[string]any{"code": "CONTROL_FAILED", "message": err.Error()}
			log.Printf("HCU: Steuern von %s fehlgeschlagen: %v", dev, err)
		}
		h.send(id, "CONTROL_RESPONSE", resp)
	case "CONFIG_TEMPLATE_REQUEST":
		h.send(id, "CONFIG_TEMPLATE_RESPONSE", h.configTemplate())
	case "CONFIG_UPDATE_REQUEST":
		status, text := h.configUpdate(m(body["properties"]))
		h.send(id, "CONFIG_UPDATE_RESPONSE", map[string]any{"status": status, "message": text})
	case "SYSTEM_INFO_RESPONSE":
		ip := asString(body["ipAddress"])
		if net.ParseIP(ip) != nil {
			h.mu.Lock()
			first := h.hcuIP == ""
			h.hcuIP = ip
			h.mu.Unlock()
			log.Printf("HCU: Adresse %s", ip)
			if first {
				h.b.autoSearch()
			}
		}
	case "HMIP_SYSTEM_RESPONSE":
		h.deliver(id, body)
	case "ERROR_RESPONSE":
		log.Printf("HCU meldet Fehler: %s / %v", asString(m(body["error"])["message"]), body["originalMessage"])
		h.deliver(id, map[string]any{"code": -1, "error": body["error"]})
	}
}

func (h *HM) saveIncluded() {
	h.mu.Lock()
	var ids []string
	for id := range h.included {
		ids = append(ids, id)
	}
	h.mu.Unlock()
	sort.Strings(ids)
	h.b.cfg.mu.Lock()
	h.b.cfg.Included = ids
	h.b.cfg.mu.Unlock()
	h.b.cfg.Save()
}

func (h *HM) sendStatus(id string, ids []any) {
	want := map[string]bool{}
	for _, v := range ids {
		want[asString(v)] = true
	}
	var devs []map[string]any
	for _, x := range h.devices() {
		h.mu.Lock()
		inc := h.included[x.ID]
		h.mu.Unlock()
		if (len(want) > 0 && want[x.ID]) || (len(want) == 0 && inc) {
			devs = append(devs, h.deviceJSON(x, false))
		}
	}
	h.send(id, "STATUS_RESPONSE", map[string]any{"success": true, "devices": orEmpty(devs)})
}

// geaenderte Werte gebuendelt an die HCU melden
func (h *HM) flusher() {
	for range time.Tick(300 * time.Millisecond) {
		h.mu.Lock()
		var ids []string
		for id := range h.dirty {
			if h.included[id] {
				ids = append(ids, id)
			}
			delete(h.dirty, id)
		}
		h.mu.Unlock()
		for _, id := range ids {
			if x := h.find(id); x != nil {
				fs := h.features(*x, false)
				if os.Getenv("HCU_DEBUG") != "" {
					raw, _ := json.Marshal(fs)
					log.Printf("STATUS_EVENT %s %s", id, raw)
				}
				h.send("", "STATUS_EVENT", map[string]any{"deviceId": id, "features": fs})
			}
		}
	}
}

// neue Shellys: Plugin-Status erneut melden, damit die HCU sucht (hoechstens alle 20 s)
func (h *HM) kicker() {
	for range h.kick {
		time.Sleep(3 * time.Second)
		h.mu.Lock()
		wait := time.Until(h.readyAt.Add(20 * time.Second))
		h.mu.Unlock()
		if wait > 0 {
			time.Sleep(wait)
		}
		h.sendState("")
	}
}

func orEmpty[T any](x []T) []T {
	if x == nil {
		return []T{}
	}
	return x
}

// Netzwerk-Scan im Netz der HCU (der Container hat ein eigenes, internes Netz)
func (h *HM) scanHosts() []string {
	h.mu.Lock()
	ip := net.ParseIP(h.hcuIP).To4()
	h.mu.Unlock()
	if ip == nil {
		return nil
	}
	base := binary.BigEndian.Uint32(ip) &^ 0xff
	var out []string
	for i := uint32(1); i < 255; i++ {
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], base+i)
		if !net.IP(b[:]).Equal(ip) {
			out = append(out, net.IP(b[:]).String())
		}
	}
	return out
}

func (h *HM) HCUIP() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.hcuIP
}
