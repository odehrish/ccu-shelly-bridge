import { useEffect, useState } from 'react'
import { api, useApi, ago } from '../api'
import { Screen, Section, List, Row, Switch, Stepper, Spinner } from '../ui/kit'
import { toast, toastError } from '../ui/toast'
import { BrandIcon } from './Login'

declare const __APP_VERSION__: string

export function SettingsScreen() {
  const { state } = useApi()
  const [server, setServer] = useState('')
  const [key, setKey] = useState('')
  const [saving, setSaving] = useState(false)
  const [poll, setPoll] = useState(5)
  useEffect(() => { if (state) { setServer(state.cloud.server); setPoll(state.pollSec) } }, [state?.cloud.server, state?.pollSec])
  if (!state) return null
  const cloud = state.cloud
  const reportUrl = `${location.protocol}//${location.host}${location.pathname.replace(/[^/]*$/, '')}api.cgi?path=/report`

  const saveCloud = async (e: React.FormEvent) => {
    e.preventDefault()
    setSaving(true)
    try {
      await api.act('/cloud', { server: server.trim(), key: key.trim(), keepKey: !key.trim() })
      setKey('')
      toast('Cloud-Zugang gespeichert')
    } catch (err) { toastError(err) } finally { setSaving(false) }
  }
  const setPollSec = (v: number) => {
    const n = Math.min(300, Math.max(2, v))
    setPoll(n)
    api.act('/settings', { pollSec: n }).catch(toastError)
  }

  return (
    <Screen title="Einstellungen">
      <Section title="Shelly Cloud" footer="Server und Schlüssel findest du in der Shelly-App unter Benutzereinstellungen → Autorisierungs-Cloud-Schlüssel. Der Schlüssel gilt für alle Geräte deines Kontos – behandle ihn wie ein Passwort.">
        <form onSubmit={saveCloud}>
          <div className="list glass-thin">
            <label className="row"><span style={{ width: 112, flexShrink: 0 }}>Server</span>
              <input className="field" value={server} onChange={(e) => setServer(e.target.value)} placeholder="shelly-xx-eu.shelly.cloud" autoCapitalize="none" autoCorrect="off" />
            </label>
            <label className="row"><span style={{ width: 112, flexShrink: 0 }}>Schlüssel</span>
              <input className="field" type="password" value={key} onChange={(e) => setKey(e.target.value)} placeholder={cloud.configured ? 'unverändert' : 'Autorisierungs-Schlüssel'} autoComplete="new-password" />
            </label>
            {cloud.configured && (
              <Row title="Status" detail={cloud.error ? <span style={{ color: 'var(--red)' }}>{cloud.error}</span> : cloud.lastOk ? `verbunden, ${ago(cloud.lastOk)}` : 'eingerichtet'} />
            )}
          </div>
          <button className="pill-btn tint" type="submit" disabled={saving || !server.trim() || (!cloud.configured && !key.trim())} style={{ width: '100%', justifyContent: 'center', height: 48, borderRadius: 24, marginTop: 12 }}>
            {saving ? <Spinner style={{ borderColor: 'rgba(255,255,255,0.3)', borderTopColor: '#fff' }} /> : 'Speichern'}
          </button>
        </form>
      </Section>

      <Section title="Abfrage" footer="Plus, Pro, Gen3 und Gen4 melden Änderungen sofort über eine dauerhafte Verbindung. Das Intervall gilt für Gen1-Geräte. Der Netzwerk-Scan prüft bei der Suche zusätzlich jede Adresse im Heimnetz und dauert etwas länger.">
        <List>
          <Row title="Abfrageintervall Gen1" detail={`${poll} s`} right={<Stepper onMinus={() => setPollSec(poll - 1)} onPlus={() => setPollSec(poll + 1)} />} />
          <Row title="Netzwerk-Scan bei der Suche" right={<Switch on={state.scan} onChange={(on) => api.act('/settings', { scan: on }).catch(toastError)} label="Netzwerk-Scan" />} />
        </List>
      </Section>

      <Section title="Gen1-Sensoren mit Batterie" footer="H&T, Door/Window und Flood schlafen die meiste Zeit. Damit Messwerte sofort ankommen, in der Weboberfläche des Sensors unter „Actions“ bzw. „Sensors report URL“ diese Adresse eintragen. Den Sensor vorher einmal hier hinzufügen (Taste am Sensor drücken, damit er wach ist).">
        <List>
          <Row title={<span style={{ fontFamily: 'ui-monospace, Menlo, monospace', fontSize: 13, wordBreak: 'break-all', userSelect: 'all' }}>{reportUrl}</span>}
            right={<button className="pill-btn" style={{ background: 'var(--fill3)' }} onClick={() => navigator.clipboard?.writeText(reportUrl).then(() => toast('Kopiert'), () => toast('Bitte manuell kopieren', 'info'))}>Kopieren</button>} />
        </List>
      </Section>

      <Section title="Zentrale">
        <List>
          <Row title="Logikschicht verbunden" detail={state.ccu ? 'Ja' : <span style={{ color: 'var(--orange)' }}>Nein – Zentrale neu starten</span>} />
          <Row title="Alle Geräte neu an die Zentrale melden" action onClick={() => api.act('/resync').then(() => toast('Geräte werden neu gemeldet'), toastError)} />
        </List>
      </Section>

      <Section style={{ paddingBottom: 30 }}>
        <div style={{ display: 'flex', alignItems: 'center', gap: 14, padding: '6px 16px 14px' }}>
          <BrandIcon size={52} />
          <div>
            <div className="t-headline">CCU Shelly Bridge</div>
            <div className="t-sub c2">Version {state.version} · Oberfläche {__APP_VERSION__}</div>
          </div>
        </div>
        <List>
          <Row title="Abmelden" destructive action onClick={() => api.logout()} />
        </List>
      </Section>
    </Screen>
  )
}
