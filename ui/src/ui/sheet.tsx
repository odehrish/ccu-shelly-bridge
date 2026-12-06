import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { AnimatePresence, animate, motion, useMotionValue, useTransform } from 'motion/react'
import { VelocityTracker, project, rubberband, springSheet, prefersReducedMotion } from './physics'
import { Icon } from './icons'

interface SheetSpec { id: number; render: (close: () => void) => ReactNode }
interface SheetApi { open: (render: (close: () => void) => ReactNode) => void }
const SheetCtx = createContext<SheetApi>({ open: () => {} })
export const useSheet = () => useContext(SheetCtx)

let sid = 0

export function SheetHost({ children }: { children: ReactNode }) {
  const [sheets, setSheets] = useState<SheetSpec[]>([])
  const open = useCallback((render: SheetSpec['render']) => setSheets((s) => [...s, { id: ++sid, render }]), [])
  const close = useCallback((id: number) => setSheets((s) => s.filter((x) => x.id !== id)), [])
  return (
    <SheetCtx.Provider value={{ open }}>
      {children}
      {createPortal(
        <AnimatePresence>
          {sheets.map((s, i) => (
            <Sheet key={s.id} onClose={() => close(s.id)} depth={sheets.length - 1 - i}>{(c) => s.render(c)}</Sheet>
          ))}
        </AnimatePresence>,
        document.body,
      )}
    </SheetCtx.Provider>
  )
}

function Sheet({ children, onClose, depth }: { children: (close: () => void) => ReactNode; onClose: () => void; depth: number }) {
  const y = useMotionValue(0)
  const ref = useRef<HTMLDivElement>(null)
  const tracker = useRef(new VelocityTracker())
  const drag = useRef<{ id: number; startY: number; base: number; active: boolean; fromBody: boolean } | null>(null)
  const scrimOpacity = useTransform(y, (v) => Math.max(0, 1 - v / ((ref.current?.offsetHeight ?? 600) * 0.9)))
  const closing = useRef(false)
  const desktop = typeof window !== 'undefined' && window.innerWidth >= 700

  const onCloseRef = useRef(onClose)
  onCloseRef.current = onClose
  const depthRef = useRef(depth)
  depthRef.current = depth

  const dismiss = useCallback((velocity = 0) => {
    if (closing.current) return
    closing.current = true
    const h = (ref.current?.offsetHeight ?? 600) + 40
    if (prefersReducedMotion()) return onCloseRef.current()
    animate(y, h, { ...springSheet, velocity, onComplete: () => onCloseRef.current() })
  }, [y])

  useEffect(() => {
    const h = (ref.current?.offsetHeight ?? 600) + 40
    if (prefersReducedMotion()) { y.set(0) } else { y.set(h); animate(y, 0, springSheet) }
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape' && depthRef.current === 0) dismiss() }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  const onPointerDown = (e: React.PointerEvent) => {
    const target = e.target as HTMLElement
    if (target.closest('[data-nodrag], input, textarea, select, .hslider, .vslider, .thermo')) return
    const body = target.closest('.sheet-body') as HTMLElement | null
    drag.current = { id: e.pointerId, startY: e.clientY, base: y.get(), active: false, fromBody: !!body }
    tracker.current.reset()
  }
  const onPointerMove = (e: React.PointerEvent) => {
    const d = drag.current
    if (!d || d.id !== e.pointerId) return
    const dy = e.clientY - d.startY
    if (!d.active) {
      if (Math.abs(dy) < 8) return

      const body = ref.current?.querySelector('.sheet-body') as HTMLElement | null
      if (d.fromBody && (dy < 0 || (body && body.scrollTop > 0))) { drag.current = null; return }
      d.active = true
      ;(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
    }
    tracker.current.add(e.clientY)
    const raw = d.base + dy
    y.set(raw < 0 ? -rubberband(-raw, 400) : raw)
  }
  const onPointerUp = () => {
    const d = drag.current
    drag.current = null
    if (!d?.active) return
    const v = tracker.current.velocity()
    const h = ref.current?.offsetHeight ?? 600
    if (y.get() + project(v, 0.99) > h * 0.4) dismiss(v)
    else animate(y, 0, { ...springSheet, velocity: v })
  }

  return (
    <>
      <motion.div className="sheet-scrim" style={{ opacity: scrimOpacity, zIndex: 50 + depth * -2 }} onClick={() => dismiss()}
        exit={{ opacity: 0 }} />
      <motion.div ref={ref} className="sheet" role="dialog" aria-modal="true"
        style={{ y, zIndex: 51, ...(desktop ? { translateY: '-50%', left: 16, right: 16 } : {}) }}
        onPointerDown={onPointerDown} onPointerMove={onPointerMove} onPointerUp={onPointerUp} onPointerCancel={onPointerUp}>
        {!desktop && <div className="sheet-grabber" />}
        {children(() => dismiss())}
      </motion.div>
    </>
  )
}

export function SheetHeader({ title, subtitle, onClose, right }: { title: ReactNode; subtitle?: ReactNode; onClose: () => void; right?: ReactNode }) {
  return (
    <div className="sheet-head">
      <div className="grow">
        <div className="t-title3" style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>{title}</div>
        {subtitle && <div className="t-sub c2" style={{ marginTop: 1 }}>{subtitle}</div>}
      </div>
      {right}
      <button className="circle-btn glass-thin" style={{ width: 36, height: 36 }} onClick={onClose} aria-label="Schließen" data-nodrag>
        <Icon name="x" size={18} />
      </button>
    </div>
  )
}

export function useConfirm() {
  const { open } = useSheet()
  return (opts: { title: string; message?: string; confirm: string; destructive?: boolean }) =>
    new Promise<boolean>((resolve) => {
      let done = false
      open((close) => {
        const finish = (v: boolean) => { if (!done) { done = true; resolve(v) } close() }
        return (
          <div className="sheet-body" style={{ paddingTop: 18 }} ref={(el) => {

            if (!el && !done) { done = true; resolve(false) }
          }}>
            <div className="t-headline" style={{ textAlign: 'center' }}>{opts.title}</div>
            {opts.message && <div className="t-sub c2" style={{ textAlign: 'center', marginTop: 6 }}>{opts.message}</div>}
            <div style={{ display: 'grid', gap: 10, marginTop: 20 }}>
              <button className="pill-btn" style={{ justifyContent: 'center', background: opts.destructive ? 'var(--red)' : 'var(--blue)', color: '#fff', height: 52, borderRadius: 26 }} onClick={() => finish(true)}>{opts.confirm}</button>
              <button className="pill-btn" style={{ justifyContent: 'center', background: 'var(--fill3)', height: 52, borderRadius: 26 }} onClick={() => finish(false)}>Abbrechen</button>
            </div>
          </div>
        )
      })
    })
}
