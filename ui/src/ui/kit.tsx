import { useEffect, useRef, useState, type ReactNode } from 'react'
import { animate, motion, useMotionValue, useTransform } from 'motion/react'
import { Icon } from './icons'
import { useNav, useLevel } from './nav'
import { VelocityTracker, haptic, springDefault } from './physics'

export function Screen({ title, children, right, left, large = true, noTabbar }: {
  title: string; children: ReactNode; right?: ReactNode; left?: ReactNode; large?: boolean; noTabbar?: boolean
}) {
  const nav = useNav()
  const level = useLevel()
  const [scrolled, setScrolled] = useState(!large)
  const ref = useRef<HTMLDivElement>(null)
  const onScroll = () => {
    const el = ref.current
    if (el) setScrolled(el.scrollTop > (large ? 38 : 2))
  }
  return (
    <>
      <div className={'navbar' + (scrolled ? ' scrolled' : '')}>
        <div className="navbar-edge" />
        {level > 0 ? (
          <button className="circle-btn glass" onClick={nav.pop} aria-label="Zurück"><Icon name="left" size={22} /></button>
        ) : left}
        <div className="navbar-title t-headline">{title}</div>
        <div className="spacer" />
        {right}
      </div>
      <div ref={ref} className={'screen' + (noTabbar ? ' no-tabbar' : '')} onScroll={onScroll}>
        <div className="content">
          {large && (
            <div className="large-title"><h1 className="t-large">{title}</h1></div>
          )}
          {children}
        </div>
      </div>
    </>
  )
}

export function Section({ title, children, action, footer, style }: { title?: ReactNode; children: ReactNode; action?: ReactNode; footer?: ReactNode; style?: React.CSSProperties }) {
  return (
    <section className="section" style={style}>
      {(title || action) && (
        <div className="section-head"><h2 className="t-title3">{title}</h2>{action}</div>
      )}
      {children}
      {footer && <div className="section-foot t-foot c2">{footer}</div>}
    </section>
  )
}

export function List({ children }: { children: ReactNode }) {
  return <div className="list glass-thin">{children}</div>
}

export function Row({ icon, iconBg, title, subtitle, detail, onClick, chevron, right, destructive, action, img }: {
  icon?: string; iconBg?: string; title: ReactNode; subtitle?: ReactNode; detail?: ReactNode; onClick?: () => void; chevron?: boolean
  right?: ReactNode; destructive?: boolean; action?: boolean; img?: string
}) {
  const inner = (
    <>
      {img && <img className="dev-img" src={img} alt="" loading="lazy" onError={(e) => ((e.target as HTMLImageElement).style.visibility = 'hidden')} />}
      {icon && <span className="row-icon" style={{ background: iconBg ?? 'var(--blue)' }}><Icon name={icon} /></span>}
      <span className="grow">
        <div className="title">{title}</div>
        {subtitle && <div className="t-foot c2" style={{ marginTop: 1, whiteSpace: 'nowrap', overflow: 'hidden', textOverflow: 'ellipsis' }}>{subtitle}</div>}
      </span>
      {detail !== undefined && <span className="detail">{detail}</span>}
      {right}
      {chevron && <span className="chev"><Icon name="right" size={16} /></span>}
    </>
  )
  const cls = 'row' + (icon || img ? ' icon-row' : '') + (destructive ? ' destructive' : '') + (action ? ' action' : '')
  return onClick ? <button className={cls} onClick={onClick}>{inner}</button> : <div className={cls}>{inner}</div>
}

export function Switch({ on, onChange, disabled, label }: { on: boolean; onChange: (v: boolean) => void; disabled?: boolean; label?: string }) {
  return (
    <button role="switch" aria-checked={on} aria-label={label} aria-disabled={disabled} className={'switch' + (on ? ' on' : '')}
      onClick={(e) => { e.stopPropagation(); if (!disabled) { haptic(); onChange(!on) } }} />
  )
}

export function Segmented<T extends string | number>({ value, options, onChange }: { value: T; options: { value: T; label: string }[]; onChange: (v: T) => void }) {
  const idx = Math.max(0, options.findIndex((o) => o.value === value))
  return (
    <div className="segmented" role="tablist">
      <motion.div className="seg-thumb" initial={false} animate={{ left: `calc(${(idx * 100) / options.length}% + 2px)`, width: `calc(${100 / options.length}% - 4px)` }} transition={springDefault} />
      {options.map((o) => (
        <button key={String(o.value)} role="tab" aria-selected={o.value === value} className={o.value === value ? 'sel' : ''} onClick={() => { haptic(); onChange(o.value) }}>{o.label}</button>
      ))}
    </div>
  )
}

export function HSlider({ value, min = 0, max = 1, step = 0, onCommit, format, color }: {
  value: number; min?: number; max?: number; step?: number; onCommit: (v: number) => void; format?: (v: number) => string; color?: string
}) {
  const ref = useRef<HTMLDivElement>(null)
  const [local, setLocal] = useState<number | null>(null)
  const v = local ?? value
  const frac = max > min ? (Math.min(max, Math.max(min, v)) - min) / (max - min) : 0
  const toVal = (clientX: number) => {
    const r = ref.current!.getBoundingClientRect()
    let x = min + Math.min(1, Math.max(0, (clientX - r.left) / r.width)) * (max - min)
    if (step) x = Math.round(x / step) * step
    return x
  }
  return (
    <div ref={ref} className="hslider" data-nodrag
      onPointerDown={(e) => { (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId); setLocal(toVal(e.clientX)) }}
      onPointerMove={(e) => { if (local !== null) setLocal(toVal(e.clientX)) }}
      onPointerUp={() => { if (local !== null) { onCommit(local); haptic() } setLocal(null) }}
      onPointerCancel={() => setLocal(null)}>
      <div className="hslider-fill" style={{ width: `${frac * 100}%`, background: color }} />
      <div className="hslider-val"><span>{format ? format(v) : v}</span></div>
    </div>
  )
}

export function VSlider({ value, onCommit, onLive, accent, icon, slats, ariaLabel }: {
  value: number; onCommit: (v: number) => void; onLive?: (v: number) => void; accent?: string; icon?: string; slats?: boolean; ariaLabel: string
}) {
  const ref = useRef<HTMLDivElement>(null)
  const frac = useMotionValue(value)
  const dragging = useRef<{ startY: number; startV: number } | null>(null)
  const tracker = useRef(new VelocityTracker())
  const [live, setLive] = useState(value)

  useEffect(() => {
    if (!dragging.current) { animate(frac, value, springDefault); setLive(value) }
  }, [value, frac])

  useEffect(() => frac.on('change', (v) => setLive(v)), [frac])

  const fillH = useTransform(frac, (v) => `${v * 100}%`)
  const slatH = useTransform(frac, (v) => `${(1 - v) * 100}%`)
  const h = () => ref.current?.offsetHeight ?? 300
  return (
    <div ref={ref} className="vslider" role="slider" aria-label={ariaLabel} aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(live * 100)} tabIndex={0}
      style={{ ['--accent' as string]: accent }}
      onKeyDown={(e) => {
        const d = e.key === 'ArrowUp' ? 0.1 : e.key === 'ArrowDown' ? -0.1 : 0
        if (d) { const nv = Math.min(1, Math.max(0, live + d)); frac.set(nv); onCommit(nv) }
      }}
      onPointerDown={(e) => {
        (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
        frac.stop()
        dragging.current = { startY: e.clientY, startV: frac.get() }
        tracker.current.reset()
      }}
      onPointerMove={(e) => {
        const d = dragging.current
        if (!d) return
        tracker.current.add(e.clientY)
        const nv = Math.min(1, Math.max(0, d.startV - (e.clientY - d.startY) / h()))
        frac.set(nv)
        onLive?.(nv)
      }}
      onPointerUp={(e) => {
        const d = dragging.current
        dragging.current = null
        if (!d) return
        const moved = Math.abs(e.clientY - d.startY)
        let nv = frac.get()
        if (moved < 6) {

          const r = ref.current!.getBoundingClientRect()
          nv = Math.min(1, Math.max(0, 1 - (e.clientY - r.top) / r.height))
          animate(frac, nv, springDefault)
        }
        nv = Math.round(nv * 100) / 100
        haptic()
        onCommit(nv)
      }}
      onPointerCancel={() => { dragging.current = null }}
    >
      {slats ? (
        <motion.div className="slats" style={{ height: slatH }} />
      ) : (
        <motion.div className="vslider-fill" style={{ height: fillH }} />
      )}
      {icon && <div className="vslider-icon" style={{ color: !slats && live > 0.12 ? 'rgba(0,0,0,0.55)' : undefined }}><Icon name={icon} /></div>}
    </div>
  )
}

export function Stepper({ onMinus, onPlus }: { onMinus: () => void; onPlus: () => void }) {
  return (
    <div className="stepper" data-nodrag>
      <button onClick={() => { haptic(); onMinus() }} aria-label="Weniger"><Icon name="minus" size={18} /></button>
      <button onClick={() => { haptic(); onPlus() }} aria-label="Mehr"><Icon name="plus" size={18} /></button>
    </div>
  )
}

export function Spinner({ style }: { style?: React.CSSProperties }) {
  return <div className="spinner" style={style} />
}

export function Empty({ icon, title, text, children }: { icon: string; title: string; text?: string; children?: ReactNode }) {
  return (
    <div className="empty">
      <Icon name={icon} />
      <h3 className="t-title3">{title}</h3>
      {text && <div className="t-sub">{text}</div>}
      {children}
    </div>
  )
}

export function useLongPress(onLong: () => void, ms = 480) {
  const t = useRef<number | null>(null)
  const fired = useRef(false)
  const start = useRef<{ x: number; y: number } | null>(null)
  const clear = () => { if (t.current) clearTimeout(t.current); t.current = null }
  return {
    fired,
    handlers: {
      onPointerDown: (e: React.PointerEvent) => {
        fired.current = false
        start.current = { x: e.clientX, y: e.clientY }
        clear()
        t.current = window.setTimeout(() => { fired.current = true; haptic('medium'); onLong() }, ms)
      },
      onPointerMove: (e: React.PointerEvent) => {
        if (start.current && Math.hypot(e.clientX - start.current.x, e.clientY - start.current.y) > 10) clear()
      },
      onPointerUp: clear,
      onPointerCancel: clear,
      onContextMenu: (e: React.MouseEvent) => { e.preventDefault(); if (!fired.current) { fired.current = true; onLong() } },
    },
  }
}
