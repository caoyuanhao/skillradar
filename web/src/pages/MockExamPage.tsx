import { useState } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router'
import { useOaProfile } from '../api/oa'
import {
  type Exam,
  type ExamProblem,
  useActiveExam,
  useCompanyProblems,
  useExam,
  useExams,
  useFinishExam,
  useProblemTags,
  useStartExam,
} from '../api/practice'
import { Card, ErrorBox, Loading } from '../components/common'
import { CompanyInput } from '../components/CompanyInput'
import { ExamClock } from '../components/ExamClock'
import { clock, pct } from '../lib/format'
import { DifficultyBadge } from './ProblemsPage'

const QUESTIONS = [1, 2, 3, 4]
const MINUTES = [30, 45, 60, 70, 75, 90, 120]

function when(iso: string): string {
  return new Date(iso).toLocaleString('en-US', { month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' })
}

function ProblemState({ p }: { p: ExamProblem }) {
  if (p.pending > 0) return <span className="small muted">judging…</span>
  if (p.attempts === 0) return <span className="small muted">not tried</span>
  return (
    <span className={p.solved ? 'verdict ok' : 'small'}>
      {p.points} / 100{p.total != null && ` · ${p.passed}/${p.total} tests`}
    </span>
  )
}

function ActiveExam({ exam, fetchedAt }: { exam: Exam; fetchedAt: number }) {
  const finish = useFinishExam()
  const [sure, setSure] = useState(false)
  return (
    <>
      <header className="page-head">
        <div>
          <h1>
            Mock exam · <ExamClock exam={exam} fetchedAt={fetchedAt} /> left
          </h1>
          <p className="muted">
            {exam.company && `For ${exam.company}. `}
            {exam.problems.length} problems, easiest first. Each scores by the share of tests your best submission
            passes. Submissions made before time is up count.
          </p>
        </div>
      </header>
      <div className="layout-2">
        <Card>
          <ol className="priority-list">
            {exam.problems.map((p) => (
              <li key={p.problemId}>
                <div className="priority-head">
                  <Link to={`/practice/${p.slug}`}>{p.title}</Link> <DifficultyBadge d={p.difficulty} />
                  <span className="grow" />
                  <ProblemState p={p} />
                </div>
              </li>
            ))}
          </ol>
        </Card>
        <aside className="side">
          <Card title="Finish">
            <p className="small muted">The exam ends by itself when time is up. Finish early if you are done.</p>
            {sure ? (
              <div className="button-row">
                <button type="button" className="primary" disabled={finish.isPending} onClick={() => finish.mutate(exam.id)}>
                  Finish now
                </button>
                <button type="button" onClick={() => setSure(false)}>
                  Keep going
                </button>
              </div>
            ) : (
              <button type="button" onClick={() => setSure(true)}>
                Finish exam…
              </button>
            )}
            {finish.isError && <ErrorBox title="Not finished." error={finish.error} />}
          </Card>
        </aside>
      </div>
    </>
  )
}

function Report({ exam }: { exam: Exam }) {
  const used = exam.finishedAt ? (Date.parse(exam.finishedAt) - Date.parse(exam.startedAt)) / 1000 : 0
  return (
    <>
      <header className="page-head">
        <div>
          <p className="small">
            <Link to="/me/mock">← Mock exams</Link>
          </p>
          <h1>Mock exam report</h1>
          <p className="muted">
            {exam.company && `${exam.company} · `}
            {when(exam.startedAt)} · {clock(used)} of {exam.minutes} min used
          </p>
        </div>
      </header>
      <div className="tiles">
        <div className="tile">
          <span className="tile-label">Score</span>
          <span className="tile-value">
            {exam.score} / {exam.maxScore}
          </span>
          <span className="tile-note muted">partial credit per test</span>
        </div>
        <div className="tile">
          <span className="tile-label">Solved</span>
          <span className="tile-value">
            {exam.solved} / {exam.problems.length}
          </span>
          <span className="tile-note muted">all tests passed</span>
        </div>
      </div>
      <div className="layout-2">
        <Card title="Problems">
          <table className="rank-table">
            <thead>
              <tr>
                <th>Problem</th>
                <th className="num">Points</th>
                <th className="num">Tests</th>
                <th className="num">Submissions</th>
                <th className="num">Solved after</th>
              </tr>
            </thead>
            <tbody>
              {exam.problems.map((p) => (
                <tr key={p.problemId}>
                  <td>
                    <Link to={`/practice/${p.slug}`}>{p.title}</Link> <DifficultyBadge d={p.difficulty} />
                  </td>
                  <td className="num">{p.points}</td>
                  <td className="num">{p.total != null ? `${p.passed}/${p.total}` : '—'}</td>
                  <td className="num">
                    {p.attempts}
                    {p.pending > 0 && ` (${p.pending} judging)`}
                  </td>
                  <td className="num">{p.solvedAfterSeconds != null ? clock(p.solvedAfterSeconds) : '—'}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </Card>
        <aside className="side">
          <Card title="Topics now">
            <ul className="plain-list">
              {exam.topics.map((t) => (
                <li key={t.tag}>
                  {t.name} <span className="small muted">· {pct(t.mastery, 0)} on a medium problem</span>
                </li>
              ))}
            </ul>
            <p className="small muted">
              Exam submissions update your <Link to="/me/progress">topic ratings</Link> like any other; unsolved
              problems stay in your <Link to="/me/plan">study plan</Link>.
            </p>
          </Card>
        </aside>
      </div>
    </>
  )
}

function StartForm() {
  const tags = useProblemTags()
  const start = useStartExam()
  const [questions, setQuestions] = useState(2)
  const [minutes, setMinutes] = useState(60)
  const [focus, setFocus] = useState('')
  const [params] = useSearchParams()
  const [company, setCompany] = useState(params.get('company') ?? '')
  const [checked, setChecked] = useState(company) // looked up once typing pauses at a blur or Enter
  const profile = useOaProfile(checked).data
  const own = useCompanyProblems(checked).data ?? 0
  const [onlyOwn, setOnlyOwn] = useState(false)
  const real = checked.trim() !== '' && profile && (profile.questions != null || profile.minutes != null)
  return (
    <Card title="New mock exam">
      <div className="filters">
        <label className="field">
          <span className="field-label">Problems</span>
          <select value={questions} onChange={(e) => setQuestions(Number(e.target.value))}>
            {QUESTIONS.map((n) => (
              <option key={n} value={n}>
                {n}
              </option>
            ))}
          </select>
        </label>
        <label className="field">
          <span className="field-label">Time</span>
          <select value={minutes} onChange={(e) => setMinutes(Number(e.target.value))}>
            {MINUTES.map((m) => (
              <option key={m} value={m}>
                {m} min
              </option>
            ))}
          </select>
        </label>
        <label className="field">
          <span className="field-label">Topics</span>
          <select value={focus} onChange={(e) => setFocus(e.target.value)}>
            <option value="">Your weakest topics</option>
            {(tags.data ?? []).map((t) => (
              <option key={t.slug} value={t.slug}>
                {t.name}
              </option>
            ))}
          </select>
        </label>
        <div
          onBlur={() => {
            if (company !== checked) setOnlyOwn(false)
            setChecked(company)
          }}
        >
          <CompanyInput label="For a company (optional)" value={company} onChange={setCompany} placeholder="e.g. Stripe" />
        </div>
      </div>
      {real && (
        <p className="small notice">
          Reported {profile.company} OAs: {profile.questions != null && `${profile.questions} problems`}
          {profile.questions != null && profile.minutes != null && ', '}
          {profile.minutes != null && `${profile.minutes} min`} (median of {profile.reports}).
        </p>
      )}
      {own > 0 && (
        <label className="small check-line">
          <input type="checkbox" checked={onlyOwn} onChange={(e) => setOnlyOwn(e.target.checked)} />
          <span>
            Only problems reported at {checked.trim()} ({own} in the bank)
          </span>
        </label>
      )}
      <p className="small muted">
        Unsolved problems you haven't seen, picked for your weakest topics (or the one you choose) and ordered easy to
        hard. With a company, topics its <Link to="/me/oa">OAs ask more often</Link> count more. The clock starts when you press Start.
      </p>
      <button
        type="button"
        className="primary"
        disabled={start.isPending}
        onClick={() =>
          start.mutate({
            questions,
            minutes,
            focus: focus ? [focus] : [],
            ...(company.trim() && { company: company.trim() }),
            ...(own > 0 && onlyOwn && { onlyCompany: true }),
          })
        }
      >
        Start
      </button>
      {start.isError && <ErrorBox title="Not started." error={start.error} />}
    </Card>
  )
}

function History() {
  const q = useExams()
  const done = (q.data ?? []).filter((e) => e.status === 'finished')
  if (done.length === 0) return null
  return (
    <Card title="Past exams">
      <table className="rank-table">
        <thead>
          <tr>
            <th>Started</th>
            <th className="num">Solved</th>
            <th className="num">Score</th>
          </tr>
        </thead>
        <tbody>
          {done.map((e) => (
            <tr key={e.id}>
              <td>
                <Link to={`/me/mock/${e.id}`}>{when(e.startedAt)}</Link>{' '}
                <span className="small muted">· {e.minutes} min{e.company && ` · ${e.company}`}</span>
              </td>
              <td className="num">
                {e.solved} / {e.questions}
              </td>
              <td className="num">
                {e.score} / {e.maxScore}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </Card>
  )
}

/** /me/mock: the exam in progress, or a form to start one and past results. */
export default function MockExamsPage() {
  const active = useActiveExam()
  if (active.isPending) return <Loading what="mock exams" />
  if (active.isError) return <ErrorBox error={active.error} />
  if (active.data) return <ActiveExam exam={active.data} fetchedAt={active.dataUpdatedAt} />
  return (
    <>
      <header className="page-head">
        <div>
          <h1>Mock exams</h1>
          <p className="muted">Timed sets of unsolved problems, scored like an online assessment.</p>
        </div>
      </header>
      <div className="stack">
        <StartForm />
        <History />
      </div>
    </>
  )
}

/** /me/mock/:id: a past exam's report (or the live view if it is still running). */
export function MockExamReportPage() {
  const { id = '' } = useParams()
  const navigate = useNavigate()
  const q = useExam(Number(id))
  if (q.isPending) return <Loading what="the exam" />
  if (q.isError) return <ErrorBox error={q.error} />
  if (q.data.status === 'active') {
    void navigate('/me/mock', { replace: true })
    return null
  }
  return <Report exam={q.data} />
}
