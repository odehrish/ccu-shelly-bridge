import { useSyncExternalStore } from 'react'
import { AnimatePresence, motion } from 'motion/react'
import { Icon } from './icons'

interface Toast { id: number; text: string; kind: 'ok' | 'error' | 'info' }
let toasts: Toast[] = []
let n = 0
const ls = new Set<() => void>()
const emit = () => ls.forEach((l) => l())

export function toast(text: string, kind: Toast['kind'] = 'ok') {
  const t = { id: ++n, text, kind }
  toasts = [...toasts.slice(-2), t]
  emit()
  setTimeout(() => { toasts = toasts.filter((x) => x.id !== t.id); emit() }, kind === 'error' ? 5000 : 2600)
}

export function toastError(e: unknown) {
  toast(e instanceof Error ? e.message : String(e), 'error')
}

export function ToastHost() {
  const list = useSyncExternalStore((l) => { ls.add(l); return () => ls.delete(l) }, () => toasts)
  return (
    <div className="toast-wrap" aria-live="polite">
      <AnimatePresence>
        {list.slice(-1).map((t) => (
          <motion.div key={t.id} className="toast glass" initial={{ y: -40, opacity: 0, scale: 0.9 }} animate={{ y: 0, opacity: 1, scale: 1 }}
            exit={{ y: -30, opacity: 0, scale: 0.95 }} transition={{ type: 'spring', bounce: 0, duration: 0.35 }}>
            <span className="row-icon" style={{ width: 26, height: 26, borderRadius: 13, background: t.kind === 'error' ? 'var(--red)' : t.kind === 'info' ? 'var(--blue)' : 'var(--green)' }}>
              <Icon name={t.kind === 'error' ? 'warn' : t.kind === 'info' ? 'info' : 'check'} size={16} />
            </span>
            {t.text}
          </motion.div>
        ))}
      </AnimatePresence>
    </div>
  )
}
