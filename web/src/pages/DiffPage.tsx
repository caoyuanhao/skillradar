import { Link, useParams, useSearchParams } from 'react-router'
import { type JobDiff, useJobDiff } from '../api/me'
import { Card, ErrorBox, Loading } from '../components/common'

function SkillChanges({ d }: { d: JobDiff }) {
  const none = !d.addedSkills.length && !d.removedSkills.length && !d.changedLevel.length
  if (none) return <p className="muted small">No change in the skills this posting asks for.</p>
  return (
    <ul className="plain-list skill-changes">
      {d.addedSkills.map((s) => (
        <li key={`a${s.id}`}>
          <span className="diff-mark ins" aria-hidden>
            +
          </span>
          <span>
            <strong>{s.name}</strong> added <span className="muted">({s.to})</span>
          </span>
        </li>
      ))}
      {d.removedSkills.map((s) => (
        <li key={`r${s.id}`}>
          <span className="diff-mark del" aria-hidden>
            −
          </span>
          <span>
            <strong>{s.name}</strong> removed <span className="muted">(was {s.from})</span>
          </span>
        </li>
      ))}
      {d.changedLevel.map((s) => (
        <li key={`c${s.id}`}>
          <span className="diff-mark chg" aria-hidden>
            ~
          </span>
          <span>
            <strong>{s.name}</strong> {s.from} → {s.to}
          </span>
        </li>
      ))}
    </ul>
  )
}

export default function DiffPage() {
  const { id = '' } = useParams()
  const [params] = useSearchParams()
  const from = params.get('from') ? Number(params.get('from')) : undefined
  const to = params.get('to') ? Number(params.get('to')) : undefined
  const q = useJobDiff(Number(id), from, to)

  if (q.isPending) return <Loading what="changes" />
  if (q.isError) return <ErrorBox error={q.error} />
  const d = q.data
  const same = d.from.versionNo === d.to.versionNo
  return (
    <>
      <header className="page-head">
        <div>
          <p className="muted small">
            <Link to="/board">Applications</Link> / <Link to="/watchlist">Watchlist</Link>
          </p>
          <h1>What changed in this posting</h1>
          <p className="muted">
            {same
              ? `Only one version recorded (${new Date(d.to.capturedAt).toLocaleDateString()}).`
              : `Version ${d.from.versionNo} (${new Date(d.from.capturedAt).toLocaleDateString()}) → version ${d.to.versionNo} (${new Date(d.to.capturedAt).toLocaleDateString()})`}
          </p>
        </div>
      </header>
      <Card title="Skills">
        <SkillChanges d={d} />
      </Card>
      {!same && (
        <Card title="Text">
          <div className="diff" role="table" aria-label="Line changes">
            {d.hunks.map((h, i) =>
              h.type === 'equal' ? (
                <div key={i} className="diff-equal">
                  {h.oldLines.slice(0, h.skipped ? 2 : undefined).map((l, j) => (
                    <div key={j} className="diff-line">
                      <span className="diff-mark" aria-hidden />
                      {l}
                    </div>
                  ))}
                  {h.skipped > 0 && <div className="diff-skip">… {h.skipped} unchanged lines …</div>}
                  {h.skipped > 0 &&
                    h.oldLines.slice(2).map((l, j) => (
                      <div key={`t${j}`} className="diff-line">
                        <span className="diff-mark" aria-hidden />
                        {l}
                      </div>
                    ))}
                </div>
              ) : (
                <div key={i}>
                  {h.oldLines.map((l, j) => (
                    <div key={`o${j}`} className="diff-line del">
                      <span className="diff-mark del">−</span>
                      <del>{l}</del>
                    </div>
                  ))}
                  {h.newLines.map((l, j) => (
                    <div key={`n${j}`} className="diff-line ins">
                      <span className="diff-mark ins">+</span>
                      <ins>{l}</ins>
                    </div>
                  ))}
                </div>
              ),
            )}
          </div>
        </Card>
      )}
    </>
  )
}
