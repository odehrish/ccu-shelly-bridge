package main

import (
	"fmt"
	"log"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Laufzeitzustand je Shelly
type Live struct {
	online   bool
	lastSeen time.Time
	status   map[string]any
	config   map[string]any
	fw       string
	err      string
	inputCnt map[int]int
	stop     chan struct{}
	ws       *wsConn
	onTime   map[int]float64
	mu       sync.Mutex // schuetzt inputCnt und onTime
}

func (l *Live) setStatus(st map[string]any) {
	l.mu.Lock()
	l.status = st
	l.mu.Unlock()
}

func (l *Live) merge(ch map[string]any) map[string]any {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.status = mergeStatus(l.status, ch)
	l.lastSeen = time.Now()
	return l.status
}

func (l *Live) Status() map[string]any {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.status
}

func (l *Live) state() (bool, string, time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.online, l.err, l.lastSeen
}

func (l *Live) setFW(fw string) {
	l.mu.Lock()
	l.fw = fw
	l.mu.Unlock()
}

func (l *Live) FW() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.fw
}

func (l *Live) takeOnTime(idx int) float64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	ot := l.onTime[idx]
	delete(l.onTime, idx)
	return ot
}

type Bridge struct {
	cfg   *Config
	hm    *HM
	mu    sync.Mutex
	live  map[string]*Live
	disc  *Discovery
	cloud *CloudClient
}

func newBridge(cfg *Config) *Bridge {
	b := &Bridge{cfg: cfg, live: map[string]*Live{}}
	b.hm = newHM(b)
	b.disc = &Discovery{b: b}
	b.cloud = newCloud(b)
	return b
}

func (b *Bridge) L(id string) *Live {
	b.mu.Lock()
	defer b.mu.Unlock()
	l := b.live[id]
	if l == nil {
		l = &Live{status: map[string]any{}, config: map[string]any{}, inputCnt: map[int]int{}, onTime: map[int]float64{}}
		b.live[id] = l
	}
	return l
}

func (b *Bridge) firmware(d *Device) string {
	if d.Source == "blu" {
		return "BLU"
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if l := b.live[d.ID]; l != nil && l.FW() != "" {
		fw := l.FW()
		if i := strings.Index(fw, "/"); i >= 0 {
			fw = fw[i+1:]
		}
		if len(fw) > 20 {
			fw = fw[:20]
		}
		return fw
	}
	return ""
}

func (b *Bridge) Start() {
	for _, d := range b.cfg.List() {
		b.startDevice(d)
	}
	go b.cloud.loop()
	go b.watchdog()
	// nach einem Neustart der Bridge die bisherige Anmeldung der Zentrale weiter nutzen
	b.cfg.mu.Lock()
	saved := map[string]string{}
	for u, id := range b.cfg.Clients {
		saved[u] = id
	}
	b.cfg.mu.Unlock()
	for u, id := range saved {
		b.hm.mu.Lock()
		b.hm.callbacks[u] = id
		b.hm.mu.Unlock()
		go b.hm.announceAll(u, id)
	}
}

func (b *Bridge) startDevice(d *Device) {
	if d.Source != "local" {
		return
	}
	l := b.L(d.ID)
	if l.stop != nil {
		return
	}
	l.stop = make(chan struct{})
	if d.Gen >= 2 {
		go b.runGen2(d, l.stop)
	} else {
		go b.runGen1(d, l.stop)
	}
}

func (b *Bridge) stopDevice(id string) {
	b.mu.Lock()
	l := b.live[id]
	delete(b.live, id)
	b.mu.Unlock()
	if l != nil && l.stop != nil {
		close(l.stop)
		if l.ws != nil {
			l.ws.c.Close()
		}
	}
}

// Erreichbarkeit regelmaessig pruefen (BLU-Sensoren und schlafende Geraete)
func (b *Bridge) watchdog() {
	for range time.Tick(30 * time.Second) {
		for _, d := range b.cfg.List() {
			if d.Source == "blu" {
				b.applyBlu(d)
			} else if d.Battery && d.Gen == 1 {
				_, _, last := b.L(d.ID).state()
				b.hm.Set(d.Address()+":0", "UNREACH", time.Since(last) > 26*time.Hour, false)
			}
		}
	}
}

func (b *Bridge) setOnline(d *Device, on bool, err string) {
	l := b.L(d.ID)
	l.mu.Lock()
	l.online = on
	l.err = err
	if on {
		l.lastSeen = time.Now()
	}
	last := l.lastSeen
	l.mu.Unlock()
	unreach := !on
	if d.Battery && d.Gen == 1 && !on {
		unreach = time.Since(last) > 26*time.Hour
	}
	b.hm.Set(d.Address()+":0", "UNREACH", unreach, false)
	for _, c := range b.cfg.List() {
		if c.Source == "blu" && c.Gateway == d.ID {
			b.applyBlu(c)
		}
	}
}

// ---------------------------------------------------------------- Kanaele aus dem Geraetestatus

func compSort(keys []string) []string {
	order := map[string]int{"switch": 1, "cover": 2, "light": 3, "rgb": 3, "rgbw": 3, "cct": 3, "input": 4, "temperature": 5, "humidity": 6,
		"illuminance": 7, "pm1": 8, "em1": 8, "em": 8, "relays": 1, "rollers": 2, "lights": 3, "inputs": 4, "meters": 8, "emeters": 8}
	sort.Slice(keys, func(i, j int) bool {
		ti, ii := splitComp(keys[i])
		tj, ij := splitComp(keys[j])
		oi, oj := order[ti], order[tj]
		if oi != oj {
			return oi < oj
		}
		if ti != tj {
			return ti < tj
		}
		return ii < ij
	})
	return keys
}

func splitComp(k string) (string, int) {
	i := strings.Index(k, ":")
	if i < 0 {
		return k, 0
	}
	n, _ := strconv.Atoi(k[i+1:])
	return k[:i], n
}

func m(v any) map[string]any {
	x, _ := v.(map[string]any)
	if x == nil {
		return map[string]any{}
	}
	return x
}

func arr(v any) []any {
	x, _ := v.([]any)
	return x
}

// Gen2+: Kanaele aus Shelly.GetStatus und Shelly.GetConfig
func planGen2(status, config map[string]any) ([]ChanMap, bool) {
	var out []ChanMap
	battery := false
	keys := make([]string, 0, len(status))
	for k := range status {
		keys = append(keys, k)
	}
	for _, k := range compSort(keys) {
		t, id := splitComp(k)
		st := m(status[k])
		name := asString(m(config[k])["name"])
		switch t {
		case "switch":
			out = append(out, ChanMap{Role: "switch", Comp: k, Label: name})
			if _, ok := st["apower"]; ok {
				out = append(out, ChanMap{Role: "power", Comp: k, Label: name})
			}
		case "cover":
			out = append(out, ChanMap{Role: "cover", Comp: k, Label: name})
			if _, ok := st["apower"]; ok {
				out = append(out, ChanMap{Role: "power", Comp: k, Label: name})
			}
		case "light", "rgb", "rgbw", "cct":
			out = append(out, ChanMap{Role: "light", Comp: k, Label: name})
		case "input":
			switch asString(m(config[k])["type"]) {
			case "button":
				out = append(out, ChanMap{Role: "button", Comp: k, Label: name})
			case "switch", "":
				out = append(out, ChanMap{Role: "input", Comp: k, Label: name})
			}
		case "temperature":
			comp := k
			if _, ok := status[fmt.Sprintf("humidity:%d", id)]; ok {
				comp += fmt.Sprintf(",humidity:%d", id)
			}
			out = append(out, ChanMap{Role: "climate", Comp: comp, Label: name})
		case "illuminance":
			out = append(out, ChanMap{Role: "lux", Comp: k, Label: name})
		case "pm1", "em1", "em":
			out = append(out, ChanMap{Role: "power", Comp: k, Label: name})
		case "devicepower":
			if _, ok := st["battery"]; ok {
				battery = true
			}
		}
	}
	return out, battery
}

// Gen1: Kanaele aus /status und /settings
func planGen1(status, settings map[string]any) ([]ChanMap, bool) {
	var out []ChanMap
	battery := false
	roller := asString(settings["mode"]) == "roller"
	relaysCfg := arr(settings["relays"])
	meters := arr(status["meters"])
	if roller {
		for i := range arr(status["rollers"]) {
			out = append(out, ChanMap{Role: "cover", Comp: fmt.Sprintf("rollers:%d", i), Label: asString(m(at(arr(settings["rollers"]), i))["name"])})
		}
	} else {
		for i := range arr(status["relays"]) {
			name := asString(m(at(relaysCfg, i))["name"])
			out = append(out, ChanMap{Role: "switch", Comp: fmt.Sprintf("relays:%d", i), Label: name})
			if i < len(meters) && asBool(m(meters[i])["is_valid"]) {
				out = append(out, ChanMap{Role: "power", Comp: fmt.Sprintf("meters:%d", i), Label: name})
			}
		}
	}
	for i := range arr(status["emeters"]) {
		out = append(out, ChanMap{Role: "power", Comp: fmt.Sprintf("emeters:%d", i)})
	}
	for i := range arr(status["lights"]) {
		out = append(out, ChanMap{Role: "light", Comp: fmt.Sprintf("lights:%d", i), Label: asString(m(at(arr(settings["lights"]), i))["name"])})
	}
	typ := asString(m(settings["device"])["type"])
	for i := range arr(status["inputs"]) {
		bt := asString(m(at(relaysCfg, i))["btn_type"])
		if bt == "" {
			bt = asString(m(at(arr(settings["lights"]), i))["btn_type"])
		}
		if strings.HasPrefix(typ, "SHIX3") || strings.HasPrefix(typ, "SHBTN") || bt == "momentary" || bt == "detached" || bt == "momentary_on_release" || bt == "action" {
			out = append(out, ChanMap{Role: "button", Comp: fmt.Sprintf("inputs:%d", i)})
		}
	}
	if _, ok := status["tmp"]; ok {
		comp := "tmp"
		if _, ok := status["hum"]; ok {
			comp = "tmp,hum"
		}
		if asBool(m(status["tmp"])["is_valid"]) || status["hum"] != nil || typ == "SHHT-1" {
			out = append(out, ChanMap{Role: "climate", Comp: comp})
		}
	}
	ext := m(status["ext_temperature"])
	keys := make([]string, 0, len(ext))
	for k := range ext {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		comp := "ext:" + k
		if _, ok := m(status["ext_humidity"])[k]; ok {
			comp += ",exthum:" + k
		}
		out = append(out, ChanMap{Role: "climate", Comp: comp})
	}
	if s, ok := status["sensor"]; ok && m(s)["state"] != nil {
		out = append(out, ChanMap{Role: "contact", Comp: "sensor"})
	}
	if _, ok := status["lux"]; ok {
		out = append(out, ChanMap{Role: "lux", Comp: "lux"})
	}
	if _, ok := status["bat"]; ok {
		battery = true
	}
	return out, battery
}

// Statusaenderungen in eine neue Karte uebernehmen (die alte wird ggf. noch parallel gelesen)
func mergeStatus(old, changes map[string]any) map[string]any {
	out := make(map[string]any, len(old)+len(changes))
	for k, v := range old {
		out[k] = v
	}
	for k, v := range changes {
		if k == "ts" {
			continue
		}
		nv, ok := v.(map[string]any)
		if !ok {
			out[k] = v
			continue
		}
		merged := map[string]any{}
		for kk, vv := range m(old[k]) {
			merged[kk] = vv
		}
		for kk, vv := range nv {
			merged[kk] = vv
		}
		out[k] = merged
	}
	return out
}

func at(a []any, i int) any {
	if i < len(a) {
		return a[i]
	}
	return nil
}

// bestehende Kanalnummern behalten, neue hinten anfuegen
func mergeChannels(old, plan []ChanMap) []ChanMap {
	key := func(c ChanMap) string { return c.Role + "|" + c.Comp }
	used := map[int]bool{}
	byKey := map[string]ChanMap{}
	for _, c := range old {
		byKey[key(c)] = c
		used[c.Index] = true
	}
	next := 1
	var out []ChanMap
	for _, c := range plan {
		if o, ok := byKey[key(c)]; ok {
			c.Index = o.Index
		} else {
			for used[next] {
				next++
			}
			c.Index = next
			used[next] = true
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Index < out[j].Index })
	return out
}

func channelsEqual(a, b []ChanMap) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Index != b[i].Index || a[i].Role != b[i].Role || a[i].Comp != b[i].Comp {
			return false
		}
	}
	return true
}

// ---------------------------------------------------------------- Werte in die Zentrale spiegeln

func (b *Bridge) chAddr(d *Device, c ChanMap) string {
	return fmt.Sprintf("%s:%d", d.Address(), c.Index)
}

func round1(x float64) float64 { return math.Round(x*10) / 10 }

func (b *Bridge) applyGen2(d *Device, status map[string]any) {
	h := b.hm
	if w := m(status["wifi"]); w["rssi"] != nil {
		h.Set(d.Address()+":0", "RSSI_DEVICE", int(asFloat(w["rssi"])), false)
	}
	if dp := m(status["devicepower:0"]); dp["battery"] != nil {
		pct := int(asFloat(m(dp["battery"])["percent"]))
		h.Set(d.Address()+":0", "BATTERY_LEVEL", pct, false)
		h.Set(d.Address()+":0", "LOW_BAT", pct > 0 && pct < 20, false)
	}
	for _, c := range d.Channels {
		a := b.chAddr(d, c)
		parts := strings.Split(c.Comp, ",")
		st := m(status[parts[0]])
		if len(st) == 0 {
			continue
		}
		switch c.Role {
		case "switch":
			if v, ok := st["output"]; ok {
				h.Set(a, "STATE", asBool(v), false)
			}
		case "power":
			p := st["apower"]
			if p == nil {
				p = st["total_act_power"]
			}
			if p != nil {
				h.Set(a, "POWER", round1(asFloat(p)), false)
			}
			if e := m(st["aenergy"]); e["total"] != nil {
				h.Set(a, "ENERGY_COUNTER", round1(asFloat(e["total"])), false)
			}
			if v := st["voltage"]; v != nil {
				h.Set(a, "VOLTAGE", round1(asFloat(v)), false)
			}
			if v := st["current"]; v != nil {
				h.Set(a, "CURRENT", math.Round(asFloat(v)*1000), false)
			}
		case "cover":
			if p, ok := st["current_pos"]; ok && p != nil {
				h.Set(a, "LEVEL", asFloat(p)/100, false)
			}
			state := asString(st["state"])
			h.Set(a, "WORKING", state == "opening" || state == "closing", false)
			dir := 0
			if state == "opening" {
				dir = 1
			} else if state == "closing" {
				dir = 2
			}
			h.Set(a, "DIRECTION", dir, false)
		case "light":
			lv := 0.0
			if asBool(st["output"]) {
				lv = asFloat(st["brightness"]) / 100
				if st["brightness"] == nil {
					lv = 1
				}
			}
			h.Set(a, "LEVEL", lv, false)
		case "input":
			if v, ok := st["state"]; ok {
				h.Set(a, "STATE", asBool(v), false)
			}
		case "climate":
			if v := st["tC"]; v != nil {
				h.Set(a, "ACTUAL_TEMPERATURE", round1(asFloat(v)), false)
			}
			if len(parts) > 1 {
				if v := m(status[parts[1]])["rh"]; v != nil {
					h.Set(a, "HUMIDITY", int(math.Round(asFloat(v))), false)
				}
			}
		case "lux":
			if v := st["lux"]; v != nil {
				h.Set(a, "CURRENT_ILLUMINATION", asFloat(v), false)
			}
		}
	}
}

func (b *Bridge) applyGen1(d *Device, status map[string]any) {
	h := b.hm
	if w := m(status["wifi_sta"]); w["rssi"] != nil {
		h.Set(d.Address()+":0", "RSSI_DEVICE", int(asFloat(w["rssi"])), false)
	}
	if bat := m(status["bat"]); bat["value"] != nil {
		pct := int(asFloat(bat["value"]))
		h.Set(d.Address()+":0", "BATTERY_LEVEL", pct, false)
		h.Set(d.Address()+":0", "LOW_BAT", pct > 0 && pct < 20, false)
	}
	l := b.L(d.ID)
	for _, c := range d.Channels {
		a := b.chAddr(d, c)
		t, i := splitComp(strings.Split(c.Comp, ",")[0])
		switch c.Role {
		case "switch":
			if r := m(at(arr(status["relays"]), i)); r["ison"] != nil {
				h.Set(a, "STATE", asBool(r["ison"]), false)
			}
		case "power":
			x := m(at(arr(status[t]), i))
			if x["power"] != nil {
				h.Set(a, "POWER", round1(asFloat(x["power"])), false)
			}
			if x["total"] != nil {
				tot := asFloat(x["total"])
				if t == "meters" {
					tot = tot / 60
				}
				h.Set(a, "ENERGY_COUNTER", round1(tot), false)
			}
			if x["voltage"] != nil {
				h.Set(a, "VOLTAGE", round1(asFloat(x["voltage"])), false)
			}
			if x["current"] != nil {
				h.Set(a, "CURRENT", math.Round(asFloat(x["current"])*1000), false)
			}
		case "cover":
			r := m(at(arr(status["rollers"]), i))
			if r["current_pos"] != nil && asBool(r["positioning"]) {
				h.Set(a, "LEVEL", asFloat(r["current_pos"])/100, false)
			}
			state := asString(r["state"])
			h.Set(a, "WORKING", state == "open" || state == "close", false)
			dir := 0
			if state == "open" {
				dir = 1
			} else if state == "close" {
				dir = 2
			}
			h.Set(a, "DIRECTION", dir, false)
		case "light":
			x := m(at(arr(status["lights"]), i))
			lv := 0.0
			if asBool(x["ison"]) {
				br := x["brightness"]
				if br == nil {
					br = x["gain"]
				}
				lv = 1
				if br != nil {
					lv = asFloat(br) / 100
				}
			}
			h.Set(a, "LEVEL", lv, false)
		case "button":
			x := m(at(arr(status["inputs"]), i))
			cnt := int(asFloat(x["event_cnt"]))
			l.mu.Lock()
			prev, ok := l.inputCnt[i]
			l.inputCnt[i] = cnt
			l.mu.Unlock()
			if ok && cnt != prev && cnt > 0 {
				key := "PRESS_SHORT"
				if strings.HasPrefix(asString(x["event"]), "L") {
					key = "PRESS_LONG"
				}
				h.Set(a, key, true, true)
			}
		case "climate":
			parts := strings.Split(c.Comp, ",")
			if parts[0] == "tmp" {
				tm := m(status["tmp"])
				v := tm["tC"]
				if v == nil {
					v = tm["value"]
				}
				if v != nil {
					h.Set(a, "ACTUAL_TEMPERATURE", round1(asFloat(v)), false)
				}
				if hu := m(status["hum"])["value"]; hu != nil {
					h.Set(a, "HUMIDITY", int(math.Round(asFloat(hu))), false)
				}
			} else {
				k := strings.TrimPrefix(parts[0], "ext:")
				if v := m(m(status["ext_temperature"])[k])["tC"]; v != nil {
					h.Set(a, "ACTUAL_TEMPERATURE", round1(asFloat(v)), false)
				}
				if v := m(m(status["ext_humidity"])[k])["hum"]; v != nil {
					h.Set(a, "HUMIDITY", int(math.Round(asFloat(v))), false)
				}
			}
		case "contact":
			st := asString(m(status["sensor"])["state"])
			v := 0
			if st == "open" {
				v = 1
			}
			h.Set(a, "STATE", v, false)
		case "lux":
			if v := m(status["lux"])["value"]; v != nil {
				h.Set(a, "CURRENT_ILLUMINATION", asFloat(v), false)
			}
		}
	}
}

// Tastendruck-Ereignisse (Gen2 NotifyEvent)
func (b *Bridge) gen2Event(d *Device, ev map[string]any) {
	comp := asString(ev["component"])
	name := asString(ev["event"])
	key := ""
	switch name {
	case "single_push", "double_push", "triple_push", "short_push":
		key = "PRESS_SHORT"
	case "long_push", "long_press":
		key = "PRESS_LONG"
	default:
		return
	}
	if strings.HasPrefix(comp, "bthome") {
		b.bluEvent(d, comp, key, ev)
		return
	}
	for _, c := range d.Channels {
		if c.Role == "button" && c.Comp == comp {
			b.hm.Set(b.chAddr(d, c), key, true, true)
		}
	}
}

// ---------------------------------------------------------------- Steuern aus der Zentrale

func (b *Bridge) Control(addr, key string, v any) error {
	dev, idx := splitAddr(addr)
	d := b.cfg.Find(dev)
	if d == nil {
		return rpcFault{-2, "Unknown instance"}
	}
	if idx == 0 || d.Source == "blu" {
		return nil
	}
	var ch *ChanMap
	for i := range d.Channels {
		if d.Channels[i].Index == idx {
			ch = &d.Channels[i]
		}
	}
	if ch == nil {
		return rpcFault{-2, "Unknown instance"}
	}
	l := b.L(d.ID)
	t, n := splitComp(strings.Split(ch.Comp, ",")[0])
	var err error
	switch {
	case key == "ON_TIME":
		l.mu.Lock()
		l.onTime[idx] = asFloat(v)
		l.mu.Unlock()
		return nil
	case ch.Role == "switch" && key == "STATE":
		on := asBool(v)
		ot := l.takeOnTime(idx)
		err = b.doSwitch(d, n, on, ot)
		if err == nil {
			b.hm.Set(addr, "STATE", on, false)
		}
	case ch.Role == "cover" && key == "LEVEL":
		err = b.doCover(d, t, n, int(math.Round(asFloat(v)*100)), false)
	case ch.Role == "cover" && key == "STOP":
		err = b.doCover(d, t, n, 0, true)
	case ch.Role == "light" && key == "LEVEL":
		lv := asFloat(v)
		ot := l.takeOnTime(idx)
		err = b.doLight(d, t, n, lv, ot)
		if err == nil {
			b.hm.Set(addr, "LEVEL", lv, false)
		}
	case ch.Role == "button" && (key == "PRESS_SHORT" || key == "PRESS_LONG"):
		b.hm.Set(addr, key, true, true)
	default:
		return nil
	}
	if err != nil {
		log.Printf("%s %s: %v", d.Name, key, err)
		return rpcFault{-1, err.Error()}
	}
	return nil
}

func (b *Bridge) doSwitch(d *Device, n int, on bool, onTime float64) error {
	if d.Source == "cloud" {
		body := map[string]any{"id": d.CloudID, "channel": n, "on": on}
		if onTime > 0 && onTime < 111600 {
			body["toggle_after"] = onTime
		}
		return b.cloud.Set("switch", body)
	}
	if d.Gen >= 2 {
		p := map[string]any{"id": n, "on": on}
		if onTime > 0 && onTime < 111600 {
			p["toggle_after"] = onTime
		}
		_, err := gen2Call(d, "Switch.Set", p)
		return err
	}
	q := "turn=off"
	if on {
		q = "turn=on"
	}
	if onTime > 0 && onTime < 111600 {
		q += fmt.Sprintf("&timer=%g", onTime)
	}
	_, err := gen1Get(d, fmt.Sprintf("/relay/%d?%s", n, q))
	return err
}

func (b *Bridge) doCover(d *Device, t string, n, pos int, stop bool) error {
	if pos < 0 {
		pos = 0
	}
	if pos > 100 {
		pos = 100
	}
	if d.Source == "cloud" {
		body := map[string]any{"id": d.CloudID, "channel": n, "position": pos}
		if stop {
			body["position"] = "stop"
		}
		return b.cloud.Set("cover", body)
	}
	if d.Gen >= 2 {
		var err error
		if stop {
			_, err = gen2Call(d, "Cover.Stop", map[string]any{"id": n})
		} else if pos == 100 {
			_, err = gen2Call(d, "Cover.Open", map[string]any{"id": n})
		} else if pos == 0 {
			_, err = gen2Call(d, "Cover.Close", map[string]any{"id": n})
		} else {
			_, err = gen2Call(d, "Cover.GoToPosition", map[string]any{"id": n, "pos": pos})
		}
		return err
	}
	q := fmt.Sprintf("go=to_pos&roller_pos=%d", pos)
	if stop {
		q = "go=stop"
	}
	_, err := gen1Get(d, fmt.Sprintf("/roller/%d?%s", n, q))
	return err
}

func (b *Bridge) doLight(d *Device, t string, n int, lv float64, onTime float64) error {
	on := lv > 0.004
	br := int(math.Round(lv * 100))
	if br < 1 {
		br = 1
	}
	if d.Source == "cloud" {
		body := map[string]any{"id": d.CloudID, "channel": n, "on": on}
		if on {
			body["brightness"] = br
		}
		return b.cloud.Set("light", body)
	}
	if d.Gen >= 2 {
		method := map[string]string{"light": "Light.Set", "rgb": "RGB.Set", "rgbw": "RGBW.Set", "cct": "CCT.Set"}[t]
		if method == "" {
			method = "Light.Set"
		}
		p := map[string]any{"id": n, "on": on}
		if on {
			p["brightness"] = br
		}
		if onTime > 0 && onTime < 111600 {
			p["toggle_after"] = onTime
		}
		_, err := gen2Call(d, method, p)
		return err
	}
	q := "turn=off"
	if on {
		q = fmt.Sprintf("turn=on&brightness=%d", br)
	}
	if onTime > 0 && onTime < 111600 {
		q += fmt.Sprintf("&timer=%g", onTime)
	}
	_, err := gen1Get(d, fmt.Sprintf("/light/%d?%s", n, q))
	return err
}

// ---------------------------------------------------------------- Geraete verwalten

func (b *Bridge) AddDevice(d *Device) {
	isNew := b.cfg.Find(d.ID) == nil
	b.cfg.Put(d)
	b.cfg.Save()
	b.startDevice(d)
	if isNew {
		b.hm.AnnounceDevice(d)
	}
}

// Kanalplan nach neuem Status aktualisieren und bei Aenderung neu anmelden
func (b *Bridge) updatePlan(d *Device, plan []ChanMap, battery bool) *Device {
	merged := mergeChannels(d.Channels, plan)
	if channelsEqual(merged, d.Channels) && d.Battery == battery {
		return d
	}
	// Kopie ablegen: andere Goroutinen lesen evtl. noch das bisherige Geraet
	nd := *d
	nd.Channels = merged
	nd.Battery = battery
	b.cfg.Put(&nd)
	b.cfg.Save()
	b.hm.AnnounceDevice(&nd)
	return &nd
}

func (b *Bridge) RemoveDevice(id string, notify bool) {
	d := b.cfg.Find(id)
	if d == nil {
		return
	}
	b.stopDevice(d.ID)
	b.cfg.Remove(d.ID)
	if notify {
		b.hm.RemoveDevice(d)
	}
	for _, c := range b.cfg.List() {
		if c.Source == "blu" && c.Gateway == d.ID {
			b.cfg.Remove(c.ID)
			if notify {
				b.hm.RemoveDevice(c)
			}
		}
	}
	b.cfg.Save()
}

// Namen aus der Shelly-App in die Zentrale uebernehmen und Geraete direkt freigeben
var nameMu sync.Mutex

func (b *Bridge) nameDevices() {
	nameMu.Lock()
	defer nameMu.Unlock()
	var sb strings.Builder
	// nur Standardnamen ("<Typ> <Adresse>") werden ersetzt, eigene Namen bleiben erhalten
	devs := b.cfg.List()
	for _, d := range devs {
		name := d.Name
		if name == "" {
			name = "Shelly " + d.Model + " " + strings.ToUpper(d.ID[max(0, len(d.ID)-4):])
		}
		roles := map[string]int{}
		for _, c := range d.Channels {
			roles[c.Role]++
		}
		suffix := map[string]string{"button": " Taster", "input": " Eingang", "lux": " Helligkeit", "power": " Verbrauch"}
		primary := false
		for r := range roles {
			if r == "switch" || r == "cover" || r == "light" || r == "climate" || r == "contact" || r == "motion" {
				primary = true
			}
		}
		if !primary {
			suffix = map[string]string{"power": " Verbrauch"}
		}
		var chs strings.Builder
		for _, c := range d.Channels {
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
			chs.WriteString(fmt.Sprintf("      if (sA == sAddr # \":%d\") { if (oC.Name().Find(sAddr) >= 0) { oC.Name(%s); } }\n", c.Index, regaQuote(cn)))
		}
		sb.WriteString("sAddr = " + regaQuote(d.Address()) + "; sName = " + regaQuote(name) + "; oDev = null;\n")
		sb.WriteString(`foreach (sId, dom.GetObject(ID_DEVICES).EnumUsedIDs()) { o = dom.GetObject(sId); if (o) { if (o.Address() == sAddr) { oDev = o; } } }
if (oDev) {
  if (oDev.Name().Find(sAddr) >= 0) { oDev.Name(sName); }
  foreach (sC, oDev.Channels()) {
    oC = dom.GetObject(sC);
    if (oC) {
      sA = oC.Address();
      if (sA == sAddr # ":0") { if (oC.Name().Find(sAddr) >= 0) { oC.Name(sName # ":0"); } }
` + chs.String() + `      oC.ReadyConfig(true);
    }
  }
  oDev.ReadyConfig(true, false);
}
`)
		// Steuerelemente der WebUI auch fuer bereits angelegte Datenpunkte nachziehen
		for _, c := range d.Channels {
			_, ps := channelParams(d, c.Index)
			for _, p := range ps {
				if p.Ctl == "" {
					continue
				}
				dp := regaQuote(fmt.Sprintf("Shelly.%s:%d.%s", d.Address(), c.Index, p.ID))
				cv := regaQuote(p.Ctl)
				sb.WriteString("o = dom.GetObject(" + dp + "); if (o) { if (o.MetaData(\"CONTROL\") != " + cv + ") { o.RemoveMetaData(\"CONTROL\"); o.AddMetaData(\"CONTROL\", " + cv + "); } }\n")
			}
		}
	}
	if len(devs) == 0 {
		return
	}
	script := "string sAddr; string sName; string sId; string sC; string sA; object oDev; object oC; object o;\n" + sb.String()
	if _, err := regaScript(script); err != nil {
		log.Printf("Namen setzen fehlgeschlagen: %v", err)
	}
}
