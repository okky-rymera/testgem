import { Folder as FolderIcon, Loader2, Search } from 'lucide-react'
import { useId, useState } from 'react'
import { useNavigate } from 'react-router'

import { errorText } from '@/api/client'
import { useFolders, useSearch } from '@/api/hooks'
import { Dialog, DialogContent, DialogTitle } from '@/components/ui/dialog'
import { cn } from '@/lib/utils'
import { caseId, idTextWidth, modKey, useDebounced } from '@/lib/helpers'

import { Highlight } from './Highlight'

/**
 * "Search or jump to…": a dialog over the page that finds folders and cases of the project as you type (GitHub,
 * Linear). Up to 3 folders and 5 cases, best match first. Up and Down move, Enter opens the highlighted result,
 * ⌘Enter (Ctrl+Enter) opens the search page with the words, Esc closes. The old results stay while new ones load.
 */
export function QuickSearch(props: { projectKey: string; projectName: string; open: boolean; onOpenChange: (open: boolean) => void }) {
  return (
    <Dialog open={props.open} onOpenChange={props.onOpenChange}>
      <DialogContent
        showCloseButton={false}
        aria-describedby={undefined}
        className="top-14 translate-y-0 gap-0 overflow-hidden p-0 data-[state=closed]:zoom-out-100 data-[state=open]:zoom-in-100 sm:max-w-[640px] md:left-[calc(50%+120px)]"
      >
        <DialogTitle className="sr-only">Search or jump to</DialogTitle>
        {/* A new dialog starts with no words. */}
        {props.open && <Body {...props} />}
      </DialogContent>
    </Dialog>
  )
}

function Body(props: { projectKey: string; projectName: string; onOpenChange: (open: boolean) => void }) {
  const key = props.projectKey
  const navigate = useNavigate()
  const [text, setText] = useState('')
  const [active, setActive] = useState(0)
  const words = useDebounced(text.trim(), 150)
  const folders = useFolders(key, 'case')
  // One request: at most 3 folders, and the cases fill the rest (5 show).
  const found = useSearch(key, { q: words, kind: 'all', limit: '8', folder_limit: '3' }, words !== '')
  const list = folders.data ?? []
  const listId = useId()

  type Option = { id: string; to: string; kind: 'folder' | 'case'; name: string; where: string; number?: number }
  const options: Option[] = []
  if (words) {
    for (const it of found.data?.items ?? [])
      if (it.folder) {
        const parent = list.find((f) => f.id === it.folder!.parent_id)
        options.push({ id: `f${it.folder.id}`, to: `/p/${key}/cases?folder=${it.folder.id}`, kind: 'folder', name: it.folder.name, where: parent?.name ?? '' })
      }
    for (const it of (found.data?.items ?? []).filter((x) => x.case).slice(0, 5))
      if (it.case) {
        const f = list.find((x) => x.id === it.case!.folder_id)
        options.push({ id: `c${it.case.number}`, to: `/p/${key}/cases/${it.case.number}`, kind: 'case', name: it.case.title, where: f?.name ?? '', number: it.case.number })
      }
  }
  const current = Math.min(active, Math.max(options.length - 1, 0))
  const waiting = text.trim() !== words || found.isFetching
  const failed = found.error
  const answered = words !== '' && found.isSuccess && !found.isPlaceholderData

  const go = (to: string) => {
    props.onOpenChange(false)
    navigate(to)
  }
  const all = () => go(`/p/${key}/search${text.trim() ? `?q=${encodeURIComponent(text.trim())}` : ''}`)

  function onKey(e: React.KeyboardEvent) {
    if (e.key === 'ArrowDown' && options.length) setActive((current + 1) % options.length)
    else if (e.key === 'ArrowUp' && options.length) setActive((current - 1 + options.length) % options.length)
    else if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) all()
    // The list on the screen can be for older words: then Enter shows all results of the typed words.
    else if (e.key === 'Enter' && text.trim() && (waiting || !answered)) all()
    else if (e.key === 'Enter' && options[current]) go(options[current].to)
    else return
    e.preventDefault()
  }

  const group = (kind: 'folder' | 'case', title: string) => {
    const items = options.map((o, i) => ({ o, i })).filter((x) => x.o.kind === kind)
    if (items.length === 0) return null
    return (
      <div role="group" aria-label={title}>
        <div className="px-2 pt-2.5 pb-1 text-xs font-semibold text-ink-soft">{title}</div>
        {items.map(({ o, i }) => (
          <div
            key={o.id}
            id={`${listId}-${o.id}`}
            role="option"
            aria-selected={i === current}
            onMouseMove={() => setActive(i)}
            onClick={() => go(o.to)}
            className={cn('flex min-h-9 items-center gap-2.5 rounded-[7px] px-2', i === current && 'bg-accent')}
          >
            {o.kind === 'folder' ? (
              <FolderIcon className="size-4 shrink-0 text-muted-foreground" aria-hidden />
            ) : (
              <span className="shrink-0 font-mono text-xs whitespace-nowrap text-muted-foreground" style={{ width: Math.max(82, idTextWidth(key.length + 8)) }}>
                {caseId(key, o.number!)}
              </span>
            )}
            <span className="min-w-0 flex-1 truncate text-sm">
              <Highlight text={o.name} words={words} />
            </span>
            {o.where && (
              <span className="max-w-[40%] shrink-0 truncate text-xs text-muted-foreground">
                {o.kind === 'case' ? <Highlight text={o.where} words={words} /> : o.where}
              </span>
            )}
          </div>
        ))}
      </div>
    )
  }

  return (
    <>
      <div className="flex h-[52px] items-center gap-2.5 border-b px-4">
        {waiting && words ? (
          <Loader2 className="size-[18px] shrink-0 animate-spin text-muted-foreground motion-reduce:animate-none" aria-label="Searching" />
        ) : (
          <Search className="size-[18px] shrink-0 text-muted-foreground" aria-hidden />
        )}
        <input
          autoFocus
          role="combobox"
          aria-label="Search or jump to"
          aria-expanded={options.length > 0}
          aria-controls={listId}
          aria-autocomplete="list"
          aria-activedescendant={options[current] ? `${listId}-${options[current].id}` : undefined}
          value={text}
          onChange={(e) => {
            setText(e.target.value)
            setActive(0)
          }}
          onKeyDown={onKey}
          placeholder="Search folders and cases"
          className="min-w-0 flex-1 bg-transparent text-base outline-none placeholder:text-muted-foreground"
        />
        <kbd className="rounded border bg-surface-soft px-1.5 py-px font-mono text-[11px] text-ink-soft">Esc</kbd>
      </div>
      <div className="px-4 pt-2 pb-0.5 text-xs text-muted-foreground">In {props.projectName}</div>
      <div id={listId} role="listbox" aria-label="Results" className="flex max-h-[60vh] flex-col overflow-y-auto px-2 pb-2 text-[13px]">
        {group('folder', 'Folders')}
        {group('case', 'Cases')}
      </div>
      {failed ? (
        <p role="alert" className="px-4 pb-4 text-sm text-red">
          {errorText(failed)}
        </p>
      ) : answered && options.length === 0 ? (
        <div role="status" className="flex flex-col items-center gap-1 px-6 pt-4 pb-7 text-center text-[13px] text-muted-foreground">
          <span className="text-sm font-semibold text-foreground">No folders or cases match “{words}”</span>
          Check the words. The search does not look in the steps of a case.
        </div>
      ) : (
        !words && <p className="px-4 pt-1 pb-4 text-[13px] text-muted-foreground">Type a case ID, words of a title, or a folder name.</p>
      )}
      <div className="flex items-center justify-end gap-1.5 border-t bg-surface-soft px-4 py-2.5 text-xs text-muted-foreground">
        <kbd className="rounded border bg-card px-1.5 py-px font-mono text-[11px] text-ink-soft">↑↓</kbd>move
        <kbd className="ml-1 rounded border bg-card px-1.5 py-px font-mono text-[11px] text-ink-soft">Enter</kbd>open
        <kbd className="ml-1 rounded border bg-card px-1.5 py-px font-mono text-[11px] text-ink-soft">{modKey === '⌘' ? '⌘Enter' : 'Ctrl Enter'}</kbd>all results
      </div>
    </>
  )
}
