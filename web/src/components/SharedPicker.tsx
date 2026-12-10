import { ArrowLeft, CircleAlert, ExternalLink, Image as ImageIcon, Loader2, Repeat2, Search } from 'lucide-react'
import { type KeyboardEvent, type ReactNode, useEffect, useId, useRef, useState } from 'react'

import { useFolders, useSharedSearch } from '@/api/hooks'
import type { SharedPick } from '@/api/types'
import { Bar, Reloading } from '@/components/Loading'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { folderPath, pickerFrame, searchPattern, useDebounced, useDelayed } from '@/lib/helpers'
import { cn } from '@/lib/utils'

// The picker "Insert shared steps": a search, a folder filter, the list of the
// shared steps (25 at a time) and the lines of the highlighted one. A click or
// an arrow key only highlights a shared step. Enter, a double click or "Insert
// shared step" inserts it. The focus stays in the search field, and the arrow
// keys move the highlight (the combobox pattern of WAI-ARIA, as the select
// panel of GitHub).

/** The words of the picker for another use: "Add a shared step as a precondition". */
type PickerWords = { title: string; description: string; button: string; verb: string }

/** The picker as its own dialog: the steps of the case editor, or a new precondition (words). */
export function SharedPickerDialog(props: { projectKey: string; words?: PickerWords; onInsert: (x: SharedPick) => void; onClose: () => void }) {
  return (
    <Dialog open onOpenChange={(open) => !open && props.onClose()}>
      <DialogContent className={pickerFrame}>
        <Picker
          projectKey={props.projectKey}
          description="The case keeps a link to the shared step. When the shared step changes, this case changes too."
          {...props.words}
          cancel="Cancel"
          onCancel={props.onClose}
          onInsert={props.onInsert}
        />
      </DialogContent>
    </Dialog>
  )
}

/**
 * The picker in the place of the content of a popup (the setup steps of a precondition, "Edit first"), because a
 * popup does not open a second popup. The popup takes the classes of pickerFrame while it shows, and Esc goes back.
 */
export function SharedPickerView(props: {
  projectKey: string
  description: string
  backLabel: string
  onBack: () => void
  onInsert: (x: SharedPick) => void
}) {
  return (
    <Picker
      projectKey={props.projectKey}
      description={props.description}
      back={{ label: props.backLabel, onClick: props.onBack }}
      cancel="Back"
      onCancel={props.onBack}
      onInsert={props.onInsert}
    />
  )
}

function Picker(props: {
  projectKey: string
  description: string
  /** The title, the button and the verb of "Enter to …". By default: "Insert shared steps", "Insert shared step", "insert". */
  title?: string
  button?: string
  verb?: string
  back?: { label: string; onClick: () => void }
  cancel: string
  onCancel: () => void
  onInsert: (x: SharedPick) => void
}) {
  const key = props.projectKey
  const [text, setText] = useState('')
  const [folder, setFolder] = useState('') // '' all folders, 'none', or a folder ID
  const q = useDebounced(text.trim(), 200)
  const search = useSharedSearch(key, q, folder)
  const folderList = useFolders(key, 'shared')
  const folders = folderList.data ?? []
  const items = search.data?.pages.flatMap((p) => p.shared) ?? []
  const total = search.data?.pages[0]?.total ?? 0
  const more = !!search.hasNextPage
  const marks = searchPattern(q)

  // The highlight goes to the first result of each new search.
  const [active, setActive] = useState(0)
  const [activeFor, setActiveFor] = useState(`${q}|${folder}`)
  if (!search.isPlaceholderData && activeFor !== `${q}|${folder}`) {
    setActiveFor(`${q}|${folder}`)
    setActive(0)
  }
  const options = items.length + (more ? 1 : 0)
  const shown: SharedPick | undefined = items[Math.min(active, items.length - 1)]
  // The list is old while the typed text is not searched yet: Enter must not insert a row of the old search.
  const stale = text.trim() !== q || search.isPlaceholderData
  const canInsert = !!shown && !stale && active < items.length

  const ids = useId()
  const optionId = (i: number) => `${ids}-${i}`
  // Only a move of the highlight scrolls the list: "Show 25 more" keeps the place.
  useEffect(() => {
    document.getElementById(`${ids}-${active}`)?.scrollIntoView({ block: 'nearest' })
  }, [ids, active])
  // The focus stays in the search field, so the arrow keys keep working after a click.
  const inputRef = useRef<HTMLInputElement>(null)
  const refocus = () => inputRef.current?.focus()
  // Esc in the search field clears the text first; the next Esc closes the picker (or goes back). The dialog
  // listens for Esc on the document before the field does (capture), so the field listens on the window.
  useEffect(() => {
    const onKey = (e: globalThis.KeyboardEvent) => {
      const input = inputRef.current
      if (e.key !== 'Escape' || e.isComposing || !input || e.target !== input || input.value === '') return
      e.stopPropagation()
      e.preventDefault()
      setText('')
    }
    window.addEventListener('keydown', onKey, true)
    return () => window.removeEventListener('keydown', onKey, true)
  }, [])

  // A skeleton only after LOAD_DELAY: a quick load shows no flash.
  const slow = useDelayed(search.data === undefined)

  const loadMore = () => {
    if (!search.isFetchingNextPage) void search.fetchNextPage()
  }
  const choose = (i: number) => {
    if (i < items.length) props.onInsert(items[i])
    else if (more) loadMore()
  }
  function onKeyDown(e: KeyboardEvent<HTMLInputElement>) {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      if (options > 0) setActive((a) => Math.max(0, Math.min(options - 1, a + (e.key === 'ArrowDown' ? 1 : -1))))
    } else if (e.key === 'Enter') {
      e.preventDefault()
      if (options > 0 && !stale) choose(Math.min(active, options - 1))
    }
  }

  const folderName = (id: number | null) => (id === null ? 'No folder' : folderPath(folders, id) || 'No folder')
  // The folder of a row: a gray bar until the folders came, never "No folder" for a shared step in a folder.
  const folderOf = (id: number | null): ReactNode =>
    id !== null && folderList.data === undefined ? <Bar className="inline-block h-2 w-16 align-middle" /> : folderName(id)
  // Only when nothing loaded: a failed reload in the background (the window gets the focus) keeps the list.
  const failed = search.isError && search.data === undefined
  const settled = search.data !== undefined && !search.isPlaceholderData
  const noShared = settled && total === 0 && q === '' && folder === ''
  const noMatch = settled && total === 0 && !noShared
  const where = folder === '' ? '' : folder === 'none' ? ' with no folder' : ` in ${folderName(Number(folder))}`

  let body: ReactNode
  if (failed) {
    body = (
      <Message>
        <span className="flex items-start gap-1.5 text-red">
          <CircleAlert className="mt-0.5 size-4 shrink-0" aria-hidden />
          The shared steps did not load. Check the connection and try again.
        </span>
        <SmallButton
          onClick={() => {
            void search.refetch()
            refocus()
          }}
        >
          Try again
        </SmallButton>
      </Message>
    )
  } else if (noShared) {
    body = (
      <Message>
        <span className="font-semibold text-foreground">This project has no shared steps yet.</span>
        <span>A shared step is a set of steps that many cases use. Make one on the Shared steps page.</span>
        <a
          href={`/p/${key}/shared`}
          target="_blank"
          rel="noreferrer"
          className="inline-flex h-7 items-center gap-1.5 rounded-md border bg-card px-2.5 text-[13px] whitespace-nowrap text-foreground hover:bg-accent"
        >
          Open Shared steps <ExternalLink className="size-3.5" aria-hidden />
        </a>
      </Message>
    )
  } else if (noMatch) {
    body = (
      <Message>
        <span className="font-semibold text-foreground">{q ? `No shared step${where} matches “${q}”.` : `No shared step${where}.`}</span>
        <span className="flex flex-wrap gap-2">
          {folder !== '' && (
            <SmallButton
              onClick={() => {
                setFolder('')
                refocus()
              }}
            >
              Look in all folders
            </SmallButton>
          )}
          {text !== '' && (
            <SmallButton
              onClick={() => {
                setText('')
                refocus()
              }}
            >
              Clear search
            </SmallButton>
          )}
        </span>
      </Message>
    )
  } else if (search.data === undefined) {
    body = slow ? <Skeleton /> : <div className="h-60 min-[900px]:h-[420px]" aria-busy="true" />
  } else {
    body = (
      <Reloading busy={search.isPlaceholderData}>
        <div className="grid grid-cols-1 grid-rows-[240px_auto] min-[900px]:h-[420px] min-[900px]:grid-cols-[340px_minmax(0,1fr)] min-[900px]:grid-rows-1">
          <ul
            id={`${ids}-list`}
            role="listbox"
            aria-label="Shared steps"
            onMouseDown={(e) => e.preventDefault()}
            className="flex flex-col gap-0.5 overflow-y-auto border-b p-1.5 min-[900px]:border-r min-[900px]:border-b-0"
          >
            {items.map((x, i) => {
              const line = x.match_step > 0 ? x.steps[x.match_step - 1] : undefined
              const lineText = line && (marks && new RegExp(marks.source, 'iu').test(line.action) ? line.action : line.expected || line.action)
              return (
                <li
                  key={x.number}
                  id={optionId(i)}
                  role="option"
                  aria-selected={i === active}
                  onClick={() => setActive(i)}
                  onDoubleClick={() => props.onInsert(x)}
                  className={cn(
                    'flex cursor-pointer flex-col gap-0.5 rounded-lg px-2.5 py-2',
                    i === active ? 'bg-blue-soft-hover shadow-[inset_0_0_0_1px_var(--color-blue)]' : 'hover:bg-accent',
                  )}
                >
                  <span className="flex items-baseline gap-2 text-sm leading-[1.35]">
                    <span className="shrink-0 font-mono text-xs whitespace-nowrap text-muted-foreground">
                      {key}-S{x.number}
                    </span>
                    <span className="min-w-0 font-medium wrap-anywhere">{marked(x.title, marks)}</span>
                  </span>
                  {line && (
                    <span className="text-xs leading-[1.45] text-ink-soft">
                      Step {x.match_step}: {marked(lineText ?? '', marks)}
                    </span>
                  )}
                  <span className="text-xs text-muted-foreground">
                    {x.steps.length} {x.steps.length === 1 ? 'step' : 'steps'} · {folderOf(x.folder_id)}
                  </span>
                </li>
              )
            })}
            {more && (
              <li
                id={optionId(items.length)}
                role="option"
                aria-selected={active === items.length}
                onClick={loadMore}
                className="flex cursor-pointer items-center justify-between gap-2 py-1 pr-1 pl-2.5 text-xs text-muted-foreground"
              >
                {search.isFetchNextPageError ? (
                  <span className="text-red">The next shared steps did not load.</span>
                ) : (
                  <span className="tabular-nums">
                    {items.length} of {total}
                  </span>
                )}
                <span
                  className={cn(
                    'inline-flex h-7 items-center gap-1.5 rounded-md border bg-card px-2.5 text-[13px] whitespace-nowrap text-foreground hover:bg-accent',
                    active === items.length && 'border-blue bg-blue-soft-hover hover:bg-blue-soft-hover',
                  )}
                >
                  {search.isFetchingNextPage && <Loader2 className="size-3.5 animate-spin motion-reduce:animate-none" aria-hidden />}
                  {search.isFetchNextPageError ? 'Try again' : 'Show 25 more'}
                </span>
              </li>
            )}
          </ul>
          {shown && <Preview projectKey={key} x={shown} marks={marks} />}
        </div>
      </Reloading>
    )
  }

  return (
    <div className="flex min-w-0 flex-col">
      <div className="flex items-start gap-2 pt-5 pr-12 pb-1 pl-6">
        {props.back && (
          <button
            type="button"
            aria-label={props.back.label}
            title={props.back.label}
            onClick={props.back.onClick}
            className="-ml-1.5 flex size-7 shrink-0 items-center justify-center rounded-md text-ink-soft hover:bg-accent hover:text-foreground"
          >
            <ArrowLeft className="size-4" aria-hidden />
          </button>
        )}
        <div className="flex min-w-0 flex-1 flex-col gap-1">
          <DialogTitle className="text-lg leading-[1.3]">{props.title ?? 'Insert shared steps'}</DialogTitle>
          <DialogDescription className="leading-normal">{props.description}</DialogDescription>
        </div>
      </div>
      {!noShared && (
        <div role="search" className="flex flex-wrap gap-2 px-6 pt-3 pb-4">
          <div className="relative min-w-[200px] flex-1">
            <Search className="pointer-events-none absolute top-2.5 left-2.5 size-4 text-muted-foreground" aria-hidden />
            <Input
              type="search"
              role="combobox"
              aria-label="Search shared steps"
              aria-expanded={items.length > 0}
              aria-controls={`${ids}-list`}
              aria-autocomplete="list"
              aria-activedescendant={options > 0 ? optionId(Math.min(active, options - 1)) : undefined}
              ref={inputRef}
              autoFocus
              placeholder="Search by title, ID or step text"
              value={text}
              onChange={(e) => setText(e.target.value)}
              onKeyDown={onKeyDown}
              className="bg-card pl-8"
            />
          </div>
          <Select value={folder || 'all'} onValueChange={(v) => setFolder(v === 'all' ? '' : v)}>
            <SelectTrigger aria-label="Folder" className="h-9 bg-card">
              <SelectValue />
            </SelectTrigger>
            <SelectContent
              onCloseAutoFocus={(e) => {
                e.preventDefault()
                refocus()
              }}
            >
              <SelectItem value="all">All folders</SelectItem>
              {folders
                .map((f) => ({ id: f.id, name: folderPath(folders, f.id) }))
                .sort((a, b) => a.name.localeCompare(b.name))
                .map((f) => (
                  <SelectItem key={f.id} value={String(f.id)}>
                    {f.name}
                  </SelectItem>
                ))}
              <SelectItem value="none">No folder</SelectItem>
            </SelectContent>
          </Select>
        </div>
      )}
      <div className={cn('border-b', noShared && 'border-t')}>{body}</div>
      <div className="flex items-center gap-2 px-6 py-3.5">
        {!noShared && (
          <span className="mr-auto text-xs text-muted-foreground [@media(hover:none)]:hidden">
            <Kbd>↑</Kbd> <Kbd>↓</Kbd> to move · <Kbd>Enter</Kbd> to {props.verb ?? 'insert'}
          </span>
        )}
        <Button type="button" variant="outline" className="ml-auto" onClick={props.onCancel}>
          {noShared && !props.back ? 'Close' : props.cancel}
        </Button>
        {!noShared && (
          <Button type="button" disabled={!canInsert || failed || noMatch} onClick={() => shown && props.onInsert(shown)}>
            {props.button ?? 'Insert shared step'}
          </Button>
        )}
      </div>
    </div>
  )
}

/** The lines of the highlighted shared step, with its parameters. */
function Preview(props: { projectKey: string; x: SharedPick; marks: RegExp | null }) {
  const { x, marks } = props
  const id = `${props.projectKey}-S${x.number}`
  return (
    <section aria-label={`Steps of ${id}`} className="flex min-w-0 flex-col gap-3.5 overflow-y-auto px-5 py-4">
      <div className="flex flex-col gap-1">
        <div className="flex items-center gap-2 text-base font-semibold">
          <Repeat2 className="size-4 shrink-0 text-blue-dark" aria-hidden />
          <span className="min-w-0 wrap-anywhere">{marked(x.title, marks)}</span>
        </div>
        <span className="text-xs text-muted-foreground">
          <span className="font-mono">{id}</span> · used in {x.used_in} {x.used_in === 1 ? 'case' : 'cases'}
        </span>
      </div>
      {x.params.length > 0 && (
        <div>
          <div className="mb-1.5 text-xs font-semibold text-muted-foreground">Parameters</div>
          <div className="flex flex-wrap gap-1.5">
            {x.params.map((p) => (
              <Chip key={p.key}>
                {'{'}
                {marked(p.key, marks)}
                {'}'}
              </Chip>
            ))}
          </div>
        </div>
      )}
      <div>
        <div className="mb-1.5 text-xs font-semibold text-muted-foreground">Steps</div>
        <ol className="overflow-hidden rounded-[10px] border">
          {x.steps.map((l, j) => (
            <li key={j} className="grid grid-cols-[32px_minmax(0,1fr)] border-b border-line-soft py-2.5 pr-3 text-sm leading-normal last:border-b-0">
              <span className="pr-2.5 text-right text-[13px] text-muted-foreground">{j + 1}</span>
              <span className="min-w-0 wrap-anywhere">
                {withParams(l.action, marks)}
                {l.image && (
                  <span role="img" aria-label="Has a screenshot" title="Has a screenshot" className="mx-1 inline-flex size-[22px] items-center justify-center align-middle text-green">
                    <ImageIcon className="size-3.5" aria-hidden />
                  </span>
                )}
                {l.expected && <span className="mt-0.5 block text-[13px] text-muted-foreground">{withParams(l.expected, marks)}</span>}
              </span>
            </li>
          ))}
        </ol>
      </div>
    </section>
  )
}

/** The text with an amber mark on each match of the search. */
function marked(text: string, marks: RegExp | null): ReactNode {
  if (!marks) return text
  const out: ReactNode[] = []
  let last = 0
  for (const m of text.matchAll(marks)) {
    if (m.index > last) out.push(text.slice(last, m.index))
    out.push(
      <mark key={m.index} className="rounded-[3px] bg-amber-soft px-px text-inherit">
        {m[0]}
      </mark>,
    )
    last = m.index + m[0].length
  }
  if (out.length === 0) return text
  out.push(text.slice(last))
  return out
}

/** The text with each {name} as a small code chip, and the marks of the search. */
function withParams(text: string, marks: RegExp | null): ReactNode[] {
  return text.split(/(\{[a-z][a-z0-9_]*\})/g).map((part, i) =>
    /^\{[a-z][a-z0-9_]*\}$/.test(part) ? <Chip key={i}>{marked(part, marks)}</Chip> : <span key={i}>{marked(part, marks)}</span>,
  )
}

function Chip(props: { children: ReactNode }) {
  return <span className="rounded-[5px] bg-green-soft px-1.5 py-px font-mono text-xs whitespace-nowrap text-green">{props.children}</span>
}

function Kbd(props: { children: ReactNode }) {
  return <kbd className="rounded border border-b-2 bg-surface-soft px-1 font-sans text-[11px] text-ink-soft">{props.children}</kbd>
}

function SmallButton(props: { onClick: () => void; children: ReactNode }) {
  return (
    <button
      type="button"
      onClick={props.onClick}
      className="inline-flex h-7 items-center gap-1.5 rounded-md border bg-card px-2.5 text-[13px] whitespace-nowrap text-foreground hover:bg-accent"
    >
      {props.children}
    </button>
  )
}

/** A body that keeps the height of the list. */
function Message(props: { children: ReactNode }) {
  return <div className="flex h-60 max-w-[560px] flex-col items-start gap-2.5 px-6 py-7 text-sm leading-normal text-ink-soft min-[900px]:h-[420px]">{props.children}</div>
}

function Skeleton() {
  const bar = 'block rounded-[5px] bg-accent'
  return (
    <div aria-busy="true" aria-label="Loading shared steps" className="grid grid-cols-1 min-[900px]:h-[420px] min-[900px]:grid-cols-[340px_minmax(0,1fr)]">
      <div className="flex flex-col gap-0.5 border-b p-1.5 min-[900px]:border-r min-[900px]:border-b-0">
        {[70, 55, 80, 60].map((w, i) => (
          <div key={i} className="flex flex-col gap-2 p-2.5">
            <span className={cn(bar, 'h-2.5')} style={{ width: `${w}%` }} />
            <span className={cn(bar, 'h-2')} style={{ width: `${w / 2}%` }} />
          </div>
        ))}
      </div>
      <div className="hidden flex-col gap-3 px-5 py-4 min-[900px]:flex">
        <span className={cn(bar, 'h-3.5 w-1/2')} />
        <span className={cn(bar, 'h-2 w-[30%]')} />
        <span className={cn(bar, 'h-10 w-[90%] rounded-lg')} />
        <span className={cn(bar, 'h-10 w-[90%] rounded-lg')} />
      </div>
    </div>
  )
}
