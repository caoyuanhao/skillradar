import { type DragEvent, useState } from 'react'
import { Link } from 'react-router'
import {
  type Application,
  type AppStatus,
  STATUSES,
  useApplication,
  useApplications,
  useCreateApplication,
  useDeleteApplication,
  useJobSearch,
  useUpdateApplication,
  useWatch,
} from '../api/me'
import { Card, ErrorBox, Loading } from '../components/common'

const COLUMNS: { title: string; statuses: AppStatus[]; drop: AppStatus }[] = [
  { title: 'Wishlist', statuses: ['wishlist'], drop: 'wishlist' },
  { title: 'Applied', statuses: ['applied'], drop: 'applied' },
  { title: 'OA', statuses: ['oa'], drop: 'oa' },
  { title: 'Interview', statuses: ['interview'], drop: 'interview' },
  { title: 'Offer', statuses: ['offer'], drop: 'offer' },
  { title: 'Closed', statuses: ['rejected', 'withdrawn'], drop: 'rejected' },
]

function date(s: string | null) {
  return s ? new Date(s).toLocaleDateString(undefined, { month: 'short', day: 'numeric' }) : null
}

/** <input type="datetime-local"> value from an ISO instant (local time). */
function localInput(iso: string | null): string {
  if (!iso) return ''
  const d = new Date(iso)
  return new Date(d.getTime() - d.getTimezoneOffset() * 60_000).toISOString().slice(0, 16)
}

function CardView({ a, onOpen }: { a: Application; onOpen: () => void }) {
  const update = useUpdateApplication()
  return (
    <li
      className="kcard"
      draggable
      onDragStart={(e) => e.dataTransfer.setData('text/plain', String(a.id))}
    >
      <button type="button" className="kcard-open" onClick={onOpen}>
        <strong>{a.company}</strong>
        <span>{a.title}</span>
      </button>
      <div className="kcard-meta">
        {a.jobStatus === 'CLOSED' && <span className="badge badge-down">posting closed</span>}
        {a.jdChanged && <span className="badge badge-unreachable">JD changed</span>}
        {a.oaDeadline && <span className="small muted">OA due {date(a.oaDeadline)}</span>}
        {a.interviewAt && <span className="small muted">Interview {date(a.interviewAt)}</span>}
      </div>
      <select
        aria-label={`Status of ${a.company} ${a.title}`}
        value={a.status}
        onChange={(e) => update.mutate({ id: a.id, status: e.target.value as AppStatus })}
      >
        {STATUSES.map(([v, t]) => (
          <option key={v} value={v}>
            {t}
          </option>
        ))}
      </select>
    </li>
  )
}

function Detail({ id, onClose }: { id: number; onClose: () => void }) {
  const q = useApplication(id)
  const update = useUpdateApplication()
  const remove = useDeleteApplication()
  const [notes, setNotes] = useState<string | null>(null)
  const [showJd, setShowJd] = useState(false)
  if (!q.data) return null
  const a = q.data.application
  const setDate = (field: 'oaDeadline' | 'interviewAt' | 'appliedAt', v: string) => {
    if (v) update.mutate({ id, [field]: new Date(v).toISOString() })
    else if (a[field]) update.mutate({ id, clear: [field] })
  }

  return (
    <aside className="drawer" aria-label="Application details">
      <div className="drawer-head">
        <div>
          <h2 className="card-title">{a.title}</h2>
          <p className="muted small">
            {a.company}
            {a.url && (
              <>
                {' '}
                ·{' '}
                <a href={a.url} target="_blank" rel="noreferrer noopener">
                  posting
                </a>
              </>
            )}
          </p>
        </div>
        <button type="button" className="ghost" onClick={onClose} aria-label="Close">
          ×
        </button>
      </div>
      <div className="filters">
        <label className="field">
          <span className="field-label">Status</span>
          <select value={a.status} onChange={(e) => update.mutate({ id, status: e.target.value as AppStatus })}>
            {STATUSES.map(([v, t]) => (
              <option key={v} value={v}>
                {t}
              </option>
            ))}
          </select>
        </label>
        <label className="field">
          <span className="field-label">OA deadline</span>
          <input type="datetime-local" defaultValue={localInput(a.oaDeadline)} onBlur={(e) => setDate('oaDeadline', e.target.value)} />
        </label>
        <label className="field">
          <span className="field-label">Interview</span>
          <input type="datetime-local" defaultValue={localInput(a.interviewAt)} onBlur={(e) => setDate('interviewAt', e.target.value)} />
        </label>
      </div>
      <label className="field">
        <span className="field-label">Notes (saved when you leave the box)</span>
        <textarea
          rows={5}
          value={notes ?? a.notes}
          onChange={(e) => setNotes(e.target.value)}
          onBlur={() => notes != null && notes !== a.notes && update.mutate({ id, notes })}
        />
      </label>
      {a.jdChanged && a.jobId && (
        <p className="notice small">
          The posting changed after you applied. <Link to={`/jobs/${a.jobId}/diff`}>See what changed →</Link>
        </p>
      )}
      {q.data.jdSnapshot && (
        <>
          <button type="button" className="link small" onClick={() => setShowJd(!showJd)}>
            {showJd ? 'Hide' : 'Show'} the JD as it was when you applied
          </button>
          {showJd && <pre className="jd">{q.data.jdSnapshot}</pre>}
        </>
      )}
      <h3 className="card-title">Timeline</h3>
      <ol className="timeline small">
        {q.data.events.map((e, i) => (
          <li key={i}>
            {new Date(e.at).toLocaleString()} — {e.fromStatus ? `${e.fromStatus} → ` : 'added as '}
            {e.toStatus}
          </li>
        ))}
      </ol>
      <button
        type="button"
        className="danger small"
        onClick={() => confirm('Remove this application from your board?') && remove.mutate(id, { onSuccess: onClose })}
      >
        Remove from board
      </button>
    </aside>
  )
}

function AddApplication({ onDone }: { onDone: () => void }) {
  const [mode, setMode] = useState<'search' | 'manual'>('search')
  const [q, setQ] = useState('')
  const jobs = useJobSearch(q)
  const create = useCreateApplication()
  const watch = useWatch()
  const [manual, setManual] = useState({ company: '', title: '', url: '' })

  return (
    <Card title="Add an application">
      <div className="segmented" role="radiogroup" aria-label="How to add">
        {(['search', 'manual'] as const).map((m) => (
          <button key={m} type="button" role="radio" aria-checked={mode === m} className={mode === m ? 'on' : ''} onClick={() => setMode(m)}>
            {m === 'search' ? 'Tracked posting' : 'Other posting'}
          </button>
        ))}
      </div>
      {mode === 'search' ? (
        <>
          <label className="field search">
            <span className="field-label">Company and title</span>
            <input type="search" value={q} placeholder="e.g. stripe new grad" onChange={(e) => setQ(e.target.value)} autoFocus />
          </label>
          <ul className="plain-list">
            {jobs.data?.map((j) => (
              <li key={j.id}>
                <span>
                  <strong>{j.company}</strong> · {j.title} <span className="muted small">{j.location}</span>
                </span>
                <span className="button-row">
                  <button type="button" className="ghost small" onClick={() => watch.mutate({ targetType: 'job', targetId: j.id })}>
                    Watch
                  </button>
                  <button type="button" className="small" onClick={() => create.mutate({ jobId: j.id }, { onSuccess: onDone })}>
                    Add
                  </button>
                </span>
              </li>
            ))}
            {jobs.data?.length === 0 && <li className="muted small">No open posting matches.</li>}
          </ul>
        </>
      ) : (
        <form
          onSubmit={(e) => {
            e.preventDefault()
            create.mutate({ ...manual, url: manual.url || undefined }, { onSuccess: onDone })
          }}
        >
          {(['company', 'title', 'url'] as const).map((k) => (
            <label key={k} className="field">
              <span className="field-label">{k === 'url' ? 'Link (optional)' : k[0].toUpperCase() + k.slice(1)}</span>
              <input value={manual[k]} onChange={(e) => setManual({ ...manual, [k]: e.target.value })} required={k !== 'url'} />
            </label>
          ))}
          <button type="submit" className="primary" disabled={!manual.company || !manual.title}>
            Add
          </button>
        </form>
      )}
      {create.isError && <p className="error small" role="alert">{create.error.message}</p>}
    </Card>
  )
}

export default function BoardPage() {
  const apps = useApplications()
  const update = useUpdateApplication()
  const [open, setOpen] = useState<number | null>(null)
  const [adding, setAdding] = useState(false)
  const [over, setOver] = useState<string | null>(null)

  function onDrop(e: DragEvent, status: AppStatus, col: string) {
    e.preventDefault()
    setOver(null)
    const id = Number(e.dataTransfer.getData('text/plain'))
    const a = apps.data?.find((x) => x.id === id)
    if (a && !COLUMNS.find((c) => c.title === col)?.statuses.includes(a.status)) update.mutate({ id, status })
  }

  return (
    <>
      <header className="page-head">
        <div>
          <h1>Applications</h1>
          <p className="muted">Drag cards between columns or use their menu. The JD is saved when you mark one applied.</p>
        </div>
        <button type="button" className="primary" onClick={() => setAdding(!adding)}>
          {adding ? 'Close' : '+ Add application'}
        </button>
      </header>
      {adding && <AddApplication onDone={() => setAdding(false)} />}
      {apps.isPending && <Loading what="applications" />}
      {apps.isError && <ErrorBox error={apps.error} />}
      {apps.data && (
        <div className="kanban">
          {COLUMNS.map((c) => {
            const list = apps.data.filter((a) => c.statuses.includes(a.status))
            return (
              <section
                key={c.title}
                className={`kcol ${over === c.title ? 'over' : ''}`}
                onDragOver={(e) => {
                  e.preventDefault()
                  setOver(c.title)
                }}
                onDragLeave={() => setOver(null)}
                onDrop={(e) => onDrop(e, c.drop, c.title)}
                aria-label={c.title}
              >
                <h2 className="kcol-title">
                  {c.title} <span className="muted">{list.length}</span>
                </h2>
                <ul className="kcards">
                  {list.map((a) => (
                    <CardView key={a.id} a={a} onOpen={() => setOpen(a.id)} />
                  ))}
                </ul>
              </section>
            )
          })}
        </div>
      )}
      {open != null && <Detail key={open} id={open} onClose={() => setOpen(null)} />}
    </>
  )
}
