// The Markdown used by problem statements: paragraphs, headings, nested
// bullet and numbered lists, tables, rules, fenced code blocks, `code`,
// **bold** and *italics*. Parsed into a tree and rendered as React elements:
// no HTML strings, so nothing in a statement can inject markup.

export type Inline =
  | { kind: 'text' | 'code'; text: string }
  | { kind: 'bold' | 'italic'; inlines: Inline[] }
export type Block =
  | { kind: 'heading' | 'para'; inlines: Inline[] }
  /** start: the first number, or null for bullets. */
  | { kind: 'list'; start: number | null; items: Block[][] }
  | { kind: 'table'; head: Inline[][]; rows: Inline[][][] }
  | { kind: 'code'; text: string }
  | { kind: 'rule' }

// Code comes first: stars inside it are just stars. So are stars next to a
// space (2 * 10^5) and single ones inside a word (a*b*c).
const INLINE =
  /`([^`]+)`|\*\*(?=\S)((?:`[^`]*`|[^`])+?)(?<=\S)\*\*|(?<![\w*])\*(?=[^\s*])((?:`[^`]*`|[^`*])+?)(?<=\S)\*(?![\w*])/g
const FENCE = /^ {0,3}```/
const RULE = /^ {0,3}(-{3,}|\*{3,}|_{3,}) *$/
const ITEM = /^ {0,3}(?:[-*+]|(\d{1,9})[.)]) +(?=\S)/
const TABLE_RULE = /^ {0,3}\|?( *:?-+:? *\|)+( *:?-+:? *)?$/

export function parseInline(s: string): Inline[] {
  const out: Inline[] = []
  let last = 0
  for (const m of s.matchAll(INLINE)) {
    const [all, code, bold, italic] = m
    if (m.index > last) out.push({ kind: 'text', text: s.slice(last, m.index) })
    if (code !== undefined) out.push({ kind: 'code', text: code })
    else if (bold !== undefined) out.push({ kind: 'bold', inlines: parseInline(bold) })
    else out.push({ kind: 'italic', inlines: parseInline(italic) })
    last = m.index + all.length
  }
  if (last < s.length) out.push({ kind: 'text', text: s.slice(last) })
  return out
}

/** A table row's cells. A | inside `code` doesn't end a cell. */
function cells(line: string): Inline[][] {
  return line
    .trim()
    .replace(/^\||\|$/g, '')
    .split(/\|(?=(?:[^`]*`[^`]*`)*[^`]*$)/)
    .map((c) => parseInline(c.trim()))
}

/** The list that starts at line i, and the number of the line after it. */
function parseList(lines: string[], i: number): [Block, number] {
  const first = ITEM.exec(lines[i])
  const numbered = first?.[1] !== undefined
  const starts = (line: string) => {
    const m = ITEM.exec(line)
    return m && (m[1] !== undefined) === numbered ? m[0].length : 0
  }
  const items: string[][] = []
  let width = Infinity // where the text of the current item begins
  for (; i < lines.length; i++) {
    const line = lines[i]
    const depth = line.search(/\S/)
    if (depth < 0) {
      // A blank line ends the list unless more of it follows.
      const next = lines.slice(i).find((l) => l.trim())
      if (!next || !(next.search(/\S/) >= width || starts(next))) break
      items[items.length - 1].push('')
    } else if (depth < width && starts(line)) {
      width = starts(line)
      items.push([line.slice(width)])
    } else if (depth > 0) {
      items[items.length - 1].push(line.slice(Math.min(depth, width)))
    } else break
  }
  return [{ kind: 'list', start: numbered ? Number(first?.[1]) : null, items: items.map(parseBlocks) }, i]
}

function parseBlocks(lines: string[]): Block[] {
  const blocks: Block[] = []
  let para: string[] = []
  const flush = () => {
    if (para.length) blocks.push({ kind: 'para', inlines: parseInline(para.join(' ')) })
    para = []
  }
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i]
    if (FENCE.test(line)) {
      flush()
      const code: string[] = []
      while (++i < lines.length && !FENCE.test(lines[i])) code.push(lines[i])
      blocks.push({ kind: 'code', text: code.join('\n') })
    } else if (/^#{1,6} /.test(line)) {
      flush()
      blocks.push({ kind: 'heading', inlines: parseInline(line.replace(/^#+ /, '')) })
    } else if (RULE.test(line)) {
      flush()
      blocks.push({ kind: 'rule' })
    } else if (line.includes('|') && TABLE_RULE.test(lines[i + 1] ?? '')) {
      flush()
      const rows: Inline[][][] = []
      i++
      while (lines[i + 1]?.includes('|')) rows.push(cells(lines[++i]))
      blocks.push({ kind: 'table', head: cells(line), rows })
    } else if (ITEM.test(line)) {
      flush()
      const [list, end] = parseList(lines, i)
      blocks.push(list)
      i = end - 1
    } else if (!line.trim()) {
      flush()
    } else {
      para.push(line.trim())
    }
  }
  flush()
  return blocks
}

export function parseMarkdown(src: string): Block[] {
  return parseBlocks(src.replace(/\r\n?/g, '\n').split('\n'))
}
