import { describe, expect, it } from 'vitest'
import { num, pct, pp } from './format'

describe('format', () => {
  it('formats shares as percentages', () => {
    expect(pct(0.4027)).toBe('40.3%')
    expect(pct(0.4027, 0)).toBe('40%')
  })

  it('formats share changes as signed percentage points', () => {
    expect(pp(0.0042)).toBe('+0.4 pp')
    expect(pp(-0.0011)).toBe('−0.1 pp')
    expect(pp(0.00001)).toBe('0.0 pp')
    expect(pp(-0.00001)).toBe('0.0 pp')
    expect(pp(0.0037, 2)).toBe('+0.37 pp')
    expect(pp(-0.00001, 2)).toBe('0.00 pp')
  })

  it('groups thousands', () => {
    expect(num(38788)).toBe('38,788')
  })
})
