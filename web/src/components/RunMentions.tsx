import { BookText, ChevronRight } from 'lucide-react'
import { Popover } from 'radix-ui'
import { type ReactNode, useContext, useEffect, useRef, useState } from 'react'

import { DefinitionBody, DefinitionPart, FromTag } from '@/components/Definitions'
import { findMention, jsonPart, mentionPattern, mentionTitle, textAnchor } from '@/lib/helpers'
import { RunDefsContext, runDefFrom } from '@/lib/mentions'
import { cn } from '@/lib/utils'

/**
 * A mention of a definition in a step of a run: the name as a link-styled button. A click, or the pointer on it for
 * 0.3 s, opens the definition above it: centered on the pointer, or on the name after a click (below it near the top of
 * the window). It closes with Esc, a click outside, or when the pointer leaves the name
 * and the popup. A mention of a key of its JSON ([[name.key]]) shows "name › key" and opens the value of the key. A
 * name with no definition, or a key that is not there, shows in amber. The popup of a key that is there also offers
 * "Show the whole definition", so the run shows each detail of a definition without a list of them.
 */
function Mention({ text }: { text: string }) {
  const found = findMention(text, useContext(RunDefsContext))
  const [open, setOpen] = useState(false)
  // The popup that the pointer opened closes when the pointer leaves; one that a click opened stays.
  const byHover = useRef(false)
  const timer = useRef<number | undefined>(undefined)
  const button = useRef<HTMLButtonElement>(null)
  // The pointer at the end of the wait: the popup opens there, and does not follow it.
  const pointer = useRef<{ x: number; y: number } | undefined>(undefined)
  const anchor = useRef<ReturnType<typeof textAnchor> | null>(null)
  useEffect(() => () => window.clearTimeout(timer.current), [])
  if (!found)
    return (
      <span className="rounded bg-amber-soft px-1 text-amber" title="The run has no definition with this name.">
        [[{text}]]
      </span>
    )
  const { def, keys } = found
  const title = mentionTitle(def.name, keys)
  const missing = keys.length > 0 && !('value' in jsonPart(def.text, keys))
  const later = (fn: () => void, ms: number) => {
    window.clearTimeout(timer.current)
    timer.current = window.setTimeout(fn, ms)
  }
  const track = (e: React.PointerEvent) => {
    if (e.pointerType === 'mouse') pointer.current = { x: e.clientX, y: e.clientY }
  }
  const enter = (e: React.PointerEvent) => {
    track(e)
    if (e.pointerType !== 'mouse' || open) return window.clearTimeout(timer.current)
    later(() => {
      if (button.current) anchor.current = textAnchor(button.current, pointer.current)
      byHover.current = true
      setOpen(true)
    }, 300)
  }
  const leave = (e: React.PointerEvent) => {
    if (e.pointerType !== 'mouse') return
    if (!open) return window.clearTimeout(timer.current)
    if (byHover.current) later(() => setOpen(false), 200)
  }
  return (
    <Popover.Root
      open={open}
      onOpenChange={(o) => {
        window.clearTimeout(timer.current)
        byHover.current = false
        // A click or a key opens the popup centered on the name.
        if (o && !open && button.current) anchor.current = textAnchor(button.current)
        setOpen(o)
      }}
    >
      <Popover.Anchor virtualRef={anchor} />
      <Popover.Trigger asChild>
        <button
          ref={button}
          type="button"
          aria-label={`${title}: open the definition`}
          onPointerEnter={enter}
          onPointerMove={track}
          onPointerLeave={leave}
          onClick={(e) => {
            // A click on a popup that the pointer opened keeps it open.
            if (open && byHover.current) {
              e.preventDefault()
              byHover.current = false
            }
          }}
          className={cn(
            'inline rounded px-1 text-left font-medium underline decoration-dotted underline-offset-3 hover:decoration-solid focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none',
            missing ? 'bg-amber-soft text-amber decoration-amber/40' : 'bg-blue-soft text-blue-dark decoration-blue-dark/40',
          )}
        >
          <BookText className="mr-1 inline size-3.5 align-[-2px]" aria-hidden />
          {title}
        </button>
      </Popover.Trigger>
      <Popover.Portal>
        <Popover.Content
          side="top"
          align="center"
          sideOffset={6}
          collisionPadding={8}
          onOpenAutoFocus={(e) => byHover.current && e.preventDefault()}
          onPointerEnter={() => window.clearTimeout(timer.current)}
          onPointerLeave={(e) => e.pointerType === 'mouse' && byHover.current && later(() => setOpen(false), 200)}
          className="z-50 flex max-h-[min(420px,70vh,var(--radix-popover-content-available-height))] w-[min(420px,calc(100vw-16px))] flex-col gap-2 overflow-y-auto rounded-lg border border-hover-card-border bg-hover-card p-3.5 text-popover-foreground shadow-xl outline-none data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:animate-in data-[state=open]:fade-in-0"
        >
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-sm font-semibold wrap-anywhere">{title}</span>
            <FromTag>{runDefFrom(def)}</FromTag>
          </div>
          <DefinitionPart text={def.text} name={def.name} keys={keys} className="text-[13px]" />
          {keys.length > 0 && !missing && (
            <details className="group border-t border-line-soft pt-2">
              <summary className="flex w-fit cursor-pointer list-none items-center gap-1 rounded text-[13px] text-muted-foreground hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none [&::-webkit-details-marker]:hidden">
                <ChevronRight className="size-3.5 transition-transform duration-150 group-open:rotate-90" aria-hidden />
                <span className="group-open:hidden">Show the whole definition</span>
                <span className="hidden group-open:inline">Hide the whole definition</span>
              </summary>
              <DefinitionBody text={def.text} className="mt-1.5 text-[13px]" />
            </details>
          )}
        </Popover.Content>
      </Popover.Portal>
    </Popover.Root>
  )
}

/** The text with each [[name]] as a button that opens its definition. */
export function WithMentions({ text }: { text: string }): ReactNode {
  const parts = text.split(new RegExp(`(${mentionPattern.source})`, 'g'))
  // split gives the whole mention and its name: the name is the next part, so it is skipped.
  const out: ReactNode[] = []
  for (let i = 0; i < parts.length; i++) {
    if (i % 3 === 1) out.push(<Mention key={i} text={parts[i + 1]} />)
    else if (i % 3 === 0 && parts[i]) out.push(parts[i])
  }
  return out
}
