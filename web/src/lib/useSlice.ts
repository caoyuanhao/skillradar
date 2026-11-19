import { useSearchParams } from 'react-router'
import { FAMILIES, LEVELS, type Family, type Level } from '../api/trends'

/** Filter state kept in the URL query, so every view is a shareable link. */
export function useSlice() {
  const [params, setParams] = useSearchParams()
  const pick = <T extends string>(key: string, allowed: readonly (readonly [T, string])[], dflt: T) => {
    const v = params.get(key) as T | null
    return v && allowed.some(([k]) => k === v) ? v : dflt
  }
  const family = pick<Family>('family', FAMILIES, 'TECH')
  const level = pick<Level>('level', LEVELS, 'ALL')
  const set = (key: string, value: string, dflt: string) => {
    const next = new URLSearchParams(params)
    if (value === dflt) next.delete(key)
    else next.set(key, value)
    setParams(next, { replace: true })
  }
  return { params, pick, family, level, set }
}
