import { clock } from '../lib/format'

/** Seconds left, in red for the last five minutes (or `low` seconds). */
export function Clock({ left, low = 300 }: { left: number; low?: number }) {
  return (
    <span className={`exam-clock${left < low ? ' low' : ''}`} role="timer" aria-label="Time left">
      {clock(left)}
    </span>
  )
}
