// Personal data (/api/v1/me, résumés, board, watchlist, notifications).
// Every query key starts with 'me' so signing out drops them all at once.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, apiJson, jsonBody } from '../auth/session'
import type { Family, Level } from './trends'

export interface UserSkill {
  skillId: string
  name: string
  category: string
  categoryName: string
  state: 'confirmed' | 'dismissed'
  source: 'resume' | 'manual'
  resumeId: number | null
  evidence: string[]
  updatedAt: string
}

export interface Resume {
  id: number
  filename: string
  sizeBytes: number
  createdAt: string
}

export interface Detected {
  id: string
  name: string
  category: string
  terms: string[]
  outcome: 'ADDED' | 'UPDATED' | 'KEPT_MANUAL' | 'KEPT_DISMISSED'
}

export interface SkillRef {
  id: string
  name: string
  category: string
  categoryName: string
}

export interface Preferences {
  family: Family
  level: Level
}

export interface Priority {
  id: string
  name: string
  category: string
  score: number
  demand: { value: number; share: number; roles: number; requiredShare: number }
  growth: { factor: number; relativeChange: number | null }
  adjacency: { factor: number; p: number; via: string | null }
}

export interface Priorities {
  week: string
  family: string
  level: string
  growthWeeks: number
  known: number
  items: Priority[]
}

export const STATUSES = [
  ['wishlist', 'Wishlist'],
  ['applied', 'Applied'],
  ['oa', 'OA'],
  ['interview', 'Interview'],
  ['offer', 'Offer'],
  ['rejected', 'Rejected'],
  ['withdrawn', 'Withdrawn'],
] as const
export type AppStatus = (typeof STATUSES)[number][0]

export interface Application {
  id: number
  jobId: number | null
  company: string
  title: string
  url: string | null
  status: AppStatus
  notes: string
  appliedAt: string | null
  oaDeadline: string | null
  interviewAt: string | null
  jdVersionId: number | null
  jobStatus: 'OPEN' | 'CLOSED' | null
  currentVersionId: number | null
  jdChanged: boolean | null
  createdAt: string
  updatedAt: string
}

export interface ApplicationDetail {
  application: Application
  jdSnapshot: string | null
  events: { fromStatus: string | null; toStatus: string; at: string }[]
}

export interface JobRef {
  id: number
  companyId: number
  company: string
  title: string
  location: string
  url: string
  status: 'OPEN' | 'CLOSED'
}

export interface CompanyRef {
  id: number
  name: string
  openJobs: number
}

export interface WatchItem {
  id: number
  targetType: 'company' | 'job'
  targetId: number
  name: string | null
  company: string | null
  status: string | null
  openJobs: number | null
  createdAt: string
}

export interface Notification {
  id: number
  type: 'job_created' | 'job_updated' | 'job_closed' | 'job_reopened'
  reason: 'watched_job' | 'applied_job' | 'watched_company'
  jobId: number
  companyId: number
  company: string
  title: string
  version: number
  createdAt: string
  readAt: string | null
}

export interface JobDiff {
  jobId: number
  from: { versionNo: number; capturedAt: string }
  to: { versionNo: number; capturedAt: string }
  hunks: { type: 'equal' | 'insert' | 'delete' | 'change'; oldLines: string[]; newLines: string[]; skipped: number }[]
  addedSkills: { id: string; name: string; from: string | null; to: string | null }[]
  removedSkills: { id: string; name: string; from: string | null; to: string | null }[]
  changedLevel: { id: string; name: string; from: string | null; to: string | null }[]
}

// ------------------------------------------------------------------ skills & résumés

export function useMySkills() {
  return useQuery({ queryKey: ['me', 'skills'], queryFn: () => apiJson<UserSkill[]>('/api/v1/me/skills') })
}

export function useResumes() {
  return useQuery({ queryKey: ['me', 'resumes'], queryFn: () => apiJson<Resume[]>('/api/v1/resumes') })
}

export function useUploadResume() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (file: File) => {
      const form = new FormData()
      form.append('file', file)
      return apiJson<{ resume: Resume; detected: Detected[] }>('/api/v1/resumes', { method: 'POST', body: form })
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: ['me'] }),
  })
}

export function useDeleteResume() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: number) => apiJson<void>(`/api/v1/resumes/${id}`, { method: 'DELETE' }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['me', 'resumes'] }),
  })
}

export async function downloadResume(r: Resume) {
  const blob = await (await api(`/api/v1/resumes/${r.id}/file`)).blob()
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = r.filename
  a.click()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}

export function useSetSkill() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ id, have }: { id: string; have: boolean }) =>
      apiJson<void>(`/api/v1/me/skills/${encodeURIComponent(id)}`, { method: have ? 'PUT' : 'DELETE' }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['me'] }),
  })
}

export function useSkillSearch(q: string) {
  return useQuery({
    queryKey: ['me', 'skill-search', q],
    enabled: q.trim().length > 0,
    queryFn: () => apiJson<SkillRef[]>(`/api/v1/skills?q=${encodeURIComponent(q.trim())}&limit=10`),
  })
}

// ------------------------------------------------------------------ role & priorities

export function usePreferences() {
  return useQuery({ queryKey: ['me', 'prefs'], queryFn: () => apiJson<Preferences>('/api/v1/me/preferences') })
}

export function useSavePreferences() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (p: Preferences) => apiJson<Preferences>('/api/v1/me/preferences', jsonBody('PUT', p)),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['me'] }),
  })
}

export function usePriorities(family?: Family, level?: Level) {
  const qs = new URLSearchParams({ limit: '30' })
  if (family) qs.set('family', family)
  if (level) qs.set('level', level)
  return useQuery({
    queryKey: ['me', 'priorities', family, level],
    queryFn: () => apiJson<Priorities>(`/api/v1/me/priorities?${qs}`),
  })
}

// ------------------------------------------------------------------ board

export function useApplications() {
  return useQuery({ queryKey: ['me', 'apps'], queryFn: () => apiJson<Application[]>('/api/v1/applications') })
}

export function useApplication(id: number | null) {
  return useQuery({
    queryKey: ['me', 'app', id],
    enabled: id != null,
    queryFn: () => apiJson<ApplicationDetail>(`/api/v1/applications/${id}`),
  })
}

export function useCreateApplication() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (body: { jobId?: number; company?: string; title?: string; url?: string; status?: AppStatus }) =>
      apiJson<Application>('/api/v1/applications', jsonBody('POST', body)),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['me'] }),
  })
}

export function useUpdateApplication() {
  const qc = useQueryClient()
  return useMutation({
    // null in a PATCH means "unchanged"; dates to empty go in `clear`.
    mutationFn: ({
      id,
      ...changes
    }: { id: number } & Partial<Pick<Application, 'status' | 'notes' | 'oaDeadline' | 'interviewAt' | 'appliedAt'>> & {
      clear?: ('oaDeadline' | 'interviewAt' | 'appliedAt')[]
    }) =>
      apiJson<Application>(`/api/v1/applications/${id}`, jsonBody('PATCH', changes)),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['me'] }),
  })
}

export function useDeleteApplication() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: number) => apiJson<void>(`/api/v1/applications/${id}`, { method: 'DELETE' }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['me'] }),
  })
}

export function useJobSearch(q: string) {
  return useQuery({
    queryKey: ['me', 'job-search', q],
    enabled: q.trim().length > 1,
    queryFn: () => apiJson<JobRef[]>(`/api/v1/jobs?q=${encodeURIComponent(q.trim())}&limit=10`),
  })
}

export function useCompanySearchAll(q: string) {
  return useQuery({
    queryKey: ['me', 'company-search', q],
    enabled: q.trim().length > 1,
    queryFn: () => apiJson<CompanyRef[]>(`/api/v1/companies?q=${encodeURIComponent(q.trim())}&limit=8`),
  })
}

// ------------------------------------------------------------------ watchlist

export function useWatchlist() {
  return useQuery({ queryKey: ['me', 'watch'], queryFn: () => apiJson<WatchItem[]>('/api/v1/watchlist') })
}

export function useWatch() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (t: { targetType: 'company' | 'job'; targetId: number }) =>
      apiJson<WatchItem>('/api/v1/watchlist', jsonBody('POST', t)),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['me', 'watch'] }),
  })
}

export function useUnwatch() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (id: number) => apiJson<void>(`/api/v1/watchlist/${id}`, { method: 'DELETE' }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['me', 'watch'] }),
  })
}

// ------------------------------------------------------------------ notifications & diffs

export function useNotifications() {
  return useQuery({
    queryKey: ['me', 'notifications'],
    queryFn: () => apiJson<Notification[]>('/api/v1/notifications?limit=30'),
  })
}

export function useMarkRead() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (ids: number[] | null) =>
      apiJson<{ unread: number }>('/api/v1/notifications/read', jsonBody('POST', { ids })),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['me', 'notifications'] }),
  })
}

export function useJobDiff(jobId: number, from?: number, to?: number) {
  const qs = new URLSearchParams()
  if (from) qs.set('from', String(from))
  if (to) qs.set('to', String(to))
  return useQuery({
    queryKey: ['me', 'diff', jobId, from, to],
    queryFn: () => apiJson<JobDiff>(`/api/v1/jobs/${jobId}/diff?${qs}`),
  })
}

export async function exportMyData() {
  const blob = await (await api('/api/v1/me/export')).blob()
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = 'skillradar-export.json'
  a.click()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}

export async function deleteAccount(password: string) {
  await apiJson<void>('/api/v1/me', jsonBody('DELETE', { password }))
}
