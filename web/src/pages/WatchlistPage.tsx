import { useState } from 'react'
import { Link } from 'react-router'
import { useCompanySearchAll, useJobSearch, useUnwatch, useWatch, useWatchlist } from '../api/me'
import { Card, ErrorBox, Loading } from '../components/common'

function AddWatch() {
  const [q, setQ] = useState('')
  const jobs = useJobSearch(q)
  const companies = useCompanySearchAll(q)
  const watch = useWatch()
  return (
    <Card title="Watch something" subtitle="Companies: hear about new postings. Postings: hear when they change or close.">
      <label className="field search">
        <span className="field-label">Company or posting</span>
        <input type="search" value={q} placeholder="e.g. Anduril, or databricks new grad" onChange={(e) => setQ(e.target.value)} />
      </label>
      {q.trim().length > 1 && (
        <ul className="plain-list">
          {companies.data?.slice(0, 3).map((c) => (
            <li key={`c${c.id}`}>
              <span>
                <strong>{c.name}</strong> <span className="muted small">company · {c.openJobs} open postings</span>
              </span>
              <button type="button" className="small" onClick={() => watch.mutate({ targetType: 'company', targetId: c.id })}>
                Watch company
              </button>
            </li>
          ))}
          {jobs.data?.map((j) => (
            <li key={`j${j.id}`}>
              <span>
                {j.company} · {j.title} <span className="muted small">{j.location}</span>
              </span>
              <button type="button" className="small" onClick={() => watch.mutate({ targetType: 'job', targetId: j.id })}>
                Watch posting
              </button>
            </li>
          ))}
        </ul>
      )}
      {watch.isError && <p className="error small" role="alert">{watch.error.message}</p>}
    </Card>
  )
}

export default function WatchlistPage() {
  const list = useWatchlist()
  const unwatch = useUnwatch()
  return (
    <>
      <header className="page-head">
        <div>
          <h1>Watchlist</h1>
          <p className="muted">Changes reach you as notifications (the bell, top right).</p>
        </div>
      </header>
      <div className="layout-2">
        <Card>
          {list.isPending && <Loading what="watchlist" />}
          {list.isError && <ErrorBox error={list.error} />}
          {list.data?.length === 0 && <p className="muted small">Nothing watched yet.</p>}
          <ul className="plain-list">
            {list.data?.map((w) => (
              <li key={w.id}>
                <span>
                  {w.targetType === 'company' ? (
                    <>
                      <strong>{w.name}</strong> <span className="muted small">company · {w.openJobs} open postings</span>
                    </>
                  ) : (
                    <>
                      <strong>{w.company}</strong> · {w.name}{' '}
                      {w.status === 'CLOSED' && <span className="badge badge-down">closed</span>}{' '}
                      <Link className="small" to={`/jobs/${w.targetId}/diff`}>
                        changes
                      </Link>
                    </>
                  )}
                </span>
                <button type="button" className="ghost small" onClick={() => unwatch.mutate(w.id)}>
                  Unwatch
                </button>
              </li>
            ))}
          </ul>
        </Card>
        <aside className="side">
          <AddWatch />
        </aside>
      </div>
    </>
  )
}
