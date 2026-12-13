import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useRef, useState } from 'react'
import { Link } from 'react-router'
import { type Notification, useMarkRead, useNotifications } from '../api/me'
import { emitLive } from '../auth/live'
import { stream } from '../auth/sse'

const VERB: Record<Notification['type'], string> = {
  job_created: 'posted',
  job_updated: 'updated',
  job_closed: 'closed',
  job_reopened: 'reopened',
}

const WHY: Record<Notification['reason'], string> = {
  watched_job: 'you watch this posting',
  applied_job: 'on your board',
  watched_company: 'you watch this company',
}

function link(n: Notification): string {
  return n.type === 'job_updated' ? `/jobs/${n.jobId}/diff` : n.reason === 'applied_job' ? '/board' : '/watchlist'
}

/** Unread badge fed live by the notification stream, with a dropdown list. */
export function NotificationBell() {
  const [unread, setUnread] = useState(0)
  const [open, setOpen] = useState(false)
  const qc = useQueryClient()
  const list = useNotifications()
  const markRead = useMarkRead()
  const root = useRef<HTMLDivElement>(null)

  useEffect(() => {
    const ctrl = new AbortController()
    void stream(
      '/api/v1/notifications/stream',
      (e) => {
        emitLive(e)
        if (e.event === 'ready') setUnread((JSON.parse(e.data) as { unread: number }).unread)
        if (e.event === 'notification') {
          setUnread((u) => u + 1)
          void qc.invalidateQueries({ queryKey: ['me', 'notifications'] })
          void qc.invalidateQueries({ queryKey: ['me', 'apps'] })
          void qc.invalidateQueries({ queryKey: ['me', 'watch'] })
        }
      },
      ctrl.signal,
    )
    return () => ctrl.abort()
  }, [qc])

  useEffect(() => {
    if (!open) return
    const close = (e: MouseEvent) => {
      if (root.current && !root.current.contains(e.target as Node)) setOpen(false)
    }
    const esc = (e: KeyboardEvent) => e.key === 'Escape' && setOpen(false)
    document.addEventListener('mousedown', close)
    document.addEventListener('keydown', esc)
    return () => {
      document.removeEventListener('mousedown', close)
      document.removeEventListener('keydown', esc)
    }
  }, [open])

  const items = list.data ?? []
  return (
    <div className="bell" ref={root}>
      <button
        type="button"
        className="ghost bell-button"
        aria-haspopup="true"
        aria-expanded={open}
        aria-label={unread ? `Notifications, ${unread} unread` : 'Notifications'}
        onClick={() => setOpen(!open)}
      >
        <svg width="18" height="18" viewBox="0 0 24 24" aria-hidden fill="none" stroke="currentColor" strokeWidth="2">
          <path d="M6 8a6 6 0 1 1 12 0c0 7 3 9 3 9H3s3-2 3-9" />
          <path d="M10.3 21a1.94 1.94 0 0 0 3.4 0" />
        </svg>
        {unread > 0 && <span className="bell-count">{unread > 99 ? '99+' : unread}</span>}
      </button>
      {open && (
        <div className="bell-menu card" role="dialog" aria-label="Notifications">
          <div className="bell-head">
            <strong>Notifications</strong>
            {unread > 0 && (
              <button
                type="button"
                className="link small"
                onClick={() => markRead.mutate(null, { onSuccess: (r) => setUnread(r.unread) })}
              >
                Mark all read
              </button>
            )}
          </div>
          {items.length === 0 && <p className="muted small">Watch postings or companies to hear about changes.</p>}
          <ul className="bell-list">
            {items.map((n) => (
              <li key={n.id} className={n.readAt ? '' : 'unread'}>
                <Link
                  to={link(n)}
                  onClick={() => {
                    setOpen(false)
                    if (!n.readAt) markRead.mutate([n.id], { onSuccess: (r) => setUnread(r.unread) })
                  }}
                >
                  <strong>{n.company}</strong> {VERB[n.type]} <em>{n.title}</em>
                </Link>
                <span className="muted small">
                  {WHY[n.reason]} · {new Date(n.createdAt).toLocaleString()}
                </span>
              </li>
            ))}
          </ul>
        </div>
      )}
    </div>
  )
}
