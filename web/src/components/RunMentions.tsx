import { BookText, ChevronRight } from 'lucide-react'
import { Popover } from 'radix-ui'
import { type ReactNode, useContext, useEffect, useRef, useState } from 'react'

import type { RunDefinition } from '@/api/types'
import { DefinitionBody, DefinitionPart, FromTag } from '@/components/Definitions'
import { defKey, findMention, jsonPart, mentionPattern, mentionTitle, mentionsIn } from '@/lib/helpers'
import { RunDefsContext, runDefFrom } from '@/lib/mentions'
import { cn } from '@/lib/utils'

/**
 * A mention of a definition in a step of a run: the name as a link-styled button. A click, or the pointer on it for
 * 0.3 s, opens the definition below it. It closes with Esc, a click outside, or when the pointer leaves the name
 * and the popup. A mention of a key of its JSON ([[name.key]]) shows "name › key" and opens the value of the key. A
 * name with no definition, or a key that is not there, shows in amber.
 */
function Mention({ text }: { text: string }) {
  const found = findMention(text, useContext(RunDefsContext))
  const [open, setOpen] = useState(false)
  // The popup that the pointer opened closes when the pointer leaves; one that a click opened stays.
  const byHover = useRef(false)
  const timer = useRef<number | undefined>(undefined)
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
  const enter = (e: React.PointerEvent) => {
    if (e.pointerType !== 'mouse' || open) return window.clearTimeout(timer.current)
    later(() => {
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
        setOpen(o)
      }}
    >
      <Popover.Trigger asChild>
        <button
          type="button"
          aria-label={`${title}: open the definition`}
          onPointerEnter={enter}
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
          side="bottom"
          align="start"
          sideOffset={6}
          collisionPadding={8}
          onOpenAutoFocus={(e) => byHover.current && e.preventDefault()}
          onPointerEnter={() => window.clearTimeout(timer.current)}
          onPointerLeave={(e) => e.pointerType === 'mouse' && byHover.current && later(() => setOpen(false), 200)}
          className="z-50 flex max-h-[min(420px,70vh,var(--radix-popover-content-available-height))] w-[min(420px,calc(100vw-16px))] flex-col gap-2 overflow-y-auto rounded-lg border bg-popover p-3.5 text-popover-foreground shadow-md outline-none data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:animate-in data-[state=open]:fade-in-0"
        >
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-sm font-semibold wrap-anywhere">{title}</span>
            <FromTag>{runDefFrom(def)}</FromTag>
          </div>
          <DefinitionPart text={def.text} name={def.name} keys={keys} className="text-[13px]" />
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

/** The name of a definition of a run, with where it comes from. */
function DefHead({ d }: { d: RunDefinition }) {
  return (
    <span className="flex flex-wrap items-center gap-2 text-sm">
      <BookText className="size-3.5 shrink-0 text-blue-dark" aria-hidden />
      <span className="font-medium wrap-anywhere">{d.name}</span>
      <FromTag>{runDefFrom(d)}</FromTag>
    </span>
  )
}

/**
 * The definitions that the steps and the preconditions of one data row mention, in the order of their first
 * mention, each with its text. texts are the texts of the row, with its values in place of the {names}.
 */
export function RowDefinitions({ texts, rowName }: { texts: string[]; rowName: string }) {
  const defs = useContext(RunDefsContext)
  // [[A.price]] and [[A.title]] list A one time.
  const list: RunDefinition[] = []
  for (const n of mentionsIn(texts.join('\n'))) {
    const d = findMention(n, defs)?.def
    if (d && !list.some((x) => defKey(x.name) === defKey(d.name))) list.push(d)
  }
  if (list.length === 0) return null
  return (
    <section aria-labelledby="def-head" className="flex flex-col gap-2">
      <div className="flex flex-wrap items-baseline gap-x-2.5">
        <h3 id="def-head" className="text-[11px] font-semibold tracking-wider text-muted-foreground uppercase">
          Definitions
        </h3>
        <span className="text-xs text-muted-foreground">for {rowName}</span>
      </div>
      <ul className="flex flex-col gap-1.5">
        {list.map((d) => (
          <li key={d.name}>
            {/* A short text shows at once. A long one opens with "Show details". */}
            {!d.text.includes('\n') && d.text.length <= 120 ? (
              <div className="rounded-lg border border-line-soft bg-card px-3 py-2">
                <DefHead d={d} />
                <DefinitionBody text={d.text} className="mt-1 pl-[22px] text-[13px]" />
              </div>
            ) : (
              <details className="group rounded-lg border border-line-soft bg-card px-3 py-2">
                <summary className="flex cursor-pointer list-none flex-wrap items-center gap-2 rounded text-sm focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none [&::-webkit-details-marker]:hidden">
                  <DefHead d={d} />
                  <span className="flex items-center gap-1 text-[13px] text-muted-foreground group-hover:text-foreground">
                    <ChevronRight className="size-3.5 transition-transform duration-150 group-open:rotate-90" aria-hidden />
                    <span className="group-open:hidden">Show details</span>
                    <span className="hidden group-open:inline">Hide details</span>
                  </span>
                </summary>
                <DefinitionBody text={d.text} className="mt-1.5 pl-[22px] text-[13px]" />
              </details>
            )}
          </li>
        ))}
      </ul>
    </section>
  )
}
