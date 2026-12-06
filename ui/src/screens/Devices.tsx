import { useState } from 'react'
import { api, useApi, ago, channelText, deviceSummary, mainChannel, modelText, sourceText, ROLE_COLOR, ROLE_ICON, ROLE_NAME, type Channel, type Device } from '../api'
import { Screen, Section, List, Row, Switch, HSlider, Empty, Spinner } from '../ui/kit'
import { Icon } from '../ui/icons'
import { useSheet, useConfirm, SheetHeader } from '../ui/sheet'
import { toast, toastError } from '../ui/toast'

const GROUPS: { source: Device['source']; title: string }[] = [
  { source: 'local', title: 'Im Netzwerk' },
  { source: 'blu', title: 'Bluetooth (BLU)' },
  { source: 'cloud', title: 'Shelly Cloud' },
]

export function DevicesScreen() {
  const { state } = useApi()
  const { open } = useSheet()
  const [busy, setBusy] = useState(false)
  if (!state) return null
  const devs = state.devices
  const offline = devs.filter((d) => !d.online).length

  const reload = async () => {
    setBusy(true)
    try { await api.refresh() } catch (e) { toastError(e) } finally { setBusy(false) }
  }

  return (
    <Screen title="Shelly" right={
      <button className="circle-btn glass" onClick={reload} aria-label="Aktualisieren">{busy ? <Spinner /> : <Icon name="refresh" size={20} />}</button>
    }>
      {!state.ccu && (
        <Section>
          <List>
            <Row icon="warn" iconBg="var(--orange)" title="Zentrale noch nicht verbunden"
              subtitle="Nach der Installation die Zentrale einmal neu starten." />
          </List>
        </Section>
      )}
      {devs.length === 0 ? (
        <Empty icon="plug" title="Noch keine Shelly-Geräte" text="Durchsuche dein Netzwerk oder trage ein Gerät per IP-Adresse ein.">
          <button className="pill-btn tint" style={{ marginTop: 16 }} onClick={() => window.dispatchEvent(new CustomEvent('shellybridge:tab', { detail: 'add' }))}>
            Gerät hinzufügen
          </button>
        </Empty>
      ) : (
        <>
          <div className="t-sub c2" style={{ padding: '0 20px 6px' }}>
            {devs.length} {devs.length === 1 ? 'Gerät' : 'Geräte'}{offline > 0 && <span style={{ color: 'var(--red)' }}> · {offline} offline</span>}
          </div>
          {GROUPS.map((g) => {
            const list = devs.filter((d) => d.source === g.source)
            if (!list.length) return null
            return (
              <Section key={g.source} title={g.title}>
                <List>
                  {list.map((d) => {
                    const c = mainChannel(d)
                    return (
                      <Row key={d.id} icon={ROLE_ICON[c?.role] ?? 'cube'} iconBg={d.online ? ROLE_COLOR[c?.role] ?? 'var(--blue)' : 'var(--label3)'}
                        title={d.name || modelText(d)} subtitle={`${modelText(d)} · ${sourceText(d, devs)}`}
                        detail={<span style={{ color: d.online ? undefined : 'var(--red)' }}>{deviceSummary(d)}</span>} chevron
                        onClick={() => open((close) => <DeviceSheet id={d.id} close={close} />)} />
                    )
                  })}
                </List>
              </Section>
            )
          })}
          <div className="t-foot c2" style={{ padding: '4px 20px 24px' }}>
            Alle Geräte stehen in der Zentrale als normale Geräte bereit – für Programme, Räume, Gewerke und Favoriten.
          </div>
        </>
      )}
    </Screen>
  )
}

function ChannelRow({ d, c }: { d: Device; c: Channel }) {
  const addr = `${d.address}:${c.index}`
  const v = c.values
  const send = (key: string, value: unknown) => api.control(addr, key, value).catch(toastError)
  const title = c.label || ROLE_NAME[c.role] || c.role
  const icon = ROLE_ICON[c.role] ?? 'cube'
  const color = ROLE_COLOR[c.role] ?? 'var(--blue)'
  const disabled = !d.online

  if (c.role === 'switch') {
    return <Row icon={icon} iconBg={color} title={title} subtitle={`Kanal ${c.index}`}
      right={<Switch on={!!v.STATE} disabled={disabled} onChange={(on) => send('STATE', on)} label={title} />} />
  }
  if (c.role === 'light' || c.role === 'cover') {
    const level = Number(v.LEVEL ?? 0)
    return (
      <div className="row" style={{ display: 'block', paddingTop: 10, paddingBottom: 12 }}>
        <div style={{ display: 'flex', alignItems: 'center', gap: 12, marginBottom: 10 }}>
          <span className="row-icon" style={{ background: color }}><Icon name={icon} /></span>
          <span className="grow"><div className="title">{title}</div><div className="t-foot c2">{channelText(c)}</div></span>
          {c.role === 'light' && <Switch on={level > 0} disabled={disabled} onChange={(on) => send('LEVEL', on ? 1 : 0)} label={title} />}
        </div>
        <HSlider value={level} onCommit={(x) => send('LEVEL', Math.round(x * 100) / 100)} format={(x) => `${Math.round(x * 100)} %`} color={color} />
        {c.role === 'cover' && (
          <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr 1fr', gap: 8, marginTop: 10 }}>
            <button className="pill-btn" disabled={disabled} style={{ justifyContent: 'center', background: 'var(--fill3)' }} onClick={() => send('LEVEL', 1)}><Icon name="up" size={18} /> Auf</button>
            <button className="pill-btn" disabled={disabled} style={{ justifyContent: 'center', background: 'var(--fill3)' }} onClick={() => send('STOP', true)}><Icon name="stop" size={18} /> Stopp</button>
            <button className="pill-btn" disabled={disabled} style={{ justifyContent: 'center', background: 'var(--fill3)' }} onClick={() => send('LEVEL', 0)}><Icon name="down" size={18} /> Zu</button>
          </div>
        )}
      </div>
    )
  }
  if (c.role === 'button') {
    return <Row icon={icon} iconBg={color} title={title} subtitle="Löst „Tastendruck kurz“ in der Zentrale aus"
      right={<button className="pill-btn" style={{ background: 'var(--fill3)' }} onClick={async () => { await send('PRESS_SHORT', true); toast('Tastendruck gesendet') }}>Testen</button>} />
  }
  if (c.role === 'power') return <Row icon={icon} iconBg={color} title="Verbrauch" subtitle={c.label || undefined} detail={channelText(c) || '–'} />
  return <Row icon={icon} iconBg={color} title={title} detail={channelText(c) || '–'} />
}

function DeviceSheet({ id, close }: { id: string; close: () => void }) {
  const { state } = useApi()
  const confirm = useConfirm()
  const d = state?.devices.find((x) => x.id === id)
  const [host, setHost] = useState(d?.host ?? '')
  const [user, setUser] = useState('admin')
  const [pass, setPass] = useState('')
  const [saving, setSaving] = useState(false)
  if (!state || !d) return <div className="sheet-body"><SheetHeader title="Gerät entfernt" onClose={close} /></div>
  const all = state.devices
  const m = d.maintenance

  const save = async () => {
    setSaving(true)
    try {
      const body: Record<string, string> = { id: d.id, host }
      if (pass) { body.user = user; body.pass = pass }
      await api.act('/update', body)
      toast('Gespeichert')
      setPass('')
    } catch (e) { toastError(e) } finally { setSaving(false) }
  }
  const remove = async () => {
    const extra = d.source !== 'blu' && all.some((x) => x.gateway === d.id) ? ' Die darüber eingebundenen BLU-Geräte werden ebenfalls entfernt.' : ''
    if (!await confirm({ title: `„${d.name || d.model}“ entfernen?`, message: 'Das Gerät wird auch aus der Zentrale gelöscht; Programme, die es verwenden, müssen angepasst werden.' + extra, confirm: 'Entfernen', destructive: true })) return
    try { await api.act('/remove', { id: d.id }); toast('Entfernt'); close() } catch (e) { toastError(e) }
  }

  return (
    <div className="sheet-body">
      <SheetHeader title={d.name || modelText(d)} subtitle={`${modelText(d)} · ${sourceText(d, all)}`} onClose={close} />
      {!d.online && (
        <div className="list glass-thin" style={{ marginBottom: 16 }}>
          <Row icon="warn" iconBg="var(--red)" title="Nicht erreichbar" subtitle={d.error || `Zuletzt gesehen ${ago(d.lastSeen)}`} />
        </div>
      )}
      <div className="list glass-thin" style={{ marginBottom: 16 }}>
        {d.channels.map((c) => <ChannelRow key={c.index} d={d} c={c} />)}
      </div>

      <div className="section-head" style={{ padding: '4px 4px 6px' }}><h2 className="t-title3">In der Zentrale</h2></div>
      <div className="list glass-thin">
        <Row title="Adresse" detail={<span style={{ userSelect: 'all' }}>{d.address}</span>} />
        <Row title="Gerätetyp" detail={d.type} />
        <Row title="Kanäle" detail={d.channels.length} />
      </div>
      <div className="t-foot c2" style={{ padding: '6px 16px 16px' }}>
        Namen, Räume und Gewerke vergibst du in der Zentrale. In Programmen findest du das Gerät unter seinem Namen in der Zentrale.
      </div>

      <div className="section-head" style={{ padding: '4px 4px 6px' }}><h2 className="t-title3">Gerät</h2></div>
      <div className="list glass-thin" style={{ marginBottom: 16 }}>
        <Row title="Generation" detail={d.source === 'blu' ? 'Bluetooth' : `Gen${d.gen}`} />
        {d.fw && <Row title="Firmware" detail={d.fw} />}
        {d.source === 'cloud' && <Row title="Geräte-ID" detail={d.cloudId} />}
        {m.RSSI_DEVICE !== undefined && Number(m.RSSI_DEVICE) !== 0 && <Row title="Signalstärke" detail={`${m.RSSI_DEVICE} dBm`} />}
        {m.BATTERY_LEVEL !== undefined && <Row title="Batterie" detail={<span style={{ color: m.LOW_BAT ? 'var(--red)' : undefined }}>{String(m.BATTERY_LEVEL)} %</span>} />}
        <Row title="Zuletzt gemeldet" detail={ago(d.lastSeen)} />
      </div>

      {d.source === 'local' && (
        <>
          <div className="section-head" style={{ padding: '4px 4px 6px' }}><h2 className="t-title3">Verbindung</h2></div>
          <div className="list glass-thin">
            <label className="row"><span style={{ width: 112, flexShrink: 0 }}>IP-Adresse</span>
              <input className="field" value={host} onChange={(e) => setHost(e.target.value)} inputMode="url" autoCapitalize="none" autoCorrect="off" />
            </label>
            <label className="row"><span style={{ width: 112, flexShrink: 0 }}>Benutzer</span>
              <input className="field" value={user} onChange={(e) => setUser(e.target.value)} autoCapitalize="none" autoCorrect="off" />
            </label>
            <label className="row"><span style={{ width: 112, flexShrink: 0 }}>Passwort</span>
              <input className="field" type="password" value={pass} onChange={(e) => setPass(e.target.value)} placeholder={d.hasPass ? 'unverändert' : 'kein Passwort'} autoComplete="new-password" />
            </label>
          </div>
          <button className="pill-btn tint" disabled={saving} style={{ width: '100%', justifyContent: 'center', height: 48, borderRadius: 24, margin: '12px 0 16px' }} onClick={save}>
            {saving ? <Spinner style={{ borderColor: 'rgba(255,255,255,0.3)', borderTopColor: '#fff' }} /> : 'Speichern'}
          </button>
        </>
      )}

      <div className="list glass-thin" style={{ marginBottom: 8 }}>
        <Row title="Gerät entfernen" destructive action onClick={remove} />
      </div>
    </div>
  )
}
