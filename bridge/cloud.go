package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Shelly Cloud Control API v2 (fuer Geraete an anderen Standorten). Hoechstens eine Anfrage pro Sekunde.

type CloudClient struct {
	b    *Bridge
	mu   sync.Mutex // err, ok
	rl   sync.Mutex // eine Anfrage pro Sekunde
	last time.Time
	err  string
	ok   time.Time
}

func newCloud(b *Bridge) *CloudClient { return &CloudClient{b: b} }

func (c *CloudClient) setResult(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		c.err = err.Error()
	} else {
		c.err = ""
		c.ok = time.Now()
	}
}

func (c *CloudClient) Err() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}

func (c *CloudClient) OK() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ok
}

func (c *CloudClient) base() (string, string, error) {
	cfg := c.b.cfg.Get().Cloud
	if cfg.Server == "" || cfg.Key == "" {
		return "", "", errors.New("Shelly Cloud ist nicht eingerichtet")
	}
	s := strings.TrimRight(strings.TrimSpace(cfg.Server), "/")
	if !strings.HasPrefix(s, "http") {
		s = "https://" + s
	}
	return s, cfg.Key, nil
}

func (c *CloudClient) post(path string, body any) ([]byte, error) {
	base, key, err := c.base()
	if err != nil {
		return nil, err
	}
	c.rl.Lock()
	if wait := time.Until(c.last.Add(1100 * time.Millisecond)); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
	c.rl.Unlock()
	bb, _ := json.Marshal(body)
	cl := &http.Client{Timeout: 15 * time.Second}
	resp, err := cl.Post(base+path+"?auth_key="+url.QueryEscape(key), "application/json", bytes.NewReader(bb))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode != 200 {
		var e struct {
			Error string `json:"error"`
		}
		json.Unmarshal(raw, &e)
		if e.Error == "" {
			e.Error = resp.Status
		}
		return nil, fmt.Errorf("Shelly Cloud: %s", e.Error)
	}
	return raw, nil
}

func (c *CloudClient) Set(kind string, body map[string]any) error {
	_, err := c.post("/v2/devices/api/set/"+kind, body)
	return err
}

type cloudState struct {
	ID       string         `json:"id"`
	Gen      string         `json:"gen"`
	Code     string         `json:"code"`
	Online   int            `json:"online"`
	Status   map[string]any `json:"status"`
	Settings map[string]any `json:"settings"`
}

func (c *CloudClient) Get(ids []string, settings bool) ([]cloudState, error) {
	sel := []string{"status"}
	if settings {
		sel = append(sel, "settings")
	}
	raw, err := c.post("/v2/devices/api/get", map[string]any{"ids": ids, "select": sel})
	if err != nil {
		return nil, err
	}
	var out []cloudState
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, errors.New("Shelly Cloud: unerwartete Antwort")
	}
	return out, nil
}

func cloudGen(g string) int {
	g = strings.TrimPrefix(strings.ToUpper(g), "G")
	if g == "1" || g == "" {
		return 1
	}
	return 2
}

// Geraet anhand der Geraete-ID aus der Shelly-App hinzufuegen
func (c *CloudClient) Add(cloudID string) (*Device, error) {
	cloudID = strings.ToLower(strings.TrimSpace(cloudID))
	states, err := c.Get([]string{cloudID}, true)
	if err != nil {
		return nil, err
	}
	if len(states) == 0 {
		return nil, errors.New("Geraet nicht in der Shelly Cloud gefunden")
	}
	s := states[0]
	d := &Device{ID: strings.ReplaceAll(cloudID, ":", ""), Source: "cloud", CloudID: cloudID, Gen: cloudGen(s.Gen), Model: s.Code}
	if old := c.b.cfg.Find(d.ID); old != nil {
		d.Channels = old.Channels
	}
	var plan []ChanMap
	var bat bool
	if d.Gen >= 2 {
		plan, bat = planGen2(s.Status, s.Settings)
		d.Name = asString(m(m(s.Settings["sys"])["device"])["name"])
	} else {
		plan, bat = planGen1(s.Status, s.Settings)
		d.Name = asString(s.Settings["name"])
	}
	d.Channels = mergeChannels(d.Channels, plan)
	d.Battery = bat
	if len(d.Channels) == 0 {
		return nil, errors.New("Das Geraet hat keine unterstuetzten Kanaele")
	}
	c.b.AddDevice(d)
	c.apply(d, s)
	return d, nil
}

func (c *CloudClient) apply(d *Device, s cloudState) {
	c.b.setOnline(d, s.Online == 1, map[bool]string{true: "", false: "offline in der Shelly Cloud"}[s.Online == 1])
	if s.Status == nil {
		return
	}
	l := c.b.L(d.ID)
	l.setStatus(s.Status)
	if d.Gen >= 2 {
		c.b.applyGen2(d, s.Status)
	} else {
		c.b.applyGen1(d, s.Status)
	}
}

// Status der Cloud-Geraete regelmaessig holen (je 10 Geraete eine Anfrage)
func (c *CloudClient) loop() {
	for {
		var ids []string
		byID := map[string]*Device{}
		for _, d := range c.b.cfg.List() {
			if d.Source == "cloud" {
				ids = append(ids, d.CloudID)
				byID[d.CloudID] = d
			}
		}
		interval := 20 * time.Second
		if len(ids) > 0 && c.b.cfg.Get().Cloud.Key != "" {
			for i := 0; i < len(ids); i += 10 {
				chunk := ids[i:min(i+10, len(ids))]
				states, err := c.Get(chunk, false)
				c.setResult(err)
				if err != nil {
					log.Printf("%v", err)
					for _, id := range chunk {
						c.b.setOnline(byID[id], false, err.Error())
					}
					continue
				}
				for _, s := range states {
					if d := byID[strings.ToLower(s.ID)]; d != nil {
						c.apply(d, s)
					} else if d := byID[s.ID]; d != nil {
						c.apply(d, s)
					}
				}
			}
			if n := len(ids); n > 50 {
				interval = time.Duration(n/2) * time.Second
			}
		}
		time.Sleep(interval)
	}
}
