// Shelly-Simulator fuer Tests ohne echte Geraete (Gen2 mit WebSocket und BLU, Gen1 REST).
package main

import (
	"bufio"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type sim struct {
	mu     sync.Mutex
	gen    int
	info   map[string]any
	status map[string]any
	config map[string]any
	pass   string
	realm  string
	conns  map[*wsConn]bool
	log    []string
}

func hsha(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }

func (s *sim) note(f string, a ...any) {
	line := fmt.Sprintf(f, a...)
	s.mu.Lock()
	s.log = append(s.log, line)
	s.mu.Unlock()
	log.Printf("[%s] %s", s.info["id"], line)
}

func comp(s *sim, k string) map[string]any {
	c, _ := s.status[k].(map[string]any)
	if c == nil {
		c = map[string]any{}
		s.status[k] = c
	}
	return c
}

// ------------------------------------------------------------------ Gen2

func (s *sim) notify(changes map[string]any) {
	changes["ts"] = float64(time.Now().Unix())
	msg, _ := json.Marshal(map[string]any{"src": s.info["id"], "dst": "x", "method": "NotifyStatus", "params": changes})
	s.broadcast(msg)
}

func (s *sim) event(component, ev string) {
	msg, _ := json.Marshal(map[string]any{"src": s.info["id"], "dst": "x", "method": "NotifyEvent", "params": map[string]any{"ts": time.Now().Unix(),
		"events": []any{map[string]any{"component": component, "event": ev, "ts": time.Now().Unix()}}}})
	s.broadcast(msg)
}

func (s *sim) broadcast(msg []byte) {
	s.mu.Lock()
	cs := make([]*wsConn, 0, len(s.conns))
	for c := range s.conns {
		cs = append(cs, c)
	}
	s.mu.Unlock()
	for _, c := range cs {
		if c.authed || s.pass == "" {
			c.write(msg)
		}
	}
}

func (s *sim) rpc(method string, p map[string]any) (any, *rpcErr) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := int(num(p["id"]))
	s.log = append(s.log, method+" "+mustJSON(p))
	log.Printf("[%s] %s %s", s.info["id"], method, mustJSON(p))
	switch method {
	case "Shelly.GetStatus":
		return s.status, nil
	case "Shelly.GetConfig":
		return s.config, nil
	case "Shelly.GetDeviceInfo":
		return s.info, nil
	case "Sys.GetConfig":
		return s.config["sys"], nil
	case "Input.SetConfig": // Eingang umstellen, z. B. {"id":0,"config":{"type":"button"}}
		k := fmt.Sprintf("input:%d", id)
		c, _ := s.config[k].(map[string]any)
		if c == nil {
			return nil, &rpcErr{-105, "Argument 'id', value " + fmt.Sprint(id) + " not found!"}
		}
		for kk, v := range p["config"].(map[string]any) {
			c[kk] = v
		}
		if c["type"] == "button" {
			s.status[k] = map[string]any{"id": id, "state": nil}
		} else {
			s.status[k] = map[string]any{"id": id, "state": false}
		}
		go func() { time.Sleep(200 * time.Millisecond); s.event("sys", "config_changed") }()
		return map[string]any{"restart_required": false}, nil
	case "Switch.Set":
		k := fmt.Sprintf("switch:%d", id)
		c := comp(s, k)
		was := c["output"]
		on := p["on"] == true
		c["output"] = on
		if _, ok := c["apower"]; ok {
			c["apower"] = map[bool]float64{true: 42.5, false: 0}[on]
		}
		go s.notify(map[string]any{k: map[string]any{"id": id, "output": on, "apower": c["apower"]}})
		if ta := num(p["toggle_after"]); ta > 0 {
			go func() {
				time.Sleep(time.Duration(ta * float64(time.Second)))
				s.mu.Lock()
				c["output"] = !on
				s.mu.Unlock()
				s.notify(map[string]any{k: map[string]any{"id": id, "output": !on}})
			}()
		}
		return map[string]any{"was_on": was}, nil
	case "Cover.GoToPosition", "Cover.Open", "Cover.Close", "Cover.Stop":
		k := fmt.Sprintf("cover:%d", id)
		c := comp(s, k)
		cur := num(c["current_pos"])
		target := cur
		switch method {
		case "Cover.GoToPosition":
			target = num(p["pos"])
		case "Cover.Open":
			target = 100
		case "Cover.Close":
			target = 0
		case "Cover.Stop":
			c["state"] = "stopped"
			go s.notify(map[string]any{k: map[string]any{"id": id, "state": "stopped"}})
			return nil, nil
		}
		st := "opening"
		if target < cur {
			st = "closing"
		}
		c["state"] = st
		go func() {
			s.notify(map[string]any{k: map[string]any{"id": id, "state": st}})
			time.Sleep(1500 * time.Millisecond)
			s.mu.Lock()
			c["state"] = "stopped"
			c["current_pos"] = target
			s.mu.Unlock()
			s.notify(map[string]any{k: map[string]any{"id": id, "state": "stopped", "current_pos": target}})
		}()
		return nil, nil
	case "Light.Set", "RGB.Set", "RGBW.Set", "CCT.Set":
		k := strings.ToLower(strings.TrimSuffix(method, ".Set")) + ":" + strconv.Itoa(id)
		c := comp(s, k)
		if v, ok := p["on"]; ok {
			c["output"] = v == true
		}
		if v, ok := p["brightness"]; ok {
			c["brightness"] = num(v)
		}
		go s.notify(map[string]any{k: map[string]any{"id": id, "output": c["output"], "brightness": c["brightness"]}})
		return nil, nil
	}
	return nil, &rpcErr{404, "No handler for " + method}
}

type rpcErr struct {
	Code int    `json:"code"`
	Msg  string `json:"message"`
}

func num(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int:
		return float64(x)
	case string:
		f, _ := strconv.ParseFloat(x, 64)
		return f
	}
	return 0
}

func mustJSON(v any) string { b, _ := json.Marshal(v); return string(b) }

func randHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func digestParams(h string) map[string]string {
	out := map[string]string{}
	h = strings.TrimPrefix(h, "Digest ")
	for _, p := range strings.Split(h, ",") {
		kv := strings.SplitN(strings.TrimSpace(p), "=", 2)
		if len(kv) == 2 {
			out[kv[0]] = strings.Trim(kv[1], `"`)
		}
	}
	return out
}

func (s *sim) checkHTTPDigest(r *http.Request) bool {
	if s.pass == "" {
		return true
	}
	p := digestParams(r.Header.Get("Authorization"))
	if p["response"] == "" {
		return false
	}
	ha1 := hsha(p["username"] + ":" + s.realm + ":" + s.pass)
	ha2 := hsha(r.Method + ":" + p["uri"])
	return p["username"] == "admin" && p["response"] == hsha(ha1+":"+p["nonce"]+":"+p["nc"]+":"+p["cnonce"]+":"+p["qop"]+":"+ha2)
}

func (s *sim) checkWSAuth(a map[string]any) bool {
	if a == nil {
		return false
	}
	ha1 := hsha(fmt.Sprint(a["username"]) + ":" + s.realm + ":" + s.pass)
	ha2 := hsha("dummy_method:dummy_uri")
	nonce := strconv.FormatInt(int64(num(a["nonce"])), 10)
	return a["username"] == "admin" && a["response"] == hsha(ha1+":"+nonce+":1:"+fmt.Sprint(a["cnonce"])+":auth:"+ha2)
}

func (s *sim) serveGen2(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/shelly":
		json.NewEncoder(w).Encode(s.info)
	case r.URL.Path == "/rpc" && strings.EqualFold(r.Header.Get("Upgrade"), "websocket"):
		s.serveWS(w, r)
	case r.URL.Path == "/rpc" || strings.HasPrefix(r.URL.Path, "/rpc/"):
		if !s.checkHTTPDigest(r) {
			w.Header().Set("WWW-Authenticate", fmt.Sprintf(`Digest qop="auth", realm="%s", nonce="%d", algorithm=SHA-256`, s.realm, time.Now().Unix()))
			w.WriteHeader(401)
			return
		}
		var req struct {
			ID     any            `json:"id"`
			Method string         `json:"method"`
			Params map[string]any `json:"params"`
		}
		if r.Method == "POST" {
			json.NewDecoder(r.Body).Decode(&req)
		} else {
			req.Method = strings.TrimPrefix(r.URL.Path, "/rpc/")
			req.Params = map[string]any{}
			for k, v := range r.URL.Query() {
				req.Params[k] = v[0]
			}
		}
		res, e := s.rpc(req.Method, req.Params)
		out := map[string]any{"id": req.ID, "src": s.info["id"]}
		if e != nil {
			out["error"] = e
		} else {
			out["result"] = res
		}
		json.NewEncoder(w).Encode(out)
	default:
		http.NotFound(w, r)
	}
}

// ------------------------------------------------------------------ WebSocket (Server)

type wsConn struct {
	c      net.Conn
	br     *bufio.Reader
	mu     sync.Mutex
	authed bool
}

func (c *wsConn) write(p []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	h := []byte{0x81}
	switch {
	case len(p) < 126:
		h = append(h, byte(len(p)))
	case len(p) < 65536:
		h = append(h, 126, byte(len(p)>>8), byte(len(p)))
	default:
		h = append(h, 127)
		var b [8]byte
		binary.BigEndian.PutUint64(b[:], uint64(len(p)))
		h = append(h, b[:]...)
	}
	c.c.SetWriteDeadline(time.Now().Add(5 * time.Second))
	_, err := c.c.Write(append(h, p...))
	return err
}

func (c *wsConn) read() (byte, []byte, error) {
	var h [2]byte
	if _, err := io.ReadFull(c.br, h[:]); err != nil {
		return 0, nil, err
	}
	op := h[0] & 0x0F
	n := uint64(h[1] & 0x7F)
	if n == 126 {
		var b [2]byte
		io.ReadFull(c.br, b[:])
		n = uint64(binary.BigEndian.Uint16(b[:]))
	} else if n == 127 {
		var b [8]byte
		io.ReadFull(c.br, b[:])
		n = binary.BigEndian.Uint64(b[:])
	}
	var mask [4]byte
	if h[1]&0x80 != 0 {
		io.ReadFull(c.br, mask[:])
	}
	p := make([]byte, n)
	if _, err := io.ReadFull(c.br, p); err != nil {
		return 0, nil, err
	}
	if h[1]&0x80 != 0 {
		for i := range p {
			p[i] ^= mask[i%4]
		}
	}
	return op, p, nil
}

func (s *sim) serveWS(w http.ResponseWriter, r *http.Request) {
	key := r.Header.Get("Sec-WebSocket-Key")
	hj, ok := w.(http.Hijacker)
	if !ok || key == "" {
		http.Error(w, "bad", 400)
		return
	}
	conn, brw, err := hj.Hijack()
	if err != nil {
		return
	}
	sum := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	fmt.Fprintf(conn, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: %s\r\n\r\n", base64.StdEncoding.EncodeToString(sum[:]))
	c := &wsConn{c: conn, br: brw.Reader}
	s.mu.Lock()
	s.conns[c] = true
	s.mu.Unlock()
	log.Printf("[%s] WebSocket verbunden", s.info["id"])
	defer func() {
		s.mu.Lock()
		delete(s.conns, c)
		s.mu.Unlock()
		conn.Close()
	}()
	for {
		op, p, err := c.read()
		if err != nil {
			return
		}
		switch op {
		case 8:
			return
		case 9:
			c.mu.Lock()
			conn.Write([]byte{0x8A, 0})
			c.mu.Unlock()
			continue
		case 1:
		default:
			continue
		}
		var req struct {
			ID     any            `json:"id"`
			Src    string         `json:"src"`
			Method string         `json:"method"`
			Params map[string]any `json:"params"`
			Auth   map[string]any `json:"auth"`
		}
		if json.Unmarshal(p, &req) != nil {
			continue
		}
		out := map[string]any{"id": req.ID, "src": s.info["id"], "dst": req.Src}
		if s.pass != "" && !s.checkWSAuth(req.Auth) {
			ch, _ := json.Marshal(map[string]any{"auth_type": "digest", "nonce": time.Now().Unix(), "nc": 1, "realm": s.realm, "algorithm": "SHA-256"})
			out["error"] = map[string]any{"code": 401, "message": string(ch)}
			c.write([]byte(mustJSON(out)))
			continue
		}
		c.authed = true
		res, e := s.rpc(req.Method, req.Params)
		if e != nil {
			out["error"] = e
		} else {
			out["result"] = res
		}
		c.write([]byte(mustJSON(out)))
	}
}

// ------------------------------------------------------------------ Gen1

func (s *sim) serveGen1(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/shelly" && s.pass != "" {
		u, p, ok := r.BasicAuth()
		if !ok || u != "admin" || p != s.pass {
			w.WriteHeader(401)
			return
		}
	}
	q := r.URL.Query()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.log = append(s.log, r.URL.String())
	log.Printf("[%s] %s", s.info["mac"], r.URL.String())
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	switch {
	case r.URL.Path == "/shelly":
		json.NewEncoder(w).Encode(s.info)
	case r.URL.Path == "/status":
		json.NewEncoder(w).Encode(s.status)
	case r.URL.Path == "/settings":
		json.NewEncoder(w).Encode(s.config)
	case len(parts) == 2 && (parts[0] == "relay" || parts[0] == "light"):
		i, _ := strconv.Atoi(parts[1])
		list := s.status[parts[0]+"s"].([]any)
		x := list[i].(map[string]any)
		switch q.Get("turn") {
		case "on":
			x["ison"] = true
		case "off":
			x["ison"] = false
		case "toggle":
			x["ison"] = x["ison"] != true
		}
		if b := q.Get("brightness"); b != "" {
			x["brightness"] = num(b)
		}
		if parts[0] == "relay" {
			if m, ok := s.status["meters"].([]any); ok && i < len(m) {
				m[i].(map[string]any)["power"] = map[bool]float64{true: 60.2, false: 0}[x["ison"] == true]
			}
		}
		json.NewEncoder(w).Encode(x)
	case len(parts) == 2 && parts[0] == "roller":
		i, _ := strconv.Atoi(parts[1])
		x := s.status["rollers"].([]any)[i].(map[string]any)
		if q.Get("go") == "to_pos" {
			x["current_pos"] = num(q.Get("roller_pos"))
		}
		json.NewEncoder(w).Encode(x)
	default:
		http.NotFound(w, r)
	}
}

// ------------------------------------------------------------------ Steuerung des Simulators (Tests)

func (s *sim) serveCtl(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	switch r.URL.Path {
	case "/sim/log":
		s.mu.Lock()
		json.NewEncoder(w).Encode(s.log)
		s.mu.Unlock()
	case "/sim/push": // Taster druecken: ?comp=input:0&event=single_push
		s.event(q.Get("comp"), q.Get("event"))
	case "/sim/blu": // ?sensor=200&value=21.5
		k := "bthomesensor:" + q.Get("sensor")
		s.mu.Lock()
		c := comp(s, k)
		var v any = num(q.Get("value"))
		if q.Get("value") == "true" || q.Get("value") == "false" {
			v = q.Get("value") == "true"
		}
		c["value"] = v
		c["last_updated_ts"] = float64(time.Now().Unix())
		s.mu.Unlock()
		s.notify(map[string]any{k: map[string]any{"id": num(q.Get("sensor")), "value": v, "last_updated_ts": float64(time.Now().Unix())}})
	case "/sim/set": // Gen1: ?path=inputs.0.event_cnt&value=3
		s.mu.Lock()
		var cur any = s.status
		ps := strings.Split(q.Get("path"), ".")
		for i, p := range ps {
			last := i == len(ps)-1
			switch x := cur.(type) {
			case map[string]any:
				if last {
					x[p] = jsonVal(q.Get("value"))
				} else {
					cur = x[p]
				}
			case []any:
				n, _ := strconv.Atoi(p)
				if last {
					x[n] = jsonVal(q.Get("value"))
				} else {
					cur = x[n]
				}
			}
		}
		s.mu.Unlock()
	}
	fmt.Fprintln(w, "ok")
}

func jsonVal(s string) any {
	var v any
	if json.Unmarshal([]byte(s), &v) == nil {
		return v
	}
	return s
}

// ------------------------------------------------------------------ Geraete

func gen2Device(mac, app, model, name string) *sim {
	id := "shelly" + strings.ToLower(app) + "-" + strings.ToLower(mac)
	return &sim{gen: 2, conns: map[*wsConn]bool{}, realm: id,
		info: map[string]any{"name": name, "id": id, "mac": mac, "model": model, "gen": 2, "fw_id": "20241011-114455/1.4.4-g6d2a586", "ver": "1.4.4", "app": app, "auth_en": false, "auth_domain": nil},
		status: map[string]any{
			"sys":  map[string]any{"mac": mac, "restart_required": false, "uptime": 1234},
			"wifi": map[string]any{"sta_ip": "192.168.1.50", "status": "got ip", "ssid": "Netz", "rssi": -58},
		},
		config: map[string]any{"sys": map[string]any{"device": map[string]any{"name": name, "mac": mac}}},
	}
}

var realIPs = flag.Bool("lan", false, "Geraete unter 192.168.178.41-52:80 statt 127.0.0.1:81xx bereitstellen (Loopback-Aliase noetig)")

func main() {
	flag.Parse()
	now := float64(time.Now().Unix())
	devs := map[string]*sim{}

	// 1) Plus 2PM im Schaltermodus mit Taster- und Schaltereingang
	a := gen2Device("A8032AB10001", "Plus2PM", "SNSW-102P16EU", "Wohnzimmer")
	a.status["switch:0"] = map[string]any{"id": 0, "source": "init", "output": false, "apower": 0.0, "voltage": 231.2, "current": 0.0, "aenergy": map[string]any{"total": 1520.25}}
	a.status["switch:1"] = map[string]any{"id": 1, "source": "init", "output": true, "apower": 12.0, "voltage": 231.2, "current": 0.05, "aenergy": map[string]any{"total": 88.5}}
	a.status["input:0"] = map[string]any{"id": 0, "state": nil}
	a.status["input:1"] = map[string]any{"id": 1, "state": false}
	a.config["switch:0"] = map[string]any{"id": 0, "name": "Deckenlicht"}
	a.config["switch:1"] = map[string]any{"id": 1, "name": "Stehlampe"}
	a.config["input:0"] = map[string]any{"id": 0, "name": nil, "type": "button"}
	a.config["input:1"] = map[string]any{"id": 1, "name": nil, "type": "switch"}
	devs["127.0.0.1:8101"] = a

	// 2) Plus 2PM als Rolladen, mit Passwort
	b := gen2Device("A8032AB10002", "Plus2PM", "SNSW-102P16EU", "Rollladen Kueche")
	b.pass = "geheim"
	b.info["auth_en"] = true
	b.info["auth_domain"] = b.realm
	b.status["cover:0"] = map[string]any{"id": 0, "source": "init", "state": "stopped", "apower": 0.0, "voltage": 230.0, "current": 0.0, "current_pos": 40.0, "pos_control": true, "aenergy": map[string]any{"total": 3.2}}
	b.config["cover:0"] = map[string]any{"id": 0, "name": nil}
	devs["127.0.0.1:8102"] = b

	// 3) Plus 1PM als BLU-Gateway mit H&T, Tuer-/Fensterkontakt und Taster
	g := gen2Device("A8032AB10003", "Plus1PM", "SNSW-001P16EU", "Flur")
	g.status["switch:0"] = map[string]any{"id": 0, "output": false, "apower": 0.0, "voltage": 230.0, "aenergy": map[string]any{"total": 5.0}}
	g.config["switch:0"] = map[string]any{"id": 0, "name": nil}
	g.config["bthomedevice:200"] = map[string]any{"id": 200, "addr": "7c:c6:b6:61:e7:1c", "name": "Bad Klima"}
	g.config["bthomedevice:201"] = map[string]any{"id": 201, "addr": "38:39:8f:70:b0:2a", "name": "Terrassentuer"}
	g.config["bthomedevice:202"] = map[string]any{"id": 202, "addr": "b0:c7:de:11:22:33", "name": "BLU Taster"}
	sensors := []struct {
		id   int
		addr string
		obj  int
		val  any
	}{
		{200, "7c:c6:b6:61:e7:1c", 0x01, 87.0}, {201, "7c:c6:b6:61:e7:1c", 0x45, 21.4}, {202, "7c:c6:b6:61:e7:1c", 0x2E, 55.0},
		{203, "38:39:8f:70:b0:2a", 0x01, 100.0}, {204, "38:39:8f:70:b0:2a", 0x2D, false}, {205, "38:39:8f:70:b0:2a", 0x05, 120.0},
		{206, "b0:c7:de:11:22:33", 0x01, 15.0}, {207, "b0:c7:de:11:22:33", 0x3A, 0.0},
	}
	for _, x := range sensors {
		k := fmt.Sprintf("bthomesensor:%d", x.id)
		g.config[k] = map[string]any{"id": x.id, "addr": x.addr, "obj_id": x.obj, "idx": 0, "name": nil}
		g.status[k] = map[string]any{"id": x.id, "value": x.val, "last_updated_ts": now}
	}
	for i := 200; i <= 202; i++ {
		g.status[fmt.Sprintf("bthomedevice:%d", i)] = map[string]any{"id": i, "rssi": -71, "battery": 90, "packet_id": 3, "last_updated_ts": now}
	}
	g.status["light:0"] = map[string]any{"id": 0, "output": false, "brightness": 50.0}
	g.config["light:0"] = map[string]any{"id": 0, "name": "Spots"}
	devs["127.0.0.1:8103"] = g

	// 4) Gen1 Shelly 1PM mit Taster
	g1 := &sim{gen: 1, info: map[string]any{"type": "SHSW-PM", "mac": "E868E7AA0004", "auth": false, "fw": "20230913-112003/v1.14.0-gcb84623", "num_outputs": 1, "num_meters": 1},
		status: map[string]any{
			"wifi_sta": map[string]any{"connected": true, "ip": "192.168.1.60", "rssi": -66},
			"relays":   []any{map[string]any{"ison": false, "has_timer": false, "source": "http"}},
			"meters":   []any{map[string]any{"power": 0.0, "is_valid": true, "total": 6000.0}},
			"inputs":   []any{map[string]any{"input": 0, "event": "", "event_cnt": 0}},
		},
		config: map[string]any{"name": "Garage", "mode": "relay", "device": map[string]any{"type": "SHSW-PM", "mac": "E868E7AA0004", "hostname": "shelly1pm-AA0004"},
			"relays": []any{map[string]any{"name": "Garagenlicht", "btn_type": "momentary"}}},
	}
	devs["127.0.0.1:8111"] = g1

	// 5) Gen1 Dimmer 2
	dm := &sim{gen: 1, info: map[string]any{"type": "SHDM-2", "mac": "E868E7AA0005", "auth": false, "fw": "20230913-114150/v1.14.0-gcb84623"},
		status: map[string]any{
			"wifi_sta": map[string]any{"connected": true, "rssi": -70},
			"lights":   []any{map[string]any{"ison": true, "brightness": 30.0}},
			"meters":   []any{map[string]any{"power": 8.0, "is_valid": true, "total": 100.0}},
			"inputs":   []any{map[string]any{"input": 0, "event": "", "event_cnt": 0}, map[string]any{"input": 0, "event": "", "event_cnt": 0}},
		},
		config: map[string]any{"name": "Esstisch", "device": map[string]any{"type": "SHDM-2", "mac": "E868E7AA0005"}, "lights": []any{map[string]any{"name": nil, "btn_type": "toggle"}}},
	}
	devs["127.0.0.1:8112"] = dm

	// 7) Shelly 1 Gen4 (Eingang zunaechst als Schalter, wird im Test auf Taster umgestellt)
	t4 := gen2Device("D4C4B4A40007", "S1G4", "S4SW-001X16EU", "Flur Taster")
	t4.status["switch:0"] = map[string]any{"id": 0, "source": "init", "output": false, "temperature": map[string]any{"tC": 38.2}}
	t4.status["input:0"] = map[string]any{"id": 0, "state": false}
	t4.config["switch:0"] = map[string]any{"id": 0, "name": nil, "in_mode": "detached"}
	t4.config["input:0"] = map[string]any{"id": 0, "name": nil, "type": "switch"}
	devs["127.0.0.1:8104"] = t4

	// 6) Cloud-Geraet (Shelly Cloud Control API v2) und mDNS-Antworten
	cl := gen2Device("C0FFEE000001", "Plus1", "SNSW-001X16EU", "Ferienwohnung Licht")
	cl.status["switch:0"] = map[string]any{"id": 0, "output": false}
	cl.config["switch:0"] = map[string]any{"id": 0, "name": nil}
	go serveCloud(cl)
	lan := map[string]string{"127.0.0.1:8101": "192.168.178.41:80", "127.0.0.1:8102": "192.168.178.42:80", "127.0.0.1:8103": "192.168.178.43:80", "127.0.0.1:8104": "192.168.178.44:80",
		"127.0.0.1:8111": "192.168.178.51:80", "127.0.0.1:8112": "192.168.178.52:80"}
	if *realIPs {
		moved := map[string]*sim{}
		for a, d := range devs {
			moved[lan[a]] = d
		}
		devs = moved
		go mdnsResponder([]string{"shellyplus2pm-a8032ab10001", "shellyplus2pm-a8032ab10002", "shellyplus1pm-a8032ab10003"}, []int{80, 80, 80}, []string{"192.168.178.41", "192.168.178.42", "192.168.178.43"})
	} else {
		go mdnsResponder([]string{"shellyplus2pm-a8032ab10001", "shelly1pm-e868e7aa0004"}, []int{8101, 8111}, []string{"127.0.0.1", "127.0.0.1"})
	}

	for addr, d := range devs {
		d := d
		mux := http.NewServeMux()
		mux.HandleFunc("/sim/", d.serveCtl)
		if d.gen >= 2 {
			mux.HandleFunc("/", d.serveGen2)
		} else {
			mux.HandleFunc("/", d.serveGen1)
		}
		go func(addr string) { log.Fatal(http.ListenAndServe(addr, mux)) }(addr)
	}
	log.Printf("Simulator laeuft mit %d Geraeten", len(devs))
	select {}
}

func serveCloud(d *sim) {
	mux := http.NewServeMux()
	mux.HandleFunc("/v2/devices/api/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("auth_key") != "testkey" {
			w.WriteHeader(401)
			json.NewEncoder(w).Encode(map[string]any{"error": "UNAUTHORIZED"})
			return
		}
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		log.Printf("[cloud] %s %s", r.URL.Path, mustJSON(body))
		d.mu.Lock()
		d.log = append(d.log, r.URL.Path+" "+mustJSON(body))
		defer d.mu.Unlock()
		switch r.URL.Path {
		case "/v2/devices/api/get":
			out := []any{}
			for _, id := range body["ids"].([]any) {
				if id == "c0ffee000001" {
					x := map[string]any{"id": id, "type": "relay", "code": "SNSW-001X16EU", "gen": "G2", "online": 1, "status": d.status}
					for _, sel := range body["select"].([]any) {
						if sel == "settings" {
							x["settings"] = d.config
						}
					}
					out = append(out, x)
				}
			}
			json.NewEncoder(w).Encode(out)
		case "/v2/devices/api/set/switch":
			c := d.status["switch:0"].(map[string]any)
			c["output"] = body["on"] == true
			w.WriteHeader(200)
		default:
			w.WriteHeader(404)
		}
	})
	log.Fatal(http.ListenAndServe("127.0.0.1:8120", mux))
}

func mdnsName(n string) []byte {
	var b []byte
	for _, p := range strings.Split(n, ".") {
		b = append(b, byte(len(p)))
		b = append(b, p...)
	}
	return append(b, 0)
}

func rr(name string, typ uint16, data []byte) []byte {
	b := mdnsName(name)
	var h [10]byte
	binary.BigEndian.PutUint16(h[0:], typ)
	binary.BigEndian.PutUint16(h[2:], 1)
	binary.BigEndian.PutUint32(h[4:], 120)
	binary.BigEndian.PutUint16(h[8:], uint16(len(data)))
	return append(append(b, h[:]...), data...)
}

// beantwortet PTR-Anfragen nach _shelly._tcp.local (Antwort per Unicast an den Absender)
func mdnsResponder(names []string, ports []int, ips []string) {
	c, err := net.ListenMulticastUDP("udp4", nil, &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353})
	if err != nil {
		log.Printf("mDNS nicht verfuegbar: %v", err)
		return
	}
	buf := make([]byte, 9000)
	for {
		n, src, err := c.ReadFromUDP(buf)
		if err != nil {
			return
		}
		if n < 12 || buf[2]&0x80 != 0 || !strings.Contains(string(buf[:n]), "_shelly") {
			continue
		}
		var ans [][]byte
		for i, nm := range names {
			inst := nm + "._shelly._tcp.local"
			host := nm + ".local"
			srv := make([]byte, 6)
			binary.BigEndian.PutUint16(srv[4:], uint16(ports[i]))
			srv = append(srv, mdnsName(host)...)
			txt := []byte{}
			for _, kv := range []string{"gen=2", "app=Test"} {
				txt = append(txt, byte(len(kv)))
				txt = append(txt, kv...)
			}
			ans = append(ans, rr("_shelly._tcp.local", 12, mdnsName(inst)), rr(inst, 33, srv), rr(inst, 16, txt), rr(host, 1, net.ParseIP(ips[i]).To4()))
		}
		msg := make([]byte, 12)
		binary.BigEndian.PutUint16(msg[2:], 0x8400)
		binary.BigEndian.PutUint16(msg[6:], uint16(len(ans)))
		for _, a := range ans {
			msg = append(msg, a...)
		}
		c.WriteToUDP(msg, src)
	}
}
