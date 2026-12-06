import { useState } from 'react'
import { motion } from 'motion/react'
import { api } from '../api'
import { Spinner } from '../ui/kit'

export function BrandIcon({ size = 84 }: { size?: number }) {
  return <img src="icon.svg" alt="" width={size} height={size} style={{ borderRadius: size * 0.27, boxShadow: '0 10px 30px rgba(22,99,217,0.35)' }} />
}

export function LoginScreen() {
  const [user, setUser] = useState(() => localStorage.getItem('shellybridge.user') ?? 'Admin')
  const [pass, setPass] = useState('')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)

  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setErr(null)
    try {
      await api.login(user.trim(), pass)
      localStorage.setItem('shellybridge.user', user.trim())
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div style={{ height: '100%', overflowY: 'auto', display: 'grid', placeItems: 'center', padding: 'calc(var(--safe-top) + 20px) 20px calc(var(--safe-bottom) + 20px)' }}>
      <motion.form onSubmit={submit} initial={{ opacity: 0, y: 20, scale: 0.98 }} animate={{ opacity: 1, y: 0, scale: 1 }} transition={{ type: 'spring', bounce: 0, duration: 0.5 }}
        style={{ width: 'min(400px, 100%)' }}>
        <div style={{ textAlign: 'center', marginBottom: 26 }}>
          <div style={{ marginBottom: 16 }}><BrandIcon /></div>
          <h1 className="t-large" style={{ margin: 0 }}>CCU Shelly Bridge</h1>
          <div className="t-sub c2" style={{ marginTop: 4 }}>Mit dem Administrator-Konto der Zentrale anmelden</div>
        </div>
        <div className="list glass-thin">
          <label className="row"><span style={{ width: 112, flexShrink: 0 }}>Benutzer</span>
            <input className="field" value={user} onChange={(e) => setUser(e.target.value)} autoComplete="username" autoCapitalize="none" autoCorrect="off" />
          </label>
          <label className="row"><span style={{ width: 112, flexShrink: 0 }}>Passwort</span>
            <input className="field" type="password" value={pass} onChange={(e) => setPass(e.target.value)} autoComplete="current-password" placeholder="leer, falls keins gesetzt" />
          </label>
        </div>
        {err && <div className="t-sub" style={{ color: 'var(--red)', padding: '14px 16px 0', textAlign: 'center' }}>{err}</div>}
        <button className="pill-btn tint" type="submit" disabled={busy} style={{ width: '100%', justifyContent: 'center', height: 52, borderRadius: 26, marginTop: 22 }}>
          {busy ? <Spinner style={{ borderColor: 'rgba(255,255,255,0.3)', borderTopColor: '#fff' }} /> : 'Anmelden'}
        </button>
      </motion.form>
    </div>
  )
}
