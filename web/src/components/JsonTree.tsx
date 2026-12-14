import { ChevronRight } from 'lucide-react'
import { useMemo, useState } from 'react'

import { cn } from '@/lib/utils'

type Container = Record<string, unknown> | unknown[]

const isContainer = (v: unknown): v is Container => typeof v === 'object' && v !== null

/** An object or a list with something in it: it opens and closes. An empty one shows as { } or [ ]. */
const canOpen = (v: unknown): v is Container => isContainer(v) && entries(v).length > 0

/** The entries of an object or a list: [key, value]. A list has its index as the key. */
const entries = (v: Container): [string, unknown][] => (Array.isArray(v) ? v.map((x, i) => [String(i), x]) : Object.entries(v))

/** "3 keys" or "2 items": what a closed node holds. */
function size(v: Container) {
  const n = entries(v).length
  return Array.isArray(v) ? `${n} ${n === 1 ? 'item' : 'items'}` : `${n} ${n === 1 ? 'key' : 'keys'}`
}

/** The path of each object and list inside the value, for "Open all". */
function containerPaths(v: Container, path: string, out: string[]) {
  for (const [k, x] of entries(v))
    if (canOpen(x)) {
      out.push(`${path}/${k}`)
      containerPaths(x, `${path}/${k}`, out)
    }
  return out
}

/** A value that is not an object or a list, in the colour of its type. A text has its quotes. */
function Leaf({ v }: { v: unknown }) {
  if (isContainer(v)) return <span className="text-muted-foreground">{Array.isArray(v) ? '[ ]' : '{ }'}</span>
  if (typeof v === 'string') return <span className="wrap-anywhere whitespace-pre-wrap text-green">“{v}”</span>
  if (typeof v === 'number') return <span className="text-blue-dark">{v}</span>
  return <span className="text-purple">{String(v)}</span>
}

/** The entries of one object or list. Each object and list inside is a button that opens and closes it. */
function Entries({ v, path, open, toggle }: { v: Container; path: string; open: Set<string>; toggle: (path: string) => void }) {
  const list = entries(v)
  if (list.length === 0) return <span className="text-muted-foreground">{Array.isArray(v) ? '[ ]' : '{ }'}</span>
  return (
    <ul className="flex flex-col gap-px">
      {list.map(([k, x]) => {
        const p = `${path}/${k}`
        const key = <span className={Array.isArray(v) ? 'text-muted-foreground' : 'text-foreground'}>{k}</span>
        if (!canOpen(x))
          return (
            <li key={k} className="pl-[18px]">
              {key}
              <span className="text-muted-foreground">: </span>
              <Leaf v={x} />
            </li>
          )
        const isOpen = open.has(p)
        return (
          <li key={k}>
            <button
              type="button"
              aria-expanded={isOpen}
              onClick={() => toggle(p)}
              className="-ml-0.5 flex w-fit items-center gap-1 rounded px-0.5 text-left hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
            >
              <ChevronRight className={cn('size-3.5 shrink-0 text-muted-foreground transition-transform duration-100', isOpen && 'rotate-90')} aria-hidden />
              {key}
              <span className="text-muted-foreground">{Array.isArray(x) ? ` [${size(x)}]` : ` {${size(x)}}`}</span>
            </button>
            {isOpen && (
              <div className="mt-px ml-[6px] border-l border-line-soft pl-[10px]">
                <Entries v={x} path={p} open={open} toggle={toggle} />
              </div>
            )}
          </li>
        )
      })}
    </ul>
  )
}

const linkButton =
  'rounded text-muted-foreground underline-offset-3 hover:text-foreground hover:underline focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none disabled:no-underline disabled:opacity-50'

/**
 * A definition text that is JSON, as a tree. The keys of the top level show; each object and list inside opens and
 * closes on its own. "Open all" and "Close all" change all of them. Each toggle is a button with aria-expanded.
 */
export function JsonTree({ value, className }: { value: object; className?: string }) {
  const root = value as Container
  const all = useMemo(() => containerPaths(root, '', []), [root])
  const [open, setOpen] = useState<Set<string>>(() => new Set())
  const toggle = (path: string) =>
    setOpen((s) => {
      const next = new Set(s)
      if (next.has(path)) next.delete(path)
      else next.add(path)
      return next
    })
  return (
    <div className={cn('flex flex-col gap-1.5 font-mono text-xs leading-5', className)}>
      {all.length > 0 && (
        <div className="flex gap-3 font-sans text-xs">
          <button type="button" disabled={open.size === all.length} onClick={() => setOpen(new Set(all))} className={linkButton}>
            Open all
          </button>
          <button type="button" disabled={open.size === 0} onClick={() => setOpen(new Set())} className={linkButton}>
            Close all
          </button>
        </div>
      )}
      <Entries v={root} path="" open={open} toggle={toggle} />
    </div>
  )
}
