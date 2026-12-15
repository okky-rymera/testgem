import ReactMarkdown, { type Components } from 'react-markdown'
import remarkBreaks from 'remark-breaks'

import { cn } from '@/lib/utils'

// react-markdown gives each component its syntax node: it is not an attribute of the element.
function dom<T extends { node?: unknown }>(props: T): Omit<T, 'node'> {
  const out = { ...props }
  delete out.node
  return out
}

const heading = 'mt-2 first:mt-0 text-sm font-semibold text-foreground'

// The folder name is the h1 of the page, so a heading of the text is one level lower.
// All levels are small, so a long text does not push the page down.
const components: Components = {
  h1: (p) => <h2 {...dom(p)} className={cn(heading, 'text-[15px]')} />,
  h2: (p) => <h3 {...dom(p)} className={heading} />,
  h3: (p) => <h4 {...dom(p)} className={heading} />,
  h4: (p) => <h5 {...dom(p)} className={heading} />,
  h5: (p) => <h6 {...dom(p)} className={heading} />,
  h6: (p) => <h6 {...dom(p)} className={heading} />,
  p: (p) => <p {...dom(p)} className="my-1 first:mt-0 last:mb-0" />,
  ul: (p) => <ul {...dom(p)} className="my-1 list-disc pl-5 first:mt-0 last:mb-0" />,
  ol: (p) => <ol {...dom(p)} className="my-1 list-decimal pl-5 first:mt-0 last:mb-0" />,
  li: (p) => <li {...dom(p)} className="my-0.5" />,
  a: (p) => (
    <a
      {...dom(p)}
      target="_blank"
      rel="noopener noreferrer"
      className="text-foreground underline decoration-muted-foreground underline-offset-2 hover:decoration-foreground"
    />
  ),
  code: (p) => <code {...dom(p)} className="rounded bg-muted px-1 py-px font-mono text-[0.85em] text-foreground" />,
  // The code of a block is not a chip. A long line scrolls inside the block, so the column keeps its width.
  pre: (p) => (
    <pre
      {...dom(p)}
      className="my-1.5 overflow-x-auto rounded-md bg-code p-2.5 font-mono text-xs leading-relaxed whitespace-pre text-code-fg first:mt-0 last:mb-0 [&>code]:bg-transparent [&>code]:p-0 [&>code]:text-[length:inherit] [&>code]:text-code-fg"
    />
  ),
  blockquote: (p) => <blockquote {...dom(p)} className="my-1 border-l-2 border-border pl-3 text-muted-foreground first:mt-0 last:mb-0" />,
  hr: (p) => <hr {...dom(p)} className="my-2 border-border" />,
  // A text shows no pictures: the alt text takes their place.
  img: ({ alt }) => <>{alt}</>,
}

/**
 * A text in Markdown (CommonMark), shown formatted. A single line break is a line break.
 * Raw HTML is left out and never runs, a picture shows as its alt text, and the default
 * link check drops javascript: and data: links. Links open in a new tab.
 */
export function Markdown(props: { text: string; className?: string }) {
  return (
    <div className={cn('text-sm leading-normal text-ink-soft wrap-anywhere', props.className)}>
      <ReactMarkdown remarkPlugins={[remarkBreaks]} skipHtml components={components}>
        {props.text}
      </ReactMarkdown>
    </div>
  )
}
