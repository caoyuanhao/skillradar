import { Link, useSearchParams } from 'react-router'
import {
  type Difficulty,
  PAGE_SIZE,
  type ProblemFilters,
  type ProblemSummary,
  useProblemCompanies,
  useProblemTags,
  useProblems,
} from '../api/practice'
import { useAuth } from '../auth/AuthContext'
import { Card, Loading, Segmented, Select } from '../components/common'

const DIFFICULTIES = [
  ['', 'Any'],
  ['easy', 'Easy'],
  ['medium', 'Medium'],
  ['hard', 'Hard'],
] as const

const KINDS = [
  ['', 'All'],
  ['practice', 'Judge here'],
  ['external', 'LeetCode'],
] as const

const STATUSES = [
  ['', 'Any'],
  ['todo', 'Not tried'],
  ['attempted', 'Attempted'],
  ['solved', 'Solved'],
] as const

export function DifficultyBadge({ d }: { d: Difficulty }) {
  return <span className={`diff diff-${d}`}>{d}</span>
}

const AI_NOTE =
  'Written by a model, then checked before publishing: its solution was stress-tested against a brute force, timed in the judge, and reviewed by a person.'

export function GeneratedBadge() {
  return (
    <span className="badge badge-ai" title={AI_NOTE}>
      AI-generated
    </span>
  )
}

function StatusMark({ s }: { s: ProblemSummary['status'] }) {
  if (s === 'solved') return <span className="mark solved" title="Solved" aria-label="Solved">✓</span>
  if (s === 'attempted') return <span className="mark attempted" title="Attempted" aria-label="Attempted">•</span>
  return <span className="mark" aria-hidden />
}

const NAMES_SHOWN = 3

function Companies({ names }: { names: string[] }) {
  const more = names.length - NAMES_SHOWN
  return (
    <span title={more > 0 ? names.join(', ') : undefined}>
      {names.slice(0, NAMES_SHOWN).join(', ')}
      {more > 0 && ` +${more}`}
    </span>
  )
}

function filtersFrom(p: URLSearchParams): ProblemFilters {
  return {
    tag: p.get('tag') ?? '',
    company: p.get('company') ?? '',
    difficulty: (p.get('difficulty') ?? '') as ProblemFilters['difficulty'],
    kind: (p.get('kind') ?? '') as ProblemFilters['kind'],
    status: (p.get('status') ?? '') as ProblemFilters['status'],
    q: p.get('q') ?? '',
    page: Number(p.get('page') ?? 0) || 0,
  }
}

export default function ProblemsPage() {
  const [params, setParams] = useSearchParams()
  const f = filtersFrom(params)
  const { status: auth } = useAuth()
  const tags = useProblemTags()
  const companies = useProblemCompanies().data ?? []
  const list = useProblems(auth === 'signed-in' ? f : { ...f, status: '' })
  const tagName = new Map(tags.data?.map((t) => [t.slug, t.name]))

  const set = (patch: Partial<ProblemFilters>) => {
    const next = { ...f, page: 0, ...patch }
    const p = new URLSearchParams()
    for (const [k, v] of Object.entries(next)) if (v !== '' && !(k === 'page' && v === 0)) p.set(k, String(v))
    setParams(p, { replace: true })
  }

  const data = list.data
  const pages = data ? Math.max(1, Math.ceil(data.total / PAGE_SIZE)) : 1
  return (
    <>
      <header className="page-head">
        <div>
          <h1>Practice</h1>
          <p className="muted">
            Original problems judged in a sandbox here, plus well-known LeetCode problems by topic (links only).
          </p>
        </div>
      </header>
      <div className="filters">
        <Select
          label="Topic"
          value={f.tag}
          options={[['', 'All topics'], ...(tags.data ?? []).map((t) => [t.slug, `${t.name} (${t.problems})`] as const)]}
          onChange={(tag) => set({ tag })}
        />
        {companies.length > 0 && (
          <Select
            label="Reported at"
            value={f.company}
            options={[['', 'Any company'], ...companies.map((c) => [c.name, `${c.name} (${c.problems})`] as const)]}
            onChange={(company) => set({ company })}
          />
        )}
        <Segmented label="Difficulty" value={f.difficulty} options={DIFFICULTIES} onChange={(d) => set({ difficulty: d as Difficulty | '' })} />
        <Segmented label="Where" value={f.kind} options={KINDS} onChange={(kind) => set({ kind })} />
        {auth === 'signed-in' && <Segmented label="Progress" value={f.status} options={STATUSES} onChange={(status) => set({ status })} />}
        <label className="field search">
          <span className="field-label">Search</span>
          <input type="search" value={f.q} placeholder="Title" onChange={(e) => set({ q: e.target.value })} />
        </label>
      </div>
      <Card>
        {list.isPending && <Loading what="problems" />}
        {list.isError && <p className="error" role="alert">{list.error.message}</p>}
        {data && data.items.length === 0 && <p className="muted small">No problems match these filters.</p>}
        {data && data.items.length > 0 && (
          <table className="rank-table problem-table">
            <thead>
              <tr>
                <th aria-label="Progress" />
                <th>Problem</th>
                <th>Difficulty</th>
                <th>Topics</th>
                {companies.length > 0 && <th className="wide-only">Reported at</th>}
                <th className="wide-only">Where</th>
              </tr>
            </thead>
            <tbody>
              {data.items.map((p) => (
                <tr key={p.id}>
                  <td>
                    <StatusMark s={p.status} />
                  </td>
                  <td>
                    {p.judgeable ? (
                      <>
                        <Link to={`/practice/${p.slug}`}>{p.title}</Link>
                        {p.origin === 'generated' && <> <GeneratedBadge /></>}
                      </>
                    ) : (
                      <a href={p.externalUrl ?? '#'} target="_blank" rel="noreferrer noopener">
                        {p.title} ↗
                      </a>
                    )}
                  </td>
                  <td>
                    <DifficultyBadge d={p.difficulty} />
                  </td>
                  <td className="small muted">{p.tags.map((t) => tagName.get(t) ?? t).join(', ')}</td>
                  {companies.length > 0 && (
                    <td className="small muted wide-only">
                      <Companies names={p.companies} />
                    </td>
                  )}
                  <td className="small muted wide-only">{p.judgeable ? 'Judge here' : (p.sourceLabel ?? 'External')}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
        {data && pages > 1 && (
          <div className="button-row pager">
            <button type="button" className="small" disabled={f.page === 0} onClick={() => set({ page: f.page - 1 })}>
              Previous
            </button>
            <span className="muted small">
              Page {f.page + 1} of {pages} · {data.total} problems
            </span>
            <button type="button" className="small" disabled={f.page + 1 >= pages} onClick={() => set({ page: f.page + 1 })}>
              Next
            </button>
          </div>
        )}
      </Card>
    </>
  )
}
