import { describe, expect, it } from 'vitest'
import { parseInline, parseMarkdown } from './markdown'

describe('markdown', () => {
  it('parses inline code and bold', () => {
    expect(parseInline('print `YES` if **both** hold')).toEqual([
      { kind: 'text', text: 'print ' },
      { kind: 'code', text: 'YES' },
      { kind: 'text', text: ' if ' },
      { kind: 'bold', inlines: [{ kind: 'text', text: 'both' }] },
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

  it('parses italics and code inside bold, but leaves plain stars alone', () => {
    expect(parseInline('**Part 1 — `count(a)`** is *any* `*x*`')).toEqual([
      { kind: 'bold', inlines: [{ kind: 'text', text: 'Part 1 — ' }, { kind: 'code', text: 'count(a)' }] },
      { kind: 'text', text: ' is ' },
      { kind: 'italic', inlines: [{ kind: 'text', text: 'any' }] },
      { kind: 'text', text: ' ' },
      { kind: 'code', text: '*x*' },
    ])
    for (const s of ['n ≤ 2 * 10^5, k ≤ 3 * 10^5', 'a*b*c', '2 ** 3 ** 4', '**', '* a *'])
      expect(parseInline(s)).toEqual([{ kind: 'text', text: s }])
  })

  const text = (s: string) => [{ kind: 'text', text: s }]
  const para = (s: string) => ({ kind: 'para', inlines: text(s) })

  it('parses nested and numbered lists', () => {
    const md = [
      '4. route:',
      '   - sort by distance,',
      '     ties by name;',
      '   - pick the first',
      '   and return it',
      '',
      '5. stop',
      '',
      'After.',
    ].join('\n')
    expect(parseMarkdown(md)).toEqual([
      {
        kind: 'list',
        start: 4,
        items: [
          [
            para('route:'),
            { kind: 'list', start: null, items: [[para('sort by distance, ties by name;')], [para('pick the first')]] },
            para('and return it'),
          ],
          [para('stop')],
        ],
      },
      para('After.'),
    ])
    // Bullets indented a little too little still belong to their number.
    expect(parseMarkdown('1. a\n  - b\n  - c\n2. d')).toEqual([
      { kind: 'list', start: 1, items: [[para('a'), { kind: 'list', start: null, items: [[para('b')], [para('c')]] }], [para('d')]] },
    ])
    expect(parseMarkdown('- a\ntext')).toEqual([{ kind: 'list', start: null, items: [[para('a')]] }, para('text')])
  })

  it('parses tables, also with a | inside code', () => {
    const md = 'Calls:\n| Call | Returns |\n|---|:--:|\n| `get(k) -> int | None` | |\n| `f(1)` | **1** |\n\n---\nEnd'
    expect(parseMarkdown(md)).toEqual([
      para('Calls:'),
      {
        kind: 'table',
        head: [text('Call'), text('Returns')],
        rows: [
          [[{ kind: 'code', text: 'get(k) -> int | None' }], []],
          [[{ kind: 'code', text: 'f(1)' }], [{ kind: 'bold', inlines: text('1') }]],
        ],
      },
      { kind: 'rule' },
      para('End'),
    ])
    expect(parseMarkdown('a | b\n- c').map((b) => b.kind)).toEqual(['para', 'list']) // no |---| line: not a table
  })

  it('keeps markup as text', () => {
    expect(parseMarkdown('<img src=x onerror=alert(1)>')).toEqual([
      { kind: 'para', inlines: [{ kind: 'text', text: '<img src=x onerror=alert(1)>' }] },
    ])
  })
})
