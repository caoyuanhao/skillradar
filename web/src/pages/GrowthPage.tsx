import { Link } from 'react-router'
import {
  CATEGORIES,
  FAMILIES,
  LEVELS,
  type Family,
  type GrowthDirection,
  type GrowthResult,
  type Level,
  useGrowth,
} from '../api/trends'
import { Card, ErrorBox, Loading, Segmented, Select } from '../components/common'
import { Sparkline } from '../components/Sparkline'
import { num, pct, pp } from '../lib/format'
import { useSlice } from '../lib/useSlice'

const METHODS = [
  ['ADJUSTED', 'Family-mix adjusted'],
  ['RAW', 'Raw share'],
] as const

const MIN_ROLES = [
  ['30', '30+ roles'],
  ['100', '100+ roles'],
  ['300', '300+ roles'],
] as const

function GrowthTable({ g }: { g: GrowthResult }) {
  if (g.skills.length === 0) return <p className="small muted">No skill in this slice meets the minimum.</p>
  return (
    <table className="rank-table growth-table">
      <thead>
        <tr>
          <th>Skill</th>
          <th>Weekly share</th>
          <th className="num">Share</th>
          <th className="num" title="Fitted change over the window (slope × weeks)">
            Change
          </th>
          <th className="num" title="R² of a straight-line fit: near 1 = steady move, low = noisy">
            Fit
          </th>
        </tr>
      </thead>
      <tbody>
        {g.skills.map((s) => (
          <tr key={s.id}>
            <td>
              <Link to={`/skills/${s.id}`}>{s.name}</Link>
              <span className="tag">{CATEGORIES[s.category] ?? s.category}</span>
            </td>
            <td>
              <Sparkline points={s.points} labels={g.weeks ?? undefined} />
            </td>
            <td className="num">
              {pct(s.firstShare)} → {pct(s.lastShare)}
              <span className="tag">{num(s.lastRoles)} roles</span>
            </td>
            <td className="num">{pp(s.change, 2)}</td>
            <td className={`num ${s.r2 != null && s.r2 < 0.6 ? 'muted' : ''}`}>{s.r2 == null ? '—' : s.r2.toFixed(2)}</td>
          </tr>
        ))}
      </tbody>
    </table>
  )
}

function Column({
  title,
  direction,
  family,
  level,
  adjusted,
  minRoles,
}: {
  title: string
  direction: GrowthDirection
  family: Family
  level: Level
  adjusted: boolean
  minRoles: number
}) {
  const q = useGrowth(family, level, { direction, adjusted, limit: 15, minRoles })
  return (
    <Card title={title} className={q.isPlaceholderData ? 'stale' : ''}>
      {q.isPending && <Loading what="growth" />}
      {q.isError && <ErrorBox error={q.error} />}
      {q.data && q.data.status === 'ok' && <GrowthTable g={q.data} />}
    </Card>
  )
}

export default function GrowthPage() {
  const { pick, family, level, set } = useSlice()
  const method = pick('method', METHODS, 'ADJUSTED')
  const minRoles = pick('min', MIN_ROLES, '100')
  const adjusted = family === 'TECH' && method === 'ADJUSTED'
  const probe = useGrowth(family, level, { adjusted, limit: 1, minRoles: Number(minRoles) })
  const g = probe.data

  return (
    <>
      <header className="page-head">
        <div>
          <h1>Rising and falling skills</h1>
          <p className="muted">
            Skills ranked by the slope of their weekly share of open roles
            {g?.weeks && g.weeks.length > 0 && (
              <>
                {' '}
                · {g.weeks.length} full weeks, {g.weeks[0]} to {g.weeks.at(-1)}
              </>
            )}
          </p>
        </div>
      </header>

      <div className="filters">
        <Select label="Job family" value={family} options={FAMILIES} onChange={(v) => set('family', v, 'TECH')} />
        <Select label="Level" value={level} options={LEVELS} onChange={(v) => set('level', v, 'ALL')} />
        {family === 'TECH' && (
          <Segmented label="Share" value={method} options={METHODS} onChange={(v) => set('method', v, 'ADJUSTED')} />
        )}
        <Select label="Minimum size" value={minRoles} options={MIN_ROLES} onChange={(v) => set('min', v, '100')} />
      </div>

      {probe.isPending && <Loading what="growth" />}
      {probe.isError && <ErrorBox error={probe.error} />}
      {g && g.status !== 'ok' && (
        <Card className="notice" title="Not enough history yet">
          <p className="small">
            Needs {g.needed} full weeks of snapshots; {g.fullWeeks} so far.
          </p>
        </Card>
      )}
      {g && g.status === 'ok' && (
        <>
          <div className="layout-2 even">
            <Column title="Rising" direction="UP" family={family} level={level} adjusted={adjusted} minRoles={Number(minRoles)} />
            <Column title="Falling" direction="DOWN" family={family} level={level} adjusted={adjusted} minRoles={Number(minRoles)} />
          </div>
          <Card title="How to read this">
            <ul className="notes">
              <li>
                Change is the fitted change in share over the window, in percentage points. With only a few weeks,
                moves of a few tenths of a point are within normal week-to-week churn: trust steady moves (fit near 1)
                more than large noisy ones.
              </li>
              {family === 'TECH' && (
                <li>
                  {adjusted
                    ? 'Family-mix adjusted: each family’s own share, weighted by that family’s average weight over the window, so a shift in which families are hiring (say, more hardware roles) does not show up as a change in skill demand.'
                    : 'Raw share: the share of all tech roles. Changes in the mix of families (software vs. hardware) show up here as skill changes.'}
                </li>
              )}
              <li>
                Collection pauses when the collecting machine sleeps; each week’s snapshot still covers every role open
                at any time that week.
              </li>
            </ul>
          </Card>
        </>
      )}
    </>
  )
}
