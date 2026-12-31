// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { type ProblemFilters, type ProblemSummary, problemQuery } from '../api/practice'

const auth = vi.hoisted(() => ({ status: 'signed-out' as 'signed-in' | 'signed-out' }))
vi.mock('../auth/AuthContext', () => ({ useAuth: () => ({ status: auth.status, session: null }) }))

const calls = vi.hoisted(() => [] as string[])
const state = vi.hoisted(() => ({ items: [] as unknown[], total: 0, companies: [] as unknown[] }))
vi.mock('../auth/session', async (orig) => ({
  ...(await orig<typeof import('../auth/session')>()),
  apiJson: vi.fn(async (path: string) => {
    calls.push(path)
    if (path === '/api/v1/problem-tags')
      return [
        { slug: 'graphs', name: 'Graphs', problems: 2 },
        { slug: 'bfs', name: 'BFS', problems: 1 },
      ]
    if (path === '/api/v1/problem-companies') return state.companies
    return { items: state.items, total: state.total, page: 0, size: 50 }
  }),
}))

const row = (over: Partial<ProblemSummary>): ProblemSummary => ({
  id: 1,
  slug: 'grid-escape',
  title: 'Warehouse Escape Route',
  difficulty: 'medium',
  tags: ['bfs', 'graphs'],
  companies: [],
  origin: 'manual',
  externalUrl: null,
  sourceLabel: null,
  judgeable: true,
  status: null,
  ...over,
})

function Where() {
  const l = useLocation()
  return <output data-testid="url">{l.pathname + l.search}</output>
}

async function renderList(url = '/practice') {
  const { default: ProblemsPage } = await import('./ProblemsPage')
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={[url]}>
        <Routes>
          <Route path="/practice" element={<ProblemsPage />} />
        </Routes>
        <Where />
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

const lastList = () => [...calls].reverse().find((c) => c.startsWith('/api/v1/problems?'))!

beforeEach(() => {
  auth.status = 'signed-out'
  calls.length = 0
  state.items = [
    row({ status: 'solved' }),
    row({
      id: 2,
      slug: 'lc-two-sum',
      title: 'Two Sum',
      difficulty: 'easy',
      tags: ['graphs'],
      origin: 'external',
      judgeable: false,
      externalUrl: 'https://leetcode.com/problems/two-sum/',
      sourceLabel: 'LeetCode 1',
    }),
  ]
  state.total = 2
  state.companies = []
})

afterEach(cleanup)

describe('problemQuery', () => {
  const f: ProblemFilters = { tag: '', company: '', difficulty: '', kind: '', status: '', q: '', page: 0 }
  it('sends only the filters that are set', () => {
    expect(problemQuery(f)).toBe('page=0&size=50')
    expect(
      problemQuery({ tag: 'bfs', company: 'Hooli Labs', difficulty: 'hard', kind: 'external', status: 'todo', q: '  a&b ', page: 2 }),
    ).toBe('tag=bfs&company=Hooli+Labs&difficulty=hard&kind=external&status=todo&q=a%26b&page=2&size=50')
  })
})

describe('ProblemsPage', () => {
  it('lists problems with tag names, links and progress', async () => {
    auth.status = 'signed-in'
    await renderList()
    const own = await screen.findByRole('link', { name: 'Warehouse Escape Route' })
    expect(own.getAttribute('href')).toBe('/practice/grid-escape')
    const ext = screen.getByRole('link', { name: /Two Sum/ })
    expect(ext.getAttribute('href')).toBe('https://leetcode.com/problems/two-sum/')
    expect(ext.getAttribute('target')).toBe('_blank')
    expect(ext.getAttribute('rel')).toContain('noopener')
    await waitFor(() => expect(screen.getByText('BFS, Graphs')).toBeTruthy())
    expect(screen.getByText('LeetCode 1')).toBeTruthy()
    expect(screen.getByLabelText('Solved')).toBeTruthy()
  })

  it('marks generated problems', async () => {
    state.items = [row({}), row({ id: 3, slug: 'ribbon-gap-pairs', title: 'Ribbon Gap Pairs', origin: 'generated' })]
    await renderList()
    await screen.findByRole('link', { name: 'Ribbon Gap Pairs' })
    const badges = screen.getAllByText('AI-generated')
    expect(badges).toHaveLength(1)
    expect(badges[0].closest('tr')?.textContent).toContain('Ribbon Gap Pairs')
    expect(badges[0].getAttribute('title')).toMatch(/brute force/)
  })

  it('filters by company once problems have company labels', async () => {
    const user = userEvent.setup()
    const first = await renderList()
    await screen.findByRole('link', { name: 'Warehouse Escape Route' })
    expect(screen.queryByRole('combobox', { name: 'Reported at' })).toBeNull()
    expect(screen.queryByRole('columnheader', { name: 'Reported at' })).toBeNull()
    first.unmount()

    state.companies = [
      { name: 'Acme', problems: 1 },
      { name: 'Hooli Labs', problems: 2 },
    ]
    state.items = [row({ companies: ['Acme', 'Hooli Labs'] }), row({ id: 5, slug: 'five', title: 'Five', companies: ['A', 'B', 'C', 'D', 'E'] })]
    await renderList()
    expect(await screen.findByRole('cell', { name: 'Acme, Hooli Labs' })).toBeTruthy()
    expect(screen.getByRole('cell', { name: 'A, B, C +2' })).toBeTruthy()
    await user.selectOptions(screen.getByRole('combobox', { name: 'Reported at' }), 'Hooli Labs (2)')
    await waitFor(() => expect(lastList()).toBe('/api/v1/problems?company=Hooli+Labs&page=0&size=50'))
    expect(screen.getByTestId('url').textContent).toBe('/practice?company=Hooli+Labs')
  })

  it('keeps filters in the URL and sends them to the API', async () => {
    const user = userEvent.setup()
    await renderList()
    await screen.findByRole('link', { name: 'Warehouse Escape Route' })
    await user.click(screen.getByRole('radio', { name: 'Hard' }))
    await user.click(screen.getByRole('radio', { name: 'LeetCode' }))
    await user.selectOptions(screen.getByRole('combobox'), 'bfs')
    await user.type(screen.getByRole('searchbox'), 'grid')
    await waitFor(() => expect(lastList()).toContain('q=grid'))
    expect(lastList()).toBe('/api/v1/problems?tag=bfs&difficulty=hard&kind=external&q=grid&page=0&size=50')
    expect(screen.getByTestId('url').textContent).toBe('/practice?tag=bfs&difficulty=hard&kind=external&q=grid')
  })

  it('restores filters from the URL', async () => {
    await renderList('/practice?difficulty=easy&kind=practice')
    await screen.findByRole('link', { name: 'Warehouse Escape Route' })
    expect(lastList()).toBe('/api/v1/problems?difficulty=easy&kind=practice&page=0&size=50')
    expect(screen.getByRole('radio', { name: 'Easy' }).getAttribute('aria-checked')).toBe('true')
  })

  it('hides the progress filter from anonymous visitors and never sends it', async () => {
    await renderList('/practice?status=solved')
    await screen.findByRole('link', { name: 'Warehouse Escape Route' })
    expect(screen.queryByRole('radiogroup', { name: 'Progress' })).toBeNull()
    expect(lastList()).not.toContain('status=')
  })

  it('pages through results and resets the page when a filter changes', async () => {
    state.total = 120
    const user = userEvent.setup()
    await renderList()
    expect(await screen.findByText(/Page 1 of 3 · 120 problems/)).toBeTruthy()
    expect((screen.getByRole('button', { name: 'Previous' }) as HTMLButtonElement).disabled).toBe(true)
    await user.click(screen.getByRole('button', { name: 'Next' }))
    await waitFor(() => expect(lastList()).toContain('page=1'))
    expect(screen.getByText(/Page 2 of 3/)).toBeTruthy()
    await user.click(screen.getByRole('radio', { name: 'Medium' }))
    await waitFor(() => expect(lastList()).toContain('difficulty=medium&page=0'))
  })

  it('says so when nothing matches', async () => {
    state.items = []
    state.total = 0
    await renderList()
    expect(await screen.findByText('No problems match these filters.')).toBeTruthy()
  })
})
