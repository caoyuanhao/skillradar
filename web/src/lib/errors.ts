// Classifying errors for the messages shown to the user.

/** What to tell the user about a failed request, beyond its message. */
export function errorHint(error: unknown): string | null {
  // fetch() rejects with a TypeError when the server cannot be reached at all
  if (error instanceof TypeError) return "Can't reach the server. Check your connection and try again."
  const { status, body } = (error ?? {}) as { status?: unknown; body?: { detail?: unknown } | null }
  // A server that explains itself also says what to do, which can be the opposite.
  const explained = typeof body?.detail === 'string'
  if (typeof status === 'number' && status >= 500 && !explained) return 'The server had a problem. Try again in a moment.'
  return null
}

/** True for a lazy import whose chunk no longer exists: the app was redeployed under an open tab. */
export function isStaleChunk(error: unknown): boolean {
  const msg = error instanceof Error ? `${error.name} ${error.message}` : String(error)
  return /dynamically imported module|Importing a module script failed|error loading dynamically imported|ChunkLoadError/i.test(msg)
}
