import { pct } from '../lib/format'

/**
 * Weekly share as a small line: one series, so no legend (the row names it).
 * 2px line, end marker r=4 with a 2px surface ring; every point has a hover
 * target wider than the mark with its week and value.
 */
export function Sparkline({
  points,
  labels,
  width = 112,
  height = 30,
}: {
  points: number[]
  labels?: string[]
  width?: number
  height?: number
}) {
  if (points.length === 0) return null
  const pad = 5
  const lo = Math.min(...points)
  const hi = Math.max(...points)
  const span = hi - lo || hi || 1
  const x = (i: number) => pad + (i * (width - 2 * pad)) / Math.max(points.length - 1, 1)
  const y = (v: number) => height - pad - ((v - lo) / span) * (height - 2 * pad)
  const d = points.map((v, i) => `${i ? 'L' : 'M'}${x(i).toFixed(1)},${y(v).toFixed(1)}`).join(' ')
  const last = points.length - 1
  const step = (width - 2 * pad) / Math.max(points.length - 1, 1)
  return (
    <svg
      className="sparkline"
      width={width}
      height={height}
      viewBox={`0 0 ${width} ${height}`}
      role="img"
      aria-label={`Weekly share from ${pct(points[0])} to ${pct(points[last])}`}
    >
      <path d={d} fill="none" stroke="var(--series-1)" strokeWidth={2} strokeLinejoin="round" strokeLinecap="round" />
      <circle cx={x(last)} cy={y(points[last])} r={4} fill="var(--series-1)" stroke="var(--surface)" strokeWidth={2} />
      {points.map((v, i) => (
        <rect key={i} x={x(i) - step / 2} y={0} width={step} height={height} fill="transparent">
          <title>{`${labels?.[i] ? `Week of ${labels[i]}: ` : ''}${pct(v, 2)}`}</title>
        </rect>
      ))}
    </svg>
  )
}
