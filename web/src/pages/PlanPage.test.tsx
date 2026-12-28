// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { PlanItem, StudyPlan } from '../api/practice'
import { dayLabel } from '../lib/format'

const item = (over: Partial<PlanItem>): PlanItem => ({
  kind: 'new',
  problemId: 1,
  slug: 'grid-escape',
  title: 'Warehouse Escape Route',
  difficulty: 'medium',
  tags: ['bfs', 'graphs'],
  minutes: 35,
  judgeable: true,
  sourceLabel: null,
  externalUrl: null,
  expected: 0.58,
  mastery: 0.24,
  forCompanies: ['Acme'],
  dueOn: null,
  ...over,
})

const acme = { applicationId: 9, company: 'Acme', title: 'SWE Intern', date: '2027-01-07' }

const state = vi.hoisted(() => ({ plan: null as unknown, calls: [] as { path: string; method: string; body?: string }[] }))
vi.mock('../auth/session', async (orig) => ({
  ...(await orig<typeof import('../auth/session')>()),
  apiJson: vi.fn(async (path: string, init?: RequestInit) => {
    state.calls.push({ path, method: init?.method ?? 'GET', body: init?.body as string | undefined })
    if (path.startsWith('/api/v1/me/study-plan')) return state.plan
    if (path === '/api/v1/problem-tags')
      return [
        { slug: 'graphs', name: 'Graphs', problems: 2 },
        { slug: 'bfs', name: 'BFS', problems: 1 },
        { slug: 'math', name: 'Math', problems: 1 },
      ]
    if (path === '/api/v1/me/study-settings') return JSON.parse(init!.body as string)
    if (path.endsWith('/done')) return undefined
    throw new Error(`unexpected ${path}`)
  }),
}))

async function renderPage() {
  const { default: PlanPage } = await import('./PlanPage')
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter>
        <PlanPage />
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

beforeEach(() => {
  state.calls.length = 0
  state.plan = {
    today: '2027-01-04',
    dailyMinutes: 60,
    until: '2027-01-06',
    deadlines: [acme],
    days: [
      {
        date: '2027-01-04',
        capacity: 60,
        minutes: 50,
        deadlines: [],
        items: [
          item({ kind: 'review', problemId: 5, slug: 'calm-streak', title: 'Calm Streak', difficulty: 'easy', tags: [], minutes: 15, expected: null, mastery: null, forCompanies: [], dueOn: '2027-01-02' }),
          item({}),
        ],
      },
      {
        date: '2027-01-05',
        capacity: 60,
        minutes: 20,
        deadlines: [],
        items: [
          item({ problemId: 7, slug: 'lc-7', title: 'Reverse Integer', difficulty: 'easy', tags: ['math'], minutes: 20, judgeable: false, sourceLabel: 'LeetCode 7', externalUrl: 'https://leetcode.com/problems/reverse-integer/' }),
        ],
      },
      { date: '2027-01-07', capacity: 60, minutes: 0, deadlines: [acme], items: [] },
    ],
    newProblems: 2,
    reviews: 1,
    unplacedReviews: 2,
    candidatesLeft: 40,
    uniformTopics: false,
    oaBasis: [{ company: 'Acme', labelled: 12, reports: 1 }],
  } satisfies StudyPlan
})

afterEach(cleanup)

describe('dayLabel', () => {
  it('names nearby days and dates the rest', () => {
    expect(dayLabel('2027-01-04', '2027-01-04')).toBe('Today')
    expect(dayLabel('2027-01-05', '2027-01-04')).toBe('Tomorrow')
    expect(dayLabel('2027-01-07', '2027-01-04')).toBe('Thu, Jan 7')
  })
})

describe('PlanPage', () => {
  it('shows each day with reviews, new problems and why they were picked', async () => {
    await renderPage()
    expect(await screen.findByText('Today')).toBeTruthy()
    expect(screen.getByText('50 of 60 min')).toBeTruthy()
    const review = screen.getByRole('link', { name: 'Calm Streak' })
    expect(review.getAttribute('href')).toBe('/practice/calm-streak')
    const fresh = screen.getByRole('link', { name: 'Warehouse Escape Route' })
    expect(fresh.getAttribute('href')).toBe('/practice/grid-escape')
    await waitFor(() =>
      expect(fresh.closest('li')!.textContent).toContain('BFS · Graphs — BFS is at 24% · 58% predicted chance · for Acme'),
    )
    expect(screen.getByText('Acme OA')).toBeTruthy()
    expect(screen.getByText('Day by day until your last OA (Acme, Thu, Jan 7).')).toBeTruthy()
    expect(screen.getByText("2 reviews don't fit in your budget before the plan ends.")).toBeTruthy()
    expect(screen.queryByText(/Every topic counts the same/)).toBeNull()
    const basis = screen.getByText(/12 reported questions, blended with all OAs/)
    expect(within(basis).getByRole('link').getAttribute('href')).toBe('/me/oa?company=Acme')
  })

  it('links external problems out and marks them done', async () => {
    await renderPage()
    const ext = await screen.findByRole('link', { name: 'Reverse Integer' })
    expect(ext.getAttribute('href')).toBe('https://leetcode.com/problems/reverse-integer/')
    expect(screen.getAllByRole('button', { name: 'Mark done' })).toHaveLength(1)
    await userEvent.click(screen.getByRole('button', { name: 'Mark done' }))
    await waitFor(() => expect(state.calls).toContainEqual({ path: '/api/v1/me/problems/lc-7/done', method: 'PUT', body: undefined }))
  })

  it('saves the daily budget', async () => {
    await renderPage()
    await userEvent.selectOptions(await screen.findByLabelText('Minutes a day'), '90')
    await waitFor(() =>
      expect(state.calls).toContainEqual(
        expect.objectContaining({ path: '/api/v1/me/study-settings', method: 'PUT', body: '{"dailyMinutes":90}' }),
      ),
    )
  })

  it('says so when no OA profiles are loaded', async () => {
    state.plan = { ...(state.plan as StudyPlan), uniformTopics: true, oaBasis: [] }
    await renderPage()
    expect(await screen.findByText(/Every topic counts the same/)).toBeTruthy()
  })

  it('without deadlines plans the next week', async () => {
    state.plan = { ...(state.plan as StudyPlan), deadlines: [], days: [] }
    await renderPage()
    expect(await screen.findByText(/The next 7 days/)).toBeTruthy()
    expect(state.calls[0].path).toBe('/api/v1/me/study-plan?days=7')
  })
})
