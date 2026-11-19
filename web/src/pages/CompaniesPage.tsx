import { useEffect, useState } from 'react'
import { Link, useParams, useSearchParams } from 'react-router'
import { CATEGORIES, useCompany, useCompanySearch } from '../api/trends'
import { Card, ErrorBox, Loading, ShareBars } from '../components/common'
import { num } from '../lib/format'

function useDebounced<T>(value: T, ms: number): T {
  const [v, setV] = useState(value)
  useEffect(() => {
    const t = setTimeout(() => setV(value), ms)
    return () => clearTimeout(t)
  }, [value, ms])
  return v
}

export function CompaniesPage() {
  const [params, setParams] = useSearchParams()
  const [text, setText] = useState(params.get('q') ?? '')
  const query = useDebounced(text, 250)
  const q = useCompanySearch(query)

  useEffect(() => {
    setParams(query ? { q: query } : {}, { replace: true })
  }, [query, setParams])

  return (
    <>
      <header className="page-head">
        <div>
          <h1>Company tech stacks</h1>
          <p className="muted">Companies with at least three open tech roles this week.</p>
        </div>
      </header>
      <label className="field search">
        <span className="field-label">Company</span>
        <input
          type="search"
          value={text}
          placeholder="e.g. Stripe, Anduril, Databricks"
          onChange={(e) => setText(e.target.value)}
          autoFocus
        />
      </label>
      {q.isFetching && !q.data && <Loading what="companies" />}
      {q.isError && <ErrorBox error={q.error} />}
      {q.data && query && (
        <Card>
          {q.data.length === 0 ? (
            <p className="muted small">No company with open tech roles matches “{query}”.</p>
          ) : (
            <ul className="company-list">
              {q.data.map((c) => (
                <li key={c.id}>
                  <Link to={`/companies/${c.id}`}>{c.name}</Link>
                  <span className="muted small">{c.skills} skills mentioned</span>
                </li>
              ))}
            </ul>
          )}
        </Card>
      )}
    </>
  )
}

export function CompanyPage() {
  const { id = '' } = useParams()
  const q = useCompany(id)
  if (q.isPending) return <Loading what="company" />
  if (q.isError) return <ErrorBox error={q.error} />
  const c = q.data
  if (!c) {
    return (
      <p>
        Unknown company. <Link to="/companies">Search companies</Link>
      </p>
    )
  }
  // share = roles / tech roles, so tech roles ≈ roles / share of the top skill
  const techRoles = c.skills.length ? Math.round(c.skills[0].roles / c.skills[0].share) : 0
  return (
    <>
      <header className="page-head">
        <div>
          <p className="muted small">
            <Link to="/companies">Companies</Link> / {c.ats}
          </p>
          <h1>{c.name}</h1>
          <p className="muted">
            {c.skills.length === 0
              ? 'Fewer than three open tech roles this week.'
              : `${num(techRoles)} open tech roles · week of ${c.week}`}
          </p>
        </div>
      </header>
      {c.skills.length > 0 && (
        <Card title="Tech stack" subtitle="Share of the company's open tech roles that mention each skill">
          <ShareBars
            rows={c.skills}
            max={1}
            label={(s) => (
              <>
                <Link to={`/skills/${s.id}`}>{s.name}</Link>
                <span className="tag">{CATEGORIES[s.category] ?? s.category}</span>
              </>
            )}
            value={(s) => s.share}
            detail={(s) => `${num(s.roles)} roles`}
          />
        </Card>
      )}
    </>
  )
}
