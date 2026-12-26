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
