// Minimal Server-Sent Events reader over fetch(): EventSource cannot send an
// Authorization header, and the access token must not go into the URL.
import { api } from './session'

export interface SseEvent {
  event: string
  data: string
  id?: string
}

/**
 * Incremental parser: feed it text chunks as they arrive; it returns the
 * complete events and keeps any partial one for the next chunk. Comment
 * lines (": keep-alive") are ignored.
 */
export class SseParser {
  private buf = ''

  push(chunk: string): SseEvent[] {
    this.buf += chunk.replace(/\r\n?/g, '\n')
    const out: SseEvent[] = []
    let sep: number
    while ((sep = this.buf.indexOf('\n\n')) >= 0) {
      const block = this.buf.slice(0, sep)
      this.buf = this.buf.slice(sep + 2)
      const ev: SseEvent = { event: 'message', data: '' }
      const data: string[] = []
      for (const line of block.split('\n')) {
        if (!line || line.startsWith(':')) continue
        const colon = line.indexOf(':')
        const field = colon < 0 ? line : line.slice(0, colon)
        let value = colon < 0 ? '' : line.slice(colon + 1)
        if (value.startsWith(' ')) value = value.slice(1)
        if (field === 'event') ev.event = value
        else if (field === 'data') data.push(value)
        else if (field === 'id') ev.id = value
      }
      if (data.length) {
        ev.data = data.join('\n')
        out.push(ev)
      }
    }
    return out
  }
}

/**
 * Keeps a stream open until the signal aborts, reconnecting with backoff
 * (1 s doubling to 30 s). Each (re)connection renews the token if needed.
 */
export async function stream(path: string, onEvent: (e: SseEvent) => void, signal: AbortSignal) {
  let delay = 1000
  while (!signal.aborted) {
    try {
      const res = await api(path, { signal, headers: { Accept: 'text/event-stream' } })
      const reader = res.body!.pipeThrough(new TextDecoderStream()).getReader()
      const parser = new SseParser()
      delay = 1000
      for (;;) {
        const { value, done } = await reader.read()
        if (done) break
        parser.push(value).forEach(onEvent)
      }
    } catch (e) {
      if (signal.aborted) return
      if (e instanceof Error && 'status' in e && (e as { status: number }).status === 401) return // signed out
    }
    await new Promise((r) => setTimeout(r, delay))
    delay = Math.min(delay * 2, 30_000)
  }
}
