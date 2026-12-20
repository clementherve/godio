import { g, type Session } from './godio.svelte'

const pad = (n: number) => String(n).padStart(2, '0')

/** 3725 → "1:02:05", 65 → "1:05" */
export function clock(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds))
  const h = Math.floor(s / 3600)
  const m = Math.floor(s / 60) % 60
  return h ? `${h}:${pad(m)}:${pad(s % 60)}` : `${m}:${pad(s % 60)}`
}

/** 3725 → "1 h 02", 65 → "1 min", 12 → "12 s" */
export function duration(seconds: number): string {
  const s = Math.round(seconds)
  if (s < 60) return `${s} s`
  const m = Math.round(s / 60)
  return m < 60 ? `${m} min` : `${Math.floor(m / 60)} h ${pad(m % 60)}`
}

export function size(bytes: number): string {
  const fr = g.boot.Lang === 'fr'
  const units = fr ? ['o', 'ko', 'Mo', 'Go'] : ['B', 'KB', 'MB', 'GB']
  let i = 0
  while (bytes >= 1000 && i < 3) {
    bytes /= 1024
    i++
  }
  return `${new Intl.NumberFormat(g.boot.Lang, { maximumFractionDigits: bytes < 10 && i ? 1 : 0 }).format(bytes)} ${units[i]}`
}

export const time = (ms: number) =>
  new Intl.DateTimeFormat(g.boot.Lang, { hour: '2-digit', minute: '2-digit' }).format(ms)

export function day(ms: number): string {
  const d = new Date(ms)
  const midnight = new Date()
  midnight.setHours(0, 0, 0, 0)
  if (ms >= midnight.getTime()) return g.boot.UI.Today
  const before = new Date(midnight)
  before.setDate(before.getDate() - 1)
  if (ms >= before.getTime()) return g.boot.UI.Yesterday
  const s = new Intl.DateTimeFormat(g.boot.Lang, {
    weekday: 'long',
    day: 'numeric',
    month: 'long',
    year: d.getFullYear() === midnight.getFullYear() ? undefined : 'numeric',
  }).format(d)
  return s[0].toUpperCase() + s.slice(1)
}

export const title = (s: Session) => s.Title || g.boot.UI.MeetingAt + time(s.Started)

/** Fills {name} placeholders. */
export const fill = (text: string, values: Record<string, string | number>) =>
  text.replace(/\{(\w+)\}/g, (_, k) => String(values[k]))

export function effortLabel(e: string): string {
  const t = g.boot.UI
  return (
    { '': t.EffortDefault, low: t.EffortLow, medium: t.EffortMedium, high: t.EffortHigh, xhigh: t.EffortXhigh, max: t.EffortMax }[e] ?? e
  )
}

/** "opus" → "Opus"; a full model id stays as written. */
export const modelLabel = (m: string) => (g.boot.Models?.includes(m) ? m[0].toUpperCase() + m.slice(1) : m)
