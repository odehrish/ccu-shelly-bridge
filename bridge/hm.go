//go:build !hcu

package main

import (
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Schnittstelle zur Logikschicht der Zentrale (verhaelt sich wie eine Funkschnittstelle).

type param struct {
	Ctl   string // Steuerelement in der WebUI (CONTROL), leer = allgemeine Anzeige
	ID    string
	Type  string // BOOL FLOAT INTEGER ENUM ACTION STRING
	Ops   int    // 1 lesen, 2 schreiben, 4 Ereignis
	Min   any
	Max   any
	Def   any
	Unit  string
	List  []string
	Flags int
}

const (
	opR  = 1
	opW  = 2
	opE  = 4
	opRE = 5
	opWE = 6
	opRW = 7
)

func pBool(id string, ops int) param {
	return param{ID: id, Type: "BOOL", Ops: ops, Min: false, Max: true, Def: false, Flags: 1}
}
func pAction(id string, ops int) param {
	return param{ID: id, Type: "ACTION", Ops: ops, Min: false, Max: true, Def: false, Flags: 1}
}
func pFloat(id string, ops int, min, max float64, unit string) param {
	return param{ID: id, Type: "FLOAT", Ops: ops, Min: min, Max: max, Def: math.Max(min, math.Min(0, max)), Unit: unit, Flags: 1}
}
func pInt(id string, ops int, lo, hi int, unit string) param {
	return param{ID: id, Type: "INTEGER", Ops: ops, Min: lo, Max: hi, Def: max(lo, min(0, hi)), Unit: unit, Flags: 1}
}
func pEnum(id string, ops int, list ...string) param {
	return param{ID: id, Type: "ENUM", Ops: ops, Min: 0, Max: len(list) - 1, Def: 0, List: list, Flags: 1}
}

// Steuerelement der WebUI setzen (wie bei Homematic-Geraeten)
func ctl(c string, p param) param {
	p.Ctl = c
	return p
}

// Kanaltyp und Datenpunkte je Rolle
func roleChannel(role, comp string) (string, []param) {
	switch role {
	case "maintenance":
		return "MAINTENANCE", nil
	case "switch":
		return "SWITCH", []param{ctl("SWITCH.STATE", pBool("STATE", opRW)), ctl("NONE", pFloat("ON_TIME", opW, 0, 111600, "s"))}
	case "power":
		ps := []param{pFloat("POWER", opRE, -100000, 100000, "W"), pFloat("ENERGY_COUNTER", opRE, 0, 1e9, "Wh")}
		// Gen1-Relais (meters) liefern weder Spannung noch Strom
		if !strings.HasPrefix(comp, "meters:") {
			ps = append(ps, pFloat("VOLTAGE", opRE, 0, 1000, "V"), pFloat("CURRENT", opRE, -100000, 100000, "mA"))
		}
		return "POWERMETER", ps
	case "cover":
		return "BLIND", []param{ctl("BLIND.LEVEL", pFloat("LEVEL", opRW, 0, 1, "100%")), ctl("BLIND.STOP", pAction("STOP", opW)),
			ctl("NONE", pBool("WORKING", opRE)), ctl("NONE", pEnum("DIRECTION", opRE, "NONE", "UP", "DOWN", "UNDEFINED"))}
	case "light":
		return "DIMMER", []param{ctl("DIMMER.LEVEL", pFloat("LEVEL", opRW, 0, 1, "100%")), ctl("NONE", pFloat("ON_TIME", opW, 0, 111600, "s")),
			ctl("NONE", pBool("WORKING", opRE))}
	case "button":
		return "KEY_TRANSCEIVER", []param{ctl("BUTTON.SHORT", pAction("PRESS_SHORT", opWE)), ctl("BUTTON.LONG", pAction("PRESS_LONG", opWE))}
	case "input":
		return "SWITCH_TRANSMITTER", []param{ctl("SWITCH_TRANSMITTER.STATE", pBool("STATE", opRE))}
	case "climate":
		ps := []param{ctl("CLIMATE_TRANSCEIVER.ACTUAL_TEMPERATURE", pFloat("ACTUAL_TEMPERATURE", opRE, -60, 150, "°C"))}
		if strings.Contains(comp, "hum") {
			ps = append(ps, ctl("CLIMATE_TRANSCEIVER.HUMIDITY", pInt("HUMIDITY", opRE, 0, 100, "%")))
		}
		return "CLIMATE_TRANSCEIVER", ps
	case "contact":
		return "SHUTTER_CONTACT", []param{ctl("DOOR_SENSOR.STATE", pEnum("STATE", opRE, "CLOSED", "OPEN"))}
	case "motion":
		ps := []param{pBool("MOTION", opRE)}
		if strings.Contains(comp, "lux") || strings.Contains(comp, "illum") {
			ps = append(ps, pFloat("ILLUMINATION", opRE, 0, 200000, "Lux"))
		}
		return "MOTION_DETECTOR_TRANSCEIVER", ps
	case "lux":
		return "BRIGHTNESS_TRANSMITTER", []param{pFloat("CURRENT_ILLUMINATION", opRE, 0, 200000, "Lux")}
	}
	return "GENERIC", nil
}

func maintenanceParams(battery bool) []param {
	ps := []param{
		{ID: "UNREACH", Type: "BOOL", Ops: opRE, Min: false, Max: true, Def: false, Flags: 9},
		{ID: "CONFIG_PENDING", Type: "BOOL", Ops: opRE, Min: false, Max: true, Def: false, Flags: 9},
		pInt("RSSI_DEVICE", opRE, -128, 127, ""),
	}
	if battery {
		ps = append(ps, param{ID: "LOW_BAT", Type: "BOOL", Ops: opRE, Min: false, Max: true, Def: false, Flags: 9},
			pInt("BATTERY_LEVEL", opRE, 0, 100, "%"))
	}
	return ps
}

func channelParams(d *Device, idx int) (string, []param) {
	if idx == 0 {
		return "MAINTENANCE", maintenanceParams(d.Battery)
	}
	for _, c := range d.Channels {
		if c.Index == idx {
			return roleChannel(c.Role, c.Comp)
		}
	}
	return "", nil
}

func paramDesc(p param) map[string]any {
	m := map[string]any{"ID": p.ID, "TYPE": p.Type, "OPERATIONS": p.Ops, "FLAGS": p.Flags, "UNIT": p.Unit,
		"TAB_ORDER": 0, "CONTROL": p.Ctl, "MIN": p.Min, "MAX": p.Max, "DEFAULT": p.Def}
	if p.Type == "ENUM" {
		l := make([]any, len(p.List))
		for i, s := range p.List {
			l[i] = s
		}
		m["VALUE_LIST"] = l
	}
	if p.Type == "BOOL" || p.Type == "ACTION" {
		m["MIN"], m["MAX"], m["DEFAULT"] = false, true, false
	}
	return m
}

func deviceDescriptions(d *Device, fw string) []any {
	addr := d.Address()
	children := []any{addr + ":0"}
	for _, c := range d.Channels {
		children = append(children, fmt.Sprintf("%s:%d", addr, c.Index))
	}
	if fw == "" {
		fw = "1.0"
	}
	out := []any{map[string]any{
		"TYPE": d.HMType(), "ADDRESS": addr, "CHILDREN": children, "PARENT": "", "PARAMSETS": []any{"MASTER"},
		"VERSION": 1, "FLAGS": 1, "FIRMWARE": fw, "AVAILABLE_FIRMWARE": fw, "UPDATABLE": false,
		"FIRMWARE_UPDATE_STATE": "UP_TO_DATE", "INTERFACE": "SHELLY", "RX_MODE": 1, "ROAMING": 0, "RF_ADDRESS": 0,
	}}
	idxs := []int{0}
	for _, c := range d.Channels {
		idxs = append(idxs, c.Index)
	}
	for _, i := range idxs {
		t, _ := channelParams(d, i)
		dir := 2
		if strings.HasSuffix(t, "TRANSMITTER") || t == "KEY_TRANSCEIVER" || t == "SHUTTER_CONTACT" || t == "MOTION_DETECTOR_TRANSCEIVER" ||
			t == "CLIMATE_TRANSCEIVER" || t == "POWERMETER" || t == "MAINTENANCE" {
			dir = 1
		}
		out = append(out, map[string]any{
			"TYPE": t, "ADDRESS": fmt.Sprintf("%s:%d", addr, i), "PARENT": addr, "PARENT_TYPE": d.HMType(), "INDEX": i,
			"PARAMSETS": []any{"MASTER", "VALUES"}, "VERSION": 1, "FLAGS": 1, "AES_ACTIVE": 0, "DIRECTION": dir,
			"LINK_SOURCE_ROLES": "", "LINK_TARGET_ROLES": "", "GROUP": "", "TEAM": "", "TEAM_TAG": "", "TEAM_CHANNELS": []any{},
		})
	}
	return out
}

// ---------------------------------------------------------------- Werte und Rueckmeldungen

type event struct {
	addr, key string
	val       any
}

type HM struct {
	b         *Bridge
	mu        sync.Mutex
	values    map[string]map[string]any
	callbacks map[string]string // url -> interfaceId
	events    chan event
}

func newHM(b *Bridge) *HM {
	h := &HM{b: b, values: map[string]map[string]any{}, callbacks: map[string]string{}, events: make(chan event, 4096)}
	go h.eventLoop()
	return h
}

// Wert setzen und bei Aenderung (oder immer bei Aktionen) an die Zentrale melden
func (h *HM) Set(addr, key string, v any, force bool) {
	h.mu.Lock()
	m := h.values[addr]
	if m == nil {
		m = map[string]any{}
		h.values[addr] = m
	}
	old, had := m[key]
	m[key] = v
	h.mu.Unlock()
	if force || !had || fmt.Sprint(old) != fmt.Sprint(v) {
		select {
		case h.events <- event{addr, key, v}:
		default:
		}
	}
}

// Art des Tastendrucks (kurz, doppelt, lang) – die CCU nutzt PRESS_SHORT/PRESS_LONG aus Set()
func (h *HM) Press(addr, kind string) {}

func (h *HM) Get(addr, key string) (any, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	v, ok := h.values[addr][key]
	return v, ok
}

func (h *HM) Drop(prefix string) {
	h.mu.Lock()
	for a := range h.values {
		if a == prefix || strings.HasPrefix(a, prefix+":") {
			delete(h.values, a)
		}
	}
	h.mu.Unlock()
}

func callback(url, method string, params ...any) (any, error) {
	switch {
	case strings.HasPrefix(url, "xmlrpc_bin://"):
		return binCall(strings.SplitN(strings.TrimPrefix(url, "xmlrpc_bin://"), "/", 2)[0], method, params...)
	case strings.HasPrefix(url, "bin://"):
		return binCall(strings.SplitN(strings.TrimPrefix(url, "bin://"), "/", 2)[0], method, params...)
	case strings.HasPrefix(url, "xmlrpc://"):
		return xmlCall("http://"+strings.TrimPrefix(url, "xmlrpc://"), method, params...)
	default:
		return xmlCall(url, method, params...)
	}
}

func (h *HM) targets() map[string]string {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := map[string]string{}
	for u, id := range h.callbacks {
		out[u] = id
	}
	return out
}

func (h *HM) eventLoop() {
	for ev := range h.events {
		for url, iid := range h.targets() {
			if _, err := callback(url, "event", iid, ev.addr, ev.key, ev.val); err != nil {
				log.Printf("Rueckmeldung an %s fehlgeschlagen: %v", url, err)
			}
		}
	}
}

func (h *HM) AnnounceDevice(d *Device) {
	descs := deviceDescriptions(d, h.b.firmware(d))
	for url, iid := range h.targets() {
		if _, err := callback(url, "newDevices", iid, descs); err != nil {
			log.Printf("newDevices an %s fehlgeschlagen: %v", url, err)
		}
	}
	go func() {
		time.Sleep(4 * time.Second)
		h.b.nameDevices()
		h.ResendValues(d.Address())
	}()
}

func (h *HM) RemoveDevice(d *Device) {
	addrs := []any{d.Address(), d.Address() + ":0"}
	for _, c := range d.Channels {
		addrs = append(addrs, fmt.Sprintf("%s:%d", d.Address(), c.Index))
	}
	for url, iid := range h.targets() {
		callback(url, "deleteDevices", iid, addrs)
	}
	h.Drop(d.Address())
}

func (h *HM) ResendValues(prefix string) {
	h.mu.Lock()
	var evs []event
	for a, m := range h.values {
		if prefix != "" && a != prefix && !strings.HasPrefix(a, prefix+":") {
			continue
		}
		for k, v := range m {
			evs = append(evs, event{a, k, v})
		}
	}
	h.mu.Unlock()
	for _, e := range evs {
		select {
		case h.events <- e:
		default:
		}
	}
}

func (h *HM) allDescriptions() []any {
	var out []any
	for _, d := range h.b.cfg.List() {
		out = append(out, deviceDescriptions(d, h.b.firmware(d))...)
	}
	if out == nil {
		out = []any{}
	}
	return out
}

func (h *HM) findDesc(addr string) map[string]any {
	for _, x := range h.allDescriptions() {
		m := x.(map[string]any)
		if m["ADDRESS"] == addr {
			return m
		}
	}
	return nil
}

func (h *HM) paramsFor(addr string) (*Device, int, []param) {
	dev, idx := splitAddr(addr)
	d := h.b.cfg.Find(dev)
	if d == nil || idx < 0 {
		return d, idx, nil
	}
	_, ps := channelParams(d, idx)
	return d, idx, ps
}

func (h *HM) dispatch(method string, params []any) (any, error) {
	str := func(i int) string {
		if i < len(params) {
			return asString(params[i])
		}
		return ""
	}
	switch method {
	case "system.multicall":
		calls, _ := params[0].([]any)
		out := []any{}
		for _, c := range calls {
			m, _ := c.(map[string]any)
			ps, _ := m["params"].([]any)
			r, err := h.dispatch(asString(m["methodName"]), ps)
			if err != nil {
				out = append(out, map[string]any{"faultCode": -1, "faultString": err.Error()})
			} else {
				out = append(out, []any{r})
			}
		}
		return out, nil
	case "system.listMethods":
		return []any{"init", "listDevices", "getDeviceDescription", "getParamsetDescription", "getParamset", "getValue", "setValue",
			"putParamset", "ping", "deleteDevice", "getLinks", "getVersion", "system.multicall", "system.listMethods"}, nil
	case "init":
		url, iid := str(0), str(1)
		log.Printf("init %s %s", url, iid)
		h.mu.Lock()
		if iid == "" {
			delete(h.callbacks, url)
			h.mu.Unlock()
			h.b.cfg.SetClients(h.targets())
			return "", nil
		}
		h.callbacks[url] = iid
		h.mu.Unlock()
		h.b.cfg.SetClients(h.targets())
		go h.announceAll(url, iid)
		return "", nil
	case "listDevices":
		return h.allDescriptions(), nil
	case "getDeviceDescription":
		if d := h.findDesc(str(0)); d != nil {
			return d, nil
		}
		return nil, rpcFault{-2, "Unknown instance"}
	case "getParamsetDescription":
		if str(1) != "VALUES" {
			return map[string]any{}, nil
		}
		_, _, ps := h.paramsFor(str(0))
		out := map[string]any{}
		for _, p := range ps {
			out[p.ID] = paramDesc(p)
		}
		return out, nil
	case "getParamsetId":
		d, _, _ := h.paramsFor(str(0))
		if d == nil {
			return "", nil
		}
		return d.HMType() + "_" + str(1), nil
	case "getParamset":
		if str(1) != "VALUES" {
			return map[string]any{}, nil
		}
		_, _, ps := h.paramsFor(str(0))
		out := map[string]any{}
		for _, p := range ps {
			if p.Ops&opR == 0 {
				continue
			}
			if v, ok := h.Get(str(0), p.ID); ok {
				out[p.ID] = v
			} else {
				out[p.ID] = p.Def
			}
		}
		return out, nil
	case "getValue":
		if v, ok := h.Get(str(0), str(1)); ok {
			return v, nil
		}
		_, _, ps := h.paramsFor(str(0))
		for _, p := range ps {
			if p.ID == str(1) {
				return p.Def, nil
			}
		}
		return "", nil
	case "setValue":
		var v any
		if len(params) > 2 {
			v = params[2]
		}
		return "", h.b.Control(str(0), str(1), v)
	case "putParamset":
		if str(1) == "VALUES" && len(params) > 2 {
			m, _ := params[2].(map[string]any)
			keys := make([]string, 0, len(m))
			for k := range m {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				if err := h.b.Control(str(0), k, m[k]); err != nil {
					return nil, err
				}
			}
		}
		return "", nil
	case "ping":
		go func() {
			for url, iid := range h.targets() {
				callback(url, "event", iid, "CENTRAL", "PONG", str(0))
			}
		}()
		return true, nil
	case "deleteDevice":
		dev, _ := splitAddr(str(0))
		if d := h.b.cfg.Find(dev); d != nil {
			h.b.RemoveDevice(d.ID, false)
		}
		return "", nil
	case "getVersion":
		return "CCU Shelly Bridge " + version, nil
	case "getLinks", "getLinkPeers", "getServiceMessages", "listBidcosInterfaces", "listReplaceableDevices":
		return []any{}, nil
	case "getInstallMode", "searchDevices":
		return 0, nil
	case "reportValueUsage", "updateFirmware":
		return true, nil
	case "rssiInfo", "getLGWStatus":
		return map[string]any{}, nil
	}
	return "", nil
}

func (h *HM) announceAll(url, iid string) {
	time.Sleep(1500 * time.Millisecond)
	descs := h.allDescriptions()
	if len(descs) > 0 {
		if _, err := callback(url, "newDevices", iid, descs); err != nil {
			log.Printf("newDevices fehlgeschlagen: %v", err)
		}
	}
	time.Sleep(3 * time.Second)
	h.b.nameDevices()
	h.ResendValues("")
}

func (h *HM) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	method, params, err := parseMethodCall(body)
	var res any
	if err == nil {
		res, err = h.dispatch(method, params)
		if err != nil {
			log.Printf("%s %v: %v", method, params, err)
		}
	}
	// die Logikschicht kann keine "chunked"-Antworten lesen: Laenge immer angeben
	out := xmlResponse(res, err)
	w.Header().Set("Content-Type", "text/xml; charset=utf-8")
	w.Header().Set("Content-Length", strconv.Itoa(len(out)))
	w.Write(out)
}

// nach einem Neustart der Bridge die bisherige Anmeldung der Zentrale weiter nutzen
func (h *HM) Restore() {
	b := h.b
	b.cfg.mu.Lock()
	saved := map[string]string{}
	for u, id := range b.cfg.Clients {
		saved[u] = id
	}
	b.cfg.mu.Unlock()
	for u, id := range saved {
		h.mu.Lock()
		h.callbacks[u] = id
		h.mu.Unlock()
		go h.announceAll(u, id)
	}
}
