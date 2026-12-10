//go:build hcu

package main

import (
	"encoding/json"
	"fmt"
	"log"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Taster an Shellys (Eingang im Tastermodus, Gen1-Taster, BLU Button) in der HCU.
// Die Connect API 1.0.1 kennt keine Tastendruecke, deshalb gibt es zwei Wege:
//  1. Hilfsgeraete je Druckart (kurz, doppelt, lang): Kontakt, der bei jedem Druck kurz ausloest –
//     darauf lassen sich Automationen in der Homematic IP App bauen.
//  2. Direkte Aktionen: je Taster und Druckart in HCUweb einstellbar; das Plugin schickt die passende
//     Anfrage an das Homematic-IP-System (HMIP_SYSTEM_REQUEST), z. B. Licht umschalten oder Alarm scharf.

var btnKinds = []struct{ key, label, verb string }{
	{"short", "kurz", "Kurz drücken"},
	{"double", "doppelt", "Doppelt drücken"},
	{"long", "lang", "Lang drücken"},
}

const noAction = "– keine Aktion –"
const pulseTime = 1500 * time.Millisecond

func helperID(d *Device, c ChanMap, kind string) string {
	return fmt.Sprintf("%s-%d-%s", d.Address(), c.Index, kind)
}

func actionKey(d *Device, c ChanMap, kind string) string {
	return fmt.Sprintf("%s:%d/%s", d.Address(), c.Index, kind)
}

var nonWord = regexp.MustCompile(`[^A-Za-z0-9]+`)

func propKey(d *Device, c ChanMap, kind string) string {
	return "btn_" + nonWord.ReplaceAllString(fmt.Sprintf("%s_%d_%s", d.Address(), c.Index, kind), "_")
}

type btnInfo struct {
	d    *Device
	c    ChanMap
	name string
}

// alle Taster mit ihrem Namen in der HCU
func (h *HM) buttons() []btnInfo {
	var out []btnInfo
	for _, x := range h.devices() {
		if x.Kind == "short" {
			out = append(out, btnInfo{x.Dev, x.Ch, strings.TrimSuffix(x.Name, " kurz")})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return out
}

// Tastendruck von der Shelly-Logik
func (h *HM) Press(addr, kind string) {
	dev, idx := splitAddr(addr)
	d := h.b.cfg.Find(dev)
	if d == nil {
		return
	}
	var ch *ChanMap
	for i := range d.Channels {
		if d.Channels[i].Index == idx && d.Channels[i].Role == "button" {
			ch = &d.Channels[i]
		}
	}
	if ch == nil {
		return
	}
	known := false
	for _, k := range btnKinds {
		known = known || k.key == kind
	}
	if !known {
		return // z. B. dreifach: weder Hilfsgeraet noch Aktion
	}
	id := helperID(d, *ch, kind)

	// Hilfsgeraet kurz ausloesen; bei schnell wiederholtem Druck vorher zuruecksetzen, damit die HCU eine neue Flanke sieht
	h.mu.Lock()
	active := time.Now().Before(h.pulse[id])
	inc := h.included[id]
	h.mu.Unlock()
	if active && inc {
		h.sendHelper(id, false)
	}
	h.mu.Lock()
	h.pulse[id] = time.Now().Add(pulseTime)
	h.dirty[id] = true
	h.mu.Unlock()
	time.AfterFunc(pulseTime+100*time.Millisecond, func() {
		h.mu.Lock()
		if !time.Now().Before(h.pulse[id]) {
			h.dirty[id] = true
		}
		h.mu.Unlock()
	})

	h.b.cfg.mu.Lock()
	a, ok := h.b.cfg.Actions[actionKey(d, *ch, kind)]
	h.b.cfg.mu.Unlock()
	if !ok || a.Path == "" {
		log.Printf("Taster %s (%s)", id, kind)
		return
	}
	go func() {
		if _, err := h.system(a.Path, a.Body, 10*time.Second); err != nil {
			log.Printf("Taster %s (%s): Aktion %q fehlgeschlagen: %v", id, kind, a.Label, err)
		} else {
			log.Printf("Taster %s (%s): %s", id, kind, a.Label)
		}
	}()
}

func (h *HM) sendHelper(id string, on bool) {
	x := h.find(id)
	if x == nil {
		return
	}
	fs := h.features(*x, false)
	for _, f := range fs {
		if f["type"] == "contactSensorState" {
			f["triggered"] = on
		}
	}
	h.send("", "STATUS_EVENT", map[string]any{"deviceId": id, "features": fs})
}

// ---------------------------------------------------------------- Anfragen an das Homematic-IP-System

func (h *HM) system(path string, body map[string]any, timeout time.Duration) (map[string]any, error) {
	if body == nil {
		body = map[string]any{}
	}
	id := newMsgID()
	ch := make(chan map[string]any, 1)
	h.mu.Lock()
	h.pending[id] = ch
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		delete(h.pending, id)
		h.mu.Unlock()
	}()
	if err := h.send(id, "HMIP_SYSTEM_REQUEST", map[string]any{"path": path, "body": body}); err != nil {
		return nil, err
	}
	select {
	case r := <-ch:
		if code := int(asFloat(r["code"])); code != 200 {
			raw, _ := json.Marshal(r)
			s := string(raw)
			if len(s) > 200 {
				s = s[:200] + "…"
			}
			return nil, fmt.Errorf("HCU antwortet %s", s)
		}
		return m(r["body"]), nil
	case <-time.After(timeout):
		return nil, fmt.Errorf("keine Antwort der HCU")
	}
}

func (h *HM) deliver(id string, body map[string]any) {
	h.mu.Lock()
	ch := h.pending[id]
	h.mu.Unlock()
	if ch != nil {
		select {
		case ch <- body:
		default:
		}
	}
}

// ---------------------------------------------------------------- Auswahl der Aktionen

// aktuelle Geraete und Gruppen der HCU als waehlbare Aktionen (Text -> Anfrage)
func (h *HM) refreshOptions() []string {
	opts := map[string]BtnAction{}
	var order []string
	add := func(label, path string, body map[string]any) {
		base := label
		for n := 2; ; n++ {
			if _, dup := opts[label]; !dup {
				break
			}
			label = fmt.Sprintf("%s (%d)", base, n)
		}
		opts[label] = BtnAction{Label: label, Path: path, Body: body}
		order = append(order, label)
	}
	errText := ""
	st, err := h.system("/hmip/home/getSystemState", nil, 6*time.Second)
	if err != nil {
		errText = err.Error()
	} else {
		devs, groups := m(st["devices"]), m(st["groups"])
		room := map[string]string{}
		for _, g := range groups {
			gm := m(g)
			if asString(gm["type"]) != "META" {
				continue
			}
			for _, c := range arr(gm["channels"]) {
				cm := m(c)
				room[fmt.Sprintf("%s:%d", asString(cm["deviceId"]), int(asFloat(cm["channelIndex"])))] = asString(gm["label"])
			}
		}
		type target struct {
			name, dev string
			idx       int
			shade     bool
		}
		var tg []target
		for id, dv := range devs {
			dm := m(dv)
			label := asString(dm["label"])
			if label == "" {
				label = asString(dm["modelType"])
			}
			var chans []map[string]any
			for _, c := range m(dm["functionalChannels"]) {
				cm := m(c)
				_, hasOn := cm["on"]
				_, hasShut := cm["shutterLevel"]
				if int(asFloat(cm["index"])) > 0 && (hasOn || hasShut) {
					chans = append(chans, cm)
				}
			}
			for _, cm := range chans {
				idx := int(asFloat(cm["index"]))
				name := label
				if cl := asString(cm["label"]); cl != "" && cl != label {
					name = label + " – " + cl
				} else if len(chans) > 1 {
					name = fmt.Sprintf("%s (Kanal %d)", label, idx)
				}
				if r := room[fmt.Sprintf("%s:%d", id, idx)]; r != "" {
					name += " · " + r
				}
				_, shade := cm["shutterLevel"]
				tg = append(tg, target{name, id, idx, shade})
			}
		}
		sort.Slice(tg, func(i, j int) bool { return strings.ToLower(tg[i].name) < strings.ToLower(tg[j].name) })
		for _, t := range tg {
			ref := map[string]any{"deviceId": t.dev, "channelIndex": t.idx}
			with := func(k string, v any) map[string]any {
				return map[string]any{"deviceId": t.dev, "channelIndex": t.idx, k: v}
			}
			if t.shade {
				add("Rollladen fahren/stoppen: "+t.name, "/hmip/device/control/toggleShadingState", ref)
				add("Rollladen hoch: "+t.name, "/hmip/device/control/setShutterLevel", with("shutterLevel", 0.0))
				add("Rollladen runter: "+t.name, "/hmip/device/control/setShutterLevel", with("shutterLevel", 1.0))
			} else {
				add("Umschalten: "+t.name, "/hmip/device/control/toggleSwitchState", ref)
				add("Einschalten: "+t.name, "/hmip/device/control/setSwitchState", with("on", true))
				add("Ausschalten: "+t.name, "/hmip/device/control/setSwitchState", with("on", false))
			}
		}
		type grp struct{ id, name string }
		var gs []grp
		for id, g := range groups {
			gm := m(g)
			if asString(gm["type"]) == "SWITCHING" {
				gs = append(gs, grp{id, asString(gm["label"])})
			}
		}
		sort.Slice(gs, func(i, j int) bool { return strings.ToLower(gs[i].name) < strings.ToLower(gs[j].name) })
		for _, g := range gs {
			add("Gruppe umschalten: "+g.name, "/hmip/group/switching/toggleSwitchState", map[string]any{"groupId": g.id})
			add("Gruppe ein: "+g.name, "/hmip/group/switching/setState", map[string]any{"groupId": g.id, "on": true})
			add("Gruppe aus: "+g.name, "/hmip/group/switching/setState", map[string]any{"groupId": g.id, "on": false})
		}
	}
	zones := func(ext, in bool) map[string]any {
		return map[string]any{"zonesActivation": map[string]any{"EXTERNAL": ext, "INTERNAL": in}}
	}
	add("Alarmanlage: aus", "/hmip/home/security/setZonesActivation", zones(false, false))
	add("Alarmanlage: Hüllschutz an", "/hmip/home/security/setZonesActivation", zones(true, false))
	add("Alarmanlage: Vollschutz an", "/hmip/home/security/setZonesActivation", zones(true, true))
	add("Abwesenheit (Eco): an", "/hmip/home/heating/activateAbsencePermanent", map[string]any{})
	add("Abwesenheit (Eco): aus", "/hmip/home/heating/deactivateAbsence", map[string]any{})
	if errText != "" {
		log.Printf("Geraeteliste der HCU nicht abrufbar: %s", errText)
	}
	h.mu.Lock()
	h.opts, h.optErr = opts, errText
	h.mu.Unlock()
	return order
}

// Einstellungen je Taster in HCUweb
func (h *HM) addButtonConfig(groups, props map[string]any) {
	bts := h.buttons()
	if len(bts) == 0 {
		return
	}
	order := h.refreshOptions()
	h.mu.Lock()
	optErr := h.optErr
	h.mu.Unlock()
	h.b.cfg.mu.Lock()
	acts := map[string]BtnAction{}
	for k, v := range h.b.cfg.Actions {
		acts[k] = v
	}
	h.b.cfg.mu.Unlock()
	for i, bt := range bts {
		gid := "btn_" + nonWord.ReplaceAllString(fmt.Sprintf("%s_%d", bt.d.Address(), bt.c.Index), "_")
		groups[gid] = map[string]any{"friendlyName": "Taster: " + bt.name, "order": 10 + i,
			"description": "Was ein Druck auf diesen Taster im Homematic-IP-System auslöst. Für eigene Automationen in der App gibt es außerdem die Geräte „" + bt.name + " kurz/doppelt/lang“ im Posteingang."}
		if i == 0 && optErr != "" {
			props["btnInfo"] = prop("READONLY", "Hinweis", gid, 0, "currentValue", "Geräteliste der HCU nicht abrufbar ("+optErr+") – nur Alarm und Abwesenheit wählbar.")
		}
		for j, k := range btnKinds {
			cur := noAction
			if a, ok := acts[actionKey(bt.d, bt.c, k.key)]; ok && a.Label != "" {
				cur = a.Label
			}
			values := append([]string{noAction}, order...)
			found := false
			for _, v := range values {
				found = found || v == cur
			}
			if !found {
				values = append(values, cur)
			}
			props[propKey(bt.d, bt.c, k.key)] = prop("ENUM", k.verb, gid, j+1, "values", values, "currentValue", cur, "defaultValue", noAction)
		}
	}
}

// gewaehlte Aktionen uebernehmen; Rueckgabe: Fehlertext oder ""
func (h *HM) applyButtonConfig(p map[string]any) string {
	var bad []string
	refreshed := false
	for _, bt := range h.buttons() {
		for _, k := range btnKinds {
			v, ok := p[propKey(bt.d, bt.c, k.key)]
			if !ok {
				continue
			}
			val := strings.TrimSpace(asString(v))
			ak := actionKey(bt.d, bt.c, k.key)
			h.b.cfg.mu.Lock()
			cur, has := h.b.cfg.Actions[ak]
			h.b.cfg.mu.Unlock()
			if val == "" || val == noAction {
				h.b.cfg.mu.Lock()
				delete(h.b.cfg.Actions, ak)
				h.b.cfg.mu.Unlock()
				continue
			}
			if has && cur.Label == val {
				continue
			}
			h.mu.Lock()
			a, found := h.opts[val]
			h.mu.Unlock()
			if !found && !refreshed {
				refreshed = true
				h.refreshOptions()
				h.mu.Lock()
				a, found = h.opts[val]
				h.mu.Unlock()
			}
			if !found {
				bad = append(bad, fmt.Sprintf("%s (%s)", bt.name, k.label))
				continue
			}
			h.b.cfg.mu.Lock()
			if h.b.cfg.Actions == nil {
				h.b.cfg.Actions = map[string]BtnAction{}
			}
			h.b.cfg.Actions[ak] = a
			h.b.cfg.mu.Unlock()
		}
	}
	if len(bad) > 0 {
		return "Aktion nicht gefunden für: " + strings.Join(bad, ", ")
	}
	return ""
}
