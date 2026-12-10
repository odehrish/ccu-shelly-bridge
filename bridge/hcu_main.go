//go:build hcu

package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

var version = "1.1.2"

const pwKeep = "********" // Platzhalter: gespeichertes Passwort bleibt unveraendert

func main() {
	cfgPath := flag.String("config", "/data/config.json", "Konfigurationsdatei")
	host := flag.String("hcu", "host.containers.internal:9001", "Connect-API-WebSocket der HCU")
	token := flag.String("token", "/TOKEN", "Datei mit dem Autorisierungs-Token")
	report := flag.String("report", ":8588", "Adresse fuer Meldungen schlafender Gen1-Sensoren")
	showVersion := flag.Bool("version", false, "Version ausgeben")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return
	}
	log.SetFlags(log.LstdFlags)
	log.SetOutput(os.Stdout)
	log.Printf("Shelly-Plugin %s fuer die Homematic IP HCU", version)

	cfg := loadConfig(*cfgPath)
	b := newBridge(cfg)
	scanHosts = func() []string {
		if h := b.hm.scanHosts(); len(h) > 0 {
			return h
		}
		return subnetHosts()
	}
	b.Start()

	mux := http.NewServeMux()
	mux.HandleFunc("/report", func(w http.ResponseWriter, r *http.Request) {
		if err := b.report(r.URL.Query()); err != nil {
			http.Error(w, err.Error(), 404)
			return
		}
		w.Write([]byte("ok"))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprintf(w, "Shelly-Plugin %s – %s\n", version, b.summary())
	})
	go func() {
		if err := http.ListenAndServe(*report, mux); err != nil {
			log.Printf("Melde-Port %s: %v", *report, err)
		}
	}()
	go b.searchLoop()
	b.hm.Run(*host, *token)
}

// ---------------------------------------------------------------- automatische Suche und feste Adressen

var (
	searchMu      sync.Mutex
	searchPending sync.Mutex // gesetzt = waehrend einer laufenden Suche erneut angefordert
	pendingFlag   bool
)

func (b *Bridge) autoSearch() { go b.searchOnce() }

func (b *Bridge) searchLoop() {
	for i := 0; i < 20 && b.hm.HCUIP() == ""; i++ {
		time.Sleep(time.Second)
	}
	for {
		b.searchOnce()
		time.Sleep(15 * time.Minute)
	}
}

type hcuSettings struct {
	hosts    []string
	pass     string
	noAuto   bool
	cloudIDs []string
}

func (b *Bridge) hcuSettings() hcuSettings {
	b.cfg.mu.Lock()
	defer b.cfg.mu.Unlock()
	return hcuSettings{append([]string(nil), b.cfg.Hosts...), b.cfg.DevPass, b.cfg.NoAuto, append([]string(nil), b.cfg.CloudIDs...)}
}

var lastProtected int

// Suche starten; laeuft schon eine, wird sie danach mit den neuen Einstellungen wiederholt
func (b *Bridge) searchOnce() {
	if !searchMu.TryLock() {
		searchPending.Lock()
		pendingFlag = true
		searchPending.Unlock()
		return
	}
	defer searchMu.Unlock()
	for {
		b.searchRun()
		searchPending.Lock()
		again := pendingFlag
		pendingFlag = false
		searchPending.Unlock()
		if !again {
			return
		}
	}
}

func (b *Bridge) searchRun() {
	s := b.hcuSettings()
	user := func(gen int, auth bool) (string, string) {
		if !auth && gen < 2 {
			return "", ""
		}
		return "admin", s.pass
	}
	known := func(host string) *Device {
		for _, d := range b.cfg.List() {
			if d.Source == "local" && d.Host == host {
				return d
			}
		}
		return nil
	}
	for _, host := range s.hosts {
		if known(host) != nil {
			continue
		}
		p, err := probe(host)
		if err != nil {
			log.Printf("%s: kein Shelly erreichbar (%v)", host, err)
			continue
		}
		u, pw := user(p.Gen, p.Auth)
		if _, err := b.addLocal(host, u, pw); err != nil {
			log.Printf("%s: %v", host, err)
		}
	}
	if !s.noAuto {
		b.disc.Start()
		time.Sleep(time.Second)
		for i := 0; i < 180; i++ {
			if running, _ := b.disc.Snapshot(); !running {
				break
			}
			time.Sleep(time.Second)
		}
		_, found := b.disc.Snapshot()
		protected := 0
		for _, p := range found {
			if old := b.cfg.Find(p.ID); old != nil {
				// neue IP-Adresse eines bekannten Shellys uebernehmen
				if old.Source == "local" && old.Host != p.Host {
					log.Printf("%s: neue Adresse %s", old.Name, p.Host)
					nd := *old
					nd.Host = p.Host
					b.stopDevice(old.ID)
					b.cfg.Put(&nd)
					b.cfg.Save()
					b.startDevice(&nd)
				}
				continue
			}
			if p.Auth && s.pass == "" {
				protected++
				continue
			}
			u, pw := user(p.Gen, p.Auth)
			if d, err := b.addLocal(p.Host, u, pw); err != nil {
				log.Printf("%s (%s): %v", p.Host, p.Model, err)
			} else {
				log.Printf("Neuer Shelly: %s (%s, %s)", d.Name, d.Model, p.Host)
			}
		}
		lastProtected = protected
	}
	if b.cfg.Get().Cloud.Key != "" {
		for _, id := range s.cloudIDs {
			if b.cfg.Find(strings.ReplaceAll(strings.ToLower(id), ":", "")) != nil {
				continue
			}
			if _, err := b.cloud.Add(id); err != nil {
				log.Printf("Cloud %s: %v", id, err)
			}
		}
	}
}

func (b *Bridge) summary() string {
	devs := b.cfg.List()
	off := 0
	for _, d := range devs {
		if online, _, _ := b.L(d.ID).state(); !online && d.Source != "blu" {
			off++
		}
	}
	s := fmt.Sprintf("%d Shellys, %d Geräte in der HCU", len(devs), len(b.hm.devices()))
	if off > 0 {
		s += fmt.Sprintf(", %d nicht erreichbar", off)
	}
	if lastProtected > 0 {
		s += fmt.Sprintf(", %d mit Passwortschutz (Passwort eintragen)", lastProtected)
	}
	return s
}

// ---------------------------------------------------------------- Einstellungen in HCUweb

func prop(dataType, name string, group string, order int, kv ...any) map[string]any {
	p := map[string]any{"dataType": dataType, "friendlyName": name, "groupId": group, "order": order}
	for i := 0; i+1 < len(kv); i += 2 {
		p[kv[i].(string)] = kv[i+1]
	}
	return p
}

func (h *HM) configTemplate() map[string]any {
	b := h.b
	s := b.hcuSettings()
	set := b.cfg.Get()
	keep := func(v string) string {
		if v != "" {
			return pwKeep
		}
		return ""
	}
	ip := h.HCUIP()
	if ip == "" {
		ip = "<IP der HCU>"
	}
	groups := map[string]any{
		"search": map[string]any{"friendlyName": "Shellys im Heimnetz", "description": "Shellys werden automatisch gefunden. Neue Geräte erscheinen im Posteingang der Homematic IP App.", "order": 1},
		"cloud":  map[string]any{"friendlyName": "Shelly Cloud (optional)", "description": "Für Shellys, die nicht im selben Netz wie die HCU sind.", "order": 2},
		"info":   map[string]any{"friendlyName": "Status", "order": 100},
	}
	props := map[string]any{
		"autoSearch": prop("BOOLEAN", "Automatisch im Netzwerk suchen", "search", 1, "currentValue", strconv.FormatBool(!s.noAuto), "defaultValue", "true"),
		"hosts": prop("STRING", "Weitere Shelly-Adressen", "search", 2, "currentValue", strings.Join(s.hosts, ", "),
			"description", "IP-Adressen, durch Komma getrennt – z. B. für Shellys in einem anderen Teilnetz.", "maximumLength", 2000),
		"devicePassword": prop("PASSWORD", "Passwort geschützter Shellys", "search", 3, "currentValue", keep(s.pass),
			"description", "Für Shellys mit aktiviertem Passwortschutz (Benutzer admin)."),
		"pollSec": prop("INTEGER", "Abfrageintervall Gen1-Geräte (Sekunden)", "search", 4, "currentValue", strconv.Itoa(set.PollSec),
			"defaultValue", "5", "minimum", 2, "maximum", 60),
		"cloudServer": prop("STRING", "Cloud-Server", "cloud", 1, "currentValue", set.Cloud.Server,
			"description", "Shelly-App: Benutzereinstellungen → Autorisierungs-Cloud-Schlüssel (z. B. shelly-123-eu.shelly.cloud)."),
		"cloudKey":  prop("PASSWORD", "Autorisierungsschlüssel", "cloud", 2, "currentValue", keep(set.Cloud.Key)),
		"cloudIds":  prop("STRING", "Geräte-IDs", "cloud", 3, "currentValue", strings.Join(s.cloudIDs, ", "), "description", "Shelly-App: Gerät → Einstellungen → Geräteinformationen → Geräte-ID; durch Komma getrennt.", "maximumLength", 2000),
		"status":    prop("READONLY", "Gefundene Shellys", "info", 1, "currentValue", b.summary()),
		"reportUrl": prop("READONLY", "Aktions-URL für Gen1-Sensoren", "info", 2, "currentValue", fmt.Sprintf("http://%s:8588/report?id=<MAC>&temp=$temperature&hum=$humidity", ip)),
		"version":   prop("READONLY", "Version", "info", 3, "currentValue", version),
	}
	h.addButtonConfig(groups, props)
	return map[string]any{"groups": groups, "properties": props}
}

func splitList(v string) []string {
	var out []string
	for _, x := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ';' || r == ' ' || r == '\n' }) {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

func (h *HM) configUpdate(p map[string]any) (string, string) {
	b := h.b
	b.cfg.mu.Lock()
	if v, ok := p["autoSearch"]; ok {
		b.cfg.NoAuto = !asBool(v)
	}
	if v, ok := p["hosts"]; ok {
		b.cfg.Hosts = splitList(asString(v))
	}
	if v, ok := p["devicePassword"]; ok && asString(v) != pwKeep {
		b.cfg.DevPass = asString(v)
	}
	if v, ok := p["cloudIds"]; ok {
		b.cfg.CloudIDs = splitList(asString(v))
	}
	newPass := b.cfg.DevPass
	b.cfg.mu.Unlock()
	b.cfg.Update(func(s *Settings) {
		if v, ok := p["pollSec"]; ok {
			if n := int(asFloat(v)); n >= 2 && n <= 60 {
				s.PollSec = n
			}
		}
		if v, ok := p["cloudServer"]; ok {
			s.Cloud.Server = strings.TrimSpace(asString(v))
		}
		if v, ok := p["cloudKey"]; ok && asString(v) != pwKeep {
			s.Cloud.Key = strings.TrimSpace(asString(v))
		}
	})
	btnErr := h.applyButtonConfig(p)
	// bereits bekannte, geschuetzte Shellys mit dem neuen Passwort neu verbinden
	for _, d := range b.cfg.List() {
		if d.Source == "local" && d.Pass != newPass && d.User != "" {
			if online, _, _ := b.L(d.ID).state(); !online {
				nd := *d
				nd.Pass = newPass
				b.stopDevice(d.ID)
				b.cfg.Put(&nd)
				b.startDevice(&nd)
			}
		}
	}
	b.cfg.Save()
	set := b.cfg.Get()
	s := b.hcuSettings()
	if set.Cloud.Key != "" && len(s.cloudIDs) > 0 {
		if set.Cloud.Server == "" {
			return "FAILED", "Bitte den Cloud-Server aus der Shelly-App eintragen."
		}
		if _, err := b.cloud.Get(s.cloudIDs[:min(10, len(s.cloudIDs))], false); err != nil {
			return "FAILED", "Shelly Cloud: " + err.Error()
		}
	}
	b.autoSearch()
	if btnErr != "" {
		return "FAILED", btnErr
	}
	return "APPLIED", "Gespeichert. Neue Shellys erscheinen in wenigen Minuten im Posteingang der Homematic IP App."
}
