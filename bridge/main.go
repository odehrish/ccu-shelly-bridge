//go:build !hcu

package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"sync"
	"time"
)

var version = "1.1.1"

func main() {
	cfgPath := flag.String("config", "/usr/local/addons/shellybridge/config.json", "Konfigurationsdatei")
	rpcAddr := flag.String("rpc", "127.0.0.1:2052", "Adresse fuer die Logikschicht (XML-RPC)")
	apiAddr := flag.String("api", "127.0.0.1:2053", "Adresse fuer die Oberflaeche")
	rega := flag.String("rega", "", "URL von rega.exe (Standard: 127.0.0.1:8183, dann 8181)")
	showVersion := flag.Bool("version", false, "Version ausgeben")
	logPath := flag.String("log", "", "Protokolldatei (Standard: Ausgabe auf stdout)")
	flag.Parse()
	if *showVersion {
		println(version)
		return
	}
	if *rega != "" {
		regaURLs = []string{*rega}
	}
	log.SetFlags(log.LstdFlags)
	log.SetOutput(os.Stdout)
	if *logPath != "" {
		log.SetOutput(&logFile{path: *logPath})
	}

	cfg := loadConfig(*cfgPath)
	b := newBridge(cfg)
	b.Start()

	go func() {
		srv := &http.Server{Addr: *apiAddr, Handler: http.HandlerFunc(b.ServeAPI), ReadTimeout: 30 * time.Second}
		log.Fatal(srv.ListenAndServe())
	}()
	log.Printf("CCU Shelly Bridge %s: %d Geraete, Schnittstelle %s", version, len(cfg.Devices), *rpcAddr)
	srv := &http.Server{Addr: *rpcAddr, Handler: b.hm, ReadTimeout: 60 * time.Second}
	log.Fatal(srv.ListenAndServe())
}

// Protokoll mit Groessenbegrenzung (die CCU hat wenig Platz unter /var/log)
type logFile struct {
	path string
	mu   sync.Mutex
}

func (l *logFile) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if st, err := os.Stat(l.path); err == nil && st.Size() > 512*1024 {
		os.Rename(l.path, l.path+".old")
	}
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return len(p), nil
	}
	defer f.Close()
	return f.Write(p)
}
