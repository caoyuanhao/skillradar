import { type Inline, parseMarkdown } from '../lib/markdown'

function Inlines({ items }: { items: Inline[] }) {
  return (
    <>
      {items.map((x, i) =>
        x.kind === 'code' ? <code key={i}>{x.text}</code> : x.kind === 'bold' ? <strong key={i}>{x.text}</strong> : x.text,
      )}
    </>
  )
}

/** Renders the statement subset of Markdown (see lib/markdown.ts). */
export function Markdown({ source }: { source: string }) {
  return (
    <div className="markdown">
      {parseMarkdown(source).map((b, i) => {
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
          case 'list':
            return (
              <ul key={i}>
                {b.items.map((it, j) => (
                  <li key={j}>
                    <Inlines items={it} />
                  </li>
                ))}
              </ul>
            )
          case 'code':
            return <pre key={i}>{b.text}</pre>
        }
      })}
    </div>
  )
}
