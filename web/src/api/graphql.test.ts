import { afterEach, describe, expect, it, vi } from 'vitest'
import { GraphQLRequestError, gql } from './graphql'

function mockFetch(status: number, body: unknown) {
  const fn = vi.fn().mockResolvedValue(
    new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } }),
  )
  vi.stubGlobal('fetch', fn)
  return fn
}

afterEach(() => vi.unstubAllGlobals())

describe('gql', () => {
  it('posts query and variables and returns data', async () => {
    const fetch = mockFetch(200, { data: { trendMeta: { fullWeeks: 1 } } })
    const data = await gql<{ trendMeta: { fullWeeks: number } }>('{ trendMeta { fullWeeks } }', { a: 1 })
    expect(data.trendMeta.fullWeeks).toBe(1)
    const [url, init] = fetch.mock.calls[0]
    expect(url).toBe('/graphql')
    expect(JSON.parse(init.body)).toEqual({ query: '{ trendMeta { fullWeeks } }', variables: { a: 1 } })
  })

  it('surfaces GraphQL errors', async () => {
    mockFetch(200, { data: null, errors: [{ message: 'trend data is temporarily unavailable' }] })
    await expect(gql('{ trendMeta { fullWeeks } }')).rejects.toThrow('trend data is temporarily unavailable')
  })

  it('surfaces HTTP errors with the status', async () => {
    mockFetch(502, {})
    const err = await gql('{ x }').catch((e: unknown) => e)
    expect(err).toBeInstanceOf(GraphQLRequestError)
    expect((err as GraphQLRequestError).status).toBe(502)
  })

  it('keeps partial data null-safe: a null field is data, not an error', async () => {
    mockFetch(200, { data: { skill: null } })
    await expect(gql('{ skill(id: "x") { week } }')).resolves.toEqual({ skill: null })
  })
})
