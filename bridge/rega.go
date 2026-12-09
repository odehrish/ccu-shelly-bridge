//go:build !hcu

package main

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Skripte direkt in der Logikschicht ausfuehren (nur lokal erreichbar).

var regaURLs = []string{"http://127.0.0.1:8183/rega.exe", "http://127.0.0.1:8181/rega.exe"}

func regaScript(script string) (string, error) {
	cl := &http.Client{Timeout: 30 * time.Second}
	var last error
	for _, u := range regaURLs {
		resp, err := cl.Post(u, "text/plain", bytes.NewReader(toLatin1(script)))
		if err != nil {
			last = err
			continue
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		out := fromLatin1(b)
		if i := strings.Index(out, "<xml>"); i >= 0 {
			out = out[:i]
		}
		return out, nil
	}
	return "", last
}

func regaQuote(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "\"", "\\\"")
	s = strings.ReplaceAll(s, "\n", " ")
	return "\"" + s + "\""
}

// Sitzungen der Weboberflaeche pruefen (Stufe 8 = Administrator)
type sessionCache struct {
	mu sync.Mutex
	ok map[string]time.Time
}

var sessions = &sessionCache{ok: map[string]time.Time{}}

func (s *sessionCache) Valid(sid string) bool {
	sid = strings.Trim(sid, "@")
	if len(sid) < 8 || len(sid) > 64 || strings.ContainsAny(sid, "\"\\ ;") {
		return false
	}
	s.mu.Lock()
	if t, ok := s.ok[sid]; ok && time.Since(t) < 2*time.Minute {
		s.mu.Unlock()
		return true
	}
	s.mu.Unlock()
	out, err := regaScript(fmt.Sprintf(`var s = system.GetSessionVarStr("%s"); if (s) { Write(s.StrValueByIndex(";", 1)); } else { Write("0"); }`, sid))
	if err != nil || strings.TrimSpace(out) != "8" {
		return false
	}
	s.mu.Lock()
	s.ok[sid] = time.Now()
	s.mu.Unlock()
	return true
}
