# CCU Shelly Bridge

**Shelly-Geräte als echte Geräte in deiner HomeMatic-Zentrale.** Die Bridge findet deine Shellys im Heimnetz, bindet sie per IP-Adresse oder über die Shelly Cloud ein und meldet sie der Zentrale wie Homematic-Geräte. Damit stehen sie überall zur Verfügung: in Programmen, Räumen, Gewerken, Favoriten, Skripten und in jeder Oberfläche, die mit der Zentrale spricht. Läuft als Add-on direkt auf der CCU3 und auf OpenCCU.

> **Zwei Pakete – je nach Zentrale:**
> `ccu-shelly-bridge-<version>.tar.gz` ist für die **CCU3 / OpenCCU** (Einstellungen → Systemsteuerung → Zusatzsoftware).
> `hcu-shelly-plugin-<version>.tar.gz` ist für die **Homematic IP Home Control Unit (HCU)** und derzeit eine **Beta** – siehe [Homematic IP HCU](#homematic-ip-home-control-unit-hcu).
> Die Pakete lassen sich nicht gegeneinander tauschen: Die HCU meldet beim CCU-Paket „Plugin nicht valide“.

<p>
  <img src="docs/geraete.png" width="190" alt="Geräteliste">
  <img src="docs/geraet.png" width="190" alt="Gerät mit Kanälen">
  <img src="docs/suche.png" width="190" alt="Suche im Netzwerk">
  <img src="docs/geraete-dark.png" width="190" alt="Dunkelmodus">
</p>

## Funktionen

- **Automatische Suche** im eigenen Netz per mDNS, auf Wunsch zusätzlich als Netzwerk-Scan
- **Manuell per IP-Adresse** hinzufügen – Generation und Kanäle werden automatisch erkannt, auch mit Passwortschutz
- **Shelly Cloud** für Geräte an anderen Standorten (Ferienwohnung, Ferienhaus, Büro)
- **Echte CCU-Geräte** mit eigener Schnittstelle „Shelly“: schalten, dimmen, Rollläden fahren, Taster auslösen – in Programmen genauso wie in der WebUI
- **Sofortige Rückmeldung**: Plus, Pro, Gen3 und Gen4 melden Änderungen über eine dauerhafte Verbindung, Tastendrücke lösen Programme direkt aus
- **Erreichbarkeit und Batterie** als Servicemeldungen der Zentrale
- **Namen** aus der Shelly-App werden übernommen, die Geräte sind sofort einsatzbereit (kein Posteingang)
- Eigene Oberfläche im Glas-Design für Smartphone, Tablet und PC – Hell- und Dunkelmodus

## Unterstützte Geräte

| Generation | Beispiele | Verbindung |
|---|---|---|
| Plus, Pro, Gen3, Gen4 | Plus 1/1PM/2PM, Pro 1–4PM, Mini Gen3, Plus Plug S, Dimmer, RGBW, i4, EM | lokal (WebSocket, sofort) oder Cloud |
| Gen1 | Shelly 1/1PM/2.5, Plug S, Dimmer 2, i3, EM/3EM, RGBW2, H&T, Door/Window | lokal (Abfrage) oder Cloud |
| BLU (Bluetooth) | BLU H&T, Door/Window, Motion, Button | über ein Plus/Pro/Gen3/Gen4-Gerät als Gateway |

So erscheinen die Kanäle in der Zentrale:

| Shelly | Kanal in der Zentrale | Datenpunkte |
|---|---|---|
| Schalter / Relais | `SWITCH` | `STATE`, `ON_TIME` |
| Licht / Dimmer / RGB(W) | `DIMMER` | `LEVEL`, `ON_TIME` |
| Rollladen (Cover) | `BLIND` | `LEVEL`, `STOP`, `WORKING`, `DIRECTION` |
| Leistungsmessung | `POWERMETER` | `POWER`, `ENERGY_COUNTER`, `VOLTAGE`, `CURRENT` |
| Taster-Eingang | `KEY_TRANSCEIVER` | `PRESS_SHORT`, `PRESS_LONG` |
| Schalter-Eingang | `SWITCH_TRANSMITTER` | `STATE` |
| Temperatur / Feuchte | `CLIMATE_TRANSCEIVER` | `ACTUAL_TEMPERATURE`, `HUMIDITY` |
| Tür-/Fensterkontakt | `SHUTTER_CONTACT` | `STATE` |
| Bewegung | `MOTION_DETECTOR_TRANSCEIVER` | `MOTION`, `ILLUMINATION` |
| Helligkeit | `BRIGHTNESS_TRANSMITTER` | `CURRENT_ILLUMINATION` |
| Wartung (Kanal 0) | `MAINTENANCE` | `UNREACH`, `RSSI_DEVICE`, `LOW_BAT`, `BATTERY_LEVEL` |

Die Adressen beginnen mit `SHY` (WLAN/Cloud) bzw. `SHB` (BLU), gefolgt von der MAC-Adresse – zum Beispiel `Shelly.SHYA8032AB12345:1.STATE` in Skripten.

## Installation (CCU3 / OpenCCU)

1. Die Datei `ccu-shelly-bridge-<version>.tar.gz` unter [Releases](../../releases/latest) herunterladen (nicht entpacken).
2. In der WebUI der Zentrale: **Einstellungen → Systemsteuerung → Zusatzsoftware**, Datei auswählen und **Installieren**. Beim ersten Mal startet die Zentrale danach neu, damit sie die neue Schnittstelle lädt.
3. Aufrufen: `http://<IP-der-Zentrale>/addons/shellybridge/` oder über **Zusatzsoftware → CCU Shelly Bridge → Einstellen**.
4. Mit einem Administrator der Zentrale anmelden, unter **Hinzufügen** das Netzwerk durchsuchen oder eine IP-Adresse eintragen.

Die neuen Geräte erscheinen nach wenigen Sekunden in der Zentrale unter **Einstellungen → Geräte** und können sofort Räumen und Gewerken zugeordnet und in Programmen verwendet werden.

**Aktualisieren:** neue Version einfach über die alte installieren – Geräte und Einstellungen bleiben erhalten, ein Neustart ist dann nicht nötig.
**Entfernen:** Zusatzsoftware → CCU Shelly Bridge → Deinstallieren. Die Geräte in der Zentrale danach bei Bedarf unter Einstellungen → Geräte löschen.

### Shelly Cloud

In der Shelly-App unter **Benutzereinstellungen → Autorisierungs-Cloud-Schlüssel** stehen Server und Schlüssel. Beides in der Bridge unter **Einstellungen** eintragen, danach Geräte unter **Hinzufügen → Shelly Cloud** mit ihrer Geräte-ID (Shelly-App → Gerät → Einstellungen → Geräteinformationen) einbinden. Cloud-Geräte werden etwa alle 20 Sekunden abgefragt, denn Shelly erlaubt eine Anfrage pro Sekunde.

### Bluetooth-Geräte (BLU)

BLU-Sensoren zuerst in der Shelly-App einem Plus-, Pro- oder Gen3/Gen4-Gerät als Bluetooth-Gerät zuweisen. Ist dieses Gateway in der Bridge eingebunden, erscheinen die BLU-Geräte automatisch – Temperatur, Feuchte, Fenster, Bewegung, Helligkeit, Batterie und Tastendrücke.

### Gen1-Sensoren mit Batterie

H&T, Door/Window und Flood schlafen die meiste Zeit. Den Sensor einmal hinzufügen, während er wach ist (Taste drücken), und in seiner Weboberfläche unter *Actions* bzw. *Sensors report URL* die Adresse eintragen, die die Bridge unter **Einstellungen** anzeigt. Dann kommen neue Messwerte sofort an.

## Homematic IP Home Control Unit (HCU)

Für die HCU gibt es die Bridge als eigenes Plugin. Es nutzt die offizielle Connect API von eQ-3, läuft direkt auf der HCU und meldet jeden Shelly-Kanal als eigenes Gerät. Die Geräte erscheinen im Posteingang der Homematic IP App und lassen sich dort Räumen zuordnen und in Automationen verwenden.

### Installation

1. In HCUweb (`https://hcu1-XXXX.local`, XXXX = letzte vier Stellen der SGTIN auf der Unterseite) den **Entwicklermodus** aktivieren. Eigene Plugins lassen sich nur in diesem Modus installieren; eQ-3 bietet für HCUs im Entwicklermodus keinen technischen Support.
2. Die Datei `hcu-shelly-plugin-<version>.tar.gz` aus der aktuellen Beta herunterladen ([Version 1.1.2](../../releases/tag/v1.1.2)) – **nicht entpacken**. Safari auf dem Mac entpackt `.tar.gz` gern automatisch zu `.tar`; dann mit Chrome oder Firefox laden.
3. In HCUweb auf der **Plugin-Seite** die Datei hochladen. Die Installation startet automatisch.
4. Das Plugin sucht die Shellys im Heimnetz selbst. Nach einigen Minuten erscheinen sie im **Posteingang der Homematic IP App**.

**Aktualisieren:** neue Version genauso hochladen; Einstellungen und Geräte bleiben erhalten.

### Einstellungen (HCUweb → Plugin → Konfiguration)

| Einstellung | Bedeutung |
|---|---|
| Automatisch im Netzwerk suchen | Suche im Netz der HCU, alle 15 Minuten und nach jeder Änderung |
| Weitere Shelly-Adressen | feste IP-Adressen, z. B. für Shellys in einem anderen Teilnetz |
| Passwort geschützter Shellys | für Shellys mit Passwortschutz (Benutzer `admin`) |
| Abfrageintervall Gen1-Geräte | Gen2 und neuer melden Änderungen sofort, Gen1 wird abgefragt |
| Shelly Cloud | Server, Autorisierungsschlüssel und Geräte-IDs – nur nötig für Shellys außerhalb des Heimnetzes |
| Taster: … | je Taster und Druckart (kurz, doppelt, lang) eine Aktion im Homematic-IP-System: Gerät oder Gruppe umschalten/ein/aus, Rollladen fahren, Alarmanlage, Abwesenheit |

Gen1-Sensoren mit Batterie (H&T, Door/Window) melden neue Werte sofort, wenn in ihrer Weboberfläche unter *Actions* die Aktions-URL eingetragen ist, die das Plugin unter **Status** anzeigt (Port 8588 der HCU).

### So erscheinen die Shellys in der HCU

| Shelly-Kanal | Gerät in der HCU |
|---|---|
| Relais / Schalter (Plus 1, Pro 4PM, Plug …) | Schalter, auch mit Ausschaltverzögerung |
| Leistungsmessung (PM, EM, 3EM, Plug) | Energiezähler mit Leistung und Zählerstand |
| Rollladen (Plus 2PM, 2.5 im Rollladenmodus) | Rollladen mit Behanghöhe und Fahrtrichtung |
| Dimmer, RGBW, Duo, Bulb | Licht mit Helligkeit |
| Temperatur und Luftfeuchte (H&T, Plus AddOn, BLU H&T) | Klimasensor |
| Helligkeit (Door/Window, BLU) | Klimasensor mit Helligkeit |
| Tür-/Fensterkontakt (Door/Window, BLU Door/Window) | Kontakt |
| Eingang im Schaltermodus | Kontakt |
| Eingang im Tastermodus (z. B. Shelly 1 Gen4), Gen1-Taster, BLU Button | je Druckart ein Kontakt „… kurz“, „… doppelt“, „… lang“, der bei jedem Druck kurz auslöst – für Automationen in der App |
| BLU Motion | Bewegungsmelder |

Wartungsdaten (nicht erreichbar, Batterie schwach) werden bei allen Geräten mitgeliefert.

### Shelly als Taster (z. B. Shelly 1 Gen4)

1. Am Shelly den Eingang auf **Taster** (Button) stellen; soll das Relais nicht selbst schalten, den Ausgang auf **Entkoppelt** (Detached). Das Plugin übernimmt die Änderung sofort.
2. Direkt schalten: In HCUweb unter **Taster: …** je Druckart auswählen, was passieren soll – z. B. „Umschalten: Deckenlicht · Wohnzimmer“. Die Liste enthält die schaltbaren Geräte, Rollläden und Schaltgruppen der HCU sowie Alarmanlage und Abwesenheit.
3. Für eigene Automationen: die Geräte „… kurz“, „… doppelt“, „… lang“ aus dem Posteingang übernehmen und in der Homematic IP App als Auslöser verwenden.

**Noch nicht möglich:** Farbe und Farbtemperatur.

## Voraussetzungen

- HomeMatic CCU3 oder OpenCCU (Raspberry Pi, x86/VM) mit Firmware 3.x – oder eine Homematic IP Home Control Unit mit Firmware 1.4.7 oder neuer
- Shellys im selben Netz wie die Zentrale – oder über die Shelly Cloud
- Für die Oberfläche ein aktueller Browser (Safari, Chrome, Firefox, Edge)

## Technik

Die Bridge ist ein kleines Programm in Go ohne Abhängigkeiten. Sie meldet sich bei der Logikschicht der Zentrale als eigene Schnittstelle (`Shelly`, XML-RPC auf `127.0.0.1:2052`) an – so wie die Funk-Schnittstellen von Homematic und Homematic IP. Mit den Shellys spricht sie direkt: Gen2+ über JSON-RPC und WebSocket, Gen1 über HTTP, die Cloud über die Shelly Cloud Control API. Die Oberfläche (React, TypeScript, Vite) nutzt die Anmeldung der Zentrale; nur Administratoren können Geräte verwalten. Alle Dienste lauschen ausschließlich lokal auf der Zentrale.

Das HCU-Plugin nutzt denselben Shelly-Teil und spricht statt mit der Logikschicht über die Connect API (WebSocket) mit der HCU. Es läuft als Container auf dem Basis-Image von eQ-3 (Alpine Linux, ARM64) auf der HCU.

```
addon/        update_script, rc.d-Skript und CGI für die Zentrale
bridge/       Dienst (Go); hcu*.go nur im HCU-Plugin (Build-Tag hcu)
hcu/          Dockerfile, Metadaten und Symbol des HCU-Plugins
ui/           Oberfläche (React)
tools/        Shelly- und HCU-Simulator für Tests ohne echte Geräte
```

## Selbst bauen

Benötigt Go 1.22 und Node.js 20 oder neuer.

```sh
cd ui && npm ci && cd ..
sh build-addon.sh         # erzeugt ccu-shelly-bridge-<version>.tar.gz
```

Das Paket enthält das Programm für ARM (CCU3, Raspberry Pi 32 Bit), ARM64 (Raspberry Pi 64 Bit) und x86-64; bei der Installation wird das passende ausgewählt.

Das HCU-Plugin baut `sh build-hcu.sh` (benötigt zusätzlich Docker) zu `hcu-shelly-plugin-<version>.tar.gz`.

Zum Testen ohne echte Geräte simuliert `tools/shellysim` mehrere Shellys (Gen2 mit WebSocket und BLU, Gen1, Cloud-API und mDNS):

```sh
cd tools/shellysim && go run .
```

`tools/hcusim` spielt die Connect-API-Seite der HCU und prüft das Plugin Schritt für Schritt (Suche, Übernahme, Status, Steuern, Einstellungen).

## Lizenz

[MIT](LICENSE)

Shelly ist eine Marke der Shelly Group. HomeMatic und Homematic IP sind Marken der eQ-3 AG. Dieses Projekt ist unabhängig und steht in keiner Verbindung zu diesen Unternehmen.

---

**English:** CCU Shelly Bridge integrates Shelly devices (Plus, Pro, Gen3, Gen4, Gen1, BLU and Shelly Cloud) into HomeMatic CCU3 and OpenCCU as native CCU devices, usable in programs, rooms and every CCU interface. It discovers devices via mDNS, adds them by IP address or via the Shelly Cloud Control API, and ships with its own mobile web interface. Download the `.tar.gz` from Releases, install it under *Settings → Control panel → Additional software*, then open `http://<ccu>/addons/shellybridge/`. For the Homematic IP Home Control Unit (HCU) use `hcu-shelly-plugin-<version>.tar.gz` instead (currently beta): enable developer mode in HCUweb and upload the file on the plugin page; Shellys are found automatically and appear in the inbox of the Homematic IP app.
