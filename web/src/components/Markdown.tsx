import { type Block, type Inline, parseMarkdown } from '../lib/markdown'

function Inlines({ items }: { items: Inline[] }) {
  return items.map((x, i) => {
    switch (x.kind) {
      case 'text':
        return x.text
      case 'code':
        return <code key={i}>{x.text}</code>
      case 'bold':
        return (
          <strong key={i}>
            <Inlines items={x.inlines} />
          </strong>
        )
      case 'italic':
        return (
          <em key={i}>
            <Inlines items={x.inlines} />
          </em>
        )
    }
  })
}

function Blocks({ items }: { items: Block[] }) {
  return items.map((b, i) => {
    switch (b.kind) {
      case 'heading':
        return (
          <h4 key={i}>
            <Inlines items={b.inlines} />
          </h4>
        )
      case 'para':
        return (
          <p key={i}>
            <Inlines items={b.inlines} />
          </p>
        )
      case 'list': {
        const entries = b.items.map((it, j) => (
          <li key={j}>
            <Blocks items={it} />
          </li>
        ))
        return b.start === null ? (
          <ul key={i}>{entries}</ul>
        ) : (
          <ol key={i} start={b.start}>
            {entries}
          </ol>
        )
      }
      case 'table':
        return (
          <div key={i} className="table-scroll">
            <table>
              <thead>
                <tr>
                  {b.head.map((c, j) => (
                    <th key={j}>
                      <Inlines items={c} />
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {b.rows.map((r, j) => (
                  <tr key={j}>
                    {r.map((c, k) => (
                      <td key={k}>
                        <Inlines items={c} />
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )
      case 'code':
        return <pre key={i}>{b.text}</pre>
      case 'rule':
        return <hr key={i} />
    }
  })
}

/** Renders the statement subset of Markdown (see lib/markdown.ts). */
export function Markdown({ source }: { source: string }) {
  return (
    <div className="markdown">
      <Blocks items={parseMarkdown(source)} />
    </div>
  )
}
