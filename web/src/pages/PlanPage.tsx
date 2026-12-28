import { Link } from 'react-router'
import {
  type PlanDay,
  type PlanItem,
  useMarkDone,
  useProblemTags,
  useSaveStudySettings,
  useStudyPlan,
} from '../api/practice'
import { Card, ErrorBox, Loading } from '../components/common'
import { dayLabel, pct } from '../lib/format'
import { DifficultyBadge } from './ProblemsPage'

const BUDGETS = [30, 45, 60, 90, 120, 180]
const DAYS = 7 // without deadlines

function Item({ it, tagName }: { it: PlanItem; tagName: (slug: string) => string }) {
  const markDone = useMarkDone()
  const title = it.judgeable ? (
    <Link to={`/practice/${it.slug}`}>{it.title}</Link>
  ) : (
    <a href={it.externalUrl ?? '#'} target="_blank" rel="noreferrer">
      {it.title}
    </a>
  )
  if (it.kind === 'review') {
    return (
      <li>
        <div className="priority-head">
          <span className="tag">Review</span> {title} <DifficultyBadge d={it.difficulty} />
          <span className="grow" />
          <span className="small muted">{it.minutes} min</span>
        </div>
        <p className="small muted why">Solve it again from scratch to stretch the gap before the next review.</p>
      </li>
    )
  }
  const why = [
    it.mastery != null && `${tagName(it.tags[0])} is at ${pct(it.mastery, 0)}`,
    it.expected != null && `${pct(it.expected, 0)} predicted chance`,
    it.forCompanies.length > 0 && `for ${it.forCompanies.join(', ')}`,
  ].filter(Boolean)
  return (
    <li>
      <div className="priority-head">
        {title} <DifficultyBadge d={it.difficulty} />
        {!it.judgeable && <span className="small muted">{it.sourceLabel}</span>}
        <span className="grow" />
        {!it.judgeable && (
          <button
            type="button"
            className="ghost small"
            disabled={markDone.isPending}
            onClick={() => markDone.mutate({ slug: it.slug, done: true })}
          >
            Mark done
          </button>
        )}
        <span className="small muted">{it.minutes} min</span>
      </div>
      <p className="small muted why">
        {it.tags.map(tagName).join(' · ')} — {why.join(' · ')}
      </p>
    </li>
  )
}

function DayCard({ d, today, tagName }: { d: PlanDay; today: string; tagName: (slug: string) => string }) {
  return (
    <Card
      title={
        <>
          {dayLabel(d.date, today)}
          {d.deadlines.map((x) => (
            <span key={x.applicationId}>
              {' '}
              <span className="badge badge-down" title={x.title}>
                {x.company} OA
              </span>
            </span>
          ))}
        </>
      }
      subtitle={`${d.minutes} of ${d.capacity} min`}
    >
      {d.items.length === 0 ? (
        <p className="small muted">Nothing planned.</p>
      ) : (
        <ol className="priority-list">
          {d.items.map((it) => (
            <Item key={`${it.kind}-${it.problemId}`} it={it} tagName={tagName} />
          ))}
        </ol>
      )}
    </Card>
  )
}

export default function PlanPage() {
  const plan = useStudyPlan(DAYS)
  const tags = useProblemTags()
  const save = useSaveStudySettings()
  const names = new Map((tags.data ?? []).map((t) => [t.slug, t.name]))
  const tagName = (slug: string) => names.get(slug) ?? slug
  const p = plan.data
  const last = p?.deadlines.at(-1)

  return (
    <>
      <header className="page-head">
        <div>
          <h1>Study plan</h1>
          <p className="muted">
            {p && last
              ? `Day by day until your last OA (${last.company}, ${dayLabel(last.date, p.today)}).`
              : 'The next 7 days. Add an OA deadline on the Applications board and the plan works toward it.'}
          </p>
        </div>
      </header>
      {plan.isPending && <Loading what="your plan" />}
      {plan.isError && <ErrorBox error={plan.error} />}
      {p && (
        <div className="layout-2">
          <div className={`stack ${plan.isFetching ? 'stale' : ''}`}>
            {p.days.map((d) => (
              <DayCard key={d.date} d={d} today={p.today} tagName={tagName} />
            ))}
          </div>
          <aside className="side">
            <Card title="Budget">
              <label className="field">
                <span className="field-label">Minutes a day</span>
                <select
                  value={p.dailyMinutes}
                  disabled={save.isPending}
                  onChange={(e) => save.mutate({ dailyMinutes: Number(e.target.value) })}
                >
                  {[...new Set([...BUDGETS, p.dailyMinutes])]
                    .sort((a, b) => a - b)
                    .map((m) => (
                      <option key={m} value={m}>
                        {m} min
                      </option>
                    ))}
                </select>
              </label>
              <p className="small muted">
                {p.newProblems} new problems and {p.reviews} reviews planned · {p.candidatesLeft} unsolved problems
                left in the bank
              </p>
              {p.unplacedReviews > 0 && (
                <p className="notice small">
                  {p.unplacedReviews} reviews don't fit in your budget before the plan ends.
                </p>
              )}
            </Card>
            {p.deadlines.length > 0 && (
              <Card title="Deadlines">
                <ul className="plain-list">
                  {p.deadlines.map((x) => (
                    <li key={x.applicationId}>
                      {x.company} <span className="small muted">· {x.title} · {dayLabel(x.date, p.today)}</span>
                    </li>
                  ))}
                </ul>
                <p className="small muted">
                  From the <Link to="/board">Applications</Link> board: wishlist, applied or OA cards with a deadline.
                </p>
              </Card>
            )}
            <Card title="How this is planned">
              <ul className="notes">
                <li>
                  <strong>Reviews first</strong>: due reviews take the start of each day, most overdue first.
                </li>
                <li>
                  <strong>Weak topics next</strong>: the lower your <Link to="/me/progress">rating</Link> in a topic,
                  the higher its problems rank; sooner deadlines count more.
                </li>
                <li>
                  <strong>Hard but doable</strong>: within a topic, problems you have about a 60% chance of solving
                  come first.
                </li>
                <li>
                  <strong>Spread</strong>: each problem already planned in a topic makes the next one rank lower.
                </li>
                <li>
                  It is recomputed on every visit, so each judged submission and each board change reshapes it.
                </li>
              </ul>
              {p.uniformTopics && p.deadlines.length > 0 && (
                <p className="small muted">
                  Every topic counts the same: no company OA profiles are loaded.
                </p>
              )}
              {p.oaBasis.length > 0 && (
                <>
                  <p className="small muted">Topics are weighed by what each company's OAs tend to ask:</p>
                  <ul className="notes">
                    {p.oaBasis.map((b) => (
                      <li key={b.company}>
                        <Link to={`/me/oa?company=${encodeURIComponent(b.company)}`}>{b.company}</Link>:{' '}
                        {b.labelled === 0
                          ? 'no topics reported, so the mix over all OAs'
                          : `${b.labelled} reported ${b.labelled === 1 ? 'question' : 'questions'}, blended with all OAs`}
                      </li>
                    ))}
                  </ul>
                </>
              )}
            </Card>
          </aside>
        </div>
      )}
    </>
  )
}
