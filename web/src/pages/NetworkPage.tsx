import {
  forceCollide,
  forceLink,
  forceManyBody,
  forceSimulation,
  forceX,
  forceY,
  type SimulationLinkDatum,
  type SimulationNodeDatum,
} from 'd3-force'
import { useMemo, useState } from 'react'
import { Link, useNavigate } from 'react-router'
import { type SkillNetwork, useNetwork } from '../api/trends'
import { Card, ErrorBox, Loading, Select } from '../components/common'
import { num, pct } from '../lib/format'

const W = 1000
const H = 680
const LABELLED = 40 // label candidates: the N most-demanded skills; the rest on hover
const CHAR_W = 8.2 // approx. width of one 15px label character in viewBox units

type LabelPos = { id: string; x: number; y: number }

/** Greedy label placement: most-demanded first, above the circle or else
 * below it; a label that would overlap one already placed is left to hover. */
function placeLabels(nodes: Node[], ids: Set<string> | null, limit: number): LabelPos[] {
  const order = [...nodes]
    .filter((n) => (ids ? ids.has(n.id) : true))
    .sort((a, b) => b.share - a.share)
    .slice(0, ids ? undefined : limit)
  const boxes: [number, number, number, number][] = []
  const out: LabelPos[] = []
  for (const n of order) {
    const w = n.name.length * CHAR_W
    for (const dy of [-n.r - 6, n.r + 17]) {
      const box: [number, number, number, number] = [n.x! - w / 2, n.y! + dy - 13, n.x! + w / 2, n.y! + dy + 3]
      const hit = boxes.some((b) => box[0] < b[2] && box[2] > b[0] && box[1] < b[3] && box[3] > b[1])
      if (!hit || ids) {
        boxes.push(box)
        out.push({ id: n.id, x: n.x!, y: n.y! + dy })
        break
      }
    }
  }
  return out
}

type Node = SkillNetwork['nodes'][number] & SimulationNodeDatum & { r: number }
type Edge = SimulationLinkDatum<Node> & { lift: number; roles: number }

function layout(net: SkillNetwork): { nodes: Node[]; edges: Edge[] } {
  const maxShare = Math.max(...net.nodes.map((n) => n.share), 0.0001)
  const nodes: Node[] = net.nodes.map((n, i) => ({
    ...n,
    r: 5 + Math.sqrt(n.share / maxShare) * 18,
    // deterministic start on a spiral so the layout is stable across renders
    x: W / 2 + Math.cos(i * 2.4) * (40 + i * 6),
    y: H / 2 + Math.sin(i * 2.4) * (40 + i * 6),
  }))
  const byId = new Map(nodes.map((n) => [n.id, n]))
  const edges: Edge[] = net.edges
    .filter((e) => byId.has(e.source) && byId.has(e.target))
    .map((e) => ({ source: byId.get(e.source)!, target: byId.get(e.target)!, lift: e.lift, roles: e.roles }))
  const maxLift = Math.max(...edges.map((e) => e.lift), 1)
  const sim = forceSimulation(nodes)
    .force(
      'link',
      forceLink<Node, Edge>(edges)
        .distance((e) => 190 - 90 * (e.lift / maxLift))
        .strength(0.3),
    )
    .force('charge', forceManyBody().strength(-520))
    // room for the label above each circle
    .force('collide', forceCollide<Node>((n) => n.r + 16).strength(0.9))
    .force('x', forceX(W / 2).strength(0.04))
    .force('y', forceY(H / 2).strength(0.06))
    .stop()
  for (let i = 0; i < 400; i++) sim.tick()
  // Fit the finished layout to the canvas (labels need the top margin).
  const xs = nodes.map((n) => n.x ?? 0)
  const ys = nodes.map((n) => n.y ?? 0)
  const [x0, x1, y0, y1] = [Math.min(...xs), Math.max(...xs), Math.min(...ys), Math.max(...ys)]
  const pad = { x: 70, top: 44, bottom: 30 }
  const sx = (W - 2 * pad.x) / Math.max(x1 - x0, 1)
  const sy = (H - pad.top - pad.bottom) / Math.max(y1 - y0, 1)
  for (const n of nodes) {
    n.x = pad.x + ((n.x ?? 0) - x0) * sx
    n.y = pad.top + ((n.y ?? 0) - y0) * sy
  }
  return { nodes, edges }
}

const SIZES = [
  ['40', '40 skills'],
  ['60', '60 skills'],
  ['100', '100 skills'],
] as const

const LIFTS = [
  ['1.5', 'Lift ≥ 1.5'],
  ['2', 'Lift ≥ 2'],
  ['3', 'Lift ≥ 3'],
] as const

export default function NetworkPage() {
  const [size, setSize] = useState<(typeof SIZES)[number][0]>('60')
  const [minLift, setMinLift] = useState<(typeof LIFTS)[number][0]>('1.5')
  const [selected, setSelected] = useState<string | null>(null)
  const [hover, setHover] = useState<string | null>(null)
  const focus = hover ?? selected
  const navigate = useNavigate()
  const q = useNetwork(Number(size), Number(minLift))

  const graph = useMemo(() => (q.data ? layout(q.data) : null), [q.data])
  const neighbors = useMemo(() => {
    if (!graph || !focus) return null
    const s = new Set<string>([focus])
    for (const e of graph.edges) {
      const a = (e.source as Node).id
      const b = (e.target as Node).id
      if (a === focus) s.add(b)
      if (b === focus) s.add(a)
    }
    return s
  }, [graph, focus])

  const labels = useMemo(() => (graph ? placeLabels(graph.nodes, neighbors, LABELLED) : []), [graph, neighbors])
  const byId = useMemo(() => new Map(graph?.nodes.map((n) => [n.id, n]) ?? []), [graph])
  const focusNode = graph?.nodes.find((n) => n.id === focus)

  return (
    <>
      <header className="page-head">
        <div>
          <h1>Skill co-occurrence</h1>
          <p className="muted">
            The most-demanded tech skills; a line joins two skills that appear in the same roles more often than
            chance (lift). Each skill keeps its four strongest ties.
          </p>
        </div>
      </header>
      <div className="filters">
        <Select label="Skills" value={size} options={SIZES} onChange={setSize} />
        <Select label="Ties" value={minLift} options={LIFTS} onChange={setMinLift} />
        {graph && (
          <Select
            label="Highlight"
            value={selected ?? ''}
            options={[['', 'None'], ...[...graph.nodes].sort((a, b) => a.name.localeCompare(b.name)).map((n) => [n.id, n.name] as const)]}
            onChange={(v) => setSelected(v || null)}
          />
        )}
      </div>

      {q.isPending && <Loading what="network" />}
      {q.isError && <ErrorBox error={q.error} />}
      {graph && (
        <div className="layout-2">
          <Card className={`network-card ${q.isPlaceholderData ? 'stale' : ''}`}>
            <svg
              viewBox={`0 0 ${W} ${H}`}
              className="network"
              role="img"
              aria-label={`Co-occurrence network of ${graph.nodes.length} skills, week of ${q.data?.week}`}
              onMouseLeave={() => setHover(null)}
            >
              <g className="edges">
                {graph.edges.map((e, i) => {
                  const a = e.source as Node
                  const b = e.target as Node
                  const on = neighbors ? neighbors.has(a.id) && neighbors.has(b.id) && (a.id === focus || b.id === focus) : false
                  return (
                    <line
                      key={i}
                      x1={a.x}
                      y1={a.y}
                      x2={b.x}
                      y2={b.y}
                      className={on ? 'edge on' : neighbors ? 'edge dim' : 'edge'}
                      strokeWidth={on ? 2 : 1}
                    />
                  )
                })}
              </g>
              <g className="nodes">
                {graph.nodes.map((n) => {
                  const state = !neighbors ? '' : n.id === focus ? 'focus' : neighbors.has(n.id) ? 'near' : 'dim'
                  return (
                    <g
                      key={n.id}
                      className={`node ${state}`}
                      transform={`translate(${n.x},${n.y})`}
                      onMouseEnter={() => setHover(n.id)}
                      onClick={() => navigate(`/skills/${n.id}`)}
                      tabIndex={0}
                      role="link"
                      aria-label={`${n.name}: ${pct(n.share)} of tech roles`}
                      onFocus={() => setHover(n.id)}
                      onBlur={() => setHover(null)}
                      onKeyDown={(ev) => ev.key === 'Enter' && navigate(`/skills/${n.id}`)}
                    >
                      {/* invisible hit target larger than the mark */}
                      <circle r={Math.max(n.r + 6, 12)} className="hit" />
                      <circle r={n.r} className="dot" />
                    </g>
                  )
                })}
              </g>
              <g className="labels" aria-hidden="true">
                {labels.map((l) => (
                  <text
                    key={l.id}
                    x={l.x}
                    y={l.y}
                    textAnchor="middle"
                    className={`node-label ${l.id === focus ? 'focus' : ''}`}
                  >
                    {byId.get(l.id)?.name}
                  </text>
                ))}
              </g>
            </svg>
          </Card>
          <aside className="side">
            <Card title={focusNode ? focusNode.name : 'Hover a skill'}>
              {focusNode ? (
                <>
                  <p className="small">
                    {pct(focusNode.share)} of tech roles · {num(focusNode.roles)} roles
                  </p>
                  <ol className="compact-list">
                    {graph.edges
                      .filter((e) => (e.source as Node).id === focusNode.id || (e.target as Node).id === focusNode.id)
                      .sort((a, b) => b.lift - a.lift)
                      .map((e) => {
                        const other = (e.source as Node).id === focusNode.id ? (e.target as Node) : (e.source as Node)
                        return (
                          <li key={other.id}>
                            <Link to={`/skills/${other.id}`}>{other.name}</Link>{' '}
                            <span className="muted">
                              lift {e.lift.toFixed(1)} · {num(e.roles)} roles
                            </span>
                          </li>
                        )
                      })}
                  </ol>
                  <p className="small">
                    <Link to={`/skills/${focusNode.id}`}>Open {focusNode.name} →</Link>
                  </p>
                </>
              ) : (
                <p className="small muted">
                  Circle size is the share of tech roles. Hover or tab to a skill to see its ties; click to open it.
                </p>
              )}
            </Card>
          </aside>
        </div>
      )}
    </>
  )
}
