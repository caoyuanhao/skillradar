import { Link } from 'react-router'
import {
  CATEGORIES,
  FAMILIES,
  LEVELS,
  type Cohort,
  type Family,
  type Level,
  useGrowth,
  useTopSkills,
  useTrendMeta,
} from '../api/trends'
import { Card, ErrorBox, Loading, Segmented, Select } from '../components/common'
import { num, pct, pp } from '../lib/format'
import { useSlice } from '../lib/useSlice'

const COHORTS = [
  ['OPEN', 'Open roles'],
  ['NEW', 'New this week'],
] as const

const LIMITS = [
  ['25', 'Top 25'],
  ['50', 'Top 50'],
  ['100', 'Top 100'],
] as const

function GrowthCard({ family, level }: { family: Family; level: Level }) {
  const growth = useGrowth(family, level, { limit: 6, minRoles: 100 })
  if (growth.isPending || growth.isError) return null
  const g = growth.data
  if (g.status !== 'ok') {
    return (
      <Card className="notice" title="Fastest-growing skills">
        <p className="small">
          Needs {g.needed} full weeks of snapshots; {g.fullWeeks} so far. Growth ranks skills by the
          slope of their weekly share, so it stays empty until there is enough history to tell a
          trend from noise.
        </p>
      </Card>
    )
  }
  return (
    <Card
      title="Fastest-growing skills"
      subtitle={`Change in weekly share over ${g.weeks?.length ?? 0} full weeks${g.method === 'family_mix_adjusted' ? ', family-mix adjusted' : ''}`}
    >
      <ol className="compact-list">
        {g.skills.map((s) => (
          <li key={s.id}>
            <Link to={`/skills/${s.id}`}>{s.name}</Link>{' '}
            <span className="muted">
              {pct(s.firstShare)} → {pct(s.lastShare)} ({pp(s.change, 2)})
            </span>
          </li>
        ))}
      </ol>
      <p className="small">
        <Link to={`/growth?family=${family}&level=${level}`}>Rising and falling skills →</Link>
      </p>
    </Card>
  )
}

export default function SkillsPage() {
  const { pick, family, level, set, params } = useSlice()
  const cohort = pick<Cohort>('cohort', COHORTS, 'OPEN')
  const limit = pick('limit', LIMITS, '50')
  const category = params.get('category')
  const validCategory = category && category in CATEGORIES ? category : null

  const meta = useTrendMeta()
  const ranking = useTopSkills({ family, level, cohort, category: validCategory, limit: Number(limit) })
  const categoryOptions = [['', 'All categories'], ...Object.entries(CATEGORIES)] as const

  return (
    <>
      <header className="page-head">
        <div>
          <h1>Skills in demand</h1>
          <p className="muted">
            Share of roles that mention each skill
            {ranking.data && (
              <>
                {' '}
                · week of {ranking.data.week} · {num(ranking.data.totalRoles)} roles
              </>
            )}
          </p>
        </div>
      </header>

      <div className="filters">
        <Select label="Job family" value={family} options={FAMILIES} onChange={(v) => set('family', v, 'TECH')} />
        <Select label="Level" value={level} options={LEVELS} onChange={(v) => set('level', v, 'ALL')} />
        <Segmented label="Roles" value={cohort} options={COHORTS} onChange={(v) => set('cohort', v, 'OPEN')} />
        <Select
          label="Category"
          value={validCategory ?? ''}
          options={categoryOptions}
          onChange={(v) => set('category', v, '')}
        />
        <Select label="Show" value={limit} options={LIMITS} onChange={(v) => set('limit', v, '50')} />
      </div>

      <div className="layout-2">
        <div>
          {ranking.isPending && <Loading what="skills" />}
          {ranking.isError && <ErrorBox error={ranking.error} />}
          {ranking.data && ranking.data.totalRoles === 0 && (
            <p className="muted">No roles in this slice for the selected week.</p>
          )}
          {ranking.data && ranking.data.totalRoles > 0 && (
            <Card className={ranking.isPlaceholderData ? 'stale' : ''}>
              {cohort === 'NEW' && ranking.data.totalRoles < 200 && (
                <p className="small muted">
                  Only {num(ranking.data.totalRoles)} new roles this week: small samples move a lot.
                </p>
              )}
              <table className="rank-table">
                <thead>
                  <tr>
                    <th className="num">#</th>
                    <th>Skill</th>
                    <th className="bar-col">Share of roles</th>
                    <th className="num" title="Of the roles mentioning the skill, the share that require it">
                      Required
                    </th>
                    <th className="num">Companies</th>
                    <th className="num" title="Change in share since the previous week">
                      vs last week
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {(() => {
                    const top = Math.max(...ranking.data.skills.map((s) => s.share), 0.0001)
                    return ranking.data.skills.map((s, i) => (
                      <tr key={s.id}>
                        <td className="num muted">{i + 1}</td>
                        <td>
                          <Link to={`/skills/${s.id}?${params.toString()}`}>{s.name}</Link>
                          <span className="tag">{CATEGORIES[s.category] ?? s.category}</span>
                        </td>
                        <td className="bar-col">
                          <span className="bar-track" title={`${num(s.roles)} roles`}>
                            <span className="bar-fill" style={{ width: `${(s.share / top) * 100}%` }} />
                            <span className="bar-value">{pct(s.share)}</span>
                          </span>
                        </td>
                        <td className="num">{pct(s.requiredShare, 0)}</td>
                        <td className="num">{num(s.companies)}</td>
                        <td className="num muted">{s.shareChange == null ? '—' : pp(s.shareChange)}</td>
                      </tr>
                    ))
                  })()}
                </tbody>
              </table>
            </Card>
          )}
        </div>

        <aside className="side">
          <GrowthCard family={family} level={level} />
          {meta.data && (
            <Card title="About this data">
              <ul className="notes">
                {meta.data.notes.map((n) => (
                  <li key={n}>{n}</li>
                ))}
              </ul>
              {meta.data.lastBuild && (
                <p className="small muted">
                  Last updated {new Date(meta.data.lastBuild.builtAt).toLocaleString()}
                </p>
              )}
            </Card>
          )}
        </aside>
      </div>
    </>
  )
}
