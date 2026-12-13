// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { onLive } from '../auth/live'
import type { SseEvent } from '../auth/sse'

// The stream is faked: the test pushes events through `push`.
const live = vi.hoisted(() => ({ push: (_e: SseEvent) => {}, aborted: false }))
vi.mock('../auth/sse', () => ({
  stream: (_path: string, onEvent: (e: SseEvent) => void, signal: AbortSignal) => {
    live.push = onEvent
    signal.addEventListener('abort', () => (live.aborted = true))
    return new Promise(() => {})
  },
}))
const posted = vi.hoisted(() => [] as unknown[])
vi.mock('../auth/session', async (orig) => ({
  ...(await orig<typeof import('../auth/session')>()),
  apiJson: vi.fn(async (_path: string, init?: RequestInit) => {
    if (init?.method === 'POST') {
      posted.push(JSON.parse(init.body as string))
      return { marked: 2, unread: 0 }
    }
    return [
      { id: 7, type: 'job_closed', reason: 'watched_job', jobId: 3, companyId: 1, company: 'Acme', title: 'SWE', version: 2, createdAt: '2026-12-12T00:00:00Z', readAt: null },
    ]
  }),
}))

afterEach(cleanup)

async function renderBell() {
  const { NotificationBell } = await import('./NotificationBell')
  return render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter>
        <NotificationBell />
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('NotificationBell', () => {
  it('counts unread from the stream and forwards every event to live subscribers', async () => {
    const seen = vi.fn()
    const off = onLive('submission', seen)
    const { unmount } = await renderBell()
    act(() => live.push({ event: 'ready', data: '{"unread":1}' }))
    expect(screen.getByRole('button', { name: 'Notifications, 1 unread' })).toBeTruthy()
    act(() => live.push({ event: 'notification', data: '{"id":8}', id: '8' }))
    expect(screen.getByRole('button', { name: 'Notifications, 2 unread' })).toBeTruthy()

    // A judging result is not a notification: no badge change, but pages hear it.
    act(() => live.push({ event: 'submission', data: '{"id":41}' }))
    expect(seen).toHaveBeenCalledWith('{"id":41}')
    expect(screen.getByRole('button', { name: 'Notifications, 2 unread' })).toBeTruthy()
    off()

    unmount()
    expect(live.aborted).toBe(true) // the stream closes with the component
  })

  it('marks everything read from the menu', async () => {
    const user = userEvent.setup()
    await renderBell()
    act(() => live.push({ event: 'ready', data: '{"unread":2}' }))
    await user.click(screen.getByRole('button', { name: /Notifications/ }))
    expect(await screen.findByText('SWE')).toBeTruthy()
    await user.click(screen.getByRole('button', { name: 'Mark all read' }))
    expect(posted).toEqual([{ ids: null }])
    expect(await screen.findByRole('button', { name: 'Notifications' })).toBeTruthy()
    await user.keyboard('{Escape}')
    expect(screen.queryByRole('dialog')).toBeNull()
  })
})
