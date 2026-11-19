// Minimal GraphQL client for core-api's /graphql (proxied same-origin by
// Vite in dev and nginx in the container). TanStack Query handles caching,
// retries and loading state on top of this.

export class GraphQLRequestError extends Error {
  readonly status?: number

  constructor(message: string, status?: number) {
    super(message)
    this.name = 'GraphQLRequestError'
    this.status = status
  }
}

interface GraphQLResponse<T> {
  data?: T | null
  errors?: { message: string; extensions?: { classification?: string } }[]
}

export async function gql<T>(
  query: string,
  variables: Record<string, unknown> = {},
  signal?: AbortSignal,
): Promise<T> {
  const res = await fetch('/graphql', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
    body: JSON.stringify({ query, variables }),
    signal,
  })
  if (!res.ok) {
    throw new GraphQLRequestError(`HTTP ${res.status}`, res.status)
  }
  const body = (await res.json()) as GraphQLResponse<T>
  if (body.errors?.length) {
    throw new GraphQLRequestError(body.errors.map((e) => e.message).join('; '))
  }
  if (body.data == null) {
    throw new GraphQLRequestError('empty response')
  }
  return body.data
}
