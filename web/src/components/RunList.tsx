import { defaultRangeExtractor, useVirtualizer } from '@tanstack/react-virtual'
import { ChevronLeft, ChevronRight, ChevronsDownUp, ChevronsUpDown, Folder as FolderIcon, Search, X } from 'lucide-react'
import { type ReactNode, useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react'

import type { RunFolder, RunListItem } from '@/api/types'
import { ClampedTitle } from '@/components/ClampedTitle'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import { caseId, resultColor, resultName } from '@/lib/helpers'
import { foldersAbove, NO_FOLDER, runRows, type RunTab } from '@/lib/runList'
import { cn } from '@/lib/utils'

const tabName: Record<RunTab, string> = { todo: 'To do', failed: 'Failed', all: 'All' }
/** The height of a folder heading, in px. */
const HEADING = 33
/** The extra space at the left of a row for each folder above it. Deeper folders stay at the last step, so a title keeps its width. */
const indent = (depth: number) => Math.min(depth, 4) * 14

/**
 * The cases of a run, at the left of the run page: the tabs, the search, "Only my cases", then the cases in their
 * folders. A run can have more than 1000 cases, so the list draws only the rows on the screen (TanStack Virtual) and
 * scrolls on its own, next to the open case. The page decides which cases show and which one is open.
 */
export function RunListPane(props: {
  projectKey: string
  folders: RunFolder[]
  /** The cases that the folder counts take: all cases of the run, or only the ones of the member. */
  scope: RunListItem[]
  /** The cases that show: of the scope, the ones of the tab that match the search. */
  shown: RunListItem[]
  counts: Record<RunTab, number>
  /** The open case. The list can be without it. */
  active: RunListItem | undefined
  tab: RunTab
  onTab: (tab: RunTab) => void
  onlyMine: boolean
  onOnlyMine: (on: boolean) => void
  search: string
  onSearch: (text: string) => void
  onPick: (item: RunListItem) => void
}) {
  const { folders, scope, shown, active, tab, onlyMine, search } = props
  const activeId = active?.id
  const searching = search.trim() !== ''

  // Only the folder of the open case is open, with the ones above it. The person can open others; a case that opens in
  // another folder closes them again. A search opens all folders, so that no match hides, and keeps its own closed
  // ones until the words change.
  const path = useMemo(() => (active ? foldersAbove(folders, active) : []), [folders, active])
  const [opened, setOpened] = useState<ReadonlySet<number>>(() => new Set(path))
  const [closedInSearch, setClosedInSearch] = useState<ReadonlySet<number>>(new Set())
  const [searchFor, setSearchFor] = useState(search)
  if (searchFor !== search) {
    setSearchFor(search)
    setClosedInSearch(new Set())
  }
  const [openedFor, setOpenedFor] = useState({ id: activeId, folder: path[0] })
  if (openedFor.id !== activeId || openedFor.folder !== path[0]) {
    setOpenedFor({ id: activeId, folder: path[0] })
    setOpened(new Set(openedFor.folder === path[0] ? [...opened, ...path] : path))
    setClosedInSearch(new Set([...closedInSearch].filter((id) => !path.includes(id))))
  }
  const ids = useMemo(() => [NO_FOLDER, ...folders.map((f) => f.id)], [folders])
  const closedNow = useMemo(() => (searching ? closedInSearch : new Set(ids.filter((id) => !opened.has(id)))), [searching, closedInSearch, ids, opened])
  const setClosedNow = (closed: ReadonlySet<number>) => (searching ? setClosedInSearch(closed) : setOpened(new Set(ids.filter((id) => !closed.has(id)))))
  const toggle = (id: number) => {
    const next = new Set(closedNow)
    if (!next.delete(id)) next.add(id)
    setClosedNow(next)
  }

  const rows = useMemo(() => runRows(folders, scope, shown, closedNow), [folders, scope, shown, closedNow])
  const anyOpen = rows.some((r) => r.kind === 'folder' && r.open)
  const box = useRef<HTMLDivElement>(null)
  // The row with the focus stays in the page when it scrolls away, so the keyboard does not lose its place.
  const [focusKey, setFocusKey] = useState<string | null>(null)
  const keyOf = (i: number) => (rows[i].kind === 'folder' ? `f${rows[i].id}` : `c${rows[i].item.id}`)
  const focusAt = focusKey === null ? -1 : rows.findIndex((_, i) => keyOf(i) === focusKey)
  /** The last folder heading at or above row i. */
  const headingAt = (i: number) => rows.findLastIndex((r, at) => at <= i && r.kind === 'folder')
  // oxlint-disable-next-line react/incompatible-library -- the React Compiler is not on; the list draws again with each scroll
  const virtual = useVirtualizer({
    count: rows.length,
    getScrollElement: () => box.current,
    estimateSize: (i) => (rows[i].kind === 'folder' ? HEADING : 78),
    getItemKey: keyOf,
    overscan: 8,
    // A row that comes into view stops below the heading that stays at the top.
    scrollPaddingStart: folders.length > 0 ? HEADING : 0,
    rangeExtractor: (range) => [...new Set([...defaultRangeExtractor(range), ...[headingAt(range.startIndex), focusAt].filter((i) => i >= 0)])].sort((a, b) => a - b),
  })
  // The heading of the folder at the top of the list stays there while its cases scroll.
  const stuck = headingAt(virtual.range?.startIndex ?? 0)

  // The open case comes into view in the list when it changes, and when a tab, the switch or the search changes the
  // list. A result that changes the rows does not move the list.
  const activeAt = rows.findIndex((r) => r.kind === 'case' && r.item.id === activeId)
  const first = useRef(true)
  // The row that the person clicked stays under the mouse when the folders above it close.
  const clicked = useRef<{ id: number; top: number } | null>(null)
  useLayoutEffect(() => {
    const row = clicked.current
    clicked.current = null
    if (row && row.id === activeId && activeAt >= 0 && box.current) box.current.scrollTop = virtual.measurementsCache[activeAt].start - row.top
    else if (activeAt >= 0) virtual.scrollToIndex(activeAt, { align: first.current ? 'center' : 'auto' })
    else virtual.scrollToOffset(0)
    first.current = false
    // oxlint-disable-next-line react-hooks/exhaustive-deps
  }, [activeId, tab, onlyMine, search])

  const pick = (item: RunListItem, row: HTMLElement) => {
    clicked.current = { id: item.id, top: row.getBoundingClientRect().top - (box.current?.getBoundingClientRect().top ?? 0) }
    props.onPick(item)
  }

  return (
    <aside aria-label="Cases in this run" className="flex max-h-[60vh] flex-col lg:sticky lg:top-0 lg:h-screen lg:max-h-none lg:w-[340px]">
      <div role="tablist" className="flex shrink-0 gap-4 border-b px-4 text-[13px]">
        {(['todo', 'failed', 'all'] as const).map((t) => (
          <button
            key={t}
            type="button"
            role="tab"
            aria-selected={tab === t}
            onClick={() => props.onTab(t)}
            className="-mb-px border-b-2 border-transparent py-2.5 text-muted-foreground aria-selected:border-foreground aria-selected:font-semibold aria-selected:text-foreground"
          >
            {tabName[t]} · {props.counts[t]}
          </button>
        ))}
      </div>
      <div role="search" className="flex shrink-0 flex-col gap-2 border-b px-4 py-2.5">
        <div className="flex h-8 items-center gap-2 rounded-md border border-input bg-card pr-1 pl-2.5 text-muted-foreground focus-within:border-ring focus-within:ring-[3px] focus-within:ring-ring/50">
          <Search className="size-3.5 shrink-0" aria-hidden />
          <input
            type="search"
            aria-label="Find a case in this run"
            placeholder="Title or case ID"
            value={search}
            onChange={(e) => props.onSearch(e.target.value)}
            className="min-w-0 flex-1 bg-transparent text-[13px] text-foreground outline-none placeholder:text-muted-foreground [&::-webkit-search-cancel-button]:hidden"
          />
          {search && (
            <button type="button" aria-label="Clear the search" onClick={() => props.onSearch('')} className="flex size-6 items-center justify-center rounded hover:bg-accent hover:text-foreground">
              <X className="size-3.5" aria-hidden />
            </button>
          )}
        </div>
        <div className="flex min-h-6 items-center justify-between">
          <label className="flex items-center gap-2 text-[13px] text-ink-soft">
            <Switch checked={onlyMine} onCheckedChange={props.onOnlyMine} />
            Only my cases
          </label>
          {folders.length > 0 && rows.length > 0 && (
            <button
              type="button"
              aria-label={anyOpen ? 'Collapse all folders' : 'Expand all folders'}
              title={anyOpen ? 'Collapse all folders' : 'Expand all folders'}
              className="flex size-6 items-center justify-center rounded text-muted-foreground hover:bg-accent hover:text-foreground"
              onClick={() => setClosedNow(new Set(anyOpen ? ids : []))}
            >
              {anyOpen ? <ChevronsDownUp className="size-3.5" aria-hidden /> : <ChevronsUpDown className="size-3.5" aria-hidden />}
            </button>
          )}
        </div>
      </div>
      {rows.length === 0 && <NoCases {...props} searching={searching} />}
      <div ref={box} className="min-h-0 flex-1 scroll-pt-[33px] overflow-y-auto overscroll-contain">
        <ul className="relative" style={{ height: virtual.getTotalSize() }}>
          {virtual.getVirtualItems().map((v) => {
            const row = rows[v.index]
            return (
              <li
                key={v.key}
                ref={virtual.measureElement}
                data-index={v.index}
                aria-setsize={rows.length}
                aria-posinset={v.index + 1}
                onFocus={() => setFocusKey(String(v.key))}
                onBlur={() => setFocusKey(null)}
                className={v.index === stuck ? 'sticky top-0 z-10' : 'absolute inset-x-0 top-0'}
                style={v.index === stuck ? undefined : { transform: `translateY(${v.start}px)` }}
              >
                {row.kind === 'folder' ? (
                  <button
                    type="button"
                    aria-expanded={row.open}
                    aria-label={`${row.name}: ${row.done} of ${row.total} cases done`}
                    onClick={() => toggle(row.id)}
                    className="flex h-[33px] w-full items-center gap-1.5 border-b border-line-soft bg-surface-soft pr-4 text-left text-[13px] font-semibold text-ink-soft outline-none hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset"
                    style={{ paddingLeft: 12 + indent(row.depth) }}
                  >
                    <ChevronRight className={cn('size-3.5 shrink-0 text-muted-foreground transition-transform motion-reduce:transition-none', row.open && 'rotate-90')} aria-hidden />
                    <FolderIcon className="size-3.5 shrink-0 text-muted-foreground" aria-hidden />
                    <span className="min-w-0 flex-1 truncate" title={row.name}>
                      {row.name}
                    </span>
                    <span className="shrink-0 text-xs font-normal text-muted-foreground tabular-nums" title={`${row.done} of ${row.total} cases done`}>
                      {row.done} of {row.total}
                    </span>
                  </button>
                ) : (
                  <CaseRow projectKey={props.projectKey} item={row.item} depth={row.depth} active={row.item.id === activeId} onPick={pick} />
                )}
              </li>
            )
          })}
        </ul>
      </div>
    </aside>
  )
}

function CaseRow({ projectKey, item: i, depth, active, onPick }: { projectKey: string; item: RunListItem; depth: number; active: boolean; onPick: (item: RunListItem, row: HTMLElement) => void }) {
  return (
    <button
      type="button"
      aria-current={active}
      onClick={(e) => onPick(i, e.currentTarget)}
      className={cn(
        'flex w-full items-start gap-2.5 border-b border-line-soft py-2.5 pr-4 text-left outline-none hover:bg-surface-soft focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset',
        active && 'bg-sidebar-accent hover:bg-sidebar-accent',
      )}
      style={{ paddingLeft: 16 + indent(depth) }}
    >
      <span className={cn('mt-1.5 size-2.5 shrink-0 rounded-sm', resultColor[i.status])} title={resultName[i.status]} />
      <span className="flex min-w-0 flex-col">
        <ClampedTitle text={i.title} className="text-sm font-medium" />
        <span className="truncate text-xs text-muted-foreground">
          <span className="font-mono">{caseId(projectKey, i.case_number)}</span>
          {i.results.length > 1 && ` · ${i.results.length} rows`}
          {i.results.some((r) => r.source === 'playwright') && ' · Playwright'}
          {i.results.some((r) => r.flaky) && ' · flaky'}
          {i.quarantined && ' · quarantined'}
          {i.assignee && ` · ${i.assignee.name}`}
        </span>
      </span>
    </button>
  )
}

/** Why the list is empty, with the one action that shows cases again. */
function NoCases(props: {
  scope: RunListItem[]
  tab: RunTab
  onTab: (tab: RunTab) => void
  onlyMine: boolean
  onOnlyMine: (on: boolean) => void
  search: string
  onSearch: (text: string) => void
  searching: boolean
}) {
  const { tab, onlyMine } = props
  let text: string
  let action: ReactNode = null
  if (onlyMine && props.scope.length === 0) {
    text = 'No case in this run is assigned to you.'
    action = <SmallButton onClick={() => props.onOnlyMine(false)}>Show the cases of all testers</SmallButton>
  } else if (props.searching) {
    text = `No case here matches “${props.search.trim()}”.`
    action = <SmallButton onClick={() => props.onSearch('')}>Clear the search</SmallButton>
  } else if (tab === 'todo') {
    text = onlyMine ? 'All your cases have a result.' : 'All cases have a result.'
    action = onlyMine ? <SmallButton onClick={() => props.onOnlyMine(false)}>Show the cases of all testers</SmallButton> : <SmallButton onClick={() => props.onTab('all')}>Show all cases</SmallButton>
  } else {
    text = tab === 'failed' ? 'No failed or blocked cases.' : 'No cases.'
  }
  return (
    <div className="flex shrink-0 flex-col items-start gap-2.5 p-4 text-[13px] text-muted-foreground">
      <p className="wrap-anywhere">{text}</p>
      {action}
    </div>
  )
}

function SmallButton(props: { onClick: () => void; children: ReactNode }) {
  return (
    <Button type="button" variant="outline" size="sm" onClick={props.onClick}>
      {props.children}
    </Button>
  )
}

/**
 * "3 of 12" and the buttons to the previous and the next case, at the right end of the row with the case ID (as in
 * the case editor). The case that opens has its own pager, so the button that the person used gets the focus there.
 */
export function RunPager(props: {
  projectKey: string
  position: string
  prev: RunListItem | undefined
  next: RunListItem | undefined
  onPick: (item: RunListItem) => void
  /** The button that opened this case. The new pager takes it and clears it. */
  usedRef: { current: 'prev' | 'next' | null }
  /** This pager goes away when the case is loaded: it leaves `usedRef` for the next one. */
  waiting?: boolean
}) {
  const nav = useRef<HTMLElement>(null)
  const { usedRef, waiting } = props
  useEffect(() => {
    if (!usedRef.current) return
    const buttons = [...(nav.current?.querySelectorAll('button') ?? [])]
    const wanted = usedRef.current === 'prev' ? buttons : buttons.reverse()
    if (!waiting) usedRef.current = null
    // At the end of the list the used button is off: the other one gets the focus.
    wanted.find((b) => !b.disabled)?.focus({ preventScroll: true })
  }, [usedRef, waiting])
  return (
    <nav ref={nav} aria-label="Cases of this run" className="ml-auto flex shrink-0 items-center gap-1 text-[13px] text-muted-foreground">
      <span className="mr-1 whitespace-nowrap tabular-nums">{props.position}</span>
      {(['prev', 'next'] as const).map((side) => {
        const item = props[side]
        const label = side === 'prev' ? 'Previous case' : 'Next case'
        return (
          <Button
            key={side}
            type="button"
            variant="outline"
            size="icon-sm"
            disabled={!item}
            aria-label={`${label}: ${item ? caseId(props.projectKey, item.case_number) : 'none'}`}
            title={item && `${label}: ${caseId(props.projectKey, item.case_number)} (${side === 'prev' ? 'K' : 'J'})`}
            onClick={() => {
              if (!item) return
              usedRef.current = side
              props.onPick(item)
            }}
          >
            {side === 'prev' ? <ChevronLeft aria-hidden /> : <ChevronRight aria-hidden />}
          </Button>
        )
      })}
    </nav>
  )
}
