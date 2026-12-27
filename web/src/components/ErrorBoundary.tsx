import { Component, type ErrorInfo, type ReactNode } from 'react'
import { isStaleChunk } from '../lib/errors'

// A render error (or a lazy page chunk that failed to load) would otherwise
// unmount the whole app and leave a blank page.

const RELOADED = 'skillradar.stale-chunk-reload'

interface State {
  error: unknown
}

export class ErrorBoundary extends Component<{ children: ReactNode }, State> {
  state: State = { error: null }

  static getDerivedStateFromError(error: unknown): State {
    return { error }
  }

  componentDidCatch(error: unknown, info: ErrorInfo) {
    console.error(error, info.componentStack)
    // A new version was deployed: reload to pick up the new index.html. At
    // most once a minute, so a chunk missing for another reason cannot loop.
    const last = Number(sessionStorage.getItem(RELOADED) ?? 0)
    if (isStaleChunk(error) && Date.now() - last > 60_000) {
      sessionStorage.setItem(RELOADED, String(Date.now()))
      window.location.reload()
    }
  }

  render() {
    const { error } = this.state
    if (error === null) {
      return this.props.children
    }
    const stale = isStaleChunk(error)
    return (
      <div className="card error-box" role="alert">
        <strong>{stale ? 'SkillRadar was updated.' : 'Something went wrong on this page.'}</strong>
        <p className="small">
          {stale ? 'Reload to get the new version.' : error instanceof Error ? error.message : String(error)}
        </p>
        <button
          type="button"
          onClick={() => window.location.reload()}
        >
          Reload
        </button>
      </div>
    )
  }
}
