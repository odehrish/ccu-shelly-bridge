package main

import (
	"encoding/binary"
	"fmt"
	"log"
	"net"
	"sort"
	"strings"
	"sync"
	"time"
)

// Geraetesuche im eigenen Netz: mDNS (_shelly._tcp / _http._tcp) und optional Netzwerk-Scan per /shelly

type Discovery struct {
	b       *Bridge
	mu      sync.Mutex
	running bool
	results map[string]*Probe
	last    time.Time
}

func (s *Discovery) Snapshot() (bool, []*Probe) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Probe, 0, len(s.results))
	for _, p := range s.results {
		cp := *p
		cp.Added = s.b.cfg.Find(p.ID) != nil
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Host < out[j].Host })
	return s.running, out
}

func (s *Discovery) Start() {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return
	}
	s.running = true
	s.results = map[string]*Probe{}
	s.mu.Unlock()
	go func() {
		defer func() {
			s.mu.Lock()
			s.running = false
			s.last = time.Now()
			s.mu.Unlock()
		}()
		hosts := mdnsBrowse(4 * time.Second)
		var wg sync.WaitGroup
		sem := make(chan struct{}, 48)
		check := func(h string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if p, err := probe(h); err == nil {
				s.add(p)
			}
		}
		for _, h := range hosts {
			wg.Add(1)
			go check(h)
		}
		if s.b.cfg.Get().Scan {
			for _, h := range scanHosts() {
				wg.Add(1)
				go check(h)
			}
		}
		wg.Wait()
		_, r := s.Snapshot()
		log.Printf("Suche beendet: %d Shelly gefunden", len(r))
	}()
}

func (s *Discovery) add(p *Probe) {
	if p.Gen >= 2 && p.Name == "" {
		if cfg, err := gen2CallHost(p.Host, "", "", "Sys.GetConfig", nil); err == nil {
			p.Name = asString(m(cfg["device"])["name"])
		}
	} else if p.Gen == 1 && !p.Auth {
		if set, err := gen1GetHost(p.Host, "", "", "/settings"); err == nil {
			p.Name = asString(set["name"])
		}
	}
	s.mu.Lock()
	s.results[p.ID] = p
	s.mu.Unlock()
}

// Adressen fuer den Netzwerk-Scan (die HCU-Variante ersetzt das durch das Netz der HCU)
var scanHosts = subnetHosts

// alle Adressen der eigenen IPv4-Netze (hoechstens /24 je Netz)
func subnetHosts() []string {
	var out []string
	ifs, _ := net.Interfaces()
	seen := map[string]bool{}
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipn.IP.To4()
			if ip == nil || ip[0] == 169 {
				continue
			}
			ones, _ := ipn.Mask.Size()
			if ones < 24 {
				ones = 24
			}
			base := binary.BigEndian.Uint32(ip) & (^uint32(0) << (32 - ones))
			size := uint32(1) << (32 - ones)
			for i := uint32(1); i < size-1; i++ {
				var b [4]byte
				binary.BigEndian.PutUint32(b[:], base+i)
				h := net.IP(b[:]).String()
				if !seen[h] && !ip.Equal(net.IP(b[:])) {
					seen[h] = true
					out = append(out, h)
				}
			}
		}
	}
	return out
}

// ---------------------------------------------------------------- mDNS (ohne externe Bibliothek)

func dnsName(name string) []byte {
	var b []byte
	for _, p := range strings.Split(strings.TrimSuffix(name, "."), ".") {
		b = append(b, byte(len(p)))
		b = append(b, p...)
	}
	return append(b, 0)
}

func mdnsQuery(names ...string) []byte {
	q := make([]byte, 12)
	binary.BigEndian.PutUint16(q[4:], uint16(len(names)))
	for _, n := range names {
		q = append(q, dnsName(n)...)
		q = append(q, 0, 12, 0, 1) // PTR, IN
	}
	return q
}

func readName(msg []byte, off int) (string, int) {
	var parts []string
	jumped := false
	end := off
	for i := 0; i < 64 && off < len(msg); i++ {
		l := int(msg[off])
		if l == 0 {
			off++
			break
		}
		if l&0xC0 == 0xC0 {
			if off+1 >= len(msg) {
				break
			}
			ptr := int(binary.BigEndian.Uint16(msg[off:]) & 0x3FFF)
			if !jumped {
				end = off + 2
			}
			jumped = true
			off = ptr
			continue
		}
		off++
		if off+l > len(msg) {
			break
		}
		parts = append(parts, string(msg[off:off+l]))
		off += l
	}
	if !jumped {
		end = off
	}
	return strings.Join(parts, "."), end
}

type mdnsInfo struct {
	host string
	port int
	ip   string
	txt  map[string]string
}

func parseMDNS(msg []byte, inst map[string]*mdnsInfo, addrs map[string]string) {
	if len(msg) < 12 {
		return
	}
	qd := int(binary.BigEndian.Uint16(msg[4:]))
	n := int(binary.BigEndian.Uint16(msg[6:])) + int(binary.BigEndian.Uint16(msg[8:])) + int(binary.BigEndian.Uint16(msg[10:]))
	off := 12
	for i := 0; i < qd; i++ {
		_, off = readName(msg, off)
		off += 4
	}
	for i := 0; i < n && off+10 <= len(msg); i++ {
		name, o := readName(msg, off)
		if o+10 > len(msg) {
			return
		}
		typ := binary.BigEndian.Uint16(msg[o:])
		rdlen := int(binary.BigEndian.Uint16(msg[o+8:]))
		rd := o + 10
		if rd+rdlen > len(msg) {
			return
		}
		get := func(k string) *mdnsInfo {
			k = strings.ToLower(k)
			if inst[k] == nil {
				inst[k] = &mdnsInfo{txt: map[string]string{}}
			}
			return inst[k]
		}
		switch typ {
		case 12: // PTR
			target, _ := readName(msg, rd)
			get(target)
		case 33: // SRV
			if rdlen >= 7 {
				x := get(name)
				x.port = int(binary.BigEndian.Uint16(msg[rd+4:]))
				x.host, _ = readName(msg, rd+6)
			}
		case 16: // TXT
			x := get(name)
			for p := rd; p < rd+rdlen; {
				l := int(msg[p])
				p++
				if p+l > rd+rdlen {
					break
				}
				kv := strings.SplitN(string(msg[p:p+l]), "=", 2)
				if len(kv) == 2 {
					x.txt[kv[0]] = kv[1]
				}
				p += l
			}
		case 1: // A
			if rdlen == 4 {
				addrs[strings.ToLower(name)] = net.IP(msg[rd : rd+4]).String()
			}
		}
		off = rd + rdlen
	}
}

func mdnsBrowse(wait time.Duration) []string {
	inst := map[string]*mdnsInfo{}
	addrs := map[string]string{}
	var mu sync.Mutex
	q := mdnsQuery("_shelly._tcp.local", "_http._tcp.local")
	group := &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353}

	var conns []*net.UDPConn
	if c, err := net.ListenUDP("udp4", &net.UDPAddr{}); err == nil {
		conns = append(conns, c)
	}
	if c, err := net.ListenMulticastUDP("udp4", nil, group); err == nil {
		conns = append(conns, c)
	}
	var wg sync.WaitGroup
	deadline := time.Now().Add(wait)
	for _, c := range conns {
		c.SetReadDeadline(deadline)
		wg.Add(1)
		go func(c *net.UDPConn) {
			defer wg.Done()
			buf := make([]byte, 9000)
			for {
				n, _, err := c.ReadFromUDP(buf)
				if err != nil {
					return
				}
				mu.Lock()
				parseMDNS(append([]byte(nil), buf[:n]...), inst, addrs)
				mu.Unlock()
			}
		}(c)
	}
	if len(conns) > 0 {
		for i := 0; i < 3; i++ {
			conns[0].WriteToUDP(q, group)
			time.Sleep(700 * time.Millisecond)
		}
	}
	wg.Wait()
	for _, c := range conns {
		c.Close()
	}
	seen := map[string]bool{}
	var out []string
	for name, x := range inst {
		isShelly := strings.HasPrefix(name, "shelly") || x.txt["gen"] != "" || strings.Contains(name, "_shelly._tcp")
		if !isShelly || x.host == "" {
			continue
		}
		ip := addrs[strings.ToLower(x.host)]
		if ip == "" {
			continue
		}
		h := ip
		if x.port != 0 && x.port != 80 {
			h = fmt.Sprintf("%s:%d", ip, x.port)
		}
		if !seen[h] {
			seen[h] = true
			out = append(out, h)
		}
	}
	return out
}
