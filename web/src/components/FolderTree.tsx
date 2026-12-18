import { ChevronRight, ChevronsDownUp, ChevronsUpDown, Folder as FolderIcon } from 'lucide-react'
import { type ReactNode, useEffect, useMemo, useRef, useState } from 'react'

import type { Folder } from '@/api/types'
import { cn } from '@/lib/utils'
import { folderAncestors, folderTotals, matchParts } from '@/lib/helpers'

/**
 * The folder tree of a side list (W3C tree pattern, GitHub Primer TreeView). Each folder has a folder icon; a
 * folder with folders inside has an arrow before it, the others an empty space, so the names line up. The arrow
 * only opens or closes; the rest of the row selects the folder. The count is all cases of the folder, with the
 * folders inside. The open folders are kept for each project in this browser, and the folders above the selected
 * one always open.
 *
 * Keys: Up and Down move, Right opens or goes to the first folder inside, Left closes or goes to the folder above,
 * Enter or Space selects, Home and End go to the first and the last row, a letter goes to the next folder that
 * starts with it. Tab goes from the row to its "…" menu.
 *
 * In a popup ("Move to folder…"): no heading, no counts, nothing kept in the browser (all folders start closed), a
 * filter that shows the folders with the text and the folders above them (open), and the current folder marked
 * "Current", which cannot be selected. The folders above the current one start open, so it shows. When a folder
 * moves, it shows gray and cannot be selected either, and the folders above it start open.
 */
export function FolderTree(props: {
  projectKey: string
  folders: Folder[]
  /** The ID of the selected folder, as text; '' or 'none' when no folder of the tree is selected. */
  active: string
  onPick: (id: number) => void
  /** The "…" menu of a folder. tabIndex is 0 for the row that has the focus, -1 for the others. */
  menu?: (f: Folder, tabIndex: number) => ReactNode
  /** More buttons of the heading, after "Collapse all" (for example "New folder"). */
  actions?: ReactNode
  /** The heading "FOLDERS" with "Expand all". By default true. */
  heading?: boolean
  /** Keep the open folders in this browser. By default true; false starts with all folders closed, except the ones above currentId. */
  remember?: boolean
  /** The case count of each folder. By default true. */
  counts?: boolean
  /** Show only the folders whose name has this text (any letter case), and the folders above them, open. */
  filter?: string
  /** A folder that cannot be selected, marked "Current" (the folder of the case to move). */
  currentId?: number | null
  /** The folder that moves ("Move to folder…" of a folder): gray, and it cannot be selected. */
  disabledId?: number | null
  /** A folder whose folders above open each time it gets a new place (a folder that moved), so that it shows. */
  reveal?: number | null
  /** A double click on a row, or Enter on the selected row. */
  onConfirm?: (id: number) => void
}) {
  const { folders, active } = props
  const remember = props.remember ?? true
  const storage = `testgem:open-folders:${props.projectKey}`
  // With nothing kept, only the folders above the folder that moves (or the current one) start open, so it shows.
  const startId = props.disabledId ?? props.currentId
  const start = () => (remember ? readOpen(storage) : new Set(startId ? folderAncestors(folders, startId) : []))
  const off = (id: number) => id === props.currentId || id === props.disabledId
  const [open, setOpen] = useState<Set<number>>(start)
  const [focusId, setFocusId] = useState<number | null>(null)
  const rowRefs = useRef(new Map<number, HTMLDivElement>())
  const typed = useRef({ text: '', at: 0 })

  // Another project has its own open folders.
  const [shownFor, setShownFor] = useState(storage)
  if (shownFor !== storage) {
    setShownFor(storage)
    setOpen(start())
  }

  // A filter shows the folders with the text and the folders above them, open. Its own open folders start again
  // with each new text, and the open folders of the tree come back when the filter is cleared.
  const filter = (props.filter ?? '').trim().toLowerCase()
  const shown = useMemo(() => {
    if (!filter) return null
    const out = new Set<number>()
    for (const f of folders) if (f.name.toLowerCase().includes(filter)) for (const id of [f.id, ...folderAncestors(folders, f.id)]) out.add(id)
    return out
  }, [folders, filter])
  const [filterOpen, setFilterOpen] = useState<Set<number>>(new Set())
  const [openFor, setOpenFor] = useState('')
  if (!shown && openFor) setOpenFor('')
  if (shown && openFor !== filter) {
    setOpenFor(filter)
    setFilterOpen(new Set(folders.filter((f) => f.parent_id !== null && shown.has(f.id)).map((f) => f.parent_id as number)))
  }
  const openNow = shown ? filterOpen : open

  // A selected folder opens the folders above it (a link to a folder, a search result), one time for each selection.
  const activeId = Number(active)
  const [openedFor, setOpenedFor] = useState('')
  if (folders.length > 0 && active && active !== 'none' && openedFor !== `${storage}:${active}`) {
    setOpenedFor(`${storage}:${active}`)
    const above = folderAncestors(folders, activeId)
    if (above.some((id) => !open.has(id))) setOpen(new Set([...open, ...above]))
  }
  // The folder to reveal opens the folders above it each time it gets a new place (a move), not at each selection:
  // a folder that the person closes after the move stays closed.
  const revealAbove = props.reveal ? folderAncestors(folders, props.reveal) : []
  const revealKey = props.reveal ? `${storage}:${props.reveal}<${revealAbove.join(',')}` : ''
  const [revealedFor, setRevealedFor] = useState('')
  if (folders.length > 0 && revealKey && revealedFor !== revealKey) {
    setRevealedFor(revealKey)
    if (revealAbove.some((id) => !open.has(id))) setOpen(new Set([...open, ...revealAbove]))
  }

  useEffect(() => {
    if (!remember) return
    try {
      localStorage.setItem(storage, JSON.stringify([...open]))
    } catch {
      // A browser that keeps no data still shows the tree; it forgets the open folders.
    }
  }, [open, storage, remember])

  const totals = useMemo(() => folderTotals(folders), [folders])
  const hasChildren = (id: number) => folders.some((f) => f.parent_id === id)
  // The rows on the screen, in order: a closed folder hides the folders inside it.
  const rows = useMemo(() => {
    const out: { f: Folder; depth: number }[] = []
    const walk = (parent: number | null, depth: number) => {
      for (const f of folders.filter((x) => x.parent_id === parent && (!shown || shown.has(x.id)))) {
        out.push({ f, depth })
        if (openNow.has(f.id)) walk(f.id, depth + 1)
      }
    }
    walk(null, 0)
    return out
  }, [folders, openNow, shown])

  // The row that Tab reaches: the focused one, else the selected one, else the first.
  const tabId = rows.some((r) => r.f.id === focusId)
    ? focusId
    : rows.some((r) => r.f.id === activeId)
      ? activeId
      : (rows[0]?.f.id ?? null)

  const toggle = (id: number, to?: boolean) =>
    (shown ? setFilterOpen : setOpen)((prev) => {
      const next = new Set(prev)
      if (to ?? !next.has(id)) next.add(id)
      else next.delete(id)
      return next
    })
  const focus = (id: number) => {
    setFocusId(id)
    rowRefs.current.get(id)?.focus()
  }
  const parents = folders.filter((f) => hasChildren(f.id))
  // The folders above the selected one stay open after "Collapse all", so the selected one stays in view.
  const kept = active && active !== 'none' ? folderAncestors(folders, activeId) : []
  const anyOpen = parents.some((f) => open.has(f.id) && !kept.includes(f.id))
  const toggleAll = () => {
    if (anyOpen) {
      setOpen(new Set(kept))
    } else {
      setOpen(new Set(parents.map((f) => f.id)))
    }
  }

  function onKey(e: React.KeyboardEvent, f: Folder, index: number) {
    if (e.target !== e.currentTarget) return // a key in the "…" menu
    const id = f.id
    const parent = hasChildren(id)
    switch (e.key) {
      case 'ArrowDown':
        if (rows[index + 1]) focus(rows[index + 1].f.id)
        break
      case 'ArrowUp':
        if (rows[index - 1]) focus(rows[index - 1].f.id)
        break
      case 'Home':
        if (rows[0]) focus(rows[0].f.id)
        break
      case 'End':
        if (rows.length) focus(rows[rows.length - 1].f.id)
        break
      case 'ArrowRight':
        if (parent && !openNow.has(id)) toggle(id, true)
        else if (parent && rows[index + 1]) focus(rows[index + 1].f.id)
        break
      case 'ArrowLeft':
        if (parent && openNow.has(id)) toggle(id, false)
        else if (f.parent_id !== null) focus(f.parent_id)
        break
      case 'Enter':
      case ' ':
        if (off(id)) break
        if (e.key === 'Enter' && props.onConfirm && String(id) === active) props.onConfirm(id)
        else props.onPick(id)
        break
      default: {
        if (e.key.length !== 1 || e.ctrlKey || e.metaKey || e.altKey) return
        const now = e.timeStamp
        typed.current = { text: (now - typed.current.at < 700 ? typed.current.text : '') + e.key.toLowerCase(), at: now }
        const text = typed.current.text
        const order = [...rows.slice(index + (text.length === 1 ? 1 : 0)), ...rows.slice(0, index + 1)]
        const hit = order.find((r) => r.f.name.toLowerCase().startsWith(text))
        if (hit) focus(hit.f.id)
        else return
      }
    }
    e.preventDefault()
  }

  return (
    <>
      {(props.heading ?? true) && (
        <div className="mt-4 flex items-center justify-between pr-1 pb-2 pl-2 text-[11px] font-semibold tracking-wider text-muted-foreground">
          FOLDERS
          <span className="flex gap-0.5">
            {parents.length > 0 && (
              <button
                type="button"
                aria-label={anyOpen ? 'Collapse all folders' : 'Expand all folders'}
                title={anyOpen ? 'Collapse all folders' : 'Expand all folders'}
                className="flex size-6 items-center justify-center rounded hover:bg-accent hover:text-foreground"
                onClick={toggleAll}
              >
                {anyOpen ? <ChevronsDownUp className="size-3.5" aria-hidden /> : <ChevronsUpDown className="size-3.5" aria-hidden />}
              </button>
            )}
            {props.actions}
          </span>
        </div>
      )}
      {rows.length > 0 && (
        <div role="tree" aria-label="Folders" className="flex flex-col gap-0.5">
          {rows.map(({ f, depth }, index) => {
            const parent = hasChildren(f.id)
            const isOpen = openNow.has(f.id)
            const selected = String(f.id) === active
            const current = f.id === props.currentId
            const disabled = off(f.id)
            const tab = f.id === tabId ? 0 : -1
            return (
              <div
                key={f.id}
                ref={(el) => {
                  if (el) rowRefs.current.set(f.id, el)
                  else rowRefs.current.delete(f.id)
                }}
                role="treeitem"
                aria-level={depth + 1}
                aria-expanded={parent ? isOpen : undefined}
                aria-selected={selected}
                aria-disabled={disabled || undefined}
                aria-label={f.name}
                tabIndex={tab}
                onFocus={(e) => {
                  if (e.target === e.currentTarget) setFocusId(f.id)
                }}
                onKeyDown={(e) => onKey(e, f, index)}
                onClick={() => !disabled && props.onPick(f.id)}
                onDoubleClick={() => !disabled && props.onConfirm?.(f.id)}
                className={cn(
                  'group flex h-[30px] items-center rounded-[7px] pr-1 outline-none focus-visible:ring-2 focus-visible:ring-ring',
                  disabled ? 'cursor-default text-muted-foreground' : 'cursor-pointer',
                  selected ? 'bg-sidebar-accent font-semibold text-foreground' : !disabled && 'text-ink-soft hover:bg-accent/60',
                )}
                style={{ paddingLeft: 4 + depth * 18 }}
              >
                {parent ? (
                  // The arrow is for the mouse; the keys Right and Left do the same on the row.
                  <span
                    aria-hidden
                    onClick={(e) => {
                      e.stopPropagation()
                      toggle(f.id)
                    }}
                    className="flex size-[18px] shrink-0 items-center justify-center rounded-[5px] text-muted-foreground hover:bg-line-strong/60 hover:text-foreground"
                  >
                    <ChevronRight className={cn('size-3.5 transition-transform motion-reduce:transition-none', isOpen && 'rotate-90')} />
                  </span>
                ) : (
                  <span className="size-[18px] shrink-0" />
                )}
                <FolderIcon className="mr-[7px] ml-[3px] size-3.5 shrink-0 text-muted-foreground" aria-hidden />
                <span className="flex-1 truncate" title={f.name}>
                  {shown
                    ? matchParts(f.name, filter).map((p, i) =>
                        p.hit ? (
                          <strong key={i} className="font-semibold text-foreground">
                            {p.text}
                          </strong>
                        ) : (
                          p.text
                        ),
                      )
                    : f.name}
                </span>
                {props.menu && (
                  // A click or a key in the menu is not a click on the row (React passes events of a menu up the tree).
                  <span className="contents" onClick={(e) => e.stopPropagation()}>
                    {props.menu(f, tab)}
                  </span>
                )}
                {current ? (
                  <span className="text-xs font-normal text-muted-foreground">Current</span>
                ) : (
                  (props.counts ?? true) && (
                    <span className="min-w-6 text-right text-xs font-normal text-muted-foreground tabular-nums">{totals.get(f.id)}</span>
                  )
                )}
              </div>
            )
          })}
        </div>
      )}
    </>
  )
}

function readOpen(storage: string): Set<number> {
  try {
    const v = JSON.parse(localStorage.getItem(storage) ?? '[]')
    return new Set(Array.isArray(v) ? v.filter((x) => typeof x === 'number') : [])
  } catch {
    return new Set()
  }
}
