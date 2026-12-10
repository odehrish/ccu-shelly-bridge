package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// Rolle eines CCU-Kanals und woher er seine Werte bekommt
type ChanMap struct {
	Index int    `json:"index"`
	Role  string `json:"role"`  // switch, power, cover, light, button, input, climate, contact, motion, lux
	Comp  string `json:"comp"`  // Gen2: "switch:0"  Gen1: "relays:0"  BLU: "bthomesensor:200,201"
	Label string `json:"label"` // Name aus der Shelly-Konfiguration
}

type Device struct {
	ID       string    `json:"id"`     // MAC ohne Trenner, klein
	Name     string    `json:"name"`   // Name aus der Shelly-App
	Model    string    `json:"model"`  // Gen2: app (Plus1PM), Gen1: type (SHSW-1)
	Gen      int       `json:"gen"`    // 1 oder 2 (2 = Gen2 und neuer)
	Source   string    `json:"source"` // local | cloud | blu
	Host     string    `json:"host,omitempty"`
	User     string    `json:"user,omitempty"`
	Pass     string    `json:"pass,omitempty"`
	CloudID  string    `json:"cloudId,omitempty"`
	Gateway  string    `json:"gateway,omitempty"` // BLU: ID des Shelly-Gateways
	BluAddr  string    `json:"bluAddr,omitempty"`
	BluID    int       `json:"bluId,omitempty"` // bthomedevice:<id>
	Battery  bool      `json:"battery,omitempty"`
	BatComp  string    `json:"batComp,omitempty"`
	Channels []ChanMap `json:"channels"`
}

func (d *Device) Address() string {
	if d.Source == "blu" {
		return "SHB" + strings.ToUpper(d.ID)
	}
	return "SHY" + strings.ToUpper(d.ID)
}

func (d *Device) HMType() string {
	m := strings.ToUpper(strings.ReplaceAll(d.Model, " ", "-"))
	if m == "" {
		m = "DEVICE"
	}
	if d.Source == "blu" {
		return "SHELLY-BLU-" + strings.TrimPrefix(m, "SBBT-")
	}
	return "SHELLY-" + m
}

type Cloud struct {
	Server string `json:"server"`
	Key    string `json:"key"`
}

// Aktion fuer einen Tastendruck (HCU-Plugin): Anfrage an das Homematic-IP-System
type BtnAction struct {
	Label string         `json:"label"`
	Path  string         `json:"path"`
	Body  map[string]any `json:"body"`
}

type Config struct {
	Devices []*Device         `json:"devices"`
	Cloud   Cloud             `json:"cloud"`
	PollSec int               `json:"pollSec"`
	Scan    bool              `json:"scan"`              // Netzwerksuche zusaetzlich zu mDNS
	Clients map[string]string `json:"clients,omitempty"` // angemeldete Logikschichten (URL -> Kennung)

	// nur im HCU-Plugin genutzt
	Hosts    []string             `json:"hosts,omitempty"`    // feste Adressen zusaetzlich zur Suche
	DevPass  string               `json:"devPass,omitempty"`  // Passwort geschuetzter Shellys
	CloudIDs []string             `json:"cloudIds,omitempty"` // Geraete-IDs fuer die Shelly Cloud
	Included []string             `json:"included,omitempty"` // von der HCU uebernommene Geraete
	NoAuto   bool                 `json:"noAuto,omitempty"`   // automatische Suche aus
	Actions  map[string]BtnAction `json:"actions,omitempty"`  // Tastendruck -> Aktion im Homematic-IP-System

	path string
	mu   sync.Mutex
}

func loadConfig(path string) *Config {
	c := &Config{path: path, PollSec: 5, Scan: true}
	if b, err := os.ReadFile(path); err == nil {
		json.Unmarshal(b, c)
	}
	if c.PollSec < 2 {
		c.PollSec = 5
	}
	return c
}

func (c *Config) Save() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	sort.Slice(c.Devices, func(i, j int) bool { return c.Devices[i].Address() < c.Devices[j].Address() })
	b, _ := json.MarshalIndent(c, "", "  ")
	os.MkdirAll(filepath.Dir(c.path), 0o755)
	tmp := c.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, c.path)
}

func (c *Config) Find(id string) *Device {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, d := range c.Devices {
		if d.ID == id || d.Address() == id {
			return d
		}
	}
	return nil
}

func (c *Config) List() []*Device {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]*Device, len(c.Devices))
	copy(out, c.Devices)
	return out
}

func (c *Config) Put(d *Device) {
	c.mu.Lock()
	for i, x := range c.Devices {
		if x.ID == d.ID {
			c.Devices[i] = d
			c.mu.Unlock()
			return
		}
	}
	c.Devices = append(c.Devices, d)
	c.mu.Unlock()
}

func (c *Config) Remove(id string) *Device {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, x := range c.Devices {
		if x.ID == id {
			c.Devices = append(c.Devices[:i], c.Devices[i+1:]...)
			return x
		}
	}
	return nil
}

func (c *Config) SetClients(cl map[string]string) {
	c.mu.Lock()
	c.Clients = cl
	c.mu.Unlock()
	c.Save()
}

// Einstellungen gesichert lesen und schreiben (werden von mehreren Goroutinen genutzt)
type Settings struct {
	Cloud   Cloud
	PollSec int
	Scan    bool
}

func (c *Config) Get() Settings {
	c.mu.Lock()
	defer c.mu.Unlock()
	return Settings{c.Cloud, c.PollSec, c.Scan}
}

func (c *Config) Update(f func(s *Settings)) {
	c.mu.Lock()
	s := Settings{c.Cloud, c.PollSec, c.Scan}
	f(&s)
	c.Cloud, c.PollSec, c.Scan = s.Cloud, s.PollSec, s.Scan
	c.mu.Unlock()
	c.Save()
}
