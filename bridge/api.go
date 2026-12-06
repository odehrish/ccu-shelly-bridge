package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

// JSON-Schnittstelle fuer die Oberflaeche (nur lokal; die Zentrale reicht sie per CGI weiter)

type apiDevice struct {
	ID       string         `json:"id"`
	Address  string         `json:"address"`
	Name     string         `json:"name"`
	Model    string         `json:"model"`
	Type     string         `json:"type"`
	Gen      int            `json:"gen"`
	Source   string         `json:"source"`
	Host     string         `json:"host,omitempty"`
	CloudID  string         `json:"cloudId,omitempty"`
	Gateway  string         `json:"gateway,omitempty"`
	HasPass  bool           `json:"hasPass"`
	Online   bool           `json:"online"`
	LastSeen int64          `json:"lastSeen"`
	Error    string         `json:"error,omitempty"`
	FW       string         `json:"fw,omitempty"`
	Battery  bool           `json:"battery"`
	Channels []apiChannel   `json:"channels"`
	Values0  map[string]any `json:"maintenance"`
}

type apiChannel struct {
	Index  int            `json:"index"`
	Role   string         `json:"role"`
	Label  string         `json:"label"`
	Values map[string]any `json:"values"`
}

func (b *Bridge) apiState() map[string]any {
	var devs []apiDevice
	for _, d := range b.cfg.List() {
		l := b.L(d.ID)
		online, lerr, last := l.state()
		if d.Source == "blu" {
			if v, ok := b.hm.Get(d.Address()+":0", "UNREACH"); ok {
				online = !asBool(v)
			}
		}
		ad := apiDevice{ID: d.ID, Address: d.Address(), Name: d.Name, Model: d.Model, Type: d.HMType(), Gen: d.Gen, Source: d.Source,
			Host: d.Host, CloudID: d.CloudID, Gateway: d.Gateway, HasPass: d.Pass != "", Online: online, Error: lerr,
			FW: b.firmware(d), Battery: d.Battery, Values0: map[string]any{}}
		if !last.IsZero() {
			ad.LastSeen = last.Unix()
		}
		b.hm.mu.Lock()
		for k, v := range b.hm.values[d.Address()+":0"] {
			ad.Values0[k] = v
		}
		for _, c := range d.Channels {
			vals := map[string]any{}
			for k, v := range b.hm.values[fmt.Sprintf("%s:%d", d.Address(), c.Index)] {
				if k != "PRESS_SHORT" && k != "PRESS_LONG" {
					vals[k] = v
				}
			}
			ad.Channels = append(ad.Channels, apiChannel{Index: c.Index, Role: c.Role, Label: c.Label, Values: vals})
		}
		b.hm.mu.Unlock()
		devs = append(devs, ad)
	}
	sort.Slice(devs, func(i, j int) bool { return strings.ToLower(devs[i].Name) < strings.ToLower(devs[j].Name) })
	running, found := b.disc.Snapshot()
	set := b.cfg.Get()
	cloud := map[string]any{"server": set.Cloud.Server, "configured": set.Cloud.Key != "", "error": b.cloud.Err()}
	if ok := b.cloud.OK(); !ok.IsZero() {
		cloud["lastOk"] = ok.Unix()
	}
	return map[string]any{
		"version": version, "devices": orEmpty(devs), "cloud": cloud, "pollSec": set.PollSec, "scan": set.Scan,
		"discovery": map[string]any{"running": running, "results": found}, "ccu": len(b.hm.targets()) > 0,
	}
}

func orEmpty[T any](x []T) []T {
	if x == nil {
		return []T{}
	}
	return x
}

func (b *Bridge) ServeAPI(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	path := q.Get("path")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	reply := func(code int, v any) {
		w.WriteHeader(code)
		json.NewEncoder(w).Encode(v)
	}
	fail := func(code int, err error) { reply(code, map[string]any{"error": err.Error()}) }

	if path == "/report" {
		if err := b.report(q); err != nil {
			fail(404, err)
			return
		}
		reply(200, map[string]any{"ok": true})
		return
	}
	if !sessions.Valid(q.Get("sid")) {
		fail(401, errors.New("Nicht angemeldet oder keine Administratorrechte"))
		return
	}
	var body map[string]any
	if r.Method == "POST" {
		raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		json.Unmarshal(raw, &body)
	}
	str := func(k string) string { return strings.TrimSpace(asString(body[k])) }

	switch path {
	case "/state":
		reply(200, b.apiState())
	case "/discover":
		b.disc.Start()
		time.Sleep(200 * time.Millisecond)
		reply(200, b.apiState())
	case "/add":
		d, err := b.addLocal(str("host"), str("user"), str("pass"))
		if err != nil {
			fail(400, err)
			return
		}
		reply(200, map[string]any{"ok": true, "id": d.ID})
	case "/add-cloud":
		d, err := b.cloud.Add(str("id"))
		if err != nil {
			fail(400, err)
			return
		}
		reply(200, map[string]any{"ok": true, "id": d.ID})
	case "/remove":
		b.RemoveDevice(str("id"), true)
		reply(200, map[string]any{"ok": true})
	case "/update":
		d := b.cfg.Find(str("id"))
		if d == nil {
			fail(404, errors.New("Geraet nicht gefunden"))
			return
		}
		nd := *d
		if body["host"] != nil && str("host") != "" {
			nd.Host = str("host")
		}
		if body["user"] != nil {
			nd.User = str("user")
		}
		if body["pass"] != nil {
			nd.Pass = str("pass")
		}
		b.stopDevice(d.ID)
		b.cfg.Put(&nd)
		b.cfg.Save()
		b.startDevice(&nd)
		reply(200, map[string]any{"ok": true})
	case "/cloud":
		b.cfg.Update(func(st *Settings) {
			key := str("key")
			if key == "" && body["keepKey"] == true {
				key = st.Cloud.Key
			}
			st.Cloud = Cloud{Server: str("server"), Key: key}
		})
		reply(200, map[string]any{"ok": true})
	case "/settings":
		b.cfg.Update(func(st *Settings) {
			if v := int(asFloat(body["pollSec"])); v >= 2 && v <= 300 {
				st.PollSec = v
			}
			if body["scan"] != nil {
				st.Scan = asBool(body["scan"])
			}
		})
		reply(200, map[string]any{"ok": true})
	case "/resync":
		for _, d := range b.cfg.List() {
			b.hm.AnnounceDevice(d)
		}
		reply(200, map[string]any{"ok": true})
	case "/control":
		err := b.Control(str("address"), str("key"), body["value"])
		if err != nil {
			fail(400, err)
			return
		}
		reply(200, map[string]any{"ok": true})
	default:
		fail(404, errors.New("unbekannter Aufruf"))
	}
}

// Shelly per IP-Adresse hinzufuegen (Generation wird erkannt)
func (b *Bridge) addLocal(host, user, pass string) (*Device, error) {
	host = strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(host, "http://"), "https://"), "/")
	if host == "" {
		return nil, errors.New("Bitte IP-Adresse angeben")
	}
	p, err := probe(host)
	if err != nil {
		return nil, fmt.Errorf("Unter %s antwortet kein Shelly (%v)", host, err)
	}
	if p.Auth && pass == "" {
		return nil, errors.New("Dieser Shelly ist passwortgeschuetzt – bitte Passwort angeben")
	}
	d := &Device{ID: p.ID, Source: "local"}
	if old := b.cfg.Find(p.ID); old != nil {
		b.stopDevice(old.ID)
		cp := *old
		d = &cp
	}
	d.Host, d.User, d.Pass, d.Gen, d.Model = host, user, pass, p.Gen, p.Model
	if p.Gen >= 2 && d.User == "" {
		d.User = "admin"
	}
	if p.Name != "" {
		d.Name = p.Name
	}
	if p.Gen >= 2 {
		err = gen2Plan(d)
	} else {
		err = gen1Plan(d)
	}
	if err != nil {
		return nil, err
	}
	if len(d.Channels) == 0 {
		return nil, errors.New("Das Geraet hat keine unterstuetzten Kanaele")
	}
	b.L(d.ID).setFW(p.FW)
	b.AddDevice(d)
	return d, nil
}
