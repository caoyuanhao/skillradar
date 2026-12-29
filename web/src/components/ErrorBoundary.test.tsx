// @vitest-environment jsdom
import { render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { errorHint, isStaleChunk } from '../lib/errors'
import { ErrorBoundary } from './ErrorBoundary'

function Boom({ error }: { error: Error }): never {
  throw error
}

describe('ErrorBoundary', () => {
  it('shows the error instead of a blank page', () => {
    vi.spyOn(console, 'error').mockImplementation(() => {})
    render(
      <ErrorBoundary>
        <Boom error={new Error('kaput')} />
      </ErrorBoundary>,
    )
    expect(screen.getByRole('alert').textContent).toContain('Something went wrong on this page.')
    expect(screen.getByRole('alert').textContent).toContain('kaput')
    expect(screen.getByRole('button', { name: 'Reload' })).toBeTruthy()
  })

  it('recognises a chunk removed by a redeploy', () => {
    expect(isStaleChunk(new TypeError('Failed to fetch dynamically imported module: /assets/PlanPage-abc.js'))).toBe(true)
    expect(isStaleChunk(new TypeError('Importing a module script failed.'))).toBe(true)
    expect(isStaleChunk(new Error('kaput'))).toBe(false)
  })
})

describe('errorHint', () => {
  it('explains unreachable servers and server errors only', () => {
    expect(errorHint(new TypeError('Failed to fetch'))).toMatch(/reach the server/)
    expect(errorHint(Object.assign(new Error('x'), { status: 502 }))).toMatch(/server had a problem/)
    expect(errorHint(Object.assign(new Error('x'), { status: 404 }))).toBeNull()
    expect(errorHint(Object.assign(new Error('x'), { status: 502, body: { detail: 'start a new one' } }))).toBeNull()
  })
})
