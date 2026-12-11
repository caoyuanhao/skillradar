import { type DragEvent, useState } from 'react'
import { Link, useNavigate } from 'react-router'
import {
  type Detected,
  deleteAccount,
  downloadResume,
  exportMyData,
  usePreferences,
  useResumes,
  useDeleteResume,
  useMySkills,
  useSavePreferences,
  useSetSkill,
  useSkillSearch,
  useUploadResume,
  type UserSkill,
} from '../api/me'
import { FAMILIES, LEVELS, type Family, type Level } from '../api/trends'
import { useAuth } from '../auth/AuthContext'
import { clearSession, logout } from '../auth/session'
import { Card, ErrorBox, Loading, Select } from '../components/common'
import { num } from '../lib/format'

const OUTCOME: Record<Detected['outcome'], string> = {
  ADDED: 'added',
  UPDATED: 'already had',
  KEPT_MANUAL: 'kept (added by you)',
  KEPT_DISMISSED: 'not added (you removed it)',
}

function ResumeCard() {
  const resumes = useResumes()
  const upload = useUploadResume()
  const remove = useDeleteResume()
  const [dragging, setDragging] = useState(false)

  function send(file: File | undefined) {
    if (file) upload.mutate(file)
  }
  function onDrop(e: DragEvent) {
    e.preventDefault()
    setDragging(false)
    send(e.dataTransfer.files[0])
  }

  const detected = upload.data?.detected ?? []
  return (
    <Card title="Résumé" subtitle="PDF up to 5 MB. Skills are detected with the same taxonomy as job postings; nothing is sent to a third party.">
      <label
        className={`dropzone ${dragging ? 'over' : ''}`}
        onDragOver={(e) => {
          e.preventDefault()
          setDragging(true)
        }}
        onDragLeave={() => setDragging(false)}
        onDrop={onDrop}
      >
        <input type="file" accept="application/pdf" onChange={(e) => send(e.target.files?.[0])} />
        {upload.isPending ? 'Reading your résumé…' : 'Drop a PDF here or choose a file'}
      </label>
      {upload.isError && <p className="error small" role="alert">{upload.error.message}</p>}
      {upload.isSuccess && (
        <div className="small">
          <p>
            Found <strong>{detected.length}</strong> skills in {upload.data.resume.filename}.
          </p>
          <ul className="chips">
            {detected.map((d) => (
              <li key={d.id} className={`chip ${d.outcome === 'ADDED' ? 'chip-new' : ''}`} title={`matched: ${d.terms.join(', ')}`}>
                {d.name} <span className="muted">· {OUTCOME[d.outcome]}</span>
              </li>
            ))}
          </ul>
        </div>
      )}
      {resumes.data && resumes.data.length > 0 && (
        <ul className="plain-list">
          {resumes.data.map((r) => (
            <li key={r.id}>
              <span>
                <button type="button" className="link" onClick={() => void downloadResume(r)}>
                  {r.filename}
                </button>
                <span className="muted small">
                  {' '}
                  · {num(Math.max(1, Math.round(r.sizeBytes / 1024)))} KB · {new Date(r.createdAt).toLocaleDateString()}
                </span>
              </span>
              <button
                type="button"
                className="ghost small"
                onClick={() => confirm(`Delete ${r.filename}? Your skills stay.`) && remove.mutate(r.id)}
              >
                Delete
              </button>
            </li>
          ))}
        </ul>
      )}
    </Card>
  )
}

function SkillsCard() {
  const skills = useMySkills()
  const setSkill = useSetSkill()
  const [q, setQ] = useState('')
  const search = useSkillSearch(q)
  const [showRemoved, setShowRemoved] = useState(false)

  if (skills.isPending) return <Loading what="skills" />
  if (skills.isError) return <ErrorBox error={skills.error} />
  const have = skills.data.filter((s) => s.state === 'confirmed')
  const removed = skills.data.filter((s) => s.state === 'dismissed')
  const byCategory = new Map<string, UserSkill[]>()
  for (const s of have) byCategory.set(s.categoryName, [...(byCategory.get(s.categoryName) ?? []), s])
  const owned = new Set(skills.data.map((s) => `${s.skillId}:${s.state}`))

  return (
    <Card title={`Your skills (${have.length})`} subtitle="Remove what you don't have; add what the résumé missed.">
      {have.length === 0 && <p className="muted small">Upload a résumé or add skills below.</p>}
      {[...byCategory.entries()].map(([cat, list]) => (
        <div key={cat} className="skill-group">
          <span className="field-label">{cat}</span>
          <ul className="chips">
            {list.map((s) => (
              <li
                key={s.skillId}
                className="chip"
                title={s.source === 'resume' ? `from résumé: ${s.evidence.join(', ')}` : 'added by you'}
              >
                {s.name}
                <button
                  type="button"
                  className="chip-x"
                  aria-label={`Remove ${s.name}`}
                  onClick={() => setSkill.mutate({ id: s.skillId, have: false })}
                >
                  ×
                </button>
              </li>
            ))}
          </ul>
        </div>
      ))}
      <label className="field search">
        <span className="field-label">Add a skill</span>
        <input type="search" value={q} placeholder="e.g. Rust, Terraform, PyTorch" onChange={(e) => setQ(e.target.value)} />
      </label>
      {search.data && q && (
        <ul className="chips">
          {search.data.map((r) => (
            <li key={r.id}>
              <button
                type="button"
                className="chip chip-add"
                disabled={owned.has(`${r.id}:confirmed`)}
                onClick={() => {
                  setSkill.mutate({ id: r.id, have: true })
                  setQ('')
                }}
              >
                + {r.name} <span className="muted">· {r.categoryName}</span>
              </button>
            </li>
          ))}
          {search.data.length === 0 && <li className="muted small">No skill matches “{q}”.</li>}
        </ul>
      )}
      {removed.length > 0 && (
        <p className="small">
          <button type="button" className="link" onClick={() => setShowRemoved(!showRemoved)}>
            {showRemoved ? 'Hide' : 'Show'} {removed.length} removed
          </button>
        </p>
      )}
      {showRemoved && (
        <ul className="chips">
          {removed.map((s) => (
            <li key={s.skillId} className="chip chip-removed">
              {s.name}
              <button type="button" className="chip-x" aria-label={`Restore ${s.name}`} onClick={() => setSkill.mutate({ id: s.skillId, have: true })}>
                ↺
              </button>
            </li>
          ))}
        </ul>
      )}
    </Card>
  )
}

function RoleCard() {
  const prefs = usePreferences()
  const save = useSavePreferences()
  if (!prefs.data) return null
  const set = (p: { family?: Family; level?: Level }) => save.mutate({ ...prefs.data, ...p })
  return (
    <Card title="Target role" subtitle="Used to rank what to learn next.">
      <div className="filters">
        <Select label="Job family" value={prefs.data.family} options={FAMILIES} onChange={(family) => set({ family })} />
        <Select label="Level" value={prefs.data.level} options={LEVELS} onChange={(level) => set({ level })} />
      </div>
      <p className="small">
        <Link to="/me/priorities">See what to learn next →</Link>
      </p>
    </Card>
  )
}

function AccountCard() {
  const { session } = useAuth()
  const navigate = useNavigate()
  const [deleting, setDeleting] = useState(false)
  const [password, setPassword] = useState('')
  const [error, setError] = useState<string | null>(null)

  async function doDelete() {
    setError(null)
    try {
      await deleteAccount(password)
      clearSession()
      navigate('/', { replace: true })
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e))
    }
  }

  return (
    <Card title="Account" subtitle={session?.user.email}>
      <div className="button-row">
        <button type="button" onClick={() => void exportMyData()}>
          Export my data
        </button>
        <button type="button" onClick={() => void logout().then(() => navigate('/'))}>
          Sign out
        </button>
        <button type="button" className="danger" onClick={() => setDeleting(!deleting)}>
          Delete account…
        </button>
      </div>
      {deleting && (
        <div className="danger-zone">
          <p className="small">
            This deletes your account, résumés (including the stored files), skills, board and notifications. It cannot be
            undone.
          </p>
          <label className="field">
            <span className="field-label">Confirm with your password</span>
            <input type="password" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="current-password" />
          </label>
          {error && <p className="error small" role="alert">{error}</p>}
          <button type="button" className="danger" disabled={!password} onClick={() => void doDelete()}>
            Delete my account
          </button>
        </div>
      )}
    </Card>
  )
}

export default function ProfilePage() {
  const { session } = useAuth()
  return (
    <>
      <header className="page-head">
        <div>
          <h1>{session?.user.displayName ? `Hi, ${session.user.displayName}` : 'Your skills'}</h1>
          <p className="muted">Your skill profile drives the learning priorities.</p>
        </div>
      </header>
      <div className="layout-2">
        <div className="stack">
          <ResumeCard />
          <SkillsCard />
        </div>
        <aside className="side">
          <RoleCard />
          <AccountCard />
        </aside>
      </div>
    </>
  )
}
