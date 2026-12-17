import { type ReactNode, useLayoutEffect, useRef, useState } from 'react'
import { flushSync } from 'react-dom'

import { scrollerOf } from '@/lib/helpers'
import { cn } from '@/lib/utils'

/** A long text shows this height at first: 8 lines of 21 px. The class max-h-[168px] below has the same value. */
const closedHeight = 168
/** A text that is at most 3 lines longer shows whole: "Show more" for a line or two is no help. */
const slack = 63

/**
 * A text that shows its first lines and "Show more" when it is long. The last line fades, so it
 * looks cut. A short text shows whole, with no button. Paper has the whole text.
 */
export function LongText(props: {
  children: ReactNode
  /** What is around the text but not around the button, for example the box that opens the text for an edit. */
  frame?: (text: ReactNode) => ReactNode
}) {
  const text = useRef<HTMLDivElement>(null)
  const button = useRef<HTMLButtonElement>(null)
  const [long, setLong] = useState(false)
  const [open, setOpen] = useState(false)
  useLayoutEffect(() => {
    const el = text.current
    if (!el) return
    // The height of the whole text, also when the box around it cuts it. A new text, a new width or
    // a font that loads later changes it.
    const measure = () => setLong(el.offsetHeight > closedHeight + slack)
    measure()
    const watch = new ResizeObserver(measure)
    watch.observe(el)
    return () => watch.disconnect()
  }, [])
  const closed = long && !open
  const body = (
    <div
      className={cn('min-w-0', closed && 'max-h-[168px] overflow-hidden mask-b-from-[calc(100%-42px)] print:max-h-none print:overflow-visible print:mask-none')}
      // The browser scrolls a cut text when the focus goes to a link in the hidden part, or when the
      // search of the browser finds a word there. Show the whole text then, and move the page by the
      // same distance, so that the link or the word is on the screen.
      onScroll={(e) => {
        const moved = e.currentTarget.scrollTop
        if (!closed || moved === 0) return
        const page = scrollerOf(e.currentTarget)
        flushSync(() => setOpen(true))
        page?.scrollBy({ top: moved, behavior: 'instant' })
      }}
    >
      <div ref={text}>{props.children}</div>
    </div>
  )
  return (
    <>
      {props.frame ? props.frame(body) : body}
      {long && (
        <button
          ref={button}
          type="button"
          aria-expanded={open}
          className="min-h-6 self-start print:hidden rounded-sm text-[13px] text-blue hover:underline focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
          onClick={() => {
            setOpen(!open)
            // The end of an open text is far below its start: keep the button on the screen.
            if (open) requestAnimationFrame(() => button.current?.scrollIntoView({ block: 'nearest' }))
          }}
        >
          {open ? 'Show less' : 'Show more'}
        </button>
      )}
    </>
  )
}
