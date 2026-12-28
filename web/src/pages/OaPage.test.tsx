// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { OaProfile, OaReport } from '../api/oa'

const profile = (over: Partial<OaProfile>): OaProfile => ({
  company: 'Acme',
  known: true,
  indexed: 42,
  labelled: 15,
  reports: 0,
  lastReported: '2026-11',
  topics: [
    { tag: 'graphs', name: 'Graphs', share: 0.4, typical: 0.08 },
    { tag: 'bfs', name: 'BFS', share: 0.18, typical: 0.04 },
  ],
  difficulty: { hard: 3, easy: 1 },
  formats: { sql: 2, algorithm: 40 },
  platforms: {},
  minutes: null,
  questions: null,
  source: { name: 'Some Index', url: 'https://example.com/index', license: 'CC BY 4.0', asOf: '2026-12-28' },
  ...over,
})

const state = vi.hoisted(() => ({
  profile: null as unknown,
  reports: [] as unknown[],
  calls: [] as { path: string; method: string; body?: string }[],
}))
vi.mock('../auth/session', async (orig) => ({
  ...(await orig<typeof import('../auth/session')>()),
  apiJson: vi.fn(async (path: string, init?: RequestInit) => {
    const method = init?.method ?? 'GET'
    state.calls.push({ path, method, body: init?.body as string | undefined })
    if (path.startsWith('/api/v1/oa/companies'))
      return [{ name: 'Acme', questions: 42, labelled: 15, lastReported: '2026-11' }]
    if (path.startsWith('/api/v1/oa/profile')) return state.profile
    if (path === '/api/v1/problem-tags')
      return [
        { slug: 'graphs', name: 'Graphs', problems: 2 },
        { slug: 'bfs', name: 'BFS', problems: 1 },
      ]
    if (path === '/api/v1/me/oa-reports' && method === 'GET') return state.reports
    if (path === '/api/v1/me/oa-reports') return { id: 1, ...JSON.parse(init!.body as string) }
    if (path === '/api/v1/me/oa-reports/5') return undefined
    throw new Error(`unexpected ${method} ${path}`)
  }),
}))

async function renderAt(url: string) {
  const { default: OaPage } = await import('./OaPage')
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={[url]}>
        <OaPage />
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

beforeEach(() => {
  state.calls.length = 0
  state.reports = []
  state.profile = profile({})
})

afterEach(cleanup)

describe('OaPage', () => {
  it('opens a profile with its topics, sample size and source', async () => {
    await renderAt('/me/oa')
    await userEvent.click(await screen.findByRole('button', { name: 'Acme (42)' }))
    expect(await screen.findByText('Acme: OA topics')).toBeTruthy()
    expect(screen.getByText('From 15 coding questions with topics, blended with the mix over all OAs.')).toBeTruthy()
    expect(screen.getByRole('link', { name: 'Graphs' }).closest('li')!.textContent).toBe('Graphs40.0%all OAs 8%')
    expect(screen.getByText('42 OA questions in the public index, latest 2026-11')).toBeTruthy()
    expect(screen.getByText('Kinds: coding 40, SQL 2')).toBeTruthy()
    expect(screen.getByText('Difficulty: easy 1, hard 3')).toBeTruthy()
    expect(screen.getByRole('link', { name: 'Some Index' }).getAttribute('href')).toBe('https://example.com/index')
    expect(screen.getByRole('link', { name: 'Mock exam for Acme' }).getAttribute('href')).toBe('/me/mock?company=Acme')
  })

  it('says when there is little or nothing to go on', async () => {
    state.profile = profile({ labelled: 1 })
    await renderAt('/me/oa?company=Acme')
    expect(await screen.findByText(/^Only 1 coding question with topics/)).toBeTruthy()
    cleanup()
    state.profile = profile({ known: false, labelled: 0, indexed: 0 })
    await renderAt('/me/oa?company=Nobody')
    expect(await screen.findByText(/No reports for this company yet/)).toBeTruthy()
  })

  it('reports an OA as labels only', async () => {
    await renderAt('/me/oa')
    await userEvent.type(screen.getByLabelText('Company you took it for'), 'Acme')
    await userEvent.selectOptions(screen.getByLabelText('Platform'), 'codesignal')
    await userEvent.type(screen.getByLabelText('Minutes allowed'), '70')
    await screen.findAllByRole('option', { name: 'Graphs' })
    await userEvent.selectOptions(screen.getByLabelText('Problem 1 topics'), 'graphs')
    await userEvent.selectOptions(screen.getByLabelText('Problem 1 topics'), 'bfs')
    await userEvent.click(screen.getByRole('button', { name: 'Remove Graphs from problem 1' }))
    await userEvent.selectOptions(screen.getByLabelText('Problem 1 difficulty'), 'hard')
    await userEvent.click(screen.getByRole('button', { name: 'Add a problem' }))
    await userEvent.click(screen.getByRole('button', { name: 'Save report' }))
    expect(await screen.findByText(/^Saved\./)).toBeTruthy()
    const post = state.calls.find((c) => c.method === 'POST')!
    expect(JSON.parse(post.body!)).toEqual({
      company: 'Acme',
      takenOn: expect.stringMatching(/^\d{4}-\d\d$/),
      platform: 'codesignal',
      minutes: 70,
      questions: [
        { topics: ['bfs'], difficulty: 'hard' },
        { topics: [], difficulty: null },
      ],
    })
    expect(document.querySelector('textarea')).toBeNull() // nowhere to paste a question
  })

  it('lists and deletes own reports', async () => {
    state.reports = [
      { id: 5, company: 'Hooli', takenOn: '2026-10', platform: 'hackerrank', minutes: 90, questions: [{ topics: [], difficulty: null }], createdAt: '2026-10-05T00:00:00Z' } satisfies OaReport,
    ]
    await renderAt('/me/oa')
    expect(await screen.findByText('· 2026-10 · 1 problem · 90 min · HackerRank')).toBeTruthy()
    await userEvent.click(screen.getByRole('button', { name: 'Delete the Hooli report of 2026-10' }))
    await waitFor(() =>
      expect(state.calls).toContainEqual({ path: '/api/v1/me/oa-reports/5', method: 'DELETE', body: undefined }),
    )
  })
})
