// The signs of a wait that each screen uses (design: "Loading and busy states", canvas version 168).
// A page or a part that loads shows gray bars in its own shape after LOAD_DELAY; a list that loads
// again keeps its rows, lighter, under a thin moving line; each other wait shows the line at the top
// of the page (TopLine). A button that sends a request shows its spinner itself (Button `loading`).

import { useIsFetching, useIsMutating } from '@tanstack/react-query'
import { Check, Loader2 } from 'lucide-react'
import { createContext, type CSSProperties, type ReactNode, useContext } from 'react'

import { useDelayed } from '@/lib/helpers'
import { cn } from '@/lib/utils'

// True inside a part that already waited LOAD_DELAY (Late, the Skeleton parts): its bars show at once.
const Waited = createContext(false)

/**
 * One gray bar. Static, with no pulse (NN/g: a skeleton in the shape of the layout). Alone (a count, a
 * title, the buttons of a page bar), it keeps its space and turns gray only after LOAD_DELAY, so a fast
 * answer shows no flash.
 */
export function Bar({ className, style }: { className?: string; style?: CSSProperties }) {
  const waited = useContext(Waited)
  const late = useDelayed(!waited)
  return <span aria-hidden className={cn('block h-2.5 rounded-[5px]', waited || late ? 'bg-accent' : 'bg-transparent', className)} style={style} />
}

/** Shows its content only when the wait is longer than LOAD_DELAY, so a fast answer shows no flash. */
export function Late({ children }: { children: ReactNode }) {
  return useDelayed(true) ? <Waited.Provider value>{children}</Waited.Provider> : null
}

/** The thin moving line. Its parent must be `relative`. */
export function LoadLine({ label = 'Loading', className }: { label?: string; className?: string }) {
  return (
    <span role="progressbar" aria-label={label} className={cn('pointer-events-none absolute inset-x-0 top-0 z-20 h-0.5 overflow-hidden', className)}>
      <span className="load-run absolute inset-y-0 left-0 w-[30%] bg-blue" />
    </span>
  )
}

/**
 * The line at the top of the page panel. It shows while a change waits for the server, or while a page
 * or a part loads its data for the first time. The refresh in the background (data that is already on
 * the screen) shows nothing.
 */
export function TopLine() {
  const changes = useIsMutating()
  const loads = useIsFetching({ predicate: (q) => q.state.data === undefined && q.state.fetchStatus === 'fetching' })
  const show = useDelayed(changes + loads > 0)
  return (
    <div className="pointer-events-none sticky top-0 z-50 h-0 print:hidden">
      {show && <LoadLine label="Loading the page" />}
    </div>
  )
}

/**
 * A list that loads again after a filter, a tab, a search or a page change: the old rows stay, lighter,
 * and the line moves along its top edge. Clicks on the rows still work.
 */
export function Reloading({ busy, className, children }: { busy: boolean; className?: string; children: ReactNode }) {
  const late = useDelayed(busy)
  return (
    <div className={cn('relative', className)} aria-busy={busy || undefined}>
      {late && <LoadLine label="Loading the list" />}
      <div className={cn('transition-opacity duration-100', late && 'opacity-55')}>{children}</div>
    </div>
  )
}

const widths = [62, 48, 74, 55, 68, 42, 58, 70]

/**
 * The rows of a table that loads: its real header stays, each cell is a gray bar. `rowClass` is the class
 * of a real row of that table, so the bars sit where the text will be.
 */
export function SkeletonRows({ columns, rows = 6, label = 'Loading', rowClass }: { columns: number; rows?: number; label?: string; rowClass?: string }) {
  if (!useDelayed(true)) return null
  return (
    <Waited.Provider value>
      {Array.from({ length: rows }, (_, r) => (
        <tr key={r} aria-busy="true" aria-label={r === 0 ? label : undefined} className={rowClass}>
          {Array.from({ length: columns }, (_, c) => (
            <td key={c}>
              <span className="flex h-5 items-center">
                <Bar className="w-full" style={{ maxWidth: `${c === 0 ? widths[r % widths.length] : 50 + ((r + c) % 3) * 12}%` }} />
              </span>
            </td>
          ))}
        </tr>
      ))}
    </Waited.Provider>
  )
}

/** A list of rows that loads (a side list, a list of cards): gray rows in its shape. */
export function SkeletonList({ rows = 5, label = 'Loading', className, row = 'py-2' }: { rows?: number; label?: string; className?: string; row?: string }) {
  if (!useDelayed(true)) return null
  return (
    <Waited.Provider value>
      <div aria-busy="true" aria-label={label} className={cn('flex flex-col', className)}>
        {Array.from({ length: rows }, (_, i) => (
          <div key={i} className={cn('px-2.5', row)}>
            <Bar style={{ width: `${widths[i % widths.length]}%` }} />
          </div>
        ))}
      </div>
    </Waited.Provider>
  )
}

/** One part of a page (a card, a tab, a side panel) that loads: lines of gray bars. */
export function SkeletonLines({ lines = 3, label = 'Loading', className }: { lines?: number; label?: string; className?: string }) {
  if (!useDelayed(true)) return null
  return (
    <Waited.Provider value>
      <div aria-busy="true" aria-label={label} className={cn('flex flex-col gap-3 py-1', className)}>
        {Array.from({ length: lines }, (_, i) => (
          <Bar key={i} style={{ width: `${[85, 65, 75, 50, 70][i % 5]}%` }} />
        ))}
      </div>
    </Waited.Provider>
  )
}

/** A part with no shape of its own (a chart, the last results): one gray block of its height. */
export function SkeletonBlock({ className, label = 'Loading' }: { className?: string; label?: string }) {
  if (!useDelayed(true)) return <div className={cn('rounded-lg', className)} />
  return <div aria-busy="true" aria-label={label} className={cn('rounded-lg bg-accent', className)} />
}

/** A count that is not known yet ("12 cases"): a short gray bar in its place, never "0". */
export function SkeletonCount({ className }: { className?: string }) {
  return <Bar className={cn('inline-block h-2.5 w-16 align-middle', className)} />
}

/**
 * A detail page that loads (a case, a run, a shared step, the settings of a project): a title bar,
 * tabs and the blocks of the content. It replaces the word "Loading…".
 */
export function SkeletonPage({ label = 'Loading the page', tabs = 0 }: { label?: string; tabs?: number }) {
  if (!useDelayed(true)) return null
  return (
    <Waited.Provider value>
      <div aria-busy="true" aria-label={label} className="page-col flex flex-col gap-6 px-6 py-6">
        <div className="flex flex-col gap-3">
          <Bar className="h-2 w-40" />
          <Bar className="h-5 w-[45%]" />
        </div>
        {tabs > 0 && (
          <div className="flex gap-6 border-b pb-3">
            {Array.from({ length: tabs }, (_, i) => (
              <Bar key={i} className="h-2.5 w-16" />
            ))}
          </div>
        )}
        <div className="flex flex-col gap-3">
          <Bar className="w-[70%]" />
          <Bar className="w-[55%]" />
        </div>
        <div className="h-28 rounded-lg bg-accent" />
        <div className="h-20 rounded-lg bg-accent" />
      </div>
    </Waited.Provider>
  )
}

/**
 * The state of a control that saves at once ("Saving…", then "Saved" for 2 seconds). It keeps its width,
 * so nothing moves when it shows. Use useSaveState for the state.
 */
export function SaveStatus({ state, className }: { state: 'saving' | 'saved' | null; className?: string }) {
  return (
    <span role="status" className={cn('inline-flex min-w-[72px] shrink-0 items-center gap-1 text-xs font-medium whitespace-nowrap', state === 'saved' ? 'text-green' : 'text-muted-foreground', className)}>
      {state === 'saving' && (
        <>
          <Loader2 className="size-3.5 animate-spin motion-reduce:animate-none" aria-hidden />
          Saving…
        </>
      )}
      {state === 'saved' && (
        <>
          <Check className="size-3.5" aria-hidden />
          Saved
        </>
      )}
    </span>
  )
}
