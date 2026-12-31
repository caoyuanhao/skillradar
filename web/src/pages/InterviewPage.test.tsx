// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Evaluation, Interview, InterviewStatus } from '../api/interviews'
import { ApiError } from '../auth/session'

const BASE = '/api/v1/mock-interviews'

const interview = (over: Partial<Interview>): Interview => ({
  id: 7,
  kind: 'behavioral',
  status: 'active',
  minutes: 30,
  questions: 3,
  question: 1,
  phase: 'questions',
  turns: 0,
  startedAt: '2027-01-04T10:00:00Z',
  finishedAt: null,
  scored: false,
  remainingSeconds: 1500,
  busy: false,
  messages: [{ from: 'interviewer', text: 'Tell me about a conflict.', at: '2027-01-04T10:00:00Z' }],
  ...over,
})

const replied = (over: Partial<Interview> = {}): Interview =>
  interview({
    turns: 1,
    messages: [
      { from: 'interviewer', text: 'Tell me about a conflict.', at: '2027-01-04T10:00:00Z' },
      { from: 'candidate', text: 'We argued.', at: '2027-01-04T10:02:00Z' },
      { from: 'interviewer', text: 'What was your part?', at: '2027-01-04T10:02:05Z' },
    ],
    ...over,
  })

const state = vi.hoisted(() => ({
  status: null as unknown,
  active: null as unknown,
  byId: null as unknown,
  list: [] as unknown[],
  level: 'NEW_GRAD',
  evaluation: null as unknown,
  evaluate: null as unknown as () => Promise<unknown>,
  answer: null as unknown as (body: unknown) => Promise<unknown>,
  calls: [] as { path: string; method: string; body?: unknown }[],
}))
vi.mock('../auth/session', async (orig) => ({
  ...(await orig<typeof import('../auth/session')>()),
  apiJson: vi.fn(async (path: string, init?: RequestInit) => {
    const method = init?.method ?? 'GET'
    const body = init?.body ? JSON.parse(init.body as string) : undefined
    state.calls.push({ path, method, body })
    if (path === '/api/v1/me/preferences') return { family: 'TECH', level: state.level }
    if (path === `${BASE}/status`) return state.status
    if (path === `${BASE}/active`) return state.active ?? undefined
    if (path === `${BASE}/consent`) {
      state.status = { ...(state.status as InterviewStatus), consented: method === 'PUT' }
      return undefined
    }
    if (path === BASE && method === 'GET') return state.list
    if (path === BASE) return (state.active = interview({}))
    if (path === `${BASE}/7/answers`) return state.answer(body)
    if (path === `${BASE}/7/finish`) {
      state.active = null
      return (state.byId = interview({ status: 'finished', finishedAt: '2027-01-04T10:05:00Z' }))
    }
    if (path === `${BASE}/7/evaluation`) return method === 'POST' ? state.evaluate() : state.evaluation
    if (path === `${BASE}/7` && method === 'DELETE') return undefined
    if (path === `${BASE}/7`) return state.byId
    throw new Error(`unexpected ${method} ${path}`)
  }),
}))

async function renderAt(url: string) {
  const { default: InterviewsPage, InterviewRecordPage } = await import('./InterviewPage')
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={[url]}>
        <Routes>
          <Route path="/me/interviews" element={<InterviewsPage />} />
          <Route path="/me/interviews/:id" element={<InterviewRecordPage />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

const sent = (method: string, path: string) => state.calls.filter((c) => c.method === method && c.path === path)

beforeEach(() => {
  state.status = {
    availability: 'ready',
    consentVersion: 1,
    consented: true,
    minutes: [15, 30, 45],
    themes: [
      { id: 'conflict', name: 'Disagreements' },
      { id: 'failure', name: 'Mistakes and setbacks' },
    ],
  } satisfies InterviewStatus
  state.active = null
  state.byId = null
  state.list = []
  state.level = 'NEW_GRAD'
  state.evaluation = { status: 'none', report: null, finishedAt: null } satisfies Evaluation
  state.evaluate = async () => (state.evaluation = { status: 'running', report: null, finishedAt: null })
  state.answer = async () => replied()
  state.calls.length = 0
  sessionStorage.clear()
})

afterEach(cleanup)

describe('before an interview', () => {
  it('says what happens to the answers and starts only after consent', async () => {
    state.status = { ...(state.status as InterviewStatus), consented: false }
    await renderAt('/me/interviews')
    expect(await screen.findByText(/sent to Anthropic, which normally keeps them for 30 days/)).toBeTruthy()
    expect(screen.queryByRole('button', { name: 'Start' })).toBeNull()
    await userEvent.click(screen.getByRole('button', { name: 'I agree' }))
    expect(await screen.findByRole('button', { name: 'Start' })).toBeTruthy()
    expect(sent('PUT', `${BASE}/consent`)[0].body).toEqual({ version: 1 })

    await userEvent.click(screen.getByRole('button', { name: 'Withdraw' }))
    expect(await screen.findByRole('button', { name: 'I agree' })).toBeTruthy()
  })

  it('starts with the chosen settings, the level taken from the profile', async () => {
    await renderAt('/me/interviews')
    await waitFor(() => expect((screen.getByLabelText('Preparing for') as HTMLSelectElement).value).toBe('new_grad'))
    await userEvent.selectOptions(screen.getByLabelText('Length'), '15')
    await userEvent.click(screen.getByLabelText('Mistakes and setbacks'))
    await userEvent.click(screen.getByRole('button', { name: 'Start' }))
    expect(await screen.findByText('Tell me about a conflict.')).toBeTruthy()
    expect(sent('POST', BASE)[0].body).toEqual({ minutes: 15, level: 'new_grad', themes: ['failure'] })
  })

  it('names no level the interviewer does not know', async () => {
    state.level = 'ALL'
    await renderAt('/me/interviews')
    await userEvent.click(await screen.findByRole('button', { name: 'Start' }))
    expect(sent('POST', BASE)[0].body).toEqual({ minutes: 30, level: null, themes: [] })
  })

  it.each([
    ['disabled', /no API key/],
    ['unavailable', /can't be reached/],
    ['daily_limit', /today's interview allowance/],
    ['monthly_limit', /for the month is used up/],
  ])('explains why none can start: %s', async (availability, text) => {
    state.status = { ...(state.status as InterviewStatus), availability: availability as InterviewStatus['availability'] }
    state.list = [interview({ status: 'finished', turns: 9 })]
    await renderAt('/me/interviews')
    expect(await screen.findByText(text)).toBeTruthy()
    expect(screen.queryByRole('button', { name: 'Start' })).toBeNull()
    expect(await screen.findByText('Past interviews')).toBeTruthy() // still readable
  })
})

describe('during an interview', () => {
  it('sends the answer and shows the reply', async () => {
    let reply: (s: Interview) => void = () => {}
    state.answer = () => new Promise((resolve) => (reply = resolve))
    state.active = interview({})
    await renderAt('/me/interviews')
    expect(await screen.findByText('Question 1 of 3')).toBeTruthy()
    const box = screen.getByLabelText('Your answer') as HTMLTextAreaElement
    expect((screen.getByRole('button', { name: 'Send' }) as HTMLButtonElement).disabled).toBe(true)
    await userEvent.type(box, 'We argued.{Control>}{Enter}{/Control}')

    // The answer joins the conversation at once.
    expect((await screen.findByRole('status')).textContent).toMatch(/thinking/)
    const talk = screen.getByRole('list', { name: 'Conversation' })
    expect(within(talk).getByText('We argued.')).toBeTruthy()
    expect(box.readOnly).toBe(true)

    reply(replied({ question: 2 }))
    expect(await screen.findByText('What was your part?')).toBeTruthy()
    expect(screen.getByText('Question 2 of 3')).toBeTruthy()
    expect(within(talk).getAllByText('We argued.')).toHaveLength(1)
    expect(box.value).toBe('')
    expect(box.readOnly).toBe(false)
    expect(document.activeElement).toBe(box) // ready for the next answer
    expect(sent('POST', `${BASE}/7/answers`)[0].body).toEqual({ turns: 0, text: 'We argued.' })
  })

  it('keeps the answer when the interviewer does not reply', async () => {
    state.answer = async () => {
      throw new ApiError(503, "the interviewer isn't answering right now")
    }
    state.active = interview({})
    await renderAt('/me/interviews')
    await userEvent.type(await screen.findByLabelText('Your answer'), 'We argued.')
    await userEvent.click(screen.getByRole('button', { name: 'Send' }))
    expect((await screen.findByRole('alert')).textContent).toMatch(/isn't answering/)
    expect((screen.getByLabelText('Your answer') as HTMLTextAreaElement).value).toBe('We argued.')

    state.answer = async () => replied()
    await userEvent.click(screen.getByRole('button', { name: 'Send' }))
    expect(await screen.findByText('What was your part?')).toBeTruthy()
    expect(screen.queryByRole('alert')).toBeNull()
  })

  it('keeps a draft over a reload', async () => {
    state.active = interview({})
    const page = await renderAt('/me/interviews')
    await userEvent.type(await screen.findByLabelText('Your answer'), 'A long story')
    page.unmount()
    await renderAt('/me/interviews')
    expect(((await screen.findByLabelText('Your answer')) as HTMLTextAreaElement).value).toBe('A long story')
  })

  it('catches up when another tab was faster', async () => {
    state.active = interview({})
    await renderAt('/me/interviews')
    state.answer = async () => {
      state.active = replied()
      throw new ApiError(409, 'an earlier answer already got a reply')
    }
    await userEvent.type(await screen.findByLabelText('Your answer'), 'Again')
    await userEvent.click(screen.getByRole('button', { name: 'Send' }))
    expect(await screen.findByText('What was your part?')).toBeTruthy()
    expect(screen.getByRole('alert').textContent).toBe('Not sent.an earlier answer already got a reply')
  })

  it('goes to the conversation when the interviewer closes', async () => {
    state.active = replied({ phase: 'candidate_questions', question: 3 })
    const closing = { from: 'interviewer' as const, text: 'Thank you, goodbye.', at: '2027-01-04T10:20:00Z' }
    state.answer = async () => {
      state.active = null
      state.byId = replied({ status: 'finished', turns: 2, messages: [...replied().messages, closing] })
      return state.byId
    }
    await renderAt('/me/interviews')
    expect(await screen.findByText('Your turn to ask questions')).toBeTruthy()
    await userEvent.type(screen.getByLabelText('Your answer'), 'No questions.')
    await userEvent.click(screen.getByRole('button', { name: 'Send' }))
    expect(await screen.findByText('Thank you, goodbye.')).toBeTruthy()
    expect(await screen.findByRole('heading', { name: 'Behavioral interview' })).toBeTruthy()
  })

  it('ends early after asking once more', async () => {
    state.active = interview({ remainingSeconds: 0 })
    await renderAt('/me/interviews')
    expect(await screen.findByText(/Time is up/)).toBeTruthy()
    await userEvent.click(screen.getByRole('button', { name: 'End interview…' }))
    expect(sent('POST', `${BASE}/7/finish`)).toHaveLength(0)
    await userEvent.click(screen.getByRole('button', { name: 'End now' }))
    expect(await screen.findByRole('heading', { name: 'Behavioral interview' })).toBeTruthy()
  })
})

describe('a past interview', () => {
  it('can be read and deleted', async () => {
    state.byId = replied({ status: 'finished' })
    state.list = [interview({ status: 'finished', turns: 1 })]
    await renderAt('/me/interviews/7')
    expect(await screen.findByText('We argued.')).toBeTruthy()
    expect(screen.getByText(/1 answer$/)).toBeTruthy()
    await userEvent.click(screen.getByRole('button', { name: 'Delete interview…' }))
    state.list = []
    await userEvent.click(screen.getByRole('button', { name: 'Delete now' }))
    expect(await screen.findByRole('button', { name: 'Start' })).toBeTruthy()
    expect(sent('DELETE', `${BASE}/7`)).toHaveLength(1)
    expect(screen.queryByText('Past interviews')).toBeNull()
  })
})

describe('the report', () => {
  const report: Evaluation = {
    status: 'done',
    finishedAt: '2027-01-04T10:30:00Z',
    report: {
      version: 'test',
      summary: 'A clear story.',
      dimensions: [
        { id: 'story', name: 'Specific story', status: 'scored', score: 3, comment: 'One occasion.', evidence: [{ quote: 'We argued', turn: 1 }], suggestion: 'Name the stakes.' },
        { id: 'learning', name: 'Learning', status: 'not_assessed', score: null, comment: '', evidence: [], suggestion: '' },
        { id: 'results', name: 'Results', status: 'unsupported', score: null, comment: '', evidence: [], suggestion: '' },
      ],
      questions: [{ question: 2, text: 'Tell me about a conflict.', feedback: 'Say how it ended.' }],
    },
  }

  it('is written on request and shows scores with quotes', async () => {
    state.byId = replied({ status: 'finished' })
    await renderAt('/me/interviews/7')
    await userEvent.click(await screen.findByRole('button', { name: 'Score this interview' }))
    expect((await screen.findByRole('status')).textContent).toMatch(/Scoring your answers/)
    state.evaluation = report
    expect(await screen.findByText('A clear story.', undefined, { timeout: 4000 })).toBeTruthy()
    expect(sent('POST', `${BASE}/7/evaluation`)).toHaveLength(1)

    const [story, learning, results] = within(screen.getByRole('list', { name: 'Scores' })).getAllByRole('listitem')
    expect(within(story).getByText('3 of 4 · Solid')).toBeTruthy()
    const link = within(story).getByRole('link', { name: 'Answer 1' })
    expect(document.querySelector(link.getAttribute('href')!)?.textContent).toContain('We argued.')
    expect(within(learning).getByText('Not assessed')).toBeTruthy()
    expect(within(results).getByText('No score')).toBeTruthy()
    expect(within(results).getByText(/no passage in your answers/)).toBeTruthy()
    expect(screen.getByText('Say how it ended.')).toBeTruthy()
    expect(screen.getByText(/haven't been checked against human ones/)).toBeTruthy()
  })

  it('can be tried again after a failure, and says why it cannot', async () => {
    state.byId = replied({ status: 'finished' })
    state.evaluation = { status: 'failed', report: null, finishedAt: '2027-01-04T10:30:00Z' }
    state.evaluate = async () => {
      throw new ApiError(429, 'the allowance is used up')
    }
    await renderAt('/me/interviews/7')
    await userEvent.click(await screen.findByRole('button', { name: 'Try again' }))
    expect((await screen.findByRole('alert')).textContent).toBe('Not scored.the allowance is used up')
  })

  it('is not offered without answers, without a key or during the interview', async () => {
    state.byId = interview({ status: 'finished' })
    let page = await renderAt('/me/interviews/7')
    expect(await screen.findByText(/nothing to score/)).toBeTruthy()
    page.unmount()
    state.byId = replied({ status: 'finished' })
    state.status = { ...(state.status as InterviewStatus), availability: 'disabled' }
    page = await renderAt('/me/interviews/7')
    expect(await screen.findByText(/Scoring is switched off/)).toBeTruthy()
    page.unmount()
    state.byId = replied()
    await renderAt('/me/interviews/7')
    expect(await screen.findByText('We argued.')).toBeTruthy()
    expect(screen.queryByText('Report')).toBeNull()
  })

  it('is marked in the list', async () => {
    state.list = [interview({ status: 'finished', turns: 3, scored: true })]
    await renderAt('/me/interviews')
    expect(await screen.findByText('Report')).toBeTruthy()
  })
})
