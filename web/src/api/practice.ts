// Problem bank and submissions (/api/v1/problems, /api/v1/submissions).
// Keys start with 'me': the answers carry the caller's progress, so signing
// out drops them along with the rest of the personal data.
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect } from 'react'
import { onLive } from '../auth/live'
import { apiJson, jsonBody } from '../auth/session'

export type Difficulty = 'easy' | 'medium' | 'hard'
export type Language = 'cpp' | 'java' | 'python'
export type Verdict = 'AC' | 'WA' | 'TLE' | 'MLE' | 'OLE' | 'RE' | 'CE' | 'SE'

export interface ProblemTag {
  slug: string
  name: string
  problems: number
}

export interface ProblemSummary {
  id: number
  slug: string
  title: string
  difficulty: Difficulty
  tags: string[]
  origin: 'manual' | 'generated' | 'external'
  externalUrl: string | null
  sourceLabel: string | null
  judgeable: boolean
  status: 'solved' | 'attempted' | null
}

export interface ProblemPage {
  items: ProblemSummary[]
  total: number
  page: number
  size: number
}

export interface Submission {
  id: number
  problemId: number
  problemSlug: string
  problemTitle: string
  language: Language
  status: 'queued' | 'running' | 'done'
  verdict: Verdict | null
  passed: number | null
  total: number | null
  timeMs: number | null
  memoryKb: number | null
  createdAt: string
  finishedAt: string | null
}

export interface TestResult {
  id: number
  verdict: Verdict
  timeMs: number
  memoryKb: number
  sample: boolean
  reason?: string
  output?: string
  stderr?: string
}

export interface SubmissionDetail extends Submission {
  source: string
  compileOutput: string | null
  results: TestResult[] | null
  message: string | null
}

export interface ProblemDetail extends ProblemSummary {
  statement: string | null
  timeLimitMs: number | null
  memoryLimitMb: number | null
  checker: string | null
  samples: { input: string; output: string }[]
  hiddenTests: number
  languages: { id: Language; name: string; timeLimit: string }[]
  recentSubmissions: Submission[]
}

export interface ProblemFilters {
  tag: string
  difficulty: Difficulty | ''
  kind: 'practice' | 'external' | ''
  status: 'solved' | 'attempted' | 'todo' | ''
  q: string
  page: number
}

export const VERDICTS: Record<Verdict, string> = {
  AC: 'Accepted',
  WA: 'Wrong answer',
  TLE: 'Time limit exceeded',
  MLE: 'Memory limit exceeded',
  OLE: 'Output limit exceeded',
  RE: 'Runtime error',
  CE: 'Compilation error',
  SE: 'System error',
}

export const PAGE_SIZE = 50

export function problemQuery(f: ProblemFilters): string {
  const p = new URLSearchParams()
  if (f.tag) p.set('tag', f.tag)
  if (f.difficulty) p.set('difficulty', f.difficulty)
  if (f.kind) p.set('kind', f.kind)
  if (f.status) p.set('status', f.status)
  if (f.q.trim()) p.set('q', f.q.trim())
  p.set('page', String(f.page))
  p.set('size', String(PAGE_SIZE))
  return p.toString()
}

export function useProblemTags() {
  return useQuery({
    queryKey: ['practice', 'tags'],
    queryFn: () => apiJson<ProblemTag[]>('/api/v1/problem-tags'),
    staleTime: 5 * 60_000,
  })
}

export function useProblems(f: ProblemFilters) {
  const qs = problemQuery(f)
  return useQuery({
    queryKey: ['me', 'problems', qs],
    queryFn: () => apiJson<ProblemPage>(`/api/v1/problems?${qs}`),
    placeholderData: keepPreviousData,
  })
}

export function useProblem(slug: string) {
  return useQuery({
    queryKey: ['me', 'problem', slug],
    queryFn: () => apiJson<ProblemDetail>(`/api/v1/problems/${encodeURIComponent(slug)}`),
  })
}

const pending = (s: Submission | undefined) => !!s && s.status !== 'done'

/**
 * One submission. While it is pending the page polls every 3 s as a fallback;
 * normally the live 'submission' event refreshes it the moment judging ends.
 */
export function useSubmission(id: number | null) {
  return useQuery({
    queryKey: ['me', 'submission', id],
    queryFn: () => apiJson<SubmissionDetail>(`/api/v1/submissions/${id}`),
    enabled: id != null,
    refetchInterval: (q) => (pending(q.state.data) ? 3000 : false),
  })
}

export function useSubmit() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (b: { problemId: number; language: Language; source: string }) =>
      apiJson<Submission>('/api/v1/submissions', jsonBody('POST', b)),
    onSuccess: (s) => {
      void qc.invalidateQueries({ queryKey: ['me', 'problem', s.problemSlug] })
    },
  })
}

/** Refreshes judging results pushed over the live stream (mount once per page). */
export function useSubmissionPush() {
  const qc = useQueryClient()
  useEffect(
    () =>
      onLive('submission', (data) => {
        const s = JSON.parse(data) as Submission
        void qc.invalidateQueries({ queryKey: ['me', 'submission', s.id] })
        void qc.invalidateQueries({ queryKey: ['me', 'problem', s.problemSlug] })
        void qc.invalidateQueries({ queryKey: ['me', 'problems'] })
        void qc.invalidateQueries({ queryKey: ['me', 'mastery'] })
        void qc.invalidateQueries({ queryKey: ['me', 'reviews'] })
        void qc.invalidateQueries({ queryKey: ['me', 'plan'] })
      }),
    [qc],
  )
}

export const STARTERS: Record<Language, string> = {
  cpp: `#include <bits/stdc++.h>
using namespace std;

int main() {
    ios::sync_with_stdio(false);
    cin.tie(nullptr);

    return 0;
}
`,
  java: `import java.io.*;
import java.util.*;

public class Main {
    public static void main(String[] args) throws IOException {
        BufferedReader in = new BufferedReader(new InputStreamReader(System.in));

    }
}
`,
  python: `import sys


def main():
    data = sys.stdin.read().split()


main()
`,
}

// ------------------------------------------------------------------ mastery & reviews

export interface TagMastery {
  tag: string
  name: string
  /** Elo-style rating; 1200 = untested, a medium problem sits at 1400. */
  rating: number
  /** Predicted chance of solving a medium problem in this topic, 0..1. */
  mastery: number
  attempts: number
  solved: number
  updatedAt: string | null
}

export interface MasteryOverview {
  tags: TagMastery[]
  solved: number
  /** Tried but not solved yet. */
  attempted: number
  reviewsDue: number
}

export interface Review {
  problemId: number
  slug: string
  title: string
  difficulty: Difficulty
  dueOn: string
  intervalDays: number
  reviews: number
  solvedAt: string
}

export function useMastery() {
  return useQuery({ queryKey: ['me', 'mastery'], queryFn: () => apiJson<MasteryOverview>('/api/v1/me/mastery') })
}

/** Reviews due today, or within the next `days` days. */
export function useReviews(days = 0) {
  return useQuery({
    queryKey: ['me', 'reviews', days],
    queryFn: () => apiJson<Review[]>(`/api/v1/me/reviews?days=${days}`),
  })
}

// ------------------------------------------------------------------ study plan

export interface PlanDeadline {
  applicationId: number
  company: string
  title: string
  date: string
}

export interface PlanItem {
  kind: 'new' | 'review'
  problemId: number
  slug: string
  title: string
  difficulty: Difficulty
  tags: string[]
  minutes: number
  judgeable: boolean
  sourceLabel: string | null
  externalUrl: string | null
  /** Predicted chance of solving it (new problems). */
  expected: number | null
  /** Mastery of its first topic before the plan (new problems). */
  mastery: number | null
  forCompanies: string[]
  /** Reviews: when it fell due (earlier than the day when overdue). */
  dueOn: string | null
}

export interface PlanDay {
  date: string
  capacity: number
  minutes: number
  items: PlanItem[]
  deadlines: PlanDeadline[]
}

export interface StudyPlan {
  today: string
  dailyMinutes: number
  until: string
  deadlines: PlanDeadline[]
  days: PlanDay[]
  newProblems: number
  reviews: number
  unplacedReviews: number
  candidatesLeft: number
  /** True until company OA profiles weigh topics differently. */
  uniformTopics: boolean
}

export function useStudyPlan(days = 7) {
  return useQuery({
    queryKey: ['me', 'plan', days],
    queryFn: () => apiJson<StudyPlan>(`/api/v1/me/study-plan?days=${days}`),
  })
}

export function useStudySettings() {
  return useQuery({
    queryKey: ['me', 'study-settings'],
    queryFn: () => apiJson<{ dailyMinutes: number }>('/api/v1/me/study-settings'),
  })
}

export function useSaveStudySettings() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (s: { dailyMinutes: number }) =>
      apiJson<{ dailyMinutes: number }>('/api/v1/me/study-settings', jsonBody('PUT', s)),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['me', 'study-settings'] })
      void qc.invalidateQueries({ queryKey: ['me', 'plan'] })
    },
  })
}

/** Marks an external (link-only) problem done, or undoes it. */
export function useMarkDone() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ slug, done }: { slug: string; done: boolean }) =>
      apiJson<void>(`/api/v1/me/problems/${encodeURIComponent(slug)}/done`, { method: done ? 'PUT' : 'DELETE' }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['me', 'plan'] })
      void qc.invalidateQueries({ queryKey: ['me', 'problems'] })
      void qc.invalidateQueries({ queryKey: ['me', 'mastery'] })
    },
  })
}
