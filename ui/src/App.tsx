import { useEffect, useState } from 'react'
import { motion } from 'motion/react'
import { api, useApi } from './api'
import { NavStack } from './ui/nav'
import { SheetHost } from './ui/sheet'
import { ToastHost } from './ui/toast'
import { Icon } from './ui/icons'
import { Spinner } from './ui/kit'
import { springDefault, haptic } from './ui/physics'
import { LoginScreen } from './screens/Login'
import { DevicesScreen } from './screens/Devices'
import { AddScreen } from './screens/Add'
import { SettingsScreen } from './screens/Settings'

const TABS = [
  { id: 'devices', label: 'Geräte', icon: 'plug' },
  { id: 'add', label: 'Hinzufügen', icon: 'plus' },
  { id: 'settings', label: 'Einstellungen', icon: 'gear' },
] as const
type TabId = (typeof TABS)[number]['id']

export default function App() {
  const { auth, connected } = useApi()
  const [tab, setTab] = useState<TabId>(() => (sessionStorage.getItem('shellybridge.tab') as TabId) || 'devices')

  useEffect(() => { api.boot() }, [])
  useEffect(() => { sessionStorage.setItem('shellybridge.tab', tab) }, [tab])
  useEffect(() => {
    const h = (e: Event) => setTab((e as CustomEvent).detail as TabId)
    window.addEventListener('shellybridge:tab', h)
    return () => window.removeEventListener('shellybridge:tab', h)
  }, [])

  let body
  if (auth === 'unknown') {
    body = <div style={{ height: '100%', display: 'grid', placeItems: 'center' }}><Spinner style={{ width: 30, height: 30 }} /></div>
  } else if (auth === 'loggedOut') {
    body = <LoginScreen />
  } else {
    body = (
      <>
        {TABS.map((t) => (
          <div key={t.id} style={{ position: 'absolute', inset: 0, visibility: tab === t.id ? 'visible' : 'hidden' }} aria-hidden={tab !== t.id}>
            <NavStack active={tab === t.id} root={t.id === 'devices' ? <DevicesScreen /> : t.id === 'add' ? <AddScreen /> : <SettingsScreen />} />
          </div>
        ))}
        <TabBar tab={tab} onTab={(t) => {
          if (t === tab) window.dispatchEvent(new CustomEvent('glassdesign:tabreselect', { detail: 'root' }))
          setTab(t); haptic()
        }} />
        {!connected && (
          <div className="toast-wrap"><div className="toast glass"><span className="offline-dot" /> Die Bridge antwortet nicht – neuer Versuch läuft …</div></div>
        )}
      </>
    )
  }

  return (
    <SheetHost>
      <div className="wallpaper" />
      <div className="app">{body}</div>
      <ToastHost />
    </SheetHost>
  )
}

function TabBar({ tab, onTab }: { tab: TabId; onTab: (t: TabId) => void }) {
  const idx = TABS.findIndex((t) => t.id === tab)
  return (
    <nav className="tabbar-wrap">
      <div className="tabbar glass" role="tablist">
        <motion.div className="tab-lens" initial={false} animate={{ left: `calc(${(idx * 100) / TABS.length}% + 4px)`, width: `calc(${100 / TABS.length}% - 8px)` }} transition={springDefault} />
        {TABS.map((t) => (
          <button key={t.id} role="tab" aria-selected={tab === t.id} className={'tab' + (tab === t.id ? ' active' : '')} onClick={() => onTab(t.id)}>
            <Icon name={t.icon} />
            {t.label}
          </button>
        ))}
      </div>
    </nav>
  )
}
