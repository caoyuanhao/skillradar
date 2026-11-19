import { Link, useParams } from 'react-router'
import {
  CartesianGrid,
  Legend,
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts'
import { FAMILIES, LEVELS, familyLabel, levelLabel, useSkill, type RelatedSkill } from '../api/trends'
import { Card, ErrorBox, Loading, Select, ShareBars } from '../components/common'
import { num, pct } from '../lib/format'
import { useSlice } from '../lib/useSlice'

const SERIES = [
  { key: 'open', name: 'Open roles', color: 'var(--series-1)' },
  { key: 'new', name: 'New roles', color: 'var(--series-2)' },
] as const

type Point = { week: string; open?: number; new?: number; openRoles?: number; newRoles?: number }

function SeriesChart({ points }: { points: Point[] }) {
  // Direct end labels only when the two lines end apart; otherwise they would
  // collide, and the legend + tooltip carry identity on their own.
  const last = points.at(-1)
  const top = Math.max(...points.flatMap((p) => [p.open ?? 0, p.new ?? 0]), 0.0001)
  const collide = last?.open != null && last?.new != null && Math.abs(last.open - last.new) / top <= 0.12
  const endLabels = !collide
  return (
    <div className="chart" role="img" aria-label="Weekly share of roles mentioning the skill">
      <ResponsiveContainer width="100%" height={240}>
        <LineChart data={points} margin={{ top: 12, right: 72, bottom: 4, left: 0 }}>
          <CartesianGrid stroke="var(--grid)" vertical={false} />
          <XAxis dataKey="week" stroke="var(--axis)" tick={{ fill: 'var(--muted)', fontSize: 12 }} tickLine={false} />
          <YAxis
            stroke="var(--axis)"
            tick={{ fill: 'var(--muted)', fontSize: 12 }}
            tickLine={false}
            axisLine={false}
            width={48}
            tickFormatter={(v: number) => pct(v, Number.isInteger(Math.round(v * 1000) / 10) ? 0 : 1)}
            domain={[0, 'auto']}
          />
          <Tooltip
            cursor={{ stroke: 'var(--axis)' }}
            contentStyle={{ background: 'var(--surface)', border: '1px solid var(--border)', borderRadius: 8 }}
            labelStyle={{ color: 'var(--text)' }}
            itemStyle={{ color: 'var(--text)' }}
            formatter={(v, name) => [pct(Number(v)), name]}
            labelFormatter={(w) => `Week of ${w}`}
          />
          <Legend wrapperStyle={{ color: 'var(--text)', fontSize: 13 }} itemSorter={null} />
          {SERIES.map((s) => (
            <Line
              key={s.key}
              type="linear"
              dataKey={s.key}
              name={s.name}
              stroke={s.color}
              strokeWidth={2}
              dot={{ r: 4, fill: s.color, stroke: 'var(--surface)', strokeWidth: 2 }}
              activeDot={{ r: 6, stroke: 'var(--surface)', strokeWidth: 2 }}
              connectNulls
              isAnimationActive={false}
              label={(props: { x?: number | string; y?: number | string; index?: number; value?: unknown }) => {
                const lastIdx = points.map((p) => p[s.key] != null).lastIndexOf(true)
                if (!endLabels || props.index !== lastIdx || props.value == null)
                  return <g key={`${s.key}-${props.index}`} />
                return (
                  <text
                    key={`${s.key}-end`}
                    x={Number(props.x) + 10}
                    y={Number(props.y) + 4}
                    fill="var(--text-secondary)"
                    fontSize={12}
                  >
                    {s.name}
                  </text>
                )
              }}
            />
          ))}
        </LineChart>
      </ResponsiveContainer>
    </div>
  )
}

function RelatedList({ rows, metric }: { rows: RelatedSkill[]; metric: 'lift' | 'p' }) {
  if (rows.length === 0) return <p className="small muted">Not enough co-occurring roles.</p>
  return (
    <ol className="compact-list">
      {rows.map((r) => (
        <li key={r.id} title={`${num(r.roles)} roles mention both`}>
          <Link to={`/skills/${r.id}`}>{r.name}</Link>{' '}
          <span className="muted">
            {metric === 'lift' ? `${r.lift.toFixed(1)}× more often than chance` : `${pct(r.pOther, 0)} of its roles`}
          </span>
        </li>
      ))}
    </ol>
  )
}

export default function SkillPage() {
  const { id = '' } = useParams()
  const { family, level, set } = useSlice()
  const q = useSkill(id, family, level)

  if (q.isPending) return <Loading what="skill" />
  if (q.isError) return <ErrorBox error={q.error} />
  const d = q.data
  if (!d) {
    return (
      <p>
        Unknown skill <code>{id}</code>. <Link to="/">Back to all skills</Link>
      </p>
    )
  }

  const byWeek = new Map<string, Point>()
  for (const s of d.series) {
    const p = byWeek.get(s.week) ?? { week: s.week }
    if (s.cohort === 'open') {
      p.open = s.share
      p.openRoles = s.roles
    } else {
      p.new = s.share
      p.newRoles = s.roles
    }
    byWeek.set(s.week, p)
  }
  const points = [...byWeek.values()].sort((a, b) => a.week.localeCompare(b.week))
  const latest = points.at(-1)
  const levelOrder = LEVELS.map(([k]) => k.toLowerCase())
  const byLevel = [...d.byLevel].sort((a, b) => levelOrder.indexOf(a.key) - levelOrder.indexOf(b.key))
  const byFamily = d.byFamily.filter((b) => b.totalRoles >= 50 && b.roles > 0)

  return (
    <>
      <header className="page-head">
        <div>
          <p className="muted small">
            <Link to="/">Skills</Link> / {d.skill.categoryName}
          </p>
          <h1>{d.skill.name}</h1>
        </div>
        <div className="filters">
          <Select label="Job family" value={family} options={FAMILIES} onChange={(v) => set('family', v, 'TECH')} />
          <Select label="Level" value={level} options={LEVELS} onChange={(v) => set('level', v, 'ALL')} />
        </div>
      </header>

      {latest?.open != null && (
        <div className="tiles">
          <div className="tile">
            <span className="tile-label">Share of roles</span>
            <span className="tile-value">{pct(latest.open)}</span>
            <span className="tile-note muted">
              {familyLabel(family.toLowerCase())} · {levelLabel(level.toLowerCase())}
            </span>
          </div>
          <div className="tile">
            <span className="tile-label">Roles mentioning it</span>
            <span className="tile-value">{num(latest.openRoles ?? 0)}</span>
            <span className="tile-note muted">week of {latest.week}</span>
          </div>
          <div className="tile">
            <span className="tile-label">Weeks tracked</span>
            <span className="tile-value">{points.length}</span>
            <span className="tile-note muted">snapshots since tracking began</span>
          </div>
        </div>
      )}

      <Card title="Share of roles by week" subtitle="Open = roles open during the week; new = roles first seen that week">
        <SeriesChart points={points} />
        {points.length < 4 && (
          <p className="small muted">
            {points.length} weekly snapshot{points.length === 1 ? '' : 's'} so far; the line becomes a trend as
            weeks accumulate.
          </p>
        )}
      </Card>

      <div className="layout-2 even">
        <Card title="By job family" subtitle="Share of each family's roles (all levels, families with 50+ roles)">
          <ShareBars
            rows={byFamily}
            label={(b) => familyLabel(b.key)}
            value={(b) => b.share}
            detail={(b) => `${num(b.roles)} / ${num(b.totalRoles)}`}
          />
        </Card>
        <Card title="By level" subtitle="Share of tech roles at each level">
          <ShareBars
            rows={byLevel}
            label={(b) => levelLabel(b.key)}
            value={(b) => b.share}
            detail={(b) => `${num(b.roles)} / ${num(b.totalRoles)}`}
          />
        </Card>
      </div>

      <div className="layout-3">
        <Card title="Most often asked together" subtitle="P(other skill | this skill), tech roles">
          <RelatedList rows={d.related.mostCommon} metric="p" />
        </Card>
        <Card title="Most distinctive companions" subtitle="Lift: how much more often than by chance">
          <RelatedList rows={d.related.distinctive} metric="lift" />
        </Card>
        <Card title="Companies hiring for it" subtitle="Open tech roles mentioning it">
          <ol className="compact-list">
            {d.topCompanies.map((c) => (
              <li key={c.id}>
                <Link to={`/companies/${c.id}`}>{c.name}</Link>{' '}
                <span className="muted">
                  {num(c.roles)} roles · {pct(c.share, 0)} of its tech roles
                </span>
              </li>
            ))}
          </ol>
        </Card>
      </div>

      {d.postingAge && (
        <Card
          title="Recently published vs. long-open roles"
          subtitle="A cross-section, not a trend: roles that closed before tracking began are missing"
        >
          <p className="small">
            {pct(d.postingAge.recentShare)} of tech roles published since {d.postingAge.recentSince} mention{' '}
            {d.skill.name}, against {pct(d.postingAge.longOpenShare)} of roles that have been open longer
            {d.postingAge.ratio != null && <> (ratio {d.postingAge.ratio.toFixed(2)})</>}. A ratio well below 1 can
            mean the skill sits in hard-to-fill roles that stay open; well above 1, in recently opened ones.
          </p>
        </Card>
      )}
    </>
  )
}
