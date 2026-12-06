import type { CSSProperties, ReactElement } from 'react'

const S = { fill: 'none', stroke: 'currentColor', strokeWidth: 1.8, strokeLinecap: 'round', strokeLinejoin: 'round' } as const

const P: Record<string, ReactElement> = {
  home: <><path {...S} d="M3.5 10.5 12 3.8l8.5 6.7" /><path {...S} d="M5.8 9v10.2c0 .6.4 1 1 1h3.6v-5.6h3.2v5.6h3.6c.6 0 1-.4 1-1V9" /></>,
  grid: <><rect {...S} x="3.5" y="3.5" width="7" height="7" rx="2" /><rect {...S} x="13.5" y="3.5" width="7" height="7" rx="2" /><rect {...S} x="3.5" y="13.5" width="7" height="7" rx="2" /><rect {...S} x="13.5" y="13.5" width="7" height="7" rx="2" /></>,
  layers: <><path {...S} d="m12 3.5 8.5 4.6-8.5 4.6-8.5-4.6z" /><path {...S} d="m3.5 12.2 8.5 4.6 8.5-4.6" /><path {...S} d="m3.5 16.2 8.5 4.6 8.5-4.6" /></>,
  automation: <><circle {...S} cx="12" cy="12" r="8.5" /><path {...S} d="M12 7.2V12l3.2 2" /></>,
  gear: <><path {...S} d="M18.94 10.08 L21.08 10.52 L21.08 13.48 L18.94 13.92 L18.26 15.55 L19.47 17.37 L17.37 19.47 L15.55 18.26 L13.92 18.94 L13.48 21.08 L10.52 21.08 L10.08 18.94 L8.45 18.26 L6.63 19.47 L4.53 17.37 L5.74 15.55 L5.06 13.92 L2.92 13.48 L2.92 10.52 L5.06 10.08 L5.74 8.45 L4.53 6.63 L6.63 4.53 L8.45 5.74 L10.08 5.06 L10.52 2.92 L13.48 2.92 L13.92 5.06 L15.55 5.74 L17.37 4.53 L19.47 6.63 L18.26 8.45 Z" /><circle {...S} cx="12" cy="12" r="3" /></>,
  bulb: <><path {...S} d="M9 17.5h6M9.8 20.5h4.4" /><path {...S} d="M12 3a6 6 0 0 0-3.6 10.8c.6.5 1 1.2 1 2v.7h5.2v-.7c0-.8.4-1.5 1-2A6 6 0 0 0 12 3z" /></>,
  bulbOn: <><path d="M9 17.6h6v.4a1 1 0 0 1-1 1h-4a1 1 0 0 1-1-1zM9.8 20h4.4l-.4.8c-.2.3-.5.5-.9.5h-1.8c-.4 0-.7-.2-.9-.5z" fill="currentColor" /><path d="M12 2.8a6.2 6.2 0 0 0-3.7 11.2c.6.5.9 1.1.9 1.9v.8h5.6v-.8c0-.8.3-1.4.9-1.9A6.2 6.2 0 0 0 12 2.8z" fill="currentColor" /></>,
  plug: <><path {...S} d="M8.5 3.5v4M15.5 3.5v4" /><path {...S} d="M6 7.5h12v3a6 6 0 0 1-12 0z" /><path {...S} d="M12 16.5v4" /></>,
  plugOn: <><path d="M7.7 3.5a.8.8 0 0 1 1.6 0v3.2h5.4V3.5a.8.8 0 0 1 1.6 0v3.2H18c.5 0 .8.3.8.8v3a6.8 6.8 0 0 1-6 6.7v3.3a.8.8 0 0 1-1.6 0v-3.3a6.8 6.8 0 0 1-6-6.7v-3c0-.5.3-.8.8-.8h1.7z" fill="currentColor" /></>,
  shutter: <><rect {...S} x="4" y="3.5" width="16" height="17" rx="2" /><path {...S} d="M4 8h16M4 12h16M4 16h16" /></>,
  blinds: <><path {...S} d="M3.5 4h17" /><path {...S} d="M5 7.5h14M5 11h14M5 14.5h14M5 18h14" /><path {...S} d="M12 4v15.5" /></>,
  thermo: <><path {...S} d="M10 13.8V5a2 2 0 0 1 4 0v8.8a4 4 0 1 1-4 0z" /><path {...S} d="M12 9v7" /></>,
  flame: <><path {...S} d="M12 21c3.9 0 6.5-2.6 6.5-6.2 0-3.7-3-6-4.3-9.8-.2-.6-1-.8-1.4-.2-1.3 2.1-1.2 4-1.2 4S9.9 7.4 9 6.3c-.4-.5-1.1-.3-1.3.3C6.6 9.8 5.5 11.7 5.5 14.8 5.5 18.4 8.1 21 12 21z" /></>,
  snow: <><path {...S} d="M12 3v18M4.2 7.5l15.6 9M4.2 16.5l15.6-9" /><path {...S} d="m9.6 4.6 2.4 2 2.4-2M9.6 19.4l2.4-2 2.4 2" /></>,
  window: <><rect {...S} x="4.5" y="3.5" width="15" height="17" rx="1.6" /><path {...S} d="M12 3.5v17M4.5 12h15" /></>,
  windowOpen: <><rect {...S} x="4.5" y="3.5" width="15" height="17" rx="1.6" /><path {...S} d="M4.5 3.5 11 6v16l-6.5-1.5z" fill="currentColor" fillOpacity=".25" /></>,
  door: <><path {...S} d="M6 20.5V4.2c0-.4.3-.7.7-.7h10.6c.4 0 .7.3.7.7v16.3M3.5 20.5h17" /><circle cx="15" cy="12.5" r="1" fill="currentColor" /></>,
  handle: <><rect {...S} x="7" y="3" width="10" height="18" rx="3" /><path {...S} d="M12 8v6" /><circle cx="12" cy="8" r="1.6" fill="currentColor" /></>,
  lock: <><rect {...S} x="5" y="10.5" width="14" height="10" rx="2.4" /><path {...S} d="M8 10.5V7.8a4 4 0 0 1 8 0v2.7" /></>,
  lockOpen: <><rect {...S} x="5" y="10.5" width="14" height="10" rx="2.4" /><path {...S} d="M8 10.5V7.8a4 4 0 0 1 7.8-1.2" /></>,
  motion: <><circle {...S} cx="13.5" cy="4.5" r="1.8" /><path {...S} d="m9 21 2.6-5.4 2.6 2.4v3M7 11.5l2.8-3.2 3.6.6 2.2 3.6 2.4 1M11.6 15.6l1.5-5.2" /></>,
  sun: <><circle {...S} cx="12" cy="12" r="4" /><path {...S} d="M12 2.8v2M12 19.2v2M2.8 12h2M19.2 12h2M5.5 5.5l1.4 1.4M17.1 17.1l1.4 1.4M5.5 18.5l1.4-1.4M17.1 6.9l1.4-1.4" /></>,
  cloudSun: <><path {...S} d="M7.5 19.5a3.8 3.8 0 0 1-.4-7.6 5.2 5.2 0 0 1 10 1.2h.4a3.2 3.2 0 0 1 0 6.4z" /><path {...S} d="M14.2 6.2a3.2 3.2 0 0 1 5.4 3" /></>,
  bolt: <><path {...S} d="M13 2.8 5.5 13.2h6l-1 8 7.5-10.4h-6z" /></>,
  button: <><rect {...S} x="4.5" y="4.5" width="15" height="15" rx="4" /><circle {...S} cx="12" cy="12" r="3.2" /></>,
  smoke: <><path {...S} d="M4 4.5h16" /><path {...S} d="M6.5 4.5v1.8c0 2 2.5 3.4 5.5 3.4s5.5-1.4 5.5-3.4V4.5" /><path {...S} d="M8.8 13c-.9.8-.9 1.7 0 2.5s.9 1.7 0 2.5" /><path {...S} d="M12 12.5c-.9.8-.9 1.7 0 2.5s.9 1.7 0 2.5s-.9 1.7 0 2.5" /><path {...S} d="M15.2 13c-.9.8-.9 1.7 0 2.5s.9 1.7 0 2.5" /></>,
  drop: <><path {...S} d="M12 3.2c3 3.8 6 7 6 10.6a6 6 0 0 1-12 0c0-3.6 3-6.8 6-10.6z" /></>,
  wrench: <><path {...S} d="M15.2 3.8a4.6 4.6 0 0 0-4.7 6.1l-6.2 6.2a2 2 0 0 0 2.8 2.8l6.2-6.2a4.6 4.6 0 0 0 6.1-4.7l-2.7 2.7-2.6-.7-.7-2.6z" /></>,
  cube: <><path {...S} d="m12 3 8 4.5v9L12 21l-8-4.5v-9z" /><path {...S} d="m4 7.5 8 4.5 8-4.5M12 12v9" /></>,
  left: <path {...S} strokeWidth={2.4} d="M14.5 5.5 8 12l6.5 6.5" />,
  right: <path {...S} strokeWidth={2} d="m9.5 5.5 6.5 6.5-6.5 6.5" />,
  down: <path {...S} strokeWidth={2.2} d="m5.5 9.5 6.5 6.5 6.5-6.5" />,
  up: <path {...S} strokeWidth={2.2} d="m5.5 14.5 6.5-6.5 6.5 6.5" />,
  plus: <path {...S} strokeWidth={2.2} d="M12 5v14M5 12h14" />,
  minus: <path {...S} strokeWidth={2.2} d="M5 12h14" />,
  x: <path {...S} strokeWidth={2.2} d="m6.5 6.5 11 11M17.5 6.5l-11 11" />,
  check: <path {...S} strokeWidth={2.4} d="m5 12.5 4.5 4.5L19 7.5" />,
  star: <path {...S} d="m12 3.5 2.6 5.3 5.9.9-4.3 4.1 1 5.8L12 16.9l-5.2 2.7 1-5.8-4.3-4.1 5.9-.9z" />,
  starFill: <path fill="currentColor" d="m12 3 2.8 5.6 6.2.9-4.5 4.4 1.1 6.2L12 17.2l-5.6 2.9 1.1-6.2L3 9.5l6.2-.9z" />,
  search: <><circle {...S} strokeWidth={2} cx="10.5" cy="10.5" r="6" /><path {...S} strokeWidth={2} d="m15 15 5 5" /></>,
  play: <path fill="currentColor" d="M8 5.2v13.6c0 .8.9 1.3 1.6.8l10.2-6.8a1 1 0 0 0 0-1.6L9.6 4.4C8.9 3.9 8 4.4 8 5.2z" />,
  stop: <rect fill="currentColor" x="6.5" y="6.5" width="11" height="11" rx="2.2" />,
  arrowUp: <path {...S} strokeWidth={2.2} d="M12 19V5M6 11l6-6 6 6" />,
  arrowDown: <path {...S} strokeWidth={2.2} d="M12 5v14M6 13l6 6 6-6" />,
  bell: <><path {...S} d="M6 16.5V11a6 6 0 0 1 12 0v5.5l1.5 2h-15z" /><path {...S} d="M10 20.5a2 2 0 0 0 4 0" /></>,
  warn: <><path {...S} d="M10.3 4.3 2.9 17.5a2 2 0 0 0 1.7 3h14.8a2 2 0 0 0 1.7-3L13.7 4.3a2 2 0 0 0-3.4 0z" /><path {...S} d="M12 9.5v4.5" /><circle cx="12" cy="17.2" r="1.1" fill="currentColor" /></>,
  info: <><circle {...S} cx="12" cy="12" r="8.5" /><path {...S} d="M12 11v5.5" /><circle cx="12" cy="7.8" r="1.1" fill="currentColor" /></>,
  list: <><path {...S} d="M9 6.5h11M9 12h11M9 17.5h11" /><circle cx="4.8" cy="6.5" r="1.2" fill="currentColor" /><circle cx="4.8" cy="12" r="1.2" fill="currentColor" /><circle cx="4.8" cy="17.5" r="1.2" fill="currentColor" /></>,
  trash: <><path {...S} d="M4.5 6.5h15M9.5 6.5V4.8c0-.7.6-1.3 1.3-1.3h2.4c.7 0 1.3.6 1.3 1.3v1.7" /><path {...S} d="m6.5 6.5.8 12.6c.1.8.7 1.4 1.5 1.4h6.4c.8 0 1.4-.6 1.5-1.4l.8-12.6" /></>,
  pencil: <><path {...S} d="M15.5 4.5a2.1 2.1 0 0 1 3 3L8 18l-4 1 1-4z" /></>,
  battery: <><rect {...S} x="2.5" y="7.5" width="17" height="9" rx="2.4" /><path {...S} d="M21.5 10.5v3" /><rect x="5" y="10" width="4" height="4" rx="1" fill="currentColor" /></>,
  signalSlash: <><path {...S} d="M4 19.5h.01M9 19.5v-4M14 19.5v-8M19 19.5v-12" /><path {...S} d="m3.5 3.5 17 17" /></>,
  power: <><path {...S} strokeWidth={2.2} d="M12 3.5v8" /><path {...S} strokeWidth={2.2} d="M7 6.2a7.5 7.5 0 1 0 10 0" /></>,
  wave: <><path {...S} d="M4.5 12a7.5 7.5 0 0 1 15 0M8 12a4 4 0 0 1 8 0" /><circle cx="12" cy="12" r="1.4" fill="currentColor" /><path {...S} d="M12 13.5v7" /></>,
  sliders: <><path {...S} d="M4 7h10M18 7h2M4 17h4M12 17h8" /><circle {...S} cx="16" cy="7" r="2" /><circle {...S} cx="10" cy="17" r="2" /></>,
  person: <><circle {...S} cx="12" cy="8" r="3.8" /><path {...S} d="M4.5 20.5a7.5 7.5 0 0 1 15 0" /></>,
  logout: <><path {...S} d="M14 4.5H6.5a1 1 0 0 0-1 1v13a1 1 0 0 0 1 1H14" /><path {...S} d="M10.5 12h10M17 8.5l3.5 3.5-3.5 3.5" /></>,
  brush: <><path {...S} d="M19.5 3.5 10.8 12.2" /><path {...S} d="M8.6 13.4c-2 0-3.1 1.6-3.1 3.6 0 1.5-.9 2.6-2 3 4.4.8 8.2-.7 8.2-4.4z" /></>,
  link: <><path {...S} d="M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1 1" /><path {...S} d="M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1-1" /></>,
  antenna: <><path {...S} d="M12 10.5v10M8.5 20.5h7" /><circle {...S} cx="12" cy="8.5" r="2" /><path {...S} d="M7.5 4a6.5 6.5 0 0 0 0 9M16.5 4a6.5 6.5 0 0 1 0 9" /></>,
  inbox: <><path {...S} d="M3.5 13.5 6 5.2c.2-.4.5-.7 1-.7h10c.5 0 .8.3 1 .7l2.5 8.3v5c0 .6-.4 1-1 1h-15c-.6 0-1-.4-1-1z" /><path {...S} d="M3.5 13.5h5l1 2.5h5l1-2.5h5" /></>,
  sparkle: <path {...S} d="M12 3.5c.6 4.6 3.9 7.9 8.5 8.5-4.6.6-7.9 3.9-8.5 8.5-.6-4.6-3.9-7.9-8.5-8.5 4.6-.6 7.9-3.9 8.5-8.5z" />,
  variable: <><path {...S} d="M7.5 4.5c-2 2-3 4.5-3 7.5s1 5.5 3 7.5M16.5 4.5c2 2 3 4.5 3 7.5s-1 5.5-3 7.5" /><path {...S} d="m9.5 9 5 6M14.5 9l-5 6" /></>,
  humidity: <><path {...S} d="M12 3.2c3 3.8 6 7 6 10.6a6 6 0 0 1-12 0c0-3.6 3-6.8 6-10.6z" /><path {...S} d="M9.5 15.5l5-5" /><circle cx="10" cy="11" r="1" fill="currentColor" /><circle cx="14" cy="15" r="1" fill="currentColor" /></>,
  more: <><circle cx="6" cy="12" r="1.7" fill="currentColor" /><circle cx="12" cy="12" r="1.7" fill="currentColor" /><circle cx="18" cy="12" r="1.7" fill="currentColor" /></>,
  reorder: <path {...S} d="M5 9h14M5 15h14" />,
  refresh: <><path {...S} d="M19.5 12a7.5 7.5 0 1 1-2.2-5.3" /><path {...S} d="M19.5 4.5v4h-4" /></>,
  boost: <><path {...S} d="M12 20.5V9.5M7.5 13.5 12 9l4.5 4.5" /><path {...S} d="M7.5 8.5 12 4l4.5 4.5" /></>,
}

export type IconName = keyof typeof P

export function Icon({ name, size, style, className }: { name: string; size?: number; style?: CSSProperties; className?: string }) {
  return (
    <svg viewBox="0 0 24 24" width={size ?? 24} height={size ?? 24} style={style} className={className} aria-hidden="true">
      {P[name] ?? P.cube}
    </svg>
  )
}
