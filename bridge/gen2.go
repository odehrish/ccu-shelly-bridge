package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync/atomic"
	"time"
)

// Shelly Gen2, Gen3, Gen4 (Plus, Pro, Mini, ...): JSON-RPC ueber HTTP und WebSocket

var rpcID atomic.Int64

func hexSHA(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func cnonce() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

var digestRe = regexp.MustCompile(`(\w+)="?([^",]*)"?`)

func parseDigest(h string) map[string]string {
	out := map[string]string{}
	for _, mm := range digestRe.FindAllStringSubmatch(strings.TrimPrefix(h, "Digest "), -1) {
		out[mm[1]] = mm[2]
	}
	return out
}

func hostURL(host string) string {
	if strings.HasPrefix(host, "http") {
		return strings.TrimRight(host, "/")
	}
	return "http://" + host
}

var httpc = &http.Client{Timeout: 8 * time.Second}

// HTTP-RPC mit SHA-256-Digest-Anmeldung
func gen2Call(d *Device, method string, params map[string]any) (map[string]any, error) {
	return gen2CallHost(d.Host, d.User, d.Pass, method, params)
}

func gen2CallHost(host, user, pass, method string, params map[string]any) (map[string]any, error) {
	if params == nil {
		params = map[string]any{}
	}
	body, _ := json.Marshal(map[string]any{"id": rpcID.Add(1), "src": "ccushellybridge", "method": method, "params": params})
	do := func(auth string) (*http.Response, error) {
		req, _ := http.NewRequest("POST", hostURL(host)+"/rpc", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		return httpc.Do(req)
	}
	resp, err := do("")
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == 401 {
		ch := parseDigest(resp.Header.Get("WWW-Authenticate"))
		resp.Body.Close()
		if pass == "" {
			return nil, errors.New("Passwort erforderlich")
		}
		if user == "" {
			user = "admin"
		}
		cn := cnonce()
		ha1 := hexSHA(user + ":" + ch["realm"] + ":" + pass)
		ha2 := hexSHA("POST:/rpc")
		r := hexSHA(ha1 + ":" + ch["nonce"] + ":00000001:" + cn + ":auth:" + ha2)
		auth := fmt.Sprintf(`Digest username="%s", realm="%s", nonce="%s", uri="/rpc", algorithm=SHA-256, response="%s", qop=auth, nc=00000001, cnonce="%s"`,
			user, ch["realm"], ch["nonce"], r, cn)
		resp, err = do(auth)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode == 401 {
			resp.Body.Close()
			return nil, errors.New("Anmeldung am Shelly fehlgeschlagen (Passwort pruefen)")
		}
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out struct {
		Result map[string]any `json:"result"`
		Error  *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("ungueltige Antwort: %s", strings.TrimSpace(string(raw[:min(len(raw), 120)])))
	}
	if out.Error != nil {
		return nil, fmt.Errorf("%s (%d)", out.Error.Message, out.Error.Code)
	}
	return out.Result, nil
}

// Grunddaten ueber /shelly (ohne Anmeldung, alle Generationen)
type Probe struct {
	Host  string `json:"host"`
	ID    string `json:"id"`
	Gen   int    `json:"gen"`
	Model string `json:"model"`
	Name  string `json:"name"`
	FW    string `json:"fw"`
	Auth  bool   `json:"auth"`
	Added bool   `json:"added"`
}

func probe(host string) (*Probe, error) {
	cl := &http.Client{Timeout: 3 * time.Second}
	resp, err := cl.Get(hostURL(host) + "/shelly")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("kein Shelly (%s)", resp.Status)
	}
	var x map[string]any
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&x); err != nil {
		return nil, errors.New("kein Shelly")
	}
	p := &Probe{Host: host}
	p.ID = strings.ToLower(strings.ReplaceAll(asString(x["mac"]), ":", ""))
	if p.ID == "" {
		return nil, errors.New("kein Shelly")
	}
	if g := asFloat(x["gen"]); g >= 2 {
		p.Gen = int(g)
		p.Model = asString(x["app"])
		if p.Model == "" {
			p.Model = asString(x["model"])
		}
		p.Name = asString(x["name"])
		p.FW = asString(x["ver"])
		p.Auth = asBool(x["auth_en"])
	} else {
		p.Gen = 1
		p.Model = asString(x["type"])
		p.FW = asString(x["fw"])
		p.Auth = asBool(x["auth"])
	}
	return p, nil
}

func gen2Plan(d *Device) error {
	st, err := gen2Call(d, "Shelly.GetStatus", nil)
	if err != nil {
		return err
	}
	cfg, err := gen2Call(d, "Shelly.GetConfig", nil)
	if err != nil {
		return err
	}
	plan, bat := planGen2(st, cfg)
	d.Channels = mergeChannels(d.Channels, plan)
	d.Battery = bat
	if d.Name == "" {
		d.Name = asString(m(m(cfg["sys"])["device"])["name"])
	}
	return nil
}

var errReplan = errors.New("Konfiguration geaendert")

// hat sich durch eine Konfigurationsaenderung der Kanalplan geaendert (z. B. Eingang Schalter -> Taster)?
func (b *Bridge) gen2PlanChanged(d *Device) bool {
	st, err := gen2Call(d, "Shelly.GetStatus", nil)
	if err != nil {
		return false
	}
	cfg, err := gen2Call(d, "Shelly.GetConfig", nil)
	if err != nil {
		return false
	}
	plan, bat := planGen2(st, cfg)
	return !channelsEqual(mergeChannels(d.Channels, plan), d.Channels) || bat != d.Battery
}

// Verbindung halten: WebSocket mit Benachrichtigungen, sonst Abfrage
func (b *Bridge) runGen2(d *Device, stop chan struct{}) {
	backoff := 3 * time.Second
	for {
		select {
		case <-stop:
			return
		default:
		}
		if cur := b.cfg.Find(d.ID); cur != nil {
			d = cur
		}
		err := b.gen2Session(d, stop)
		if errors.Is(err, errReplan) {
			// Eingang/Ausgang am Shelly umgestellt: mit neuem Kanalplan sofort neu verbinden
			log.Printf("%s: Konfiguration geaendert – Kanaele werden neu eingelesen", d.Name)
			backoff = 3 * time.Second
			time.Sleep(500 * time.Millisecond)
			continue
		}
		if err != nil {
			b.setOnline(d, false, err.Error())
		}
		select {
		case <-stop:
			return
		case <-time.After(backoff):
		}
		if backoff < 60*time.Second {
			backoff *= 2
		}
	}
}

func (b *Bridge) gen2Session(d *Device, stop chan struct{}) error {
	st, err := gen2Call(d, "Shelly.GetStatus", nil)
	if err != nil {
		return err
	}
	cfg, err := gen2Call(d, "Shelly.GetConfig", nil)
	if err != nil {
		return err
	}
	l := b.L(d.ID)
	if info, err := gen2Call(d, "Shelly.GetDeviceInfo", nil); err == nil {
		l.setFW(asString(info["ver"]))
	}
	l.setStatus(st)
	l.config = cfg
	plan, bat := planGen2(st, cfg)
	d = b.updatePlan(d, plan, bat)
	b.syncBlu(d, cfg, st)
	b.setOnline(d, true, "")
	b.applyGen2(d, st)
	b.applyBluAll(d)

	ws, err := wsDial(strings.TrimPrefix(strings.TrimPrefix(d.Host, "http://"), "https://"), "/rpc", 8*time.Second)
	if err != nil {
		// ohne WebSocket regelmaessig abfragen
		return b.gen2Poll(d, stop)
	}
	l.ws = ws
	defer ws.Close()
	send := func(method string, auth map[string]any) error {
		req := map[string]any{"id": rpcID.Add(1), "src": "ccushellybridge-" + d.ID, "method": method}
		if auth != nil {
			req["auth"] = auth
		}
		bb, _ := json.Marshal(req)
		return ws.WriteText(bb)
	}
	if err := send("Shelly.GetStatus", nil); err != nil {
		return err
	}
	done := make(chan struct{})
	defer close(done)
	go func() {
		t := time.NewTicker(45 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-stop:
				ws.c.Close()
				return
			case <-t.C:
				send("Shelly.GetStatus", nil)
			}
		}
	}()
	var lastAuth time.Time
	var auth map[string]any
	for {
		msg, err := ws.ReadMessage(150 * time.Second)
		if err != nil {
			return err
		}
		var f map[string]any
		if json.Unmarshal(msg, &f) != nil {
			continue
		}
		if e := m(f["error"]); len(e) > 0 && asFloat(e["code"]) == 401 {
			if d.Pass == "" {
				return errors.New("Passwort erforderlich")
			}
			if time.Since(lastAuth) < 10*time.Second {
				return errors.New("Anmeldung am Shelly fehlgeschlagen (Passwort pruefen)")
			}
			ch := map[string]any{}
			json.Unmarshal([]byte(asString(e["message"])), &ch)
			user := d.User
			if user == "" {
				user = "admin"
			}
			cn := cnonce()
			realm := asString(ch["realm"])
			nonce := asString(ch["nonce"])
			ha1 := hexSHA(user + ":" + realm + ":" + d.Pass)
			ha2 := hexSHA("dummy_method:dummy_uri")
			resp := hexSHA(ha1 + ":" + nonce + ":1:" + cn + ":auth:" + ha2)
			auth = map[string]any{"realm": realm, "username": user, "nonce": ch["nonce"], "cnonce": cn, "response": resp, "algorithm": "SHA-256"}
			lastAuth = time.Now()
			send("Shelly.GetStatus", auth)
			continue
		}
		switch asString(f["method"]) {
		case "NotifyStatus", "NotifyFullStatus":
			b.applyGen2(d, l.merge(m(f["params"])))
			b.applyBluAll(d)
		case "NotifyEvent":
			for _, e := range arr(m(f["params"])["events"]) {
				if asString(m(e)["event"]) == "config_changed" && b.gen2PlanChanged(d) {
					return errReplan
				}
				b.gen2Event(d, m(e))
			}
		default:
			if r := m(f["result"]); len(r) > 0 && r["sys"] != nil {
				l.setStatus(r)
				b.setOnline(d, true, "")
				b.applyGen2(d, r)
				b.applyBluAll(d)
			}
		}
	}
}

func (b *Bridge) gen2Poll(d *Device, stop chan struct{}) error {
	l := b.L(d.ID)
	t := time.NewTicker(time.Duration(b.cfg.Get().PollSec) * time.Second)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return nil
		case <-t.C:
		}
		st, err := gen2Call(d, "Shelly.GetStatus", nil)
		if err != nil {
			return err
		}
		l.setStatus(st)
		b.setOnline(d, true, "")
		b.applyGen2(d, st)
		b.applyBluAll(d)
	}
}

// ---------------------------------------------------------------- BLU-Geraete ueber ein Shelly-Gateway

var bluKinds = map[int]string{0x01: "battery", 0x02: "temp", 0x45: "temp", 0x03: "hum", 0x2E: "hum", 0x05: "lux",
	0x21: "motion", 0x2D: "window", 0x1A: "window", 0x3A: "button", 0x3F: "rotation"}

func (b *Bridge) syncBlu(gw *Device, cfg, status map[string]any) {
	type sensor struct {
		id   int
		kind string
		idx  int
	}
	devs := map[string]map[string]any{}
	sensors := map[string][]sensor{}
	for k, v := range cfg {
		t, id := splitComp(k)
		c := m(v)
		addr := strings.ToLower(strings.ReplaceAll(asString(c["addr"]), ":", ""))
		if addr == "" {
			continue
		}
		switch t {
		case "bthomedevice":
			c["_id"] = id
			devs[addr] = c
		case "bthomesensor":
			kind := bluKinds[int(asFloat(c["obj_id"]))]
			if kind != "" {
				sensors[addr] = append(sensors[addr], sensor{id, kind, int(asFloat(c["idx"]))})
			}
		}
	}
	for addr, dc := range devs {
		ss := sensors[addr]
		sort.Slice(ss, func(i, j int) bool { return ss[i].id < ss[j].id })
		find := func(kind string) []sensor {
			var out []sensor
			for _, s := range ss {
				if s.kind == kind {
					out = append(out, s)
				}
			}
			return out
		}
		var plan []ChanMap
		model := "SENSOR"
		battery := len(find("battery")) > 0
		temps, hums, wins, mots, luxs, btns := find("temp"), find("hum"), find("window"), find("motion"), find("lux"), find("button")
		if len(temps) > 0 {
			comp := fmt.Sprintf("temp=%d", temps[0].id)
			if len(hums) > 0 {
				comp += fmt.Sprintf(",hum=%d", hums[0].id)
			}
			plan = append(plan, ChanMap{Role: "climate", Comp: comp})
			model = "HT"
		}
		for _, w := range wins {
			plan = append(plan, ChanMap{Role: "contact", Comp: fmt.Sprintf("window=%d", w.id)})
			model = "DW"
		}
		for _, mo := range mots {
			comp := fmt.Sprintf("motion=%d", mo.id)
			if len(luxs) > 0 {
				comp += fmt.Sprintf(",lux=%d", luxs[0].id)
			}
			plan = append(plan, ChanMap{Role: "motion", Comp: comp})
			model = "MOTION"
		}
		if len(mots) == 0 {
			for _, lx := range luxs {
				plan = append(plan, ChanMap{Role: "lux", Comp: fmt.Sprintf("lux=%d", lx.id)})
			}
		}
		for _, bt := range btns {
			plan = append(plan, ChanMap{Role: "button", Comp: fmt.Sprintf("button=%d", bt.id)})
			if model == "SENSOR" {
				model = "BUTTON"
			}
		}
		batComp := ""
		if bs := find("battery"); len(bs) > 0 {
			batComp = fmt.Sprint(bs[0].id)
		}
		old := b.cfg.Find(addr)
		var child Device
		if old != nil {
			child = *old
		} else {
			child = Device{ID: addr, Source: "blu", Gen: 2, BluAddr: asString(dc["addr"]), Name: asString(dc["name"])}
		}
		child.BluID = int(asFloat(dc["_id"]))
		child.Model = model
		child.Gateway = gw.ID
		child.Channels = mergeChannels(child.Channels, plan)
		child.Battery = battery
		child.BatComp = batComp
		structural := old == nil || !channelsEqual(child.Channels, old.Channels) || old.Battery != battery
		changed := structural || old.BluID != child.BluID || old.Model != model || old.Gateway != gw.ID || old.BatComp != batComp
		if changed {
			b.cfg.Put(&child)
			b.cfg.Save()
			if structural {
				b.hm.AnnounceDevice(&child)
			}
		}
	}
}

func (b *Bridge) applyBluAll(gw *Device) {
	for _, c := range b.cfg.List() {
		if c.Source == "blu" && c.Gateway == gw.ID {
			b.applyBlu(c)
		}
	}
}

func bluIDs(comp string) map[string]string {
	out := map[string]string{}
	for _, p := range strings.Split(comp, ",") {
		kv := strings.SplitN(p, "=", 2)
		if len(kv) == 2 {
			out[kv[0]] = kv[1]
		}
	}
	return out
}

func (b *Bridge) applyBlu(d *Device) {
	gw := b.cfg.Find(d.Gateway)
	if gw == nil {
		return
	}
	gl := b.L(gw.ID)
	st := gl.Status()
	gwOnline, _, _ := gl.state()
	h := b.hm
	dev := m(st[fmt.Sprintf("bthomedevice:%d", d.BluID)])
	last := asFloat(dev["last_updated_ts"])
	stale := last > 0 && time.Since(time.Unix(int64(last), 0)) > 3*time.Hour
	h.Set(d.Address()+":0", "UNREACH", !gwOnline || stale, false)
	if r := dev["rssi"]; r != nil {
		h.Set(d.Address()+":0", "RSSI_DEVICE", int(asFloat(r)), false)
	}
	sens := func(id string) any { return m(st["bthomesensor:"+id])["value"] }
	for _, c := range d.Channels {
		ids := bluIDs(c.Comp)
		a := fmt.Sprintf("%s:%d", d.Address(), c.Index)
		switch c.Role {
		case "climate":
			if v := sens(ids["temp"]); v != nil {
				h.Set(a, "ACTUAL_TEMPERATURE", round1(asFloat(v)), false)
			}
			if id, ok := ids["hum"]; ok {
				if v := sens(id); v != nil {
					h.Set(a, "HUMIDITY", int(math.Round(asFloat(v))), false)
				}
			}
		case "contact":
			if v := sens(ids["window"]); v != nil {
				s := 0
				if asBool(v) {
					s = 1
				}
				h.Set(a, "STATE", s, false)
			}
		case "motion":
			if v := sens(ids["motion"]); v != nil {
				h.Set(a, "MOTION", asBool(v), false)
			}
			if id, ok := ids["lux"]; ok {
				if v := sens(id); v != nil {
					h.Set(a, "ILLUMINATION", asFloat(v), false)
				}
			}
		case "lux":
			if v := sens(ids["lux"]); v != nil {
				h.Set(a, "CURRENT_ILLUMINATION", asFloat(v), false)
			}
		}
	}
	var bat any
	if d.BatComp != "" {
		bat = sens(d.BatComp)
	}
	if bat == nil {
		bat = dev["battery"]
	}
	if bat != nil && d.Battery {
		pct := int(asFloat(bat))
		h.Set(d.Address()+":0", "BATTERY_LEVEL", pct, false)
		h.Set(d.Address()+":0", "LOW_BAT", pct > 0 && pct < 20, false)
	}
}

func (b *Bridge) bluEvent(gw *Device, comp, key, kind string, ev map[string]any) {
	t, id := splitComp(comp)
	for _, c := range b.cfg.List() {
		if c.Source != "blu" || c.Gateway != gw.ID {
			continue
		}
		for _, ch := range c.Channels {
			if ch.Role != "button" {
				continue
			}
			ids := bluIDs(ch.Comp)
			if (t == "bthomesensor" && ids["button"] == fmt.Sprint(id)) || (t == "bthomedevice" && c.BluID == id) {
				b.hm.Set(fmt.Sprintf("%s:%d", c.Address(), ch.Index), key, true, true)
				b.hm.Press(fmt.Sprintf("%s:%d", c.Address(), ch.Index), kind)
				if t == "bthomedevice" {
					return
				}
			}
		}
	}
	log.Printf("BLU-Ereignis ohne Zuordnung: %s %s", comp, key)
}
