// Fan-out for the signed-in user's live stream (/api/v1/notifications/stream).
// One connection per tab (owned by NotificationBell); pages subscribe to the
// event names they care about, e.g. 'submission' for finished judging.
import type { SseEvent } from './sse'

type Handler = (data: string) => void

const handlers = new Map<string, Set<Handler>>()

export function onLive(event: string, h: Handler): () => void {
  let set = handlers.get(event)
  if (!set) handlers.set(event, (set = new Set()))
  set.add(h)
  return () => {
    set.delete(h)
  }
}

export function emitLive(e: SseEvent) {
  handlers.get(e.event)?.forEach((h) => h(e.data))
}
