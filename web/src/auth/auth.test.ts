import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { safeNext } from '../pages/AuthPage'
import { SseParser } from './sse'

describe('SseParser', () => {
  it('joins events split across chunks and skips comments', () => {
    const p = new SseParser()
    expect(p.push('event:ready\nda')).toEqual([])
    expect(p.push('ta:{"unread":2}\n\n: keep-alive\n\nevent:notification\nid:7\ndata:{"id":7}\n\n')).toEqual([
      { event: 'ready', data: '{"unread":2}' },
      { event: 'notification', id: '7', data: '{"id":7}' },
    ])
  })

  it('handles CRLF, a space after the colon and multi-line data', () => {
    const p = new SseParser()
    expect(p.push('event: x\r\ndata: a\r\ndata: b\r\n\r\n')).toEqual([{ event: 'x', data: 'a\nb' }])
  })
})

describe('safeNext', () => {
  it('keeps same-site paths only', () => {
    expect(safeNext('/board?x=1')).toBe('/board?x=1')
    expect(safeNext('//evil.example')).toBe('/me')
    expect(safeNext('https://evil.example')).toBe('/me')
    expect(safeNext(null)).toBe('/me')
  })
})

describe('session', () => {
  const tokens = (n: number) => ({
    accessToken: `token-${n}`,
    tokenType: 'Bearer',
    expiresAt: new Date(Date.now() + 15 * 60_000).toISOString(),
    user: { id: 1, email: 'a@example.com', displayName: null, createdAt: '2026-12-01T00:00:00Z' },
  })
  const json = (status: number, body: unknown) =>
    new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })

  beforeEach(() => vi.resetModules())
  afterEach(() => vi.unstubAllGlobals())

  it('shares one refresh between concurrent callers (refresh tokens rotate)', async () => {
    const fetch = vi.fn().mockImplementation(async () => json(200, tokens(1)))
    vi.stubGlobal('fetch', fetch)
    const s = await import('./session')
    const [a, b] = await Promise.all([s.refresh(), s.refresh()])
    expect(a?.accessToken).toBe('token-1')
    expect(b).toBe(a)
    expect(fetch).toHaveBeenCalledTimes(1)
    s.clearSession()
  })

  it('renews once on 401 and retries with the new token', async () => {
    let refreshes = 0
    const fetch = vi.fn().mockImplementation(async (url: string, init: RequestInit) => {
      if (url.endsWith('/auth/refresh')) return json(200, tokens(++refreshes))
      const auth = (init.headers as Record<string, string>).Authorization
      return auth === 'Bearer token-2' ? json(200, { ok: true }) : json(401, {})
    })
    vi.stubGlobal('fetch', fetch)
    const s = await import('./session')
    await s.refresh() // token-1, which the API then rejects
    expect(await s.apiJson<{ ok: boolean }>('/api/v1/me')).toEqual({ ok: true })
    expect(refreshes).toBe(2)
    s.clearSession()
  })

  it('ends the session when renewal fails', async () => {
    vi.stubGlobal('fetch', vi.fn().mockImplementation(async () => json(401, { detail: 'Please sign in again.' })))
    const s = await import('./session')
    expect(await s.refresh()).toBeNull()
    await expect(s.api('/api/v1/me')).rejects.toMatchObject({ status: 401 })
    expect(s.getSession()).toBeNull()
  })
})
