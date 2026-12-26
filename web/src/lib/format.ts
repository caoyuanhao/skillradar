// Number formatting shared by the trend pages.

export function pct(x: number, digits = 1): string {
  return `${(x * 100).toFixed(digits)}%`
}

/** Change in share as percentage points: "+0.4 pp", "−0.1 pp", "0.0 pp". */
export function pp(x: number, digits = 1): string {
  const v = x * 100
  const s = Math.abs(v).toFixed(digits)
  if (Number(s) === 0) return `${s} pp`
  return `${v > 0 ? '+' : '−'}${s} pp`
}

export function num(x: number): string {
  return x.toLocaleString('en-US')
}

/** "Today", "Tomorrow", else "Mon, Jan 6". Dates are UTC days. */
export function dayLabel(date: string, today: string): string {
  const diff = Math.round((Date.parse(date) - Date.parse(today)) / 86_400_000)
  if (diff === 0) return 'Today'
  if (diff === 1) return 'Tomorrow'
  return new Date(`${date}T00:00:00Z`).toLocaleDateString('en-US', {
    weekday: 'short',
    month: 'short',
    day: 'numeric',
    timeZone: 'UTC',
  })
}

/** Seconds as "m:ss", or "h:mm:ss" from an hour up. */
export function clock(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds))
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  const ss = String(s % 60).padStart(2, '0')
  return h > 0 ? `${h}:${String(m).padStart(2, '0')}:${ss}` : `${m}:${ss}`
}
