import { useEffect, useState } from 'react'

/** The current time in ms, refreshed every `everyMs` while `on`. */
export function useNow(everyMs = 1000, on = true): number {
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    if (!on) return
    const t = setInterval(() => setNow(Date.now()), everyMs)
    return () => clearInterval(t)
  }, [everyMs, on])
  return now
}

/**
 * Seconds left, never below zero. Counts from the server's remaining seconds
 * as of when they were fetched (not from an end time), so a wrong local clock
 * doesn't matter.
 */
export function useTimeLeft(remainingSeconds: number, fetchedAt: number, running = true): number {
  const now = useNow(1000, running)
  return running ? Math.max(0, remainingSeconds - (now - fetchedAt) / 1000) : 0
}
