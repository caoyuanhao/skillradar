import { afterEach, describe, expect, it, vi } from 'vitest'
import { SERVICES, fetchHealth, normalizeHealth } from './services'

describe('normalizeHealth', () => {
  it('reads the Go / Python format', () => {
    expect(
      normalizeHealth({
        service: 'ingestion',
        version: '1.2.3',
        status: 'DOWN',
        checks: { postgres: { status: 'UP' }, kafka: { status: 'DOWN', error: 'refused' } },
      }),
    ).toEqual({ status: 'DOWN', version: '1.2.3', checks: { postgres: 'UP', kafka: 'DOWN' } })
  })

  it('reads the Spring Actuator format', () => {
    expect(
      normalizeHealth({ status: 'UP', components: { db: { status: 'UP' }, redis: { status: 'UP' } } }),
    ).toEqual({ status: 'UP', version: undefined, checks: { db: 'UP', redis: 'UP' } })
  })

  it('treats unknown statuses and bodies as DOWN', () => {
    expect(normalizeHealth({ status: 'OUT_OF_SERVICE' }).status).toBe('DOWN')
    expect(normalizeHealth(null).status).toBe('DOWN')
  })
})

describe('fetchHealth', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('reports UNREACHABLE when the proxy returns HTML', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => new Response('<html>502</html>', { status: 502 })))
    expect(await fetchHealth(SERVICES[0])).toMatchObject({ status: 'UNREACHABLE', error: 'HTTP 502' })
  })

  it('reports UNREACHABLE when fetch throws', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => { throw new TypeError('Failed to fetch') }))
    expect(await fetchHealth(SERVICES[1])).toMatchObject({ status: 'UNREACHABLE', error: 'Failed to fetch' })
  })

  it('parses a healthy JSON response', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => Response.json({ status: 'UP', checks: {} })))
    expect(await fetchHealth(SERVICES[2])).toEqual({ status: 'UP', version: undefined, checks: {} })
  })
})
