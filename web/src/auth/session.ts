// Session state for the signed-in user.
//
// The access token (a 15-minute JWT) lives only in memory; the refresh token
// is an httpOnly cookie that page scripts never see. On load and shortly
// before expiry the session is renewed with POST /api/v1/auth/refresh.
// Concurrent renewals share one request: refresh tokens rotate on every use,
// and two parallel refreshes would look like token reuse and end the session.

export interface User {
  id: number
  email: string
  displayName: string | null
  createdAt: string
}

export interface Session {
  user: User
  accessToken: string
  expiresAt: number // epoch ms
}

export class ApiError extends Error {
  readonly status: number
  readonly body: Record<string, unknown> | null

  constructor(status: number, message: string, body: Record<string, unknown> | null = null) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.body = body
  }
}

type Listener = (s: Session | null) => void

let current: Session | null = null
let inflight: Promise<Session | null> | null = null
let timer: ReturnType<typeof setTimeout> | undefined
const listeners = new Set<Listener>()

export function getSession(): Session | null {
  return current
}

export function onSession(l: Listener): () => void {
  listeners.add(l)
  return () => {
    listeners.delete(l)
  }
}

function set(s: Session | null) {
  current = s
  clearTimeout(timer)
  if (s) {
    // renew a minute before expiry (at least 10 s from now)
    const delay = Math.max(10_000, s.expiresAt - Date.now() - 60_000)
    timer = setTimeout(() => void refresh(), delay)
  }
  listeners.forEach((l) => l(s))
}

/** Problem-details aware error from a failed response. */
async function errorFrom(res: Response): Promise<ApiError> {
  let body: Record<string, unknown> | null = null
  try {
    body = (await res.json()) as Record<string, unknown>
  } catch {
    // not JSON
  }
  const detail = (body?.detail as string) || (body?.title as string) || `HTTP ${res.status}`
  return new ApiError(res.status, detail, body)
}

interface TokenResponse {
  accessToken: string
  expiresAt: string
  user: User
}

function fromTokens(t: TokenResponse): Session {
  return { user: t.user, accessToken: t.accessToken, expiresAt: Date.parse(t.expiresAt) }
}

async function authPost(path: string, body?: unknown): Promise<Response> {
  return fetch(`/api/v1/auth/${path}`, {
    method: 'POST',
    credentials: 'same-origin',
    headers: body ? { 'Content-Type': 'application/json' } : undefined,
    body: body ? JSON.stringify(body) : undefined,
  })
}

/** Renews the session from the refresh cookie; null when there is none. */
export function refresh(): Promise<Session | null> {
  if (!inflight) {
    inflight = (async () => {
      try {
        const res = await authPost('refresh')
        if (!res.ok) {
          set(null)
          return null
        }
        const s = fromTokens((await res.json()) as TokenResponse)
        set(s)
        return s
      } catch {
        // network error: keep whatever we have; the next call retries
        return current
      } finally {
        inflight = null
      }
    })()
  }
  return inflight
}

export async function login(email: string, password: string): Promise<Session> {
  const res = await authPost('login', { email, password })
  if (!res.ok) throw await errorFrom(res)
  const s = fromTokens((await res.json()) as TokenResponse)
  set(s)
  return s
}

export async function register(email: string, password: string, displayName: string): Promise<Session> {
  const res = await authPost('register', { email, password, displayName: displayName || undefined })
  if (!res.ok) throw await errorFrom(res)
  const s = fromTokens((await res.json()) as TokenResponse)
  set(s)
  return s
}

export async function logout(): Promise<void> {
  try {
    await authPost('logout')
  } finally {
    set(null)
  }
}

/** Forget the session locally (after the account was deleted server-side). */
export function clearSession() {
  set(null)
}

/**
 * fetch() for /api/v1 with the access token. A 401 triggers one renewal and
 * a retry; after that the session is over.
 */
export async function api(path: string, init: RequestInit = {}): Promise<Response> {
  const send = (token: string | undefined) =>
    fetch(path, {
      ...init,
      credentials: 'same-origin',
      headers: { ...(init.headers ?? {}), ...(token ? { Authorization: `Bearer ${token}` } : {}) },
    })
  let s = current ?? (await refresh())
  let res = await send(s?.accessToken)
  if (res.status === 401) {
    s = await refresh()
    if (!s) throw new ApiError(401, 'Please sign in again.')
    res = await send(s.accessToken)
  }
  if (!res.ok) throw await errorFrom(res)
  return res
}

export async function apiJson<T>(path: string, init: RequestInit = {}): Promise<T> {
  const res = await api(path, init)
  if (res.status === 204) return undefined as T
  return (await res.json()) as T
}

export function jsonBody(method: string, body: unknown): RequestInit {
  return { method, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) }
}
