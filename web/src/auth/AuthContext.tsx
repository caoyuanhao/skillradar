import { useQueryClient } from '@tanstack/react-query'
import { createContext, type ReactNode, useContext, useEffect, useState } from 'react'
import { Navigate, useLocation } from 'react-router'
import { getSession, onSession, refresh, type Session } from './session'

type Status = 'loading' | 'signed-out' | 'signed-in'

const AuthContext = createContext<{ status: Status; session: Session | null }>({
  status: 'loading',
  session: null,
})

export function AuthProvider({ children }: { children: ReactNode }) {
  const [session, setSession] = useState<Session | null>(getSession())
  const [ready, setReady] = useState(false)
  const queryClient = useQueryClient()

  useEffect(() => {
    const off = onSession((s) => {
      setSession((prev) => {
        // a different (or no) user: drop every cached personal query
        if (prev?.user.id !== s?.user.id) queryClient.removeQueries({ queryKey: ['me'] })
        return s
      })
    })
    void refresh().finally(() => setReady(true))
    return off
  }, [queryClient])

  const status: Status = !ready && !session ? 'loading' : session ? 'signed-in' : 'signed-out'
  return <AuthContext.Provider value={{ status, session }}>{children}</AuthContext.Provider>
}

// eslint-disable-next-line react/only-export-components
export function useAuth() {
  return useContext(AuthContext)
}

/** Renders children only when signed in; otherwise sends the user to sign in and back. */
export function RequireAuth({ children }: { children: ReactNode }) {
  const { status } = useAuth()
  const location = useLocation()
  if (status === 'loading') return <p className="muted">Loading…</p>
  if (status === 'signed-out') {
    const next = encodeURIComponent(location.pathname + location.search)
    return <Navigate to={`/login?next=${next}`} replace />
  }
  return <>{children}</>
}
