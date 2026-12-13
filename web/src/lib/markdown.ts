// The small Markdown subset used by problem statements: paragraphs, ###
// headings, "- " lists, fenced code blocks, `code` and **bold**. Parsed into
// a tree and rendered as React elements: no HTML strings, so nothing in a
// statement can inject markup.

export type Inline = { kind: 'text' | 'code' | 'bold'; text: string }
export type Block =
  | { kind: 'heading'; inlines: Inline[] }
  | { kind: 'para'; inlines: Inline[] }
  | { kind: 'list'; items: Inline[][] }
  | { kind: 'code'; text: string }

export function parseInline(s: string): Inline[] {
  const out: Inline[] = []
  const re = /`([^`]+)`|\*\*([^*]+)\*\*/g
  let last = 0
  for (let m; (m = re.exec(s)); ) {
    if (m.index > last) out.push({ kind: 'text', text: s.slice(last, m.index) })
    out.push(m[1] !== undefined ? { kind: 'code', text: m[1] } : { kind: 'bold', text: m[2] })
    last = re.lastIndex
  }
  if (last < s.length) out.push({ kind: 'text', text: s.slice(last) })
  return out
}

export function parseMarkdown(src: string): Block[] {
  const lines = src.replace(/\r\n?/g, '\n').split('\n')
  const blocks: Block[] = []
  let para: string[] = []
  let list: string[] | null = null
  const flush = () => {
    if (para.length) blocks.push({ kind: 'para', inlines: parseInline(para.join(' ')) })
    if (list) blocks.push({ kind: 'list', items: list.map(parseInline) })
    para = []
    list = null
  }
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i]
    if (line.startsWith('```')) {
      flush()
      const code: string[] = []
      while (++i < lines.length && !lines[i].startsWith('```')) code.push(lines[i])
      blocks.push({ kind: 'code', text: code.join('\n') })
    } else if (/^#{1,6} /.test(line)) {
      flush()
      blocks.push({ kind: 'heading', inlines: parseInline(line.replace(/^#+ /, '')) })
    } else if (/^[-*] /.test(line)) {
      if (para.length) flush()
      ;(list ??= []).push(line.slice(2))
    } else if (!line.trim()) {
      flush()
    } else if (list && /^\s+/.test(line)) {
      list[list.length - 1] += ' ' + line.trim() // continuation of a list item
    } else {
      if (list) flush()
      para.push(line.trim())
    }
  }
  flush()
  return blocks
}
