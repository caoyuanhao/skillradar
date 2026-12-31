// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, cleanup, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { ProblemDetail, Submission, SubmissionDetail } from '../api/practice'
import { emitLive } from '../auth/live'
import { ApiError } from '../auth/session'

// ---------------------------------------------------------------- fakes

const auth = vi.hoisted(() => ({ status: 'signed-in' as 'signed-in' | 'signed-out' }))
vi.mock('../auth/AuthContext', () => ({ useAuth: () => ({ status: auth.status, session: null }) }))

type Handler = (path: string, init?: RequestInit) => unknown
const server = vi.hoisted(() => ({ handle: null as unknown as Handler, calls: [] as { path: string; init?: RequestInit }[] }))
vi.mock('../auth/session', async (orig) => {
  const real = await orig<typeof import('../auth/session')>()
  return {
    ...real,
    apiJson: vi.fn(async (path: string, init?: RequestInit) => {
      server.calls.push({ path, init })
      return server.handle(path, init)
    }),
  }
})

const problem: ProblemDetail = {
  id: 9,
  slug: 'pair-sum-count',
  title: 'Matching Crate Pairs',
  difficulty: 'easy',
  tags: ['arrays-hashing'],
  companies: [],
  origin: 'manual',
  externalUrl: null,
  sourceLabel: null,
  judgeable: true,
  status: null,
  statement: 'Count pairs that sum to **K**.\n\n### Input\nThe first line has `n` and `K`.',
  timeLimitMs: 1000,
  memoryLimitMb: 256,
  checker: 'tokens',
  starter: null,
  samples: [{ input: '5 6\n1 5 3 3 2\n', output: '2\n' }],
  visibleTests: [],
  hiddenTests: 11,
  languages: [
    { id: 'cpp', name: 'C++ (g++ 14)', timeLimit: '1000 ms' },
    { id: 'java', name: 'Java 25', timeLimit: '2500 ms' },
    { id: 'python', name: 'Python 3.13', timeLimit: '5000 ms' },
  ],
  recentSubmissions: [],
  retired: false,
}

// Solved by completing a class; unit tests judge it.
const unitProblem: ProblemDetail = {
  ...problem,
  tags: ['design'],
  companies: ['Hooli', 'Acme'],
  origin: 'imported',
  statement: '## Level 1\n\n| Call | Result |\n|---|---|\n| `get("a")` | `None` |',
  starter: 'class Store:\n    def get(self, key: str) -> int | None:\n        raise NotImplementedError\n',
  samples: [],
  visibleTests: ['TestLevel1.test_get', 'TestLevel1.test_set', 'TestLevel2.test_scan'],
  hiddenTests: 0,
  languages: [{ id: 'python', name: 'Python 3.13', timeLimit: '10000 ms' }],
}

const summary = (over: Partial<Submission> = {}): Submission => ({
  id: 41,
  problemId: 9,
  problemSlug: 'pair-sum-count',
  problemTitle: 'Matching Crate Pairs',
  language: 'python',
  status: 'queued',
  verdict: null,
  passed: null,
  total: null,
  timeMs: null,
  memoryKb: null,
  createdAt: '2026-12-12T00:00:00Z',
  finishedAt: null,
  ...over,
})

const detail = (over: Partial<SubmissionDetail> = {}): SubmissionDetail => ({
  ...summary(),
  source: 'print(2)',
  compileOutput: null,
  results: null,
  message: null,
  ...over,
})

const done = detail({
  status: 'done',
  verdict: 'WA',
  passed: 0,
  total: 12,
  timeMs: 16,
  memoryKb: 23_000,
  results: [{ id: 1, verdict: 'WA', timeMs: 16, memoryKb: 23_000, sample: true, reason: 'token 1 differs', output: '0\n' }],
})

let submission: SubmissionDetail

function routes(p: ProblemDetail = problem, activeExam: unknown = undefined): Handler {
  return (path, init) => {
    if (path === '/api/v1/mock-exams/active') return activeExam
    if (path.endsWith('/done')) return undefined
    if (path === '/api/v1/problem-tags') return [{ slug: 'arrays-hashing', name: 'Arrays & hashing', problems: 3 }]
    if (path.startsWith('/api/v1/problems/')) return p
    if (path === '/api/v1/submissions' && init?.method === 'POST') return summary()
    if (path === '/api/v1/submissions/41') return submission
    throw new Error(`unexpected ${init?.method ?? 'GET'} ${path}`)
  }
}

async function renderPage(slug = 'pair-sum-count') {
  const { default: ProblemPage } = await import('./ProblemPage')
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={[`/practice/${slug}`]}>
        <Routes>
          <Route path="/practice/:slug" element={<ProblemPage />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

const editor = () => screen.getByRole('textbox', { name: 'Source code' }) as HTMLTextAreaElement

beforeEach(() => {
  auth.status = 'signed-in'
  server.calls = []
  server.handle = routes()
  submission = detail()
  localStorage.clear()
})

afterEach(() => {
  cleanup()
  vi.useRealTimers()
})

// ---------------------------------------------------------------- tests

describe('ProblemPage', () => {
  it('renders the statement, samples and limits', async () => {
    await renderPage()
    expect(await screen.findByRole('heading', { name: /Matching Crate Pairs/ })).toBeTruthy()
    expect(screen.getAllByText('K').map((e) => e.tagName)).toEqual(['STRONG', 'CODE'])
    expect(screen.getByText('n').tagName).toBe('CODE')
    expect(screen.getByRole('heading', { name: 'Input' })).toBeTruthy()
    expect(screen.getByText(/Judged on 1 sample and 11 hidden tests/)).toBeTruthy()
    expect(await screen.findByText(/Arrays & hashing/)).toBeTruthy() // tag name, not slug
    expect(editor().value).toContain('#include <bits/stdc++.h>')
  })

  it('opens unit-tested problems with their starter code, in their language', async () => {
    localStorage.setItem('skillradar:language', 'cpp') // used last, but this problem is Python only
    server.handle = routes(unitProblem)
    await renderPage()
    expect(await screen.findByText(/10000 ms · 256 MB · reported at Hooli, Acme/)).toBeTruthy()
    expect(screen.getByRole('columnheader', { name: 'Result' })).toBeTruthy()
    expect(screen.getByRole('cell', { name: 'get("a")' })).toBeTruthy()
    expect(editor().value).toBe(unitProblem.starter)
    expect((screen.getByRole('combobox') as HTMLSelectElement).value).toBe('python')
    expect(screen.getByText(/keep its names and parameters/)).toBeTruthy()
    expect(screen.queryByText(/Read standard input/)).toBeNull()
    expect(screen.getByText('Judged on 3 visible tests')).toBeTruthy()
    expect(screen.getByText('TestLevel2.test_scan')).toBeTruthy()

    const user = userEvent.setup()
    await user.type(editor(), '# mine')
    vi.spyOn(window, 'confirm').mockReturnValueOnce(true)
    await user.click(screen.getByRole('button', { name: 'Reset' }))
    expect(editor().value).toBe(unitProblem.starter)
    expect(localStorage.getItem('skillradar:language')).toBe('cpp') // the preference stays
  })

  it('names visible unit tests and counts them per level', async () => {
    const test = (id: number, name: string, verdict: 'AC' | 'WA') =>
      ({ id, name, verdict, timeMs: 40, memoryKb: 12_000, sample: true, ...(verdict === 'WA' && { reason: 'an assertion failed', stderr: 'AssertionError: 1 != 2' }) })
    submission = detail({
      status: 'done',
      verdict: 'WA',
      passed: 2,
      total: 3,
      results: [test(1, 'TestLevel1.test_get', 'AC'), test(2, 'TestLevel1.test_set', 'AC'), test(3, 'TestLevel2.test_scan', 'WA')],
    })
    server.handle = routes({ ...unitProblem, recentSubmissions: [summary({ status: 'done', verdict: 'WA' })] })
    await renderPage()
    const panel = (await screen.findByText('2/3 tests')).closest('.result') as HTMLElement
    expect(within(panel).getByText('Level1').textContent).toBe('Level1 2/2')
    expect(within(panel).getByText('Level2').textContent).toBe('Level2 0/1')
    const failed = within(panel).getByText('TestLevel2.test_scan').closest('li') as HTMLElement
    expect(within(failed).getByLabelText('stderr').textContent).toBe('AssertionError: 1 != 2')
    expect(screen.queryByText(/not run/)).toBeNull()
  })

  it('counts tests that never ran, and says why', async () => {
    const slow = { id: 1, name: 'TestLevel1.test_get', verdict: 'TLE' as const, timeMs: 10_010, memoryKb: 12_000, sample: true }
    submission = detail({ status: 'done', verdict: 'TLE', passed: 0, total: 3, results: [slow] })
    const recentSubmissions = [summary({ status: 'done', verdict: 'TLE' })]
    server.handle = routes({ ...unitProblem, recentSubmissions })
    await renderPage()
    const panel = (await screen.findByText('0/3 tests')).closest('.result') as HTMLElement
    expect(within(panel).getByText('Level1').textContent).toBe('Level1 0/2')
    expect(within(panel).getByText('Level2').textContent).toBe('Level2 0/1')
    expect(within(panel).getByText(/^2 more tests were not run/)).toBeTruthy()

    // With hidden tests the levels can't be counted from here.
    cleanup()
    server.handle = routes({ ...unitProblem, hiddenTests: 1, recentSubmissions })
    await renderPage()
    await screen.findByText('0/3 tests')
    expect(screen.queryByText('Level1')).toBeNull()

    // Ordinary problems stop at the first failure: nothing to explain.
    cleanup()
    server.handle = routes({ ...problem, recentSubmissions })
    await renderPage()
    await screen.findByText('0/3 tests')
    expect(screen.queryByText(/not run/)).toBeNull()
  })

  it('marks generated problems and only those', async () => {
    await renderPage()
    await screen.findByRole('heading', { name: /Matching Crate Pairs/ })
    expect(screen.queryByText('AI-generated')).toBeNull()
    cleanup()
    server.handle = routes({ ...problem, origin: 'generated' })
    await renderPage()
    await screen.findByRole('heading', { name: /Matching Crate Pairs/ })
    expect(screen.getByText('AI-generated')).toBeTruthy()
  })

  it('shows a retired problem read-only, with past submissions', async () => {
    server.handle = routes({
      ...problem,
      retired: true,
      recentSubmissions: [
        { id: 7, problemId: problem.id, language: 'cpp', status: 'done', verdict: 'AC', passed: 12, total: 12, createdAt: '2026-12-01T10:00:00Z' },
      ],
    } as ProblemDetail)
    await renderPage()
    expect(await screen.findByText(/This problem was retired/)).toBeTruthy()
    expect(screen.getByText('#7')).toBeTruthy()
    expect(screen.queryByRole('button', { name: 'Submit' })).toBeNull()
    expect(screen.queryByRole('textbox')).toBeNull()
  })

  it('asks anonymous visitors to sign in instead of submitting', async () => {
    auth.status = 'signed-out'
    await renderPage()
    const link = await screen.findByRole('link', { name: 'Sign in to submit' })
    expect(link.getAttribute('href')).toBe('/login?next=%2Fpractice%2Fpair-sum-count')
    expect(screen.queryByRole('button', { name: 'Submit' })).toBeNull()
  })

  it('submits, then shows the verdict when the live push arrives', async () => {
    const user = userEvent.setup()
    await renderPage()
    await user.selectOptions(await screen.findByRole('combobox'), 'python')
    await user.clear(editor())
    await user.type(editor(), 'print(0)')
    await user.click(screen.getByRole('button', { name: 'Submit' }))

    const post = server.calls.find((c) => c.init?.method === 'POST')!
    expect(JSON.parse(post.init!.body as string)).toEqual({ problemId: 9, language: 'python', source: 'print(0)' })
    expect(await screen.findByText('Queued…')).toBeTruthy()

    submission = done
    act(() => emitLive({ event: 'submission', data: JSON.stringify(summary({ status: 'done', verdict: 'WA' })) }))
    const result = await screen.findByText('Wrong answer')
    const panel = result.closest('.result') as HTMLElement
    expect(within(panel).getByText(/0\/12 tests · 16 ms · 22.5 MB/)).toBeTruthy()
    expect(within(panel).getByText('token 1 differs')).toBeTruthy()
    expect(within(panel).getByLabelText('Your output').textContent).toBe('0\n')
  })

  it('falls back to polling while a submission is pending', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime })
    await renderPage()
    await user.click(await screen.findByRole('button', { name: 'Submit' }))
    expect(await screen.findByText('Queued…')).toBeTruthy()

    submission = detail({ status: 'running' })
    await act(() => vi.advanceTimersByTimeAsync(3100))
    expect(await screen.findByText('Judging…')).toBeTruthy()

    submission = done
    await act(() => vi.advanceTimersByTimeAsync(3100))
    expect(await screen.findByText('Wrong answer')).toBeTruthy()

    // Once done, polling stops.
    const polls = server.calls.filter((c) => c.path === '/api/v1/submissions/41').length
    await act(() => vi.advanceTimersByTimeAsync(10_000))
    expect(server.calls.filter((c) => c.path === '/api/v1/submissions/41').length).toBe(polls)
  })

  it('ignores pushes for other submissions', async () => {
    const user = userEvent.setup()
    await renderPage()
    await user.click(await screen.findByRole('button', { name: 'Submit' }))
    await screen.findByText('Queued…')
    const before = server.calls.length
    act(() => emitLive({ event: 'submission', data: JSON.stringify(summary({ id: 99, problemSlug: 'other' })) }))
    await new Promise((r) => setTimeout(r, 50))
    expect(server.calls.slice(before).some((c) => c.path === '/api/v1/submissions/41')).toBe(false)
  })

  it('shows why a submission was refused', async () => {
    server.handle = (path, init) => {
      if (init?.method === 'POST') throw new ApiError(429, 'wait for your earlier submissions to finish')
      return routes()(path, init)
    }
    const user = userEvent.setup()
    await renderPage()
    await user.click(await screen.findByRole('button', { name: 'Submit' }))
    expect((await screen.findByRole('alert')).textContent).toContain('wait for your earlier submissions')
  })

  it('keeps a draft per language and restores it', async () => {
    const user = userEvent.setup()
    const first = await renderPage()
    await screen.findByRole('combobox')
    await user.clear(editor())
    await user.type(editor(), 'int main(){{}')
    await waitFor(() => expect(localStorage.getItem('skillradar:draft:pair-sum-count:cpp')).toBe('int main(){}'))

    await user.selectOptions(screen.getByRole('combobox'), 'python')
    expect(editor().value).toContain('import sys') // python starter, not the C++ draft
    first.unmount()

    await renderPage() // language and draft come back
    await screen.findByRole('combobox')
    expect((screen.getByRole('combobox') as HTMLSelectElement).value).toBe('python')
    await user.selectOptions(screen.getByRole('combobox'), 'cpp')
    expect(editor().value).toBe('int main(){}')
  })

  it('reset asks first and restores the starter', async () => {
    const user = userEvent.setup()
    await renderPage()
    await screen.findByRole('combobox')
    await user.type(editor(), 'garbage')
    const confirm = vi.spyOn(window, 'confirm').mockReturnValueOnce(false).mockReturnValueOnce(true)
    await user.click(screen.getByRole('button', { name: 'Reset' }))
    expect(editor().value).toContain('garbage')
    await user.click(screen.getByRole('button', { name: 'Reset' }))
    expect(editor().value).not.toContain('garbage')
    expect(confirm).toHaveBeenCalledTimes(2)
  })

  it('Tab indents and Ctrl+Enter submits', async () => {
    const user = userEvent.setup()
    await renderPage()
    await screen.findByRole('combobox')
    await user.clear(editor())
    await user.type(editor(), 'x')
    await user.keyboard('{Tab}')
    expect(editor().value).toBe('x    ')
    expect(document.activeElement).toBe(editor())
    await user.keyboard('{Control>}{Enter}{/Control}')
    await waitFor(() => expect(server.calls.some((c) => c.init?.method === 'POST')).toBe(true))
  })

  it('does not submit an empty editor', async () => {
    const user = userEvent.setup()
    await renderPage()
    await screen.findByRole('combobox')
    await user.clear(editor())
    expect((screen.getByRole('button', { name: 'Submit' }) as HTMLButtonElement).disabled).toBe(true)
    await user.keyboard('{Control>}{Enter}{/Control}')
    expect(server.calls.some((c) => c.init?.method === 'POST')).toBe(false)
  })

  it('links external problems out instead of showing an editor', async () => {
    server.handle = routes({
      ...problem,
      origin: 'external',
      judgeable: false,
      statement: null,
      externalUrl: 'https://leetcode.com/problems/two-sum/',
      sourceLabel: 'LeetCode 1',
      samples: [],
      languages: [],
    })
    await renderPage()
    const link = await screen.findByRole('link', { name: /LeetCode 1/ })
    expect(link.getAttribute('href')).toBe('https://leetcode.com/problems/two-sum/')
    expect(link.getAttribute('rel')).toContain('noopener')
    expect(screen.queryByRole('textbox')).toBeNull()

    await userEvent.click(screen.getByRole('button', { name: 'Mark done' }))
    await waitFor(() =>
      expect(server.calls).toContainEqual(
        expect.objectContaining({ path: '/api/v1/me/problems/pair-sum-count/done', init: { method: 'PUT' } }),
      ),
    )
  })

  it('shows the exam clock when the problem is part of the exam in progress', async () => {
    const exam = { id: 7, status: 'active', remainingSeconds: 600, problems: [{ problemId: 9 }] }
    server.handle = routes(problem, exam)
    await renderPage()
    expect((await screen.findByRole('timer')).textContent).toMatch(/^(10:00|9:5\d)$/)
    expect(screen.getByRole('link', { name: 'Back to the exam' }).getAttribute('href')).toBe('/me/mock')
  })

  it('shows no exam clock for other problems', async () => {
    server.handle = routes(problem, { id: 7, status: 'active', remainingSeconds: 600, problems: [{ problemId: 1 }] })
    await renderPage()
    await screen.findByText('Matching Crate Pairs')
    await waitFor(() => expect(server.calls.some((c) => c.path === '/api/v1/mock-exams/active')).toBe(true))
    expect(screen.queryByRole('timer')).toBeNull()
  })

  it('reports a missing problem', async () => {
    server.handle = () => {
      throw new ApiError(404, 'problem not found')
    }
    await renderPage('nope')
    expect((await screen.findByRole('alert')).textContent).toBe('problem not found')
  })
})
