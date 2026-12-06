import { useSyncExternalStore } from 'react'

export interface Channel { index: number; role: string; label: string; values: Record<string, unknown> }
export interface Device {
  id: string; address: string; name: string; model: string; type: string; gen: number
  source: 'local' | 'cloud' | 'blu'; host?: string; cloudId?: string; gateway?: string; hasPass: boolean
  online: boolean; lastSeen: number; error?: string; fw?: string; battery: boolean
  channels: Channel[]; maintenance: Record<string, unknown>
}
export interface Found { host: string; id: string; gen: number; model: string; name: string; fw: string; auth: boolean; added: boolean }
export interface State {
  version: string; devices: Device[]; pollSec: number; scan: boolean; ccu: boolean
  cloud: { server: string; configured: boolean; error: string; lastOk?: number }
  discovery: { running: boolean; results: Found[] }
}

type Auth = 'unknown' | 'loggedIn' | 'loggedOut'

const KEY = 'shellybridge.sid'
const store = (k: string) => { try { return localStorage.getItem(k) } catch { return null } }
const save = (k: string, v: string | null) => { try { if (v) localStorage.setItem(k, v); else localStorage.removeItem(k) } catch { /* privat */ } }

class Api {
  sid = ''
  auth: Auth = 'unknown'
  state: State | null = null
  connected = true
  private ls = new Set<() => void>()
  private timer = 0

  subscribe = (l: () => void) => { this.ls.add(l); return () => { this.ls.delete(l) } }
  private emit() { this.ls.forEach((l) => l()) }

  async boot() {
    const url = new URLSearchParams(location.search).get('sid')
    const candidates = [url, store(KEY), store('glassdesign.sid')].filter(Boolean).map((s) => s!.replace(/@/g, ''))
    for (const sid of candidates) {
      this.sid = sid
      try {
        await this.refresh()
        save(KEY, sid)
        this.setAuth('loggedIn')
        return
      } catch { /* naechste Sitzung probieren */ }
    }
    this.sid = ''
    this.setAuth('loggedOut')
  }

  private setAuth(a: Auth) {
    this.auth = a
    if (a === 'loggedIn') this.poll()
    else { clearTimeout(this.timer); this.state = null }
    this.emit()
  }

  private poll() {
    clearTimeout(this.timer)
    const wait = this.state?.discovery.running ? 1000 : document.hidden ? 15000 : 3000
    this.timer = window.setTimeout(async () => {
      try { await this.refresh() } catch { /* Fehler wird angezeigt */ }
      if (this.auth === 'loggedIn') this.poll()
    }, wait)
  }

  async login(user: string, pass: string) {
    const res = await fetch('/api/homematic.cgi', {
      method: 'POST', headers: { 'Content-Type': 'application/json' }, cache: 'no-store',
      body: JSON.stringify({ version: '1.1', method: 'Session.login', params: { username: user, password: pass } }),
    }).catch(() => { throw new Error('Keine Verbindung zur Zentrale.') })
    const json = await res.json().catch(() => ({ error: { message: 'Ungültige Antwort der Zentrale.' } }))
    if (json.error || !json.result) throw new Error(json.error?.code === 501 ? 'Benutzername oder Passwort falsch – oder zu viele offene Sitzungen.' : json.error?.message ?? 'Anmeldung fehlgeschlagen.')
    this.sid = String(json.result)
    await this.refresh()
    save(KEY, this.sid)
    this.setAuth('loggedIn')
  }

  async logout() {
    const sid = this.sid
    save(KEY, null)
    this.sid = ''
    this.setAuth('loggedOut')
    fetch('/api/homematic.cgi', { method: 'POST', body: JSON.stringify({ version: '1.1', method: 'Session.logout', params: { _session_id_: sid } }) }).catch(() => {})
  }

  async call<T = unknown>(path: string, body?: unknown): Promise<T> {
    let res: Response
    try {
      res = await fetch(`api.cgi?path=${encodeURIComponent(path)}&sid=${encodeURIComponent(this.sid)}`, {
        method: body === undefined ? 'GET' : 'POST', cache: 'no-store',
        headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
        body: body === undefined ? undefined : JSON.stringify(body),
      })
    } catch {
      this.setConnected(false)
      throw new Error('Keine Verbindung zur Zentrale.')
    }
    const json = await res.json().catch(() => ({ error: `Ungültige Antwort (HTTP ${res.status})` }))
    if (res.status === 401) {
      if (this.auth === 'loggedIn') { save(KEY, null); this.setAuth('loggedOut') }
      throw new Error(json.error ?? 'Nicht angemeldet')
    }
    this.setConnected(res.status !== 503)
    if (!res.ok || json.error) throw new Error(json.error ?? `HTTP ${res.status}`)
    return json as T
  }

  private setConnected(c: boolean) {
    if (c !== this.connected) { this.connected = c; this.emit() }
  }

  async refresh() {
    this.state = await this.call<State>('/state')
    this.emit()
    return this.state
  }

  /** Aktion ausfuehren und danach sofort neu laden */
  async act<T = unknown>(path: string, body?: unknown) {
    const r = await this.call<T>(path, body ?? {})
    this.refresh().catch(() => {})
    return r
  }

  control(address: string, key: string, value: unknown) {
    return this.act('/control', { address, key, value })
  }
}

export const api = new Api()
document.addEventListener('visibilitychange', () => { if (!document.hidden && api.auth === 'loggedIn') api.refresh().catch(() => {}) })

export function useApi() {
  const auth = useSyncExternalStore(api.subscribe, () => api.auth)
  const state = useSyncExternalStore(api.subscribe, () => api.state)
  const connected = useSyncExternalStore(api.subscribe, () => api.connected)
  return { auth, state, connected }
}

// ------------------------------------------------------------------ Darstellung

export const ROLE_ICON: Record<string, string> = {
  switch: 'plug', light: 'bulb', cover: 'blinds', climate: 'thermo', contact: 'window', motion: 'motion',
  button: 'button', input: 'button', power: 'bolt', lux: 'sun',
}
export const ROLE_COLOR: Record<string, string> = {
  switch: 'var(--orange)', light: 'var(--yellow, #f5b400)', cover: 'var(--indigo, #5856d6)', climate: 'var(--red)',
  contact: 'var(--teal, #30b0c7)', motion: 'var(--purple, #af52de)', button: 'var(--gray, #8e8e93)', input: 'var(--gray, #8e8e93)',
  power: 'var(--green)', lux: 'var(--yellow, #f5b400)',
}
export const ROLE_NAME: Record<string, string> = {
  switch: 'Schalter', light: 'Licht', cover: 'Rollladen', climate: 'Klima', contact: 'Fensterkontakt', motion: 'Bewegung',
  button: 'Taster', input: 'Eingang', power: 'Verbrauch', lux: 'Helligkeit',
}

export const mainChannel = (d: Device) => d.channels.find((c) => c.role !== 'power') ?? d.channels[0]

const num = (v: unknown) => (typeof v === 'number' ? v : Number(v))
const de = (v: number, digits = 1) => v.toLocaleString('de-DE', { maximumFractionDigits: digits, minimumFractionDigits: 0 })

export function channelText(c: Channel): string {
  const v = c.values
  switch (c.role) {
    case 'switch':
    case 'input':
      return v.STATE === undefined ? '' : v.STATE ? 'An' : 'Aus'
    case 'light':
      return v.LEVEL === undefined ? '' : num(v.LEVEL) > 0 ? `${Math.round(num(v.LEVEL) * 100)} %` : 'Aus'
    case 'cover': {
      if (v.LEVEL === undefined) return ''
      const p = Math.round(num(v.LEVEL) * 100)
      if (v.WORKING) return v.DIRECTION === 1 ? 'Fährt auf …' : v.DIRECTION === 2 ? 'Fährt zu …' : 'Fährt …'
      return p <= 0 ? 'Geschlossen' : p >= 100 ? 'Offen' : `${p} % offen`
    }
    case 'climate': {
      const parts = []
      if (v.ACTUAL_TEMPERATURE !== undefined) parts.push(`${de(num(v.ACTUAL_TEMPERATURE))} °C`)
      if (v.HUMIDITY !== undefined) parts.push(`${num(v.HUMIDITY)} %`)
      return parts.join(' · ')
    }
    case 'contact':
      return v.STATE === undefined ? '' : num(v.STATE) ? 'Offen' : 'Geschlossen'
    case 'motion':
      return v.MOTION === undefined ? '' : v.MOTION ? 'Bewegung' : 'Keine Bewegung'
    case 'lux':
      return v.CURRENT_ILLUMINATION === undefined ? '' : `${de(num(v.CURRENT_ILLUMINATION), 0)} lx`
    case 'power': {
      const parts = []
      if (v.POWER !== undefined) parts.push(`${de(num(v.POWER))} W`)
      if (v.ENERGY_COUNTER !== undefined && num(v.ENERGY_COUNTER) > 0) parts.push(`${de(num(v.ENERGY_COUNTER) / 1000, 2)} kWh`)
      return parts.join(' · ')
    }
  }
  return ''
}

export function deviceSummary(d: Device): string {
  if (!d.online) return 'Offline'
  const c = mainChannel(d)
  if (!c) return ''
  let t = channelText(c)
  const p = d.channels.find((x) => x.role === 'power' && x.values.POWER !== undefined)
  if (p && (c.role === 'switch' || c.role === 'light' || c.role === 'cover') && num(p.values.POWER) > 0) t += ` · ${de(num(p.values.POWER))} W`
  return t
}

export function sourceText(d: Device, all: Device[]): string {
  if (d.source === 'cloud') return 'Shelly Cloud'
  if (d.source === 'blu') {
    const gw = all.find((x) => x.id === d.gateway)
    return gw ? `über ${gw.name || gw.model}` : 'Bluetooth'
  }
  return d.host ?? ''
}

const GEN1: Record<string, string> = {
  'SHSW-1': 'Shelly 1', 'SHSW-PM': 'Shelly 1PM', 'SHSW-L': 'Shelly 1L', 'SHSW-21': 'Shelly 2', 'SHSW-25': 'Shelly 2.5', 'SHSW-44': 'Shelly 4Pro',
  'SHPLG-1': 'Plug', 'SHPLG2-1': 'Plug', 'SHPLG-S': 'Plug S', 'SHPLG-U1': 'Plug US', 'SHDM-1': 'Dimmer', 'SHDM-2': 'Dimmer 2',
  'SHIX3-1': 'i3', 'SHBTN-1': 'Button1', 'SHBTN-2': 'Button1', 'SHHT-1': 'H&T', 'SHDW-1': 'Door/Window', 'SHDW-2': 'Door/Window 2',
  'SHWT-1': 'Flood', 'SHEM': 'EM', 'SHEM-3': '3EM', 'SHRGBW2': 'RGBW2', 'SHBLB-1': 'Bulb', 'SHBDUO-1': 'Duo', 'SHVIN-1': 'Vintage',
  'SHMOS-01': 'Motion', 'SHMOS-02': 'Motion 2', 'SHGS-1': 'Gas', 'SHUNI-1': 'Uni', 'SHSM-01': 'Smoke', 'SHTRV-01': 'TRV', 'SHCB-1': 'Duo RGBW',
}

export function modelText(d: Device): string {
  if (d.source === 'blu') return { HT: 'BLU H&T', DW: 'BLU Door/Window', MOTION: 'BLU Motion', BUTTON: 'BLU Button', SENSOR: 'BLU Sensor' }[d.model] ?? `BLU ${d.model}`
  return prettyModel(d.model, d.gen)
}

export function prettyModel(m: string, gen: number): string {
  if (gen === 1) return GEN1[m] ? `${GEN1[m]} (Gen1)` : `${m} (Gen1)`
  if (/^[A-Z0-9]{3,5}-[A-Z0-9]{5,}$/.test(m)) return m
  return m.replace(/^(Plus|Pro|Mini|Wall|Outdoor)(?=[A-Z0-9])/, '$1 ').replace(/G([34])$/, ' Gen$1').replace(/Plug(S|UK|IT|US)$/, 'Plug $1')
    .replace(/\bHT\b/, 'H&T').replace(/\bI4\b/, 'i4')
}

export function ago(ts: number): string {
  if (!ts) return '–'
  const s = Math.max(0, Date.now() / 1000 - ts)
  if (s < 60) return 'gerade eben'
  if (s < 3600) return `vor ${Math.round(s / 60)} min`
  if (s < 86400) return `vor ${Math.round(s / 3600)} h`
  return new Date(ts * 1000).toLocaleString('de-DE')
}
