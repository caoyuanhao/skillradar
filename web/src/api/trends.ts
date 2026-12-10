// Typed trend queries against the GraphQL schema in
// core-api/src/main/resources/graphql/trends.graphqls.
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { gql } from './graphql'

export const FAMILIES = [
  ['TECH', 'All tech roles'],
  ['SOFTWARE', 'Software'],
  ['ML_AI', 'ML / AI'],
  ['DATA', 'Data'],
  ['INFRA_DEVOPS', 'Infra / DevOps'],
  ['SECURITY', 'Security'],
  ['QA', 'QA / Test'],
  ['HARDWARE', 'Hardware'],
  ['RESEARCH', 'Research'],
  ['PRODUCT', 'Product'],
  ['DESIGN', 'Design'],
] as const

export const LEVELS = [
  ['ALL', 'All levels'],
  ['INTERN', 'Intern'],
  ['NEW_GRAD', 'New grad'],
  ['MID', 'Mid'],
  ['SENIOR', 'Senior'],
  ['STAFF_PLUS', 'Staff+'],
  ['MANAGER', 'Manager'],
] as const

export const CATEGORIES: Record<string, string> = {
  language: 'Languages',
  frontend: 'Frontend',
  backend: 'Backend & APIs',
  mobile: 'Mobile',
  database: 'Databases',
  'data-eng': 'Data engineering',
  analytics: 'Analytics & BI',
  ml: 'Machine learning',
  genai: 'GenAI & LLMs',
  cloud: 'Cloud',
  container: 'Containers',
  devops: 'DevOps & CI/CD',
  observability: 'Observability',
  security: 'Security',
  testing: 'Testing & QA',
  systems: 'Systems & CS',
  hardware: 'Hardware & embedded',
  practice: 'Practices',
  tool: 'Dev tools',
  business: 'Business software',
}

export type Family = (typeof FAMILIES)[number][0]
export type Level = (typeof LEVELS)[number][0]
export type Cohort = 'OPEN' | 'NEW'

const OTHER_FAMILIES: Record<string, string> = {
  business_ops: 'Business / Ops',
  sales_marketing: 'Sales / Marketing',
  other: 'Other',
}

/** Lower-case API value ("ml_ai") -> label. */
export function familyLabel(api: string): string {
  return FAMILIES.find(([k]) => k.toLowerCase() === api)?.[1] ?? OTHER_FAMILIES[api] ?? api
}
export function levelLabel(api: string): string {
  return LEVELS.find(([k]) => k.toLowerCase() === api)?.[1] ?? api
}

// ------------------------------------------------------------------ types

export interface TrendMeta {
  weeks: { week: string; openRoles: number | null; newRoles: number | null }[]
  latestWeek: string | null
  fullWeeks: number
  growthAvailable: boolean
  lastBuild: { builtAt: string; taxonomy: string } | null
  notes: string[]
}

export interface SkillStat {
  id: string
  name: string
  category: string
  roles: number
  share: number
  companies: number
  requiredShare: number
  shareChange: number | null
}

export interface SkillRanking {
  week: string
  totalRoles: number
  skills: SkillStat[]
}

export interface Breakdown {
  key: string
  totalRoles: number
  roles: number
  share: number
}

export interface RelatedSkill {
  id: string
  name: string
  category: string
  roles: number
  lift: number
  pOther: number
  pBack: number
}

export interface SkillTrend {
  skill: { id: string; name: string; category: string; categoryName: string }
  week: string
  series: { week: string; cohort: string; totalRoles: number; roles: number; share: number }[]
  byFamily: Breakdown[]
  byLevel: Breakdown[]
  related: { distinctive: RelatedSkill[]; mostCommon: RelatedSkill[] }
  topCompanies: { id: string; name: string; roles: number; share: number }[]
  postingAge: {
    recentSince: string
    recentShare: number
    longOpenShare: number
    ratio: number | null
    recentRoles: number
    longOpenRoles: number
  } | null
}

export interface GrowthSkill {
  id: string
  name: string
  category: string
  slope: number
  change: number
  r2: number | null
  firstShare: number
  lastShare: number
  lastRoles: number
  points: number[]
}

export interface GrowthResult {
  status: string
  fullWeeks: number | null
  needed: number | null
  weeks: string[] | null
  direction: string | null
  method: string | null
  skills: GrowthSkill[]
}

export type GrowthDirection = 'UP' | 'DOWN'

export interface SkillNetwork {
  week: string
  nodes: { id: string; name: string; category: string; roles: number; share: number }[]
  edges: { source: string; target: string; roles: number; lift: number }[]
}

export interface CompanyHit {
  id: string
  name: string
  skills: number
  topSkillRoles: number
}

export interface CompanyStack {
  week: string
  id: string
  name: string
  ats: string
  skills: { id: string; name: string; category: string; roles: number; share: number }[]
}

// ------------------------------------------------------------------ hooks

const STALE = 5 * 60_000 // trend tables change every few hours

export function useTrendMeta() {
  return useQuery({
    queryKey: ['trendMeta'],
    staleTime: STALE,
    queryFn: ({ signal }) =>
      gql<{ trendMeta: TrendMeta }>(
        `{ trendMeta { weeks { week openRoles newRoles } latestWeek fullWeeks growthAvailable
                       lastBuild { builtAt taxonomy } notes } }`,
        {},
        signal,
      ).then((d) => d.trendMeta),
  })
}

export function useTopSkills(v: {
  family: Family
  level: Level
  cohort: Cohort
  category: string | null
  limit: number
}) {
  return useQuery<SkillRanking>({
    queryKey: ['topSkills', v],
    staleTime: STALE,
    placeholderData: keepPreviousData,
    queryFn: ({ signal }) =>
      gql<{ topSkills: SkillRanking }>(
        `query($family: Family, $level: Level, $cohort: Cohort, $category: String, $limit: Int) {
           topSkills(family: $family, level: $level, cohort: $cohort, category: $category, limit: $limit) {
             week totalRoles
             skills { id name category roles share companies requiredShare shareChange }
           } }`,
        v,
        signal,
      ).then((d) => d.topSkills),
  })
}

export function useSkill(id: string, family: Family, level: Level) {
  return useQuery({
    queryKey: ['skill', id, family, level],
    staleTime: STALE,
    queryFn: ({ signal }) =>
      gql<{ skill: SkillTrend | null }>(
        `query($id: ID!, $family: Family, $level: Level) {
           skill(id: $id, family: $family, level: $level) {
             skill { id name category categoryName }
             week
             series { week cohort totalRoles roles share }
             byFamily { key totalRoles roles share }
             byLevel { key totalRoles roles share }
             related {
               distinctive { id name category roles lift pOther pBack }
               mostCommon { id name category roles lift pOther pBack }
             }
             topCompanies { id name roles share }
             postingAge { recentSince recentShare longOpenShare ratio recentRoles longOpenRoles }
           } }`,
        { id, family, level },
        signal,
      ).then((d) => d.skill),
  })
}

export function useGrowth(
  family: Family,
  level: Level,
  opts: { direction?: GrowthDirection; adjusted?: boolean; limit?: number; minRoles?: number } = {},
) {
  const v = {
    family,
    level,
    direction: opts.direction ?? 'UP',
    adjusted: opts.adjusted ?? true,
    limit: opts.limit ?? 10,
    minRoles: opts.minRoles ?? 30,
  }
  return useQuery<GrowthResult>({
    queryKey: ['growth', v],
    staleTime: STALE,
    placeholderData: keepPreviousData,
    queryFn: ({ signal }) =>
      gql<{ skillGrowth: GrowthResult }>(
        `query($family: Family, $level: Level, $direction: GrowthDirection, $adjusted: Boolean,
               $limit: Int, $minRoles: Int) {
           skillGrowth(family: $family, level: $level, direction: $direction, adjusted: $adjusted,
                       limit: $limit, minRoles: $minRoles) {
             status fullWeeks needed weeks direction method
             skills { id name category slope change r2 firstShare lastShare lastRoles points }
           } }`,
        v,
        signal,
      ).then((d) => d.skillGrowth),
  })
}

export function useNetwork(nodes: number, minLift: number) {
  return useQuery<SkillNetwork>({
    queryKey: ['network', nodes, minLift],
    staleTime: STALE,
    placeholderData: keepPreviousData,
    queryFn: ({ signal }) =>
      gql<{ skillNetwork: SkillNetwork }>(
        `query($nodes: Int, $minLift: Float) {
           skillNetwork(nodes: $nodes, minLift: $minLift) {
             week nodes { id name category roles share } edges { source target roles lift }
           } }`,
        { nodes, minLift },
        signal,
      ).then((d) => d.skillNetwork),
  })
}

export function useCompanySearch(query: string) {
  return useQuery<CompanyHit[]>({
    queryKey: ['companies', query],
    enabled: query.trim().length > 0,
    staleTime: STALE,
    placeholderData: keepPreviousData,
    queryFn: ({ signal }) =>
      gql<{ companies: CompanyHit[] }>(
        `query($q: String!) { companies(query: $q, limit: 20) { id name skills topSkillRoles } }`,
        { q: query.trim() },
        signal,
      ).then((d) => d.companies),
  })
}

export function useCompany(id: string) {
  return useQuery({
    queryKey: ['company', id],
    staleTime: STALE,
    queryFn: ({ signal }) =>
      gql<{ company: CompanyStack | null }>(
        `query($id: ID!) { company(id: $id) { week id name ats skills { id name category roles share } } }`,
        { id },
        signal,
      ).then((d) => d.company),
  })
}
