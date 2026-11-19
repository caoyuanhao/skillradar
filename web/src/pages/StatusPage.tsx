import { useCallback, useEffect, useState } from 'react'
import { SERVICES, fetchHealth, type ServiceHealth, type Status } from '../services'

const REFRESH_MS = 10_000

function Badge({ status }: { status: Status }) {
  return <span className={`badge badge-${status.toLowerCase()}`}>{status}</span>
}

export default function StatusPage() {
  const [health, setHealth] = useState<Record<string, ServiceHealth>>({})
  const [checkedAt, setCheckedAt] = useState<Date | null>(null)

  const refresh = useCallback(async (signal?: AbortSignal) => {
    const results = await Promise.all(SERVICES.map((s) => fetchHealth(s, signal)))
    if (signal?.aborted) return
    setHealth(Object.fromEntries(SERVICES.map((s, i) => [s.name, results[i]])))
    setCheckedAt(new Date())
  }, [])

  useEffect(() => {
    const ctrl = new AbortController()
    // Polling an external system; state is only set after the fetches resolve.
    // eslint-disable-next-line react/set-state-in-effect
    void refresh(ctrl.signal)
    const id = setInterval(() => void refresh(ctrl.signal), REFRESH_MS)
    return () => {
      ctrl.abort()
      clearInterval(id)
    }
  }, [refresh])

  const upCount = SERVICES.filter((s) => health[s.name]?.status === 'UP').length

  return (
    <div>
      <header className="header">
        <div>
          <h1>System status</h1>
          <p className="muted">Service health, refreshed every 10 s</p>
        </div>
        <div className="summary">
          <strong>
            {upCount}/{SERVICES.length}
          </strong>{' '}
          services up
          <button type="button" onClick={() => void refresh()}>
            Refresh
          </button>
        </div>
      </header>

      <ul className="grid">
        {SERVICES.map((s) => {
          const h = health[s.name]
          return (
            <li key={s.name} className="card">
              <div className="card-head">
                <h2>{s.name}</h2>
                {h ? <Badge status={h.status} /> : <span className="muted">checking…</span>}
              </div>
              <p className="muted small">
                {s.lang}
                {h?.version ? ` · ${h.version}` : ''}
              </p>
              <p className="small">{s.role}</p>
              {h && Object.keys(h.checks).length > 0 && (
                <ul className="checks">
                  {Object.entries(h.checks).map(([name, st]) => (
                    <li key={name}>
                      <span>{name}</span>
                      <Badge status={st} />
                    </li>
                  ))}
                </ul>
              )}
              {h?.error && <p className="error small">{h.error}</p>}
            </li>
          )
        })}
      </ul>

      <footer className="muted small">
        {checkedAt ? `Last checked ${checkedAt.toLocaleTimeString()}` : 'Checking…'} · auto-refresh every{' '}
        {REFRESH_MS / 1000}s
      </footer>
    </div>
  )
}
