package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Shelly Gen1 (Shelly 1, 2.5, Plug S, Dimmer, i3, H&T, Door/Window ...): REST ueber HTTP

func gen1Get(d *Device, path string) (map[string]any, error) {
	return gen1GetHost(d.Host, d.User, d.Pass, path)
}

func gen1GetHost(host, user, pass, path string) (map[string]any, error) {
	req, _ := http.NewRequest("GET", hostURL(host)+path, nil)
	if pass != "" {
		req.SetBasicAuth(user, pass)
	}
	resp, err := httpc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 {
		return nil, errors.New("Anmeldung am Shelly fehlgeschlagen (Benutzer/Passwort pruefen)")
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("Shelly antwortet mit %s", resp.Status)
	}
	var out map[string]any
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, errors.New("ungueltige Antwort")
	}
	return out, nil
}

func gen1Plan(d *Device) error {
	st, err := gen1Get(d, "/status")
	if err != nil {
		return err
	}
	set, err := gen1Get(d, "/settings")
	if err != nil {
		return err
	}
	plan, bat := planGen1(st, set)
	d.Channels = mergeChannels(d.Channels, plan)
	d.Battery = bat
	if d.Name == "" {
		d.Name = asString(set["name"])
	}
	return nil
}

func (b *Bridge) runGen1(d *Device, stop chan struct{}) {
	l := b.L(d.ID)
	planned := false
	for {
		st, err := gen1Get(d, "/status")
		if err == nil {
			if !planned {
				if set, err2 := gen1Get(d, "/settings"); err2 == nil {
					l.config = set
					l.setFW(asString(set["fw"]))
					plan, bat := planGen1(st, set)
					d = b.updatePlan(d, plan, bat)
					planned = true
				}
			}
			l.setStatus(st)
			b.setOnline(d, true, "")
			b.applyGen1(d, st)
		} else if _, _, last := l.state(); !d.Battery || last.IsZero() || time.Since(last) > 26*time.Hour {
			// schlafende Sensoren gelten erst nach 26 Stunden ohne Meldung als nicht erreichbar
			b.setOnline(d, false, err.Error())
		}
		wait := time.Duration(b.cfg.Get().PollSec) * time.Second
		if err != nil {
			wait = 30 * time.Second
			if d.Battery {
				wait = 5 * time.Minute
			}
		}
		select {
		case <-stop:
			return
		case <-time.After(wait):
		}
	}
}

// Schlafende Gen1-Sensoren melden sich per Aktions-URL:
// http://<CCU>/addons/shellybridge/api.cgi?path=/report&id=<MAC>&temp=..&hum=..&state=open|close&lux=..&bat=..
func (b *Bridge) report(q url.Values) error {
	id := strings.ToLower(strings.ReplaceAll(q.Get("id"), ":", ""))
	if i := strings.LastIndex(id, "-"); i >= 0 {
		id = id[i+1:]
	}
	var d *Device
	for _, x := range b.cfg.List() {
		if strings.HasSuffix(x.ID, id) && id != "" && len(id) >= 6 {
			d = x
		}
	}
	if d == nil {
		return errors.New("unbekanntes Geraet")
	}
	st := map[string]any{}
	if v := q.Get("temp"); v != "" {
		st["tmp"] = map[string]any{"tC": asFloat(v), "is_valid": true}
	}
	if v := q.Get("hum"); v != "" {
		st["hum"] = map[string]any{"value": asFloat(v)}
	}
	if v := q.Get("state"); v != "" {
		st["sensor"] = map[string]any{"state": v}
	}
	if v := q.Get("lux"); v != "" {
		st["lux"] = map[string]any{"value": asFloat(v)}
	}
	if v := q.Get("bat"); v != "" {
		st["bat"] = map[string]any{"value": asFloat(v)}
	}
	l := b.L(d.ID)
	merged := l.merge(st)
	b.setOnline(d, true, "")
	b.applyGen1(d, merged)
	return nil
}
