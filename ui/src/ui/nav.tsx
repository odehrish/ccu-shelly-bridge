import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { animate, motion, useMotionValue, useTransform, type MotionValue } from 'motion/react'
import { VelocityTracker, project, prefersReducedMotion, springDefault, springMomentum } from './physics'

interface Entry { key: string; node: ReactNode }
interface NavApi {
  push: (node: ReactNode, key?: string) => void
  pop: () => void
  popToRoot: () => void
  depth: number
}

const NavCtx = createContext<NavApi>({ push: () => {}, pop: () => {}, popToRoot: () => {}, depth: 0 })
const LevelCtx = createContext(0)
export const useNav = () => useContext(NavCtx)
export const useLevel = () => useContext(LevelCtx)

let seq = 0

export function NavStack({ root, active }: { root: ReactNode; active: boolean }) {
  const [stack, setStackState] = useState<Entry[]>([])
  const stackRef = useRef<Entry[]>([])
  const setStack = useCallback((s: Entry[]) => { stackRef.current = s; setStackState(s) }, [])
  const [leaving, setLeaving] = useState<Entry | null>(null)
  const width = () => window.innerWidth
  const x = useMotionValue(0)
  const busy = useRef(false)

  const push = useCallback((node: ReactNode, key?: string) => {
    if (busy.current) return
    x.set(prefersReducedMotion() ? 0 : width())
    setStack([...stackRef.current, { key: key ?? `s${++seq}`, node }])
    requestAnimationFrame(() => {
      if (prefersReducedMotion()) return
      animate(x, 0, springDefault)
    })
  }, [x, setStack])

  const finishPop = useCallback(() => {
    setLeaving(null)
    x.set(0)
    busy.current = false
  }, [x])

  const pop = useCallback((velocity = 0) => {
    const s = stackRef.current
    if (!s.length || busy.current) return
    busy.current = true
    setLeaving(s[s.length - 1])
    setStack(s.slice(0, -1))
    if (prefersReducedMotion()) requestAnimationFrame(finishPop)
    else animate(x, width(), { ...(velocity > 300 ? springMomentum : springDefault), bounce: 0, velocity, onComplete: finishPop })
  }, [x, finishPop, setStack])

  const popToRoot = useCallback(() => setStack([]), [setStack])

  useEffect(() => {
    const h = (e: Event) => { if (active && (e as CustomEvent).detail === 'root') setStack([]) }
    window.addEventListener('glassdesign:tabreselect', h)
    return () => window.removeEventListener('glassdesign:tabreselect', h)
  }, [active, setStack])

  const api = useMemo<NavApi>(() => ({ push, pop: () => pop(0), popToRoot, depth: stack.length }), [push, pop, popToRoot, stack.length])

  const layers: { key: string; node: ReactNode; level: number }[] = [{ key: 'root', node: root, level: 0 }]
  stack.forEach((e, i) => layers.push({ key: e.key, node: e.node, level: i + 1 }))
  if (leaving) layers.push({ key: leaving.key, node: leaving.node, level: layers.length })
  const topIndex = layers.length - 1

  return (
    <NavCtx.Provider value={api}>
      {layers.map((l, i) => (
        <Layer key={l.key} level={l.level} x={x} isTop={i === topIndex} isUnder={i === topIndex - 1 && topIndex > 0}
          hidden={i < topIndex - 1} onSwipeBack={(v) => pop(v)} canSwipe={i === topIndex && topIndex > 0 && !leaving}>
          {l.node}
        </Layer>
      ))}
    </NavCtx.Provider>
  )
}

function Layer({ children, level, x, isTop, isUnder, hidden, canSwipe, onSwipeBack }: {
  children: ReactNode; level: number; x: MotionValue<number>; isTop: boolean; isUnder: boolean; hidden: boolean; canSwipe: boolean; onSwipeBack: (v: number) => void
}) {
  const underX = useTransform(x, (v) => (v - window.innerWidth) * 0.3)
  const underDim = useTransform(x, [0, window.innerWidth], [0.12, 0])
  const tracker = useRef(new VelocityTracker())
  const drag = useRef<{ id: number; startX: number; started: boolean; startY: number } | null>(null)

  const onPointerDown = (e: React.PointerEvent) => {
    if (!canSwipe || e.clientX > 28) return
    drag.current = { id: e.pointerId, startX: e.clientX, startY: e.clientY, started: false }
    tracker.current.reset()
  }
  const onPointerMove = (e: React.PointerEvent) => {
    const d = drag.current
    if (!d || d.id !== e.pointerId) return
    const dx = e.clientX - d.startX
    if (!d.started) {
      if (Math.abs(e.clientY - d.startY) > 12) { drag.current = null; return }
      if (dx < 10) return
      d.started = true
      ;(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
    }
    tracker.current.add(e.clientX)
    x.set(Math.max(0, dx - 10))
  }
  const onPointerUp = (e: React.PointerEvent) => {
    const d = drag.current
    drag.current = null
    if (!d?.started) return
    const v = tracker.current.velocity()
    const projected = x.get() + project(v, 0.99)
    if (projected > window.innerWidth / 2) onSwipeBack(Math.max(v, 0))
    else animate(x, 0, { ...springDefault, velocity: v })
    void e
  }

  const style = isTop && level > 0 ? { x } : isUnder ? { x: underX } : undefined
  return (
    <LevelCtx.Provider value={level}>
      <motion.div
        className="nav-layer"
        style={{ position: 'absolute', inset: 0, display: hidden ? 'none' : 'block', zIndex: level, background: level > 0 ? 'transparent' : undefined, ...style }}
        onPointerDown={onPointerDown} onPointerMove={onPointerMove} onPointerUp={onPointerUp} onPointerCancel={onPointerUp}
      >
        {level > 0 && <div className="wallpaper" style={{ position: 'absolute', boxShadow: '-10px 0 40px rgba(0,0,0,0.15)' }} />}
        {children}
        {isUnder && <motion.div style={{ position: 'absolute', inset: 0, background: '#000', opacity: underDim, pointerEvents: 'none', zIndex: 100 }} />}
      </motion.div>
    </LevelCtx.Provider>
  )
}
