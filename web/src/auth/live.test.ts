import { describe, expect, it, vi } from 'vitest'
import { emitLive, onLive } from './live'

describe('live event fan-out', () => {
  it('delivers events by name to every subscriber until they unsubscribe', () => {
    const a = vi.fn()
    const b = vi.fn()
    const other = vi.fn()
    const offA = onLive('submission', a)
    onLive('submission', b)
    onLive('notification', other)

    emitLive({ event: 'submission', data: '{"id":1}' })
    expect(a).toHaveBeenCalledWith('{"id":1}')
    expect(b).toHaveBeenCalledWith('{"id":1}')
    expect(other).not.toHaveBeenCalled()

    offA()
    emitLive({ event: 'submission', data: '{"id":2}' })
    expect(a).toHaveBeenCalledTimes(1)
    expect(b).toHaveBeenCalledTimes(2)
  })

  it('ignores events nobody listens to', () => {
    expect(() => emitLive({ event: 'ready', data: '{}' })).not.toThrow()
  })
})
