import { describe, expect, it } from 'vitest'
import { parseInline, parseMarkdown } from './markdown'

describe('markdown', () => {
  it('parses inline code and bold', () => {
    expect(parseInline('print `YES` if **both** hold')).toEqual([
      { kind: 'text', text: 'print ' },
      { kind: 'code', text: 'YES' },
      { kind: 'text', text: ' if ' },
      { kind: 'bold', text: 'both' },
      { kind: 'text', text: ' hold' },
    ])
  })

  it('parses headings, paragraphs, lists and code blocks', () => {
    const md = 'First line\nsame para.\n\n### Input\nThe first line has n.\n\n### Constraints\n- 1 ≤ n\n- `U a b` links\n\n```\n3\n1 2\n```\n'
    expect(parseMarkdown(md).map((b) => b.kind)).toEqual(['para', 'heading', 'para', 'heading', 'list', 'code'])
    const [first, , , , list, code] = parseMarkdown(md)
    expect(first).toEqual({ kind: 'para', inlines: [{ kind: 'text', text: 'First line same para.' }] })
    expect(list.kind === 'list' && list.items.length).toBe(2)
    expect(code).toEqual({ kind: 'code', text: '3\n1 2' })
  })

  it('keeps markup as text', () => {
    expect(parseMarkdown('<img src=x onerror=alert(1)>')).toEqual([
      { kind: 'para', inlines: [{ kind: 'text', text: '<img src=x onerror=alert(1)>' }] },
    ])
  })
})
