// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, render, screen, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { MasteryOverview, Review, TagMastery } from '../api/practice'

const today = new Date().toISOString().slice(0, 10)
const inDays = (n: number) => new Date(Date.parse(today) + n * 86_400_000).toISOString().slice(0, 10)

const tag = (over: Partial<TagMastery>): TagMastery => ({
  tag: 'graphs',
  name: 'Graphs',
  rating: 1200,
  mastery: 0.24,
  attempts: 0,
  solved: 0,
  updatedAt: null,
  ...over,
})

const review = (over: Partial<Review>): Review => ({
  problemId: 1,
  slug: 'grid-escape',
  title: 'Warehouse Escape Route',
  difficulty: 'medium',
  dueOn: today,
  intervalDays: 1,
  reviews: 0,
  solvedAt: '2026-12-20T10:00:00Z',
  ...over,
})

const state = vi.hoisted(() => ({ overview: null as unknown, reviews: [] as unknown[], calls: [] as string[] }))
vi.mock('../auth/session', async (orig) => ({
  ...(await orig<typeof import('../auth/session')>()),
  apiJson: vi.fn(async (path: string) => {
    state.calls.push(path)
    if (path === '/api/v1/me/mastery') return state.overview
    if (path.startsWith('/api/v1/me/reviews')) return state.reviews
    throw new Error(`unexpected ${path}`)
  }),
}))

async function renderPage() {
  const { default: ProgressPage } = await import('./ProgressPage')
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter>
        <ProgressPage />
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

beforeEach(() => {
  state.calls.length = 0
  state.overview = {
    tags: [
      tag({ tag: 'graphs', name: 'Graphs', rating: 1290, mastery: 0.35, attempts: 3, solved: 2 }),
      tag({ tag: 'heap', name: 'Heap', rating: 1150, mastery: 0.19, attempts: 1, solved: 0 }),
      tag({ tag: 'trees', name: 'Trees' }),
    ],
    solved: 2,
    attempted: 3,
    reviewsDue: 1,
  } satisfies MasteryOverview
  state.reviews = [
    review({}),
    review({ problemId: 2, slug: 'running-median', title: 'Running Median', difficulty: 'hard', dueOn: inDays(1) }),
  ]
})

afterEach(cleanup)

describe('ProgressPage', () => {
  it('lists tried topics weakest first and links the rest', async () => {
    await renderPage()
    const items = within(await screen.findByText('Topics, weakest first').then((h) => h.closest('section')!))
      .getAllByRole('listitem')
      .map((li) => li.textContent)
    expect(items[0]).toContain('Heap')
    expect(items[1]).toContain('Graphs')
    expect(items[1]).toContain('2 solved / 3 attempts · rating 1290')
    expect(screen.getByText('Not tried yet:', { exact: false })).toBeTruthy()
    expect(screen.getByRole('link', { name: 'Trees' }).getAttribute('href')).toBe('/practice?tag=trees')
  })

  it('shows the counts and splits the review queue into today and later', async () => {
    await renderPage()
    expect(await screen.findByText('Problems solved')).toBeTruthy()
    expect(screen.getByText('3 tried, not solved yet')).toBeTruthy()
    expect(screen.getByText('1 more this week')).toBeTruthy()
    const today = screen.getByRole('link', { name: 'Warehouse Escape Route' })
    expect(today.getAttribute('href')).toBe('/practice/grid-escape')
    expect(today.parentElement!.textContent).toContain('due today')
    expect(screen.getByRole('link', { name: 'Running Median' }).parentElement!.textContent).toContain('tomorrow')
    expect(state.calls).toContain('/api/v1/me/reviews?days=7')
  })

  it('invites a first solve when nothing is rated', async () => {
    state.overview = { tags: [tag({})], solved: 0, attempted: 0, reviewsDue: 0 }
    state.reviews = []
    await renderPage()
    expect(await screen.findByText('Nothing rated yet.', { exact: false })).toBeTruthy()
    expect(await screen.findByText('Nothing due today.')).toBeTruthy()
  })
})
