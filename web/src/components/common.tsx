import type { ReactNode } from 'react'
import { pct } from '../lib/format'

export function Loading({ what }: { what: string }) {
  return (
    <p className="muted" role="status">
      Loading {what}…
    </p>
  )
}

export function ErrorBox({ error }: { error: unknown }) {
  const msg = error instanceof Error ? error.message : String(error)
  return (
    <div className="card error-box" role="alert">
      <strong>Could not load trend data.</strong>
      <p className="small">{msg}</p>
      <p className="small muted">
        Check that core-api (8080) and analytics (8001) are running and that the trend tables have
        been built.
      </p>
    </div>
  )
}

export function Select<T extends string>({
  label,
  value,
  options,
  onChange,
}: {
  label: string
  value: T
  options: readonly (readonly [T, string])[]
  onChange: (v: T) => void
}) {
  return (
    <label className="field">
      <span className="field-label">{label}</span>
      <select value={value} onChange={(e) => onChange(e.target.value as T)}>
        {options.map(([v, text]) => (
          <option key={v} value={v}>
            {text}
          </option>
        ))}
      </select>
    </label>
  )
}

export function Segmented<T extends string>({
  label,
  value,
  options,
  onChange,
}: {
  label: string
  value: T
  options: readonly (readonly [T, string])[]
  onChange: (v: T) => void
}) {
  return (
    <div className="field">
      <span className="field-label">{label}</span>
      <div className="segmented" role="radiogroup" aria-label={label}>
        {options.map(([v, text]) => (
          <button
            key={v}
            type="button"
            role="radio"
            aria-checked={value === v}
            className={value === v ? 'on' : ''}
            onClick={() => onChange(v)}
          >
            {text}
          </button>
        ))}
      </div>
    </div>
  )
}

export function Card({
  title,
  subtitle,
  children,
  className = '',
}: {
  title?: ReactNode
  subtitle?: ReactNode
  children: ReactNode
  className?: string
}) {
  return (
    <section className={`card ${className}`}>
      {title && <h3 className="card-title">{title}</h3>}
      {subtitle && <p className="muted small card-subtitle">{subtitle}</p>}
      {children}
    </section>
  )
}

/**
 * Horizontal share bars as an HTML list: one series, so one color and no
 * legend; the value sits at the bar tip and every number is also in the row,
 * so the list doubles as the table view. Hovering a row shows its detail.
 */
export function ShareBars<T>({
  rows,
  label,
  value,
  max,
  detail,
  title,
}: {
  rows: T[]
  label: (r: T) => ReactNode
  value: (r: T) => number
  max?: number
  detail?: (r: T) => ReactNode
  title?: (r: T) => string
}) {
  const top = max ?? Math.max(...rows.map(value), 0.0001)
  return (
    <ul className="bars">
      {rows.map((r, i) => {
        const v = value(r)
        return (
          <li key={i} className="bar-row" title={title?.(r)}>
            <span className="bar-label">{label(r)}</span>
            <span className="bar-track">
              <span className="bar-fill" style={{ width: `${Math.max((v / top) * 100, 0.5)}%` }} />
              <span className="bar-value">{pct(v)}</span>
            </span>
            {detail && <span className="bar-detail muted">{detail(r)}</span>}
          </li>
        )
      })}
    </ul>
  )
}
