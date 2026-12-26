import { useState } from 'react'
import { Link } from 'react-router'
import { type Review, type TagMastery, useMastery, useReviews } from '../api/practice'
import { Card, ErrorBox, Loading } from '../components/common'
import { pct } from '../lib/format'
import { DifficultyBadge } from './ProblemsPage'

const UPCOMING_DAYS = 7

function dueText(r: Review, today: string): string {
  if (r.dueOn <= today) return 'due today'
  const days = Math.round((Date.parse(r.dueOn) - Date.parse(today)) / 86_400_000)
  return days === 1 ? 'tomorrow' : `in ${days} days`
}

function TagRow({ t }: { t: TagMastery }) {
  return (
    <li>
      <div className="priority-head">
        <Link to={`/practice?tag=${encodeURIComponent(t.tag)}`}>{t.name}</Link>
        <span className="grow" />
        <span className="small muted">
          {t.solved} solved / {t.attempts} {t.attempts === 1 ? 'attempt' : 'attempts'} · rating {Math.round(t.rating)}
        </span>
      </div>
      <span className="bar-track" title={`${pct(t.mastery, 0)} predicted chance on a medium problem`}>
        <span className="bar-fill" style={{ width: `${t.mastery * 100}%` }} />
      </span>
      <p className="small muted why">{pct(t.mastery, 0)} predicted chance on a medium problem</p>
    </li>
  )
}

function ReviewList({ items, today }: { items: Review[]; today: string }) {
  return (
    <ul className="plain-list">
      {items.map((r) => (
        <li key={r.problemId}>
          <Link to={`/practice/${r.slug}`}>{r.title}</Link> <DifficultyBadge d={r.difficulty} />
          <span className="small muted">
            {' '}
            · {dueText(r, today)} · review {r.reviews + 1}
          </span>
        </li>
      ))}
    </ul>
  )
}

export default function ProgressPage() {
  const m = useMastery()
  const reviews = useReviews(UPCOMING_DAYS)
  const [today] = useState(() => new Date().toISOString().slice(0, 10)) // the API's dates are UTC too

  const tried = (m.data?.tags ?? []).filter((t) => t.attempts > 0).sort((a, b) => a.mastery - b.mastery)
  const untried = (m.data?.tags ?? []).filter((t) => t.attempts === 0)
  const due = (reviews.data ?? []).filter((r) => r.dueOn <= today)
  const upcoming = (reviews.data ?? []).filter((r) => r.dueOn > today)

  return (
    <>
      <header className="page-head">
        <div>
          <h1>Practice progress</h1>
          <p className="muted">
            Topic ratings from your judged submissions, and solved problems coming back for review.
          </p>
        </div>
      </header>
      {m.isPending && <Loading what="progress" />}
      {m.isError && <ErrorBox error={m.error} />}
      {m.data && (
        <>
          <div className="tiles">
            <div className="tile">
              <span className="tile-label">Problems solved</span>
              <span className="tile-value">{m.data.solved}</span>
              <span className="tile-note muted">{m.data.attempted} tried, not solved yet</span>
            </div>
            <div className="tile">
              <span className="tile-label">Reviews due today</span>
              <span className="tile-value">{m.data.reviewsDue}</span>
              <span className="tile-note muted">{upcoming.length} more this week</span>
            </div>
            <div className="tile">
              <span className="tile-label">Topics tried</span>
              <span className="tile-value">{tried.length}</span>
              <span className="tile-note muted">of {m.data.tags.length}</span>
            </div>
          </div>
          <div className="layout-2">
            <Card title="Topics, weakest first">
              {tried.length === 0 ? (
                <p className="muted">
                  Nothing rated yet. <Link to="/practice">Solve a problem</Link> and its topics appear here.
                </p>
              ) : (
                <ol className="priority-list">
                  {tried.map((t) => (
                    <TagRow key={t.tag} t={t} />
                  ))}
                </ol>
              )}
              {untried.length > 0 && (
                <p className="small muted">
                  Not tried yet:{' '}
                  {untried.map((t, i) => (
                    <span key={t.tag}>
                      {i > 0 && ', '}
                      <Link to={`/practice?tag=${encodeURIComponent(t.tag)}`}>{t.name}</Link>
                    </span>
                  ))}
                </p>
              )}
            </Card>
            <aside className="side">
              <Card title="Review queue">
                {reviews.isPending && <Loading what="reviews" />}
                {reviews.isError && <ErrorBox error={reviews.error} />}
                {reviews.data && due.length === 0 && <p className="muted small">Nothing due today.</p>}
                {due.length > 0 && <ReviewList items={due} today={today} />}
                {upcoming.length > 0 && (
                  <>
                    <h4 className="small muted">Next {UPCOMING_DAYS} days</h4>
                    <ReviewList items={upcoming} today={today} />
                  </>
                )}
              </Card>
              <Card title="How this works">
                <ul className="notes">
                  <li>
                    <strong>Rating</strong>: each topic starts at 1200 and moves after every judged attempt, by more when
                    the result is a surprise. Problems have ratings too (easy 1100, medium 1400, hard 1700).
                  </li>
                  <li>
                    <strong>Only counts once</strong>: attempts up to your first accepted answer move the rating; later
                    resubmissions don't, and compile errors never do.
                  </li>
                  <li>
                    <strong>Reviews</strong>: a solved problem comes back after 1 day, then 6, then at growing gaps
                    (SM-2). Solve it again when due to stretch the gap; fail and it resets to 1 day.
                  </li>
                </ul>
              </Card>
            </aside>
          </div>
        </>
      )}
    </>
  )
}
