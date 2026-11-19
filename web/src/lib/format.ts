// Number formatting shared by the trend pages.

export function pct(x: number, digits = 1): string {
  return `${(x * 100).toFixed(digits)}%`
}

/** Change in share as percentage points: "+0.4 pp", "−0.1 pp", "0.0 pp". */
export function pp(x: number): string {
  const v = x * 100
  const s = Math.abs(v).toFixed(1)
  if (s === '0.0') return '0.0 pp'
  return `${v > 0 ? '+' : '−'}${s} pp`
}

export function num(x: number): string {
  return x.toLocaleString('en-US')
}
