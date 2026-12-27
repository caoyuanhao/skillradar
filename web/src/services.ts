// Service registry + health normalization for the P0 status page.
// Each health check goes through the same-origin path /svc/<name>/<health>
// (nginx forwards only those exact paths)
// (Vite dev proxy locally, nginx in the container), so there is no CORS.

export type Status = 'UP' | 'DOWN' | 'UNREACHABLE'

export interface ServiceDef {
  name: string
  lang: string
  role: string
  healthPath: string
}

export interface ServiceHealth {
  status: Status
  version?: string
  checks: Record<string, Status>
  error?: string
}

export const SERVICES: ServiceDef[] = [
  { name: 'core-api', lang: 'Java · Spring Boot', role: 'Users, watchlist, applications, notifications', healthPath: '/svc/core-api/actuator/health' },
  { name: 'ingestion', lang: 'Go', role: 'Connectors, sync, versioning, skill matching', healthPath: '/svc/ingestion/readyz' },
  { name: 'judge', lang: 'Go', role: 'Sandboxed code execution', healthPath: '/svc/judge/readyz' },
  { name: 'analytics', lang: 'Python · FastAPI', role: 'Skills, trends, OA practice, agent, MCP', healthPath: '/svc/analytics/readyz' },
  { name: 'interview', lang: 'Python · FastAPI', role: 'Mock interviews, evaluation, voice', healthPath: '/svc/interview/readyz' },
]

const asStatus = (v: unknown): Status => (v === 'UP' ? 'UP' : 'DOWN')

/**
 * Accepts both health formats in the repo:
 *  - Go / Python:  { status, version, checks: { name: { status } } }
 *  - Spring:       { status, components: { name: { status } } }
 */
export function normalizeHealth(body: unknown): ServiceHealth {
  if (typeof body !== 'object' || body === null) {
    return { status: 'DOWN', checks: {}, error: 'unexpected response body' }
  }
  const b = body as Record<string, unknown>
  const raw = (b.checks ?? b.components ?? {}) as Record<string, { status?: unknown }>
  const checks: Record<string, Status> = {}
  for (const [name, value] of Object.entries(raw)) {
    checks[name] = asStatus(value?.status)
  }
  return {
    status: asStatus(b.status),
    version: typeof b.version === 'string' ? b.version : undefined,
    checks,
  }
}

export async function fetchHealth(def: ServiceDef, signal?: AbortSignal): Promise<ServiceHealth> {
  try {
    const res = await fetch(def.healthPath, { signal })
    const text = await res.text()
    let body: unknown
    try {
      body = JSON.parse(text)
    } catch {
      // Proxies answer 502/504 with HTML when the service is not running.
      return { status: 'UNREACHABLE', checks: {}, error: `HTTP ${res.status}` }
    }
    return normalizeHealth(body)
  } catch (err) {
    return { status: 'UNREACHABLE', checks: {}, error: err instanceof Error ? err.message : String(err) }
  }
}
