// Company OA profiles (/api/v1/oa) and the user's own OA reports.
// Keys start with 'me', like the rest of the signed-in data.
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { apiJson, jsonBody } from '../auth/session'
import type { Difficulty } from './practice'

export interface OaCompany {
  name: string
  questions: number
  labelled: number
  lastReported: string | null
}

export interface OaProfile {
  company: string
  /** False: no index entry and no report, so the topics are the mix over all OAs. */
  known: boolean
  /** OA questions of any kind in the public index. */
  indexed: number
  /** Coding questions with topics behind the shares, index and reports together. */
  labelled: number
  reports: number
  lastReported: string | null
  /** Highest share first. typical: the same share over all OAs. */
  topics: { tag: string; name: string; share: number; typical: number }[]
  difficulty: Partial<Record<Difficulty, number>>
  formats: Record<string, number>
  platforms: Record<string, number>
  /** Medians over reports. */
  minutes: number | null
  questions: number | null
  source: { name: string; url: string; license: string; asOf: string }
}

export interface OaReportQuestion {
  topics: string[]
  difficulty: Difficulty | null
}

export interface NewOaReport {
  company: string
  /** YYYY-MM */
  takenOn: string
  platform: string
  minutes: number | null
  questions: OaReportQuestion[]
}

export interface OaReport extends NewOaReport {
  id: number
  createdAt: string
}

export const PLATFORMS: Record<string, string> = {
  unknown: "Don't know",
  codesignal: 'CodeSignal',
  hackerrank: 'HackerRank',
  codility: 'Codility',
  hackerearth: 'HackerEarth',
  coderpad: 'CoderPad',
  leetcode: 'LeetCode',
  company: "Company's own",
  other: 'Other',
}

export function useOaCompanies() {
  return useQuery({
    queryKey: ['me', 'oa', 'companies'],
    queryFn: () => apiJson<OaCompany[]>('/api/v1/oa/companies?limit=500'),
    staleTime: 5 * 60_000,
  })
}

/** Disabled while company is blank. */
export function useOaProfile(company: string) {
  const name = company.trim()
  return useQuery({
    queryKey: ['me', 'oa', 'profile', name.toLowerCase()],
    queryFn: () => apiJson<OaProfile>(`/api/v1/oa/profile?company=${encodeURIComponent(name)}`),
    enabled: name !== '',
    placeholderData: keepPreviousData,
  })
}

export function useOaReports() {
  return useQuery({ queryKey: ['me', 'oa', 'reports'], queryFn: () => apiJson<OaReport[]>('/api/v1/me/oa-reports') })
}

function useRefresh() {
  const qc = useQueryClient()
  return () => {
    void qc.invalidateQueries({ queryKey: ['me', 'oa'] })
    void qc.invalidateQueries({ queryKey: ['me', 'plan'] })
  }
}

export function useAddOaReport() {
  return useMutation({
    mutationFn: (r: NewOaReport) => apiJson<OaReport>('/api/v1/me/oa-reports', jsonBody('POST', r)),
    onSuccess: useRefresh(),
  })
}

export function useDeleteOaReport() {
  return useMutation({
    mutationFn: (id: number) => apiJson<void>(`/api/v1/me/oa-reports/${id}`, { method: 'DELETE' }),
    onSuccess: useRefresh(),
  })
}
