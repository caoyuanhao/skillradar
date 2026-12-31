// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Exam, ExamProblem, ExamSummary } from '../api/practice'
import { clock } from '../lib/format'

vi.mock('../auth/AuthContext', () => ({ useAuth: () => ({ status: 'signed-in', session: null }) }))

const prob = (over: Partial<ExamProblem>): ExamProblem => ({
  position: 1,
  problemId: 1,
  slug: 'calm-streak',
  title: 'Calm Streak',
  difficulty: 'easy',
  tags: ['sliding-window'],
  points: 0,
  passed: null,
  total: null,
  attempts: 0,
  pending: 0,
  solved: false,
  solvedAfterSeconds: null,
  ...over,
})

const exam = (over: Partial<Exam>): Exam => ({
  id: 7,
  status: 'active',
  minutes: 60,
  focus: [],
  company: null,
  startedAt: '2027-01-04T10:00:00Z',
  endsAt: '2027-01-04T11:00:00Z',
  finishedAt: null,
  remainingSeconds: 1500,
  problems: [
    prob({ points: 100, passed: 10, total: 10, attempts: 2, solved: true, solvedAfterSeconds: 754 }),
    prob({ position: 2, problemId: 2, slug: 'build-order', title: 'Build Order', difficulty: 'medium', points: 40, passed: 4, total: 10, attempts: 1 }),
    prob({ position: 3, problemId: 3, slug: 'coin-ways', title: 'Coin Ways', difficulty: 'hard' }),
  ],
  score: 140,
  maxScore: 300,
  solved: 1,
  topics: [{ tag: 'sliding-window', name: 'Sliding window', rating: 1230, mastery: 0.29 }],
  ...over,
})

const state = vi.hoisted(() => ({
  active: null as unknown,
  byId: null as unknown,
  list: [] as unknown[],
  calls: [] as { path: string; method: string; body?: string }[],
}))
vi.mock('../auth/session', async (orig) => ({
  ...(await orig<typeof import('../auth/session')>()),
  apiJson: vi.fn(async (path: string, init?: RequestInit) => {
    const method = init?.method ?? 'GET'
    state.calls.push({ path, method, body: init?.body as string | undefined })
    if (path === '/api/v1/mock-exams/active') return state.active ?? undefined
    if (path === '/api/v1/mock-exams' && method === 'GET') return state.list
    if (path === '/api/v1/mock-exams' && method === 'POST') return exam({})
    if (path === '/api/v1/mock-exams/7/finish') return exam({ status: 'finished' })
    if (path === '/api/v1/mock-exams/7') return state.byId
    if (path === '/api/v1/problem-tags') return [{ slug: 'graphs', name: 'Graphs', problems: 3 }]
    if (path.startsWith('/api/v1/oa/companies')) return [{ name: 'Acme', questions: 9, labelled: 3, lastReported: null }]
    if (path === '/api/v1/oa/profile?company=Acme') return { company: 'Acme', reports: 2, questions: 4, minutes: 70 }
    if (path === '/api/v1/oa/profile?company=Hooli') return { company: 'Hooli', reports: 0, questions: null, minutes: null }
    if (path === '/api/v1/problems?company=Acme&kind=practice&size=1') return { items: [], total: 0 }
    if (path === '/api/v1/problems?company=Hooli&kind=practice&size=1') return { items: [], total: 7 }
    throw new Error(`unexpected ${method} ${path}`)
  }),
}))

async function renderAt(url: string) {
  const { default: MockExamsPage, MockExamReportPage } = await import('./MockExamPage')
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={[url]}>
        <Routes>
          <Route path="/me/mock" element={<MockExamsPage />} />
          <Route path="/me/mock/:id" element={<MockExamReportPage />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

beforeEach(() => {
  state.active = null
  state.byId = null
  state.list = []
  state.calls.length = 0
})

afterEach(cleanup)

describe('clock', () => {
  it('formats minutes and hours', () => {
    expect(clock(0)).toBe('0:00')
    expect(clock(754)).toBe('12:34')
    expect(clock(3725.9)).toBe('1:02:05')
    expect(clock(-5)).toBe('0:00')
  })
})

describe('MockExamsPage', () => {
  it('starts an exam with the chosen size, time and topic', async () => {
    state.list = [
      { id: 3, status: 'finished', minutes: 45, company: 'Hooli', startedAt: '2027-01-02T10:00:00Z', finishedAt: '2027-01-02T10:40:00Z', questions: 2, solved: 1, score: 150, maxScore: 200 } satisfies ExamSummary,
    ]
    await renderAt('/me/mock')
    expect(await screen.findByText('New mock exam')).toBeTruthy()
    expect(await screen.findByText('150 / 200')).toBeTruthy() // history
    await userEvent.selectOptions(screen.getByLabelText('Problems'), '3')
    await userEvent.selectOptions(screen.getByLabelText('Time'), '90')
    await userEvent.selectOptions(screen.getByLabelText('Topics'), 'graphs')
    await userEvent.click(screen.getByRole('button', { name: 'Start' }))
    await waitFor(() =>
      expect(state.calls).toContainEqual({
        path: '/api/v1/mock-exams',
        method: 'POST',
        body: '{"questions":3,"minutes":90,"focus":["graphs"]}',
      }),
    )
  })

  it('composes for a company and shows its reported format', async () => {
    await renderAt('/me/mock?company=Acme')
    expect(await screen.findByText(/Reported Acme OAs: 4 problems, 70 min \(median of 2\)/)).toBeTruthy()
    await userEvent.click(screen.getByRole('button', { name: 'Start' }))
    await waitFor(() =>
      expect(state.calls).toContainEqual({
        path: '/api/v1/mock-exams',
        method: 'POST',
        body: '{"questions":2,"minutes":60,"focus":[],"company":"Acme"}',
      }),
    )
  })

  it("can take only a company's own problems, if the bank has any", async () => {
    await renderAt('/me/mock?company=Acme')
    await screen.findByText(/Reported Acme OAs/)
    expect(screen.queryByRole('checkbox')).toBeNull()
    cleanup()

    await renderAt('/me/mock?company=Hooli')
    const start = async () => {
      state.calls.length = 0
      await userEvent.click(screen.getByRole('button', { name: 'Start' }))
      await waitFor(() => expect(state.calls.some((c) => c.method === 'POST')).toBe(true))
      return JSON.parse(state.calls.find((c) => c.method === 'POST')!.body!)
    }
    const box = await screen.findByRole('checkbox', { name: 'Only problems reported at Hooli (7 in the bank)' })
    expect(await start()).toEqual({ questions: 2, minutes: 60, focus: [], company: 'Hooli' })
    await userEvent.click(box)
    expect(await start()).toEqual({ questions: 2, minutes: 60, focus: [], company: 'Hooli', onlyCompany: true })

    // The tick was for Hooli: naming another company clears it.
    const name = screen.getByRole('combobox', { name: 'For a company (optional)' })
    await userEvent.clear(name)
    await userEvent.type(name, 'Acme')
    await userEvent.tab()
    await waitFor(() => expect(screen.queryByRole('checkbox')).toBeNull())
    expect(await start()).toEqual({ questions: 2, minutes: 60, focus: [], company: 'Acme' })
  })

  it('shows the exam in progress with a clock, and finishes after a second click', async () => {
    state.active = exam({})
    await renderAt('/me/mock')
    expect((await screen.findByRole('timer')).textContent).toMatch(/^2[45]:\d\d$/)
    const rows = screen.getAllByRole('listitem').map((li) => li.textContent)
    expect(rows[0]).toContain('Calm Streak')
    expect(rows[0]).toContain('100 / 100 · 10/10 tests')
    expect(rows[1]).toContain('40 / 100 · 4/10 tests')
    expect(rows[2]).toContain('not tried')
    await userEvent.click(screen.getByRole('button', { name: 'Finish exam…' }))
    expect(state.calls.some((c) => c.path.endsWith('/finish'))).toBe(false)
    await userEvent.click(screen.getByRole('button', { name: 'Finish now' }))
    await waitFor(() => expect(state.calls).toContainEqual(expect.objectContaining({ path: '/api/v1/mock-exams/7/finish', method: 'POST' })))
  })

  it('reports a finished exam', async () => {
    state.byId = exam({ status: 'finished', finishedAt: '2027-01-04T10:41:30Z', remainingSeconds: 0 })
    await renderAt('/me/mock/7')
    expect(await screen.findByText('Mock exam report')).toBeTruthy()
    expect(screen.getByText('140 / 300')).toBeTruthy()
    expect(screen.getByText('41:30 of 60 min used', { exact: false })).toBeTruthy()
    const table = screen.getByRole('table')
    const first = within(table).getByRole('link', { name: 'Calm Streak' }).closest('tr')!
    expect([...first.querySelectorAll('td')].map((td) => td.textContent)).toEqual([
      'Calm Streak easy',
      '100',
      '10/10',
      '2',
      '12:34',
    ])
    expect(screen.getByText('· 29% on a medium problem')).toBeTruthy()
  })
})
