export function project(velocity: number, decelerationRate = 0.998) {
  return ((velocity / 1000) * decelerationRate) / (1 - decelerationRate)
}

export function rubberband(overshoot: number, dimension: number, constant = 0.55) {
  return (overshoot * dimension * constant) / (dimension + constant * Math.abs(overshoot))
}

export class VelocityTracker {
  private pts: { t: number; v: number }[] = []
  add(v: number) {
    const t = performance.now()
    this.pts.push({ t, v })
    while (this.pts.length > 2 && t - this.pts[0].t > 100) this.pts.shift()
  }
  velocity() {
    if (this.pts.length < 2) return 0
    const a = this.pts[0]
    const b = this.pts[this.pts.length - 1]
    const dt = (b.t - a.t) / 1000
    return dt > 0 ? (b.v - a.v) / dt : 0
  }
  reset() {
    this.pts = []
  }
}

export const prefersReducedMotion = () => window.matchMedia?.('(prefers-reduced-motion: reduce)').matches

export const springDefault = { type: 'spring' as const, bounce: 0, duration: 0.4 }
export const springSheet = { type: 'spring' as const, bounce: 0, duration: 0.38 }
export const springMomentum = { type: 'spring' as const, bounce: 0.18, duration: 0.42 }

export function haptic(kind: 'light' | 'medium' | 'success' | 'warning' = 'light') {

  try {
    navigator.vibrate?.(kind === 'light' ? 8 : kind === 'medium' ? 14 : kind === 'success' ? [10, 40, 10] : [20, 60, 20])
  } catch {}
}
