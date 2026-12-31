// Mock interviews in writing (/api/v1/mock-interviews).
// Keys start with 'me', like the rest of the signed-in data.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type ApiError, apiJson, jsonBody } from '../auth/session'

const BASE = '/api/v1/mock-interviews'
const ALL = ['me', 'interview']
const ACTIVE = [...ALL, 'active']
const LIST = [...ALL, 'list']

export const MAX_ANSWER = 6000

export interface InterviewStatus {
  /** Whether an interview can be started now, or why not. */
  availability: 'ready' | 'disabled' | 'unavailable' | 'daily_limit' | 'monthly_limit'
  /** Of the consent text this server expects. */
  consentVersion: number
  consented: boolean
  /** Lengths and themes to choose from. */
  minutes: number[]
  themes: { id: string; name: string }[]
}

export interface InterviewMessage {
  from: 'interviewer' | 'candidate'
  text: string
  at: string
}

export interface InterviewSummary {
  id: number
  kind: 'behavioral'
  status: 'active' | 'finished'
  minutes: number
  questions: number
  /** Answers so far. */
  turns: number
  startedAt: string
  finishedAt: string | null
  /** Has a report. */
  scored: boolean
}

export interface Interview extends InterviewSummary {
  /** The question being discussed, from 1. */
  question: number
  /** candidate_questions: near the end, when the candidate asks. */
  phase: 'questions' | 'candidate_questions' | 'ended'
  remainingSeconds: number
  /** An answer is with the interviewer. */
  busy: boolean
  messages: InterviewMessage[]
}

export interface ReportDimension {
  id: string
  name: string
  /** not_assessed: it didn't come up. unsupported: scored, but no passage in the answers backs the score. */
  status: 'scored' | 'not_assessed' | 'unsupported'
  /** 1 to 4, only when scored. */
  score: number | null
  comment: string
  /** The candidate's own words; turn is the number of the answer, from 1. */
  evidence: { quote: string; turn: number }[]
  suggestion: string
}

export interface InterviewReport {
  /** Of the rubric. */
  version: string
  summary: string
  dimensions: ReportDimension[]
  questions: { question: number; text: string; feedback: string }[]
}

export interface Evaluation {
  status: 'none' | 'running' | 'done' | 'failed'
  report: InterviewReport | null
  finishedAt: string | null
}

export function useInterviewStatus() {
  return useQuery({ queryKey: [...ALL, 'status'], queryFn: () => apiJson<InterviewStatus>(`${BASE}/status`) })
}

/** The interview in progress, or null. Polls while a reply is on its way that this page didn't ask for. */
export function useActiveInterview() {
  return useQuery({
    queryKey: ACTIVE,
    queryFn: async () => (await apiJson<Interview | undefined>(`${BASE}/active`)) ?? null,
    refetchInterval: (q) => (q.state.data?.busy ? 2000 : false),
  })
}

export function useInterview(id: number) {
  return useQuery({ queryKey: [...ALL, id], queryFn: () => apiJson<Interview>(`${BASE}/${id}`) })
}

export function useInterviews() {
  // Always read again: a report may have been finished in the meantime.
  return useQuery({ queryKey: LIST, queryFn: () => apiJson<InterviewSummary[]>(BASE), refetchOnMount: 'always' })
}

/** The report on a finished interview. Polls while it is being written. */
export function useEvaluation(id: number) {
  return useQuery({
    queryKey: [...ALL, id, 'evaluation'],
    queryFn: () => apiJson<Evaluation>(`${BASE}/${id}/evaluation`),
    refetchInterval: (q) => (q.state.data?.status === 'running' ? 2000 : false),
  })
}

/** Starts the scoring, which goes on in the background. */
export function useEvaluate(id: number) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => apiJson<Evaluation>(`${BASE}/${id}/evaluation`, { method: 'POST' }),
    onSuccess: (e) => qc.setQueryData([...ALL, id, 'evaluation'], e),
  })
}

/** After a change, everything about interviews is read again. */
function useChange<V, R>(mutationFn: (v: V) => Promise<R>) {
  const qc = useQueryClient()
  return useMutation({ mutationFn, onSuccess: () => qc.invalidateQueries({ queryKey: ALL }) })
}

export function useAgree() {
  return useChange((version: number) => apiJson<void>(`${BASE}/consent`, jsonBody('PUT', { version })))
}

export function useWithdrawConsent() {
  return useChange<void, void>(() => apiJson(`${BASE}/consent`, { method: 'DELETE' }))
}

export function useStartInterview() {
  return useChange((b: { minutes: number; level: string | null; themes: string[] }) =>
    apiJson<Interview>(BASE, jsonBody('POST', b)),
  )
}

export function useFinishInterview() {
  return useChange((id: number) => apiJson<Interview>(`${BASE}/${id}/finish`, { method: 'POST' }))
}

export function useDeleteInterview() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: number) => apiJson<void>(`${BASE}/${id}`, { method: 'DELETE' }),
    // Not the interview itself: its page is still open and would read a 404.
    onSuccess: () => qc.invalidateQueries({ queryKey: LIST }),
  })
}

/** Sends an answer and waits for the reply, which takes seconds. turns: the answers seen so far. */
export function useAnswer() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, ...body }: { id: number; turns: number; text: string }) =>
      apiJson<Interview>(`${BASE}/${id}/answers`, jsonBody('POST', body)),
    onSuccess: (s) => {
      qc.setQueryData([...ALL, s.id], s)
      if (s.status === 'active') qc.setQueryData(ACTIVE, s)
      else void qc.invalidateQueries({ queryKey: ALL })
    },
    // 409: this page is behind (another tab answered or ended the interview).
    onError: (e) => {
      if ((e as ApiError).status === 409) void qc.invalidateQueries({ queryKey: ACTIVE })
    },
  })
}
