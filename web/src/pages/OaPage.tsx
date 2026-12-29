import { type FormEvent, useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import {
  type OaProfile,
  type OaReportQuestion,
  PLATFORMS,
  useAddOaReport,
  useDeleteOaReport,
  useOaCompanies,
  useOaProfile,
  useOaReports,
} from '../api/oa'
import { type Difficulty, useProblemTags } from '../api/practice'
import { Card, ErrorBox, Loading, ShareBars } from '../components/common'
import { CompanyInput } from '../components/CompanyInput'
import { num, pct } from '../lib/format'

const TOP_TOPICS = 12
const FEW = 10
const MAX_QUESTIONS = 10
const MAX_TOPICS = 5

const FORMATS: Record<string, string> = {
  algorithm: 'coding',
  'object-oriented-programming': 'object-oriented design',
  'ai-coding': 'AI-assisted coding',
  sql: 'SQL',
  'cs-fundamentals': 'CS fundamentals',
}

const count = (n: number, one: string) => `${num(n)} ${one}${n === 1 ? '' : 's'}`

/** "coding 40, SQL 2", largest first. */
function counts(m: Record<string, number>, names: Record<string, string> = {}): string {
  return Object.entries(m)
    .sort((a, b) => b[1] - a[1])
    .map(([k, n]) => `${names[k] ?? k.replaceAll('-', ' ')} ${n}`)
    .join(', ')
}

function basis(p: OaProfile): string {
  if (!p.known) return 'No reports for this company yet. This is the topic mix over all OAs in the index.'
  if (p.labelled === 0) return 'Its reported questions have no topic labels, so this is the topic mix over all OAs.'
  const n = count(p.labelled, 'coding question')
  if (p.labelled < FEW) return `Only ${n} with topics, so this stays close to the mix over all OAs.`
  return `From ${n} with topics, blended with the mix over all OAs.`
}

function Profile({ p }: { p: OaProfile }) {
  const difficulty = (['easy', 'medium', 'hard'] as Difficulty[])
    .filter((d) => p.difficulty[d])
    .map((d) => `${d} ${p.difficulty[d]}`)
  return (
    <div className="layout-2">
      <Card title={`${p.company}: OA topics`} subtitle={basis(p)}>
        <ShareBars
          rows={p.topics.slice(0, TOP_TOPICS)}
          label={(t) => <Link to={`/practice?tag=${encodeURIComponent(t.tag)}`}>{t.name}</Link>}
          value={(t) => t.share}
          detail={(t) => `all OAs ${pct(t.typical, 0)}`}
        />
        <p className="small muted">
          Estimated share of its OA questions that touch each topic. One question can touch several.
        </p>
      </Card>
      <aside className="side">
        <Card title="What is known">
          <ul className="plain-list">
            <li>{count(p.indexed, 'OA question')} in the public index{p.lastReported && `, latest ${p.lastReported}`}</li>
            <li>{count(p.reports, 'report')} from SkillRadar users</li>
            {Object.keys(p.formats).length > 0 && <li>Kinds: {counts(p.formats, FORMATS)}</li>}
            {difficulty.length > 0 && <li>Difficulty: {difficulty.join(', ')}</li>}
            {Object.keys(p.platforms).length > 0 && <li>Platform: {counts(p.platforms, PLATFORMS)}</li>}
            {p.questions != null && <li>Problems per OA: {p.questions} (median)</li>}
            {p.minutes != null && <li>Time: {p.minutes} min (median)</li>}
          </ul>
          {p.reports === 0 && (
            <p className="small muted">Platform, time and number of problems come from reports only.</p>
          )}
          <p>
            <Link to={`/me/mock?company=${encodeURIComponent(p.company)}`}>Mock exam for {p.company}</Link>
          </p>
          <p className="small muted">
            Index:{' '}
            <a href={p.source.url} target="_blank" rel="noreferrer">
              {p.source.name}
            </a>{' '}
            ({p.source.license}), {p.source.asOf}, reduced to counts per company.
          </p>
        </Card>
      </aside>
    </div>
  )
}

function QuestionRow({
  i,
  q,
  onChange,
  onRemove,
}: {
  i: number
  q: OaReportQuestion
  onChange: (q: OaReportQuestion) => void
  onRemove?: () => void
}) {
  const tags = useProblemTags()
  const names = new Map((tags.data ?? []).map((t) => [t.slug, t.name]))
  const n = i + 1
  return (
    <li>
      <div className="filters">
        <label className="field">
          <span className="field-label">Problem {n} topics</span>
          <select
            value=""
            disabled={q.topics.length >= MAX_TOPICS}
            onChange={(e) => onChange({ ...q, topics: [...q.topics, e.target.value] })}
          >
            <option value="">Add a topic…</option>
            {(tags.data ?? [])
              .filter((t) => !q.topics.includes(t.slug))
              .map((t) => (
                <option key={t.slug} value={t.slug}>
                  {t.name}
                </option>
              ))}
          </select>
        </label>
        <label className="field">
          <span className="field-label">Problem {n} difficulty</span>
          <select
            value={q.difficulty ?? ''}
            onChange={(e) => onChange({ ...q, difficulty: (e.target.value || null) as Difficulty | null })}
          >
            <option value="">Not sure</option>
            <option value="easy">easy</option>
            <option value="medium">medium</option>
            <option value="hard">hard</option>
          </select>
        </label>
        {onRemove && (
          <button type="button" className="ghost small" aria-label={`Remove problem ${n}`} onClick={onRemove}>
            Remove
          </button>
        )}
      </div>
      {q.topics.length > 0 && (
        <div className="button-row">
          {q.topics.map((t) => (
            <button
              key={t}
              type="button"
              className="ghost small"
              aria-label={`Remove ${names.get(t) ?? t} from problem ${n}`}
              onClick={() => onChange({ ...q, topics: q.topics.filter((x) => x !== t) })}
            >
              {names.get(t) ?? t} ×
            </button>
          ))}
        </div>
      )}
    </li>
  )
}

const EMPTY: OaReportQuestion = { topics: [], difficulty: null }

function ReportForm({ initialCompany }: { initialCompany: string }) {
  const add = useAddOaReport()
  const [thisMonth] = useState(() => {
    const d = new Date()
    return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`
  })
  const [company, setCompany] = useState(initialCompany)
  const [takenOn, setTakenOn] = useState(thisMonth)
  const [platform, setPlatform] = useState('unknown')
  const [minutes, setMinutes] = useState('')
  const [questions, setQuestions] = useState<OaReportQuestion[]>([EMPTY])

  const submit = (e: FormEvent) => {
    e.preventDefault()
    add.mutate(
      { company: company.trim(), takenOn, platform, minutes: minutes === '' ? null : Number(minutes), questions },
      {
        onSuccess: () => {
          setQuestions([EMPTY])
          setMinutes('')
        },
      },
    )
  }
  return (
    <Card title="Report an OA you took" subtitle="Labels only. Many OAs ask you not to share their questions, so there is nowhere to type one.">
      <form onSubmit={submit}>
        <div className="filters">
          <CompanyInput label="Company you took it for" value={company} onChange={setCompany} />
          <label className="field">
            <span className="field-label">Month</span>
            <input type="month" required max={thisMonth} value={takenOn} onChange={(e) => setTakenOn(e.target.value)} />
          </label>
          <label className="field">
            <span className="field-label">Platform</span>
            <select value={platform} onChange={(e) => setPlatform(e.target.value)}>
              {Object.entries(PLATFORMS).map(([k, v]) => (
                <option key={k} value={k}>
                  {v}
                </option>
              ))}
            </select>
          </label>
          <label className="field">
            <span className="field-label">Minutes allowed</span>
            <input type="number" min={10} max={600} value={minutes} onChange={(e) => setMinutes(e.target.value)} />
          </label>
        </div>
        <ol className="priority-list">
          {questions.map((q, i) => (
            <QuestionRow
              key={i}
              i={i}
              q={q}
              onChange={(next) => setQuestions(questions.map((x, j) => (j === i ? next : x)))}
              onRemove={questions.length > 1 ? () => setQuestions(questions.filter((_, j) => j !== i)) : undefined}
            />
          ))}
        </ol>
        <div className="button-row">
          <button
            type="button"
            disabled={questions.length >= MAX_QUESTIONS}
            onClick={() => setQuestions([...questions, EMPTY])}
          >
            Add a problem
          </button>
          <button type="submit" className="primary" disabled={add.isPending || company.trim() === ''}>
            Save report
          </button>
        </div>
        {add.isSuccess && (
          <p className="small" role="status">
            Saved. It now counts in {add.data.company}'s profile and in your plan.
          </p>
        )}
        {add.isError && <ErrorBox title="Not saved." error={add.error} />}
      </form>
    </Card>
  )
}

function MyReports() {
  const q = useOaReports()
  const remove = useDeleteOaReport()
  if (!q.data || q.data.length === 0) return null
  return (
    <Card title="Your reports" subtitle="Others only see them added into a company's totals, without your name.">
      <ul className="company-list">
        {q.data.map((r) => (
          <li key={r.id}>
            <span>
              {r.company}{' '}
              <span className="small muted">
                · {r.takenOn} · {count(r.questions.length, 'problem')}
                {r.minutes != null && ` · ${r.minutes} min`}
                {r.platform !== 'unknown' && ` · ${PLATFORMS[r.platform] ?? r.platform}`}
              </span>
            </span>
            <button
              type="button"
              className="ghost small"
              aria-label={`Delete the ${r.company} report of ${r.takenOn}`}
              disabled={remove.isPending}
              onClick={() => remove.mutate(r.id)}
            >
              Delete
            </button>
          </li>
        ))}
      </ul>
      {remove.isError && <ErrorBox title="Not deleted." error={remove.error} />}
    </Card>
  )
}

/** /me/oa?company=: what a company's OAs tend to ask, and the user's own reports. */
export default function OaPage() {
  const [params, setParams] = useSearchParams()
  const company = params.get('company') ?? ''
  const [text, setText] = useState(company)
  const companies = useOaCompanies()
  const profile = useOaProfile(company)
  const show = (name: string) => {
    setText(name)
    setParams(name.trim() ? { company: name.trim() } : {})
  }
  return (
    <>
      <header className="page-head">
        <div>
          <h1>OA profiles</h1>
          <p className="muted">
            What each company's online assessments tend to ask. Your study plan uses these for companies with an OA
            deadline.
          </p>
        </div>
      </header>
      <form
        className="filters"
        onSubmit={(e) => {
          e.preventDefault()
          show(text)
        }}
      >
        <CompanyInput value={text} onChange={setText} placeholder="e.g. Stripe" />
        <button type="submit" className="primary">
          Show
        </button>
      </form>
      <div className="stack">
        {company && profile.isPending && <Loading what="the profile" />}
        {company && profile.isError && <ErrorBox error={profile.error} />}
        {company && profile.data && (
          <div className={profile.isPlaceholderData ? 'stale' : ''}>
            <Profile p={profile.data} />
          </div>
        )}
        {!company && companies.data && companies.data.length > 0 && (
          <Card title="Most reported">
            <div className="button-row">
              {companies.data.slice(0, 20).map((c) => (
                <button key={c.name} type="button" className="ghost small" onClick={() => show(c.name)}>
                  {c.name} ({c.questions})
                </button>
              ))}
            </div>
          </Card>
        )}
        <ReportForm key={company} initialCompany={company} />
        <MyReports />
      </div>
    </>
  )
}
