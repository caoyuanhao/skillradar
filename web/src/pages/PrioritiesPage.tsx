import { useState } from 'react'
import { Link } from 'react-router'
import { type Priority, usePreferences, usePriorities, useSetSkill } from '../api/me'
import { CATEGORIES, FAMILIES, LEVELS, type Family, type Level, familyLabel, levelLabel } from '../api/trends'
import { Card, ErrorBox, Loading, Select } from '../components/common'
import { pct } from '../lib/format'

function growthText(p: Priority, weeks: number): string {
  const r = p.growth.relativeChange
  if (r == null || weeks === 0) return 'no trend yet'
  if (Math.abs(r) < 0.03) return `steady over ${weeks} weeks`
  return `${r > 0 ? 'rising' : 'falling'} ${Math.abs(r * 100).toFixed(0)}% over ${weeks} weeks`
}

function Why({ p, slice, weeks }: { p: Priority; slice: string; weeks: number }) {
  return (
    <p className="small muted why">
      In {pct(p.demand.share)} of {slice} roles ({pct(p.demand.requiredShare, 0)} require it)
      {p.adjacency.via && (
        <>
          {' '}
          · {pct(p.adjacency.p, 0)} of roles asking for your {p.adjacency.via} also ask for it
        </>
      )}
      {' '}· {growthText(p, weeks)}
    </p>
  )
}

export default function PrioritiesPage() {
  const prefs = usePreferences()
  const [family, setFamily] = useState<Family | undefined>()
  const [level, setLevel] = useState<Level | undefined>()
  const f = family ?? prefs.data?.family
  const l = level ?? prefs.data?.level
  const q = usePriorities(f, l)
  const setSkill = useSetSkill()

  const top = Math.max(...(q.data?.items.map((i) => i.score) ?? [0]), 0.0001)
  const slice = q.data ? `${familyLabel(q.data.family).toLowerCase()} · ${levelLabel(q.data.level).toLowerCase()}` : ''

  return (
    <>
      <header className="page-head">
        <div>
          <h1>What to learn next</h1>
          <p className="muted">
            Ranked by demand in your target role, how close each skill sits to the ones you have, and its trend.
          </p>
        </div>
      </header>
      {f && l && (
        <div className="filters">
          <Select label="Job family" value={f} options={FAMILIES} onChange={setFamily} />
          <Select label="Level" value={l} options={LEVELS} onChange={setLevel} />
        </div>
      )}
      {q.isPending && <Loading what="priorities" />}
      {q.isError && <ErrorBox error={q.error} />}
      {q.data && (
        <div className="layout-2">
          <Card className={q.isFetching ? 'stale' : ''}>
            {q.data.known === 0 && (
              <p className="notice small">
                You have no skills yet, so this is plain market demand. <Link to="/me">Add your résumé</Link> to make it
                personal.
              </p>
            )}
            <ol className="priority-list">
              {q.data.items.map((p) => (
                <li key={p.id}>
                  <div className="priority-head">
                    <Link to={`/skills/${p.id}`}>{p.name}</Link>
                    <span className="tag">{CATEGORIES[p.category] ?? p.category}</span>
                    <span className="grow" />
                    <button
                      type="button"
                      className="ghost small"
                      title="Add to your skills"
                      onClick={() => setSkill.mutate({ id: p.id, have: true })}
                    >
                      I know this
                    </button>
                  </div>
                  <span className="bar-track">
                    <span className="bar-fill" style={{ width: `${(p.score / top) * 100}%` }} />
                  </span>
                  <Why p={p} slice={slice} weeks={q.data.growthWeeks} />
                </li>
              ))}
            </ol>
          </Card>
          <aside className="side">
            <Card title="How this is ranked">
              <ul className="notes">
                <li>
                  <strong>Demand</strong>: share of {slice} roles naming the skill, weighted up when it is a requirement
                  rather than a duty.
                </li>
                <li>
                  <strong>Closeness</strong>: of the roles that ask for a skill you have, the share that also ask for
                  this one. Skills next to your stack rank higher.
                </li>
                <li>
                  <strong>Trend</strong>: the family-wide weekly trend, a mild ×0.74–1.35, discounted when noisy.
                </li>
              </ul>
              <p className="small muted">
                Based on {q.data.known} skills you have · week of {q.data.week}
              </p>
            </Card>
          </aside>
        </div>
      )}
    </>
  )
}
