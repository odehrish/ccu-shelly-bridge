import { useState } from 'react'
import { api, useApi, prettyModel, type Found } from '../api'
import { Screen, Section, List, Row, Spinner } from '../ui/kit'
import { Icon } from '../ui/icons'
import { useSheet, SheetHeader } from '../ui/sheet'
import { toast, toastError } from '../ui/toast'

const goSettings = () => window.dispatchEvent(new CustomEvent('shellybridge:tab', { detail: 'settings' }))

export function AddScreen() {
  const { state } = useApi()
  const { open } = useSheet()
  const [host, setHost] = useState('')
  const [user, setUser] = useState('admin')
  const [pass, setPass] = useState('')
  const [busy, setBusy] = useState<string | null>(null)
  const [cloudId, setCloudId] = useState('')
  if (!state) return null
  const disc = state.discovery
  const found = disc.results

  const addLocal = async (h: string, u = '', p = '') => {
    setBusy(h)
    try {
      await api.act('/add', { host: h, user: u, pass: p })
      toast('Gerät hinzugefügt – es erscheint gleich in der Zentrale')
      return true
    } catch (e) {
      toastError(e)
      return false
    } finally {
      setBusy(null)
    }
  }

  const addFound = (f: Found) => {
    if (!f.auth) { addLocal(f.host); return }
    open((close) => <PasswordSheet f={f} close={close} onAdd={async (u, p) => { if (await addLocal(f.host, u, p)) close() }} />)
  }

  const addManual = async (e: React.FormEvent) => {
    e.preventDefault()
    if (await addLocal(host.trim(), user.trim(), pass)) { setHost(''); setPass('') }
  }

  const addCloud = async (e: React.FormEvent) => {
    e.preventDefault()
    setBusy('cloud')
    try {
      await api.act('/add-cloud', { id: cloudId.trim() })
      toast('Cloud-Gerät hinzugefügt')
      setCloudId('')
    } catch (err) { toastError(err) } finally { setBusy(null) }
  }

  return (
    <Screen title="Hinzufügen">
      <Section title="Im Netzwerk suchen" footer={
        state.scan
          ? 'Gesucht wird per mDNS und zusätzlich im ganzen Heimnetz (Netzwerk-Scan).'
          : 'Gesucht wird per mDNS. Fehlt ein Gerät, schalte in den Einstellungen den Netzwerk-Scan ein oder trage die IP-Adresse unten ein.'
      }>
        <List>
          <Row icon="search" iconBg="var(--blue)" title={disc.running ? 'Suche läuft …' : 'Netzwerk durchsuchen'} action
            right={disc.running ? <Spinner /> : undefined}
            onClick={disc.running ? undefined : () => api.act('/discover').catch(toastError)} />
          {found.map((f) => (
            <Row key={f.id} icon="plug" iconBg={f.added ? 'var(--label3)' : 'var(--teal)'} title={f.name || prettyModel(f.model, f.gen)}
              subtitle={`${prettyModel(f.model, f.gen)} · ${f.host}${f.auth ? ' · mit Passwort' : ''}`}
              right={f.added
                ? <span className="t-sub c2" style={{ display: 'flex', alignItems: 'center', gap: 4 }}><Icon name="check" size={16} /> Eingebunden</span>
                : <button className="pill-btn tint" disabled={busy === f.host} onClick={() => addFound(f)}>{busy === f.host ? <Spinner style={{ borderColor: 'rgba(255,255,255,0.3)', borderTopColor: '#fff' }} /> : 'Hinzufügen'}</button>} />
          ))}
          {!disc.running && found.length === 0 && (
            <Row title={<span className="c2">Noch keine Ergebnisse</span>} />
          )}
        </List>
      </Section>

      <Section title="Per IP-Adresse" footer="Für Plus, Pro, Gen3, Gen4 und Gen1. Die Generation wird automatisch erkannt. Benutzer und Passwort nur angeben, wenn am Shelly ein Passwort gesetzt ist.">
        <form onSubmit={addManual}>
          <div className="list glass-thin">
            <label className="row"><span style={{ width: 112, flexShrink: 0 }}>IP-Adresse</span>
              <input className="field" value={host} onChange={(e) => setHost(e.target.value)} placeholder="z. B. 192.168.1.50" inputMode="url" autoCapitalize="none" autoCorrect="off" required />
            </label>
            <label className="row"><span style={{ width: 112, flexShrink: 0 }}>Benutzer</span>
              <input className="field" value={user} onChange={(e) => setUser(e.target.value)} autoCapitalize="none" autoCorrect="off" />
            </label>
            <label className="row"><span style={{ width: 112, flexShrink: 0 }}>Passwort</span>
              <input className="field" type="password" value={pass} onChange={(e) => setPass(e.target.value)} placeholder="optional" autoComplete="new-password" />
            </label>
          </div>
          <button className="pill-btn tint" type="submit" disabled={!host.trim() || busy === host.trim()} style={{ width: '100%', justifyContent: 'center', height: 48, borderRadius: 24, marginTop: 12 }}>
            {busy === host.trim() && host ? <Spinner style={{ borderColor: 'rgba(255,255,255,0.3)', borderTopColor: '#fff' }} /> : 'Hinzufügen'}
          </button>
        </form>
      </Section>

      <Section title="Shelly Cloud" footer="Für Geräte an anderen Standorten, die nicht im selben Netz wie die Zentrale sind. Die Geräte-ID steht in der Shelly-App unter Gerät → Einstellungen → Geräteinformationen. Cloud-Geräte werden etwa alle 20 Sekunden abgefragt.">
        {state.cloud.configured ? (
          <form onSubmit={addCloud}>
            <div className="list glass-thin">
              <label className="row"><span style={{ width: 112, flexShrink: 0 }}>Geräte-ID</span>
                <input className="field" value={cloudId} onChange={(e) => setCloudId(e.target.value)} placeholder="z. B. a8032ab12345" autoCapitalize="none" autoCorrect="off" required />
              </label>
            </div>
            <button className="pill-btn tint" type="submit" disabled={!cloudId.trim() || busy === 'cloud'} style={{ width: '100%', justifyContent: 'center', height: 48, borderRadius: 24, marginTop: 12 }}>
              {busy === 'cloud' ? <Spinner style={{ borderColor: 'rgba(255,255,255,0.3)', borderTopColor: '#fff' }} /> : 'Aus der Cloud hinzufügen'}
            </button>
          </form>
        ) : (
          <List>
            <Row icon="antenna" iconBg="var(--indigo)" title="Cloud-Zugang einrichten" subtitle="Server und Schlüssel aus der Shelly-App eintragen" chevron onClick={goSettings} />
          </List>
        )}
      </Section>

      <Section title="Bluetooth (BLU)" style={{ paddingBottom: 24 }}>
        <div className="t-foot c2" style={{ padding: '0 16px' }}>
          BLU H&T, Door/Window, Motion und Button erscheinen automatisch, sobald sie in einem Shelly Plus, Pro oder Gen3/Gen4 als Bluetooth-Gerät eingebunden sind
          (Shelly-App → Gerät → Bluetooth-Geräte bzw. „BTHome-Geräte“). Das Gateway-Gerät muss hier eingebunden sein.
        </div>
      </Section>
    </Screen>
  )
}

function PasswordSheet({ f, close, onAdd }: { f: Found; close: () => void; onAdd: (user: string, pass: string) => Promise<void> }) {
  const [user, setUser] = useState('admin')
  const [pass, setPass] = useState('')
  const [busy, setBusy] = useState(false)
  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    setBusy(true)
    try { await onAdd(user.trim(), pass) } finally { setBusy(false) }
  }
  return (
    <form className="sheet-body" onSubmit={submit}>
      <SheetHeader title={f.name || prettyModel(f.model, f.gen)} subtitle={`${f.host} ist passwortgeschützt`} onClose={close} />
      <div className="list glass-thin">
        <label className="row"><span style={{ width: 112, flexShrink: 0 }}>Benutzer</span>
          <input className="field" value={user} onChange={(e) => setUser(e.target.value)} autoCapitalize="none" autoCorrect="off" />
        </label>
        <label className="row"><span style={{ width: 112, flexShrink: 0 }}>Passwort</span>
          <input className="field" type="password" value={pass} onChange={(e) => setPass(e.target.value)} autoComplete="new-password" autoFocus required />
        </label>
      </div>
      <button className="pill-btn tint" type="submit" disabled={busy || !pass} style={{ width: '100%', justifyContent: 'center', height: 48, borderRadius: 24, marginTop: 14 }}>
        {busy ? <Spinner style={{ borderColor: 'rgba(255,255,255,0.3)', borderTopColor: '#fff' }} /> : 'Hinzufügen'}
      </button>
    </form>
  )
}
