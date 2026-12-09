//go:build !hcu

package main

import (
	"fmt"
	"log"
	"strings"
	"sync"
)

// Namen aus der Shelly-App in die Zentrale uebernehmen und Geraete direkt freigeben
var nameMu sync.Mutex

func (b *Bridge) nameDevices() {
	nameMu.Lock()
	defer nameMu.Unlock()
	var sb strings.Builder
	// nur Standardnamen ("<Typ> <Adresse>") werden ersetzt, eigene Namen bleiben erhalten
	devs := b.cfg.List()
	for _, d := range devs {
		name := d.Name
		if name == "" {
			name = "Shelly " + d.Model + " " + strings.ToUpper(d.ID[max(0, len(d.ID)-4):])
		}
		roles := map[string]int{}
		for _, c := range d.Channels {
			roles[c.Role]++
		}
		suffix := map[string]string{"button": " Taster", "input": " Eingang", "lux": " Helligkeit", "power": " Verbrauch"}
		primary := false
		for r := range roles {
			if r == "switch" || r == "cover" || r == "light" || r == "climate" || r == "contact" || r == "motion" {
				primary = true
			}
		}
		if !primary {
			suffix = map[string]string{"power": " Verbrauch"}
		}
		var chs strings.Builder
		for _, c := range d.Channels {
			cn := c.Label
			if cn == "" {
				cn = name + suffix[c.Role]
				if roles[c.Role] > 1 {
					_, n := splitComp(strings.Split(c.Comp, ",")[0])
					if d.Source == "blu" {
						n = c.Index - 1
					}
					cn = fmt.Sprintf("%s %d", cn, n+1)
				}
			} else if c.Role == "power" {
				cn += suffix["power"]
			}
			chs.WriteString(fmt.Sprintf("      if (sA == sAddr # \":%d\") { if (oC.Name().Find(sAddr) >= 0) { oC.Name(%s); } }\n", c.Index, regaQuote(cn)))
		}
		sb.WriteString("sAddr = " + regaQuote(d.Address()) + "; sName = " + regaQuote(name) + "; oDev = null;\n")
		sb.WriteString(`foreach (sId, dom.GetObject(ID_DEVICES).EnumUsedIDs()) { o = dom.GetObject(sId); if (o) { if (o.Address() == sAddr) { oDev = o; } } }
if (oDev) {
  if (oDev.Name().Find(sAddr) >= 0) { oDev.Name(sName); }
  foreach (sC, oDev.Channels()) {
    oC = dom.GetObject(sC);
    if (oC) {
      sA = oC.Address();
      if (sA == sAddr # ":0") { if (oC.Name().Find(sAddr) >= 0) { oC.Name(sName # ":0"); } }
` + chs.String() + `      oC.ReadyConfig(true);
    }
  }
  oDev.ReadyConfig(true, false);
}
`)
		// Steuerelemente der WebUI auch fuer bereits angelegte Datenpunkte nachziehen
		for _, c := range d.Channels {
			_, ps := channelParams(d, c.Index)
			for _, p := range ps {
				if p.Ctl == "" {
					continue
				}
				dp := regaQuote(fmt.Sprintf("Shelly.%s:%d.%s", d.Address(), c.Index, p.ID))
				cv := regaQuote(p.Ctl)
				sb.WriteString("o = dom.GetObject(" + dp + "); if (o) { if (o.MetaData(\"CONTROL\") != " + cv + ") { o.RemoveMetaData(\"CONTROL\"); o.AddMetaData(\"CONTROL\", " + cv + "); } }\n")
			}
		}
	}
	if len(devs) == 0 {
		return
	}
	script := "string sAddr; string sName; string sId; string sC; string sA; object oDev; object oC; object o;\n" + sb.String()
	if _, err := regaScript(script); err != nil {
		log.Printf("Namen setzen fehlgeschlagen: %v", err)
	}
}
