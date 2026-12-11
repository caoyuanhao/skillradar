import { type FormEvent, useState } from 'react'
import { Link, Navigate, useNavigate, useSearchParams } from 'react-router'
import { useAuth } from '../auth/AuthContext'
import { login, register } from '../auth/session'

/** Only same-site paths: an attacker-supplied ?next=https://evil.example must not redirect off-site. */
// eslint-disable-next-line react/only-export-components
export function safeNext(next: string | null): string {
  return next && next.startsWith('/') && !next.startsWith('//') ? next : '/me'
}

export default function AuthPage({ mode }: { mode: 'login' | 'register' }) {
  const { status } = useAuth()
  const [params] = useSearchParams()
  const navigate = useNavigate()
  const next = safeNext(params.get('next'))
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [name, setName] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  if (status === 'signed-in') return <Navigate to={next} replace />

  async function submit(e: FormEvent) {
    e.preventDefault()
    setError(null)
    setBusy(true)
    try {
      if (mode === 'login') await login(email, password)
      else await register(email, password, name)
      navigate(next, { replace: true })
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err))
    } finally {
      setBusy(false)
    }
  }

  const isLogin = mode === 'login'
  const other = `${isLogin ? '/register' : '/login'}${params.get('next') ? `?next=${encodeURIComponent(next)}` : ''}`
  return (
    <div className="auth">
      <form className="card auth-card" onSubmit={submit} noValidate>
        <h1>{isLogin ? 'Sign in' : 'Create an account'}</h1>
        <p className="muted small">
          {isLogin ? 'Your skills, priorities and applications.' : 'Upload a résumé and see what to learn next.'}
        </p>
        {!isLogin && (
          <label className="field">
            <span className="field-label">Name (optional)</span>
            <input value={name} onChange={(e) => setName(e.target.value)} autoComplete="name" maxLength={80} />
          </label>
        )}
        <label className="field">
          <span className="field-label">Email</span>
          <input type="email" value={email} onChange={(e) => setEmail(e.target.value)} autoComplete="email" required />
        </label>
        <label className="field">
          <span className="field-label">Password{isLogin ? '' : ' (10–72 characters)'}</span>
          <input
            type="password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            autoComplete={isLogin ? 'current-password' : 'new-password'}
            minLength={isLogin ? undefined : 10}
            maxLength={72}
            required
          />
        </label>
        {error && (
          <p className="error small" role="alert">
            {error}
          </p>
        )}
        <button type="submit" className="primary" disabled={busy || !email || !password}>
          {busy ? 'Please wait…' : isLogin ? 'Sign in' : 'Create account'}
        </button>
        <p className="small muted">
          {isLogin ? 'No account yet? ' : 'Already have an account? '}
          <Link to={other}>{isLogin ? 'Create one' : 'Sign in'}</Link>
        </p>
      </form>
    </div>
  )
}
