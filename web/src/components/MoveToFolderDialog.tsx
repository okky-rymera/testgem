import { Folder as FolderIcon } from 'lucide-react'
import { useState } from 'react'

import { errorText } from '@/api/client'
import { useFolders } from '@/api/hooks'
import { FolderTree } from '@/components/FolderTree'
import { SkeletonList } from '@/components/Loading'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { folderAncestors } from '@/lib/helpers'
import { cn } from '@/lib/utils'

// "Move to folder…" of the case editor and of a folder of the case list (the "Move to" dialog of Google Drive and
// Notion): a filter, "No folder" (for a folder: "Top level") and the folder tree of the case list, all folders closed.
// A click selects the target, "Move here" (or a double click, or Enter on the selected row) moves the case or the
// folder. The current place is marked and cannot be the target. A folder that moves shows gray, with no folders
// inside it: it cannot go into itself or into a folder inside it.

/** The target: 'none' for no folder, else a folder ID. null while nothing is selected. */
type Target = number | 'none' | null

export function MoveToFolderDialog(props: {
  projectKey: string
  /** The line below the title, for example "Choose the folder for CHK-TC12." */
  description: string
  /** The folder that it is in now, or null. */
  currentId: number | null
  /** The name of the target with no folder. By default "No folder". */
  noneLabel?: string
  /** The folder that moves, when the dialog moves a folder. */
  moving?: number
  /** The editor has changes that are not saved. */
  unsaved?: boolean
  onMove: (id: number | null) => Promise<unknown>
  onClose: () => void
}) {
  const folders = useFolders(props.projectKey, 'case')
  const [text, setText] = useState('')
  const [target, setTarget] = useState<Target>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const filter = text.trim().toLowerCase()
  // A folder that moves cannot go into a folder inside it: they are not in the tree.
  const list = (folders.data ?? []).filter((f) => props.moving === undefined || !folderAncestors(folders.data ?? [], f.id).includes(props.moving))
  const matches = filter ? list.filter((f) => f.name.toLowerCase().includes(filter)) : list
  const isCurrent = (t: Target) => (t === 'none' ? props.currentId === null : t === props.currentId || t === props.moving)
  // A selection that the filter hides is cleared, so "Move here" never moves to a folder that is not on the screen.
  const visible = target === null || (target === 'none' ? !filter : !filter || shownByFilter(list, filter, target))
  const chosen = visible ? target : null
  const canMove = chosen !== null && !isCurrent(chosen) && !busy

  function move(t: Target = chosen) {
    if (t === null || isCurrent(t) || busy) return
    setBusy(true)
    setError('')
    props.onMove(t === 'none' ? null : t).then(props.onClose, (err) => {
      setError(errorText(err))
      setBusy(false)
    })
  }

  return (
    <Dialog open onOpenChange={(open) => !open && !busy && props.onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Move to folder</DialogTitle>
          <DialogDescription>{props.description}</DialogDescription>
        </DialogHeader>
        <Input
          aria-label="Filter folders"
          placeholder="Filter folders"
          value={text}
          disabled={!folders.data}
          onChange={(e) => setText(e.target.value)}
          autoFocus
        />
        <div className="-mx-1 max-h-[50vh] min-h-24 overflow-y-auto px-1">
          {folders.isPending ? (
            <SkeletonList label="Loading the folders" />
          ) : folders.isError ? (
            <p className="text-[13px] text-red">
              {errorText(folders.error)}{' '}
              <button type="button" className="underline" onClick={() => folders.refetch()}>
                Try again
              </button>
            </p>
          ) : (
            <>
              {!filter && (
                <button
                  type="button"
                  aria-pressed={chosen === 'none'}
                  disabled={busy || props.currentId === null}
                  onClick={() => setTarget('none')}
                  onDoubleClick={() => move('none')}
                  className={cn(
                    'mb-0.5 flex h-[30px] w-full items-center rounded-[7px] pr-1 pl-[25px] text-left outline-none focus-visible:ring-2 focus-visible:ring-ring',
                    chosen === 'none'
                      ? 'bg-sidebar-accent font-semibold text-foreground'
                      : props.currentId === null
                        ? 'text-muted-foreground'
                        : 'text-ink-soft hover:bg-accent/60',
                  )}
                >
                  <FolderIcon className="mr-[7px] ml-[3px] size-3.5 shrink-0 text-muted-foreground" aria-hidden />
                  <span className="flex-1">{props.noneLabel ?? 'No folder'}</span>
                  {props.currentId === null && <span className="text-xs font-normal text-muted-foreground">Current</span>}
                </button>
              )}
              {list.length === 0 ? (
                <p className="px-2 py-2 text-[13px] text-muted-foreground">This project has no folders yet. Make one in the test cases list.</p>
              ) : (
                <>
                  {matches.length === 0 && (
                    <p className="px-2 py-2 text-[13px] text-muted-foreground">
                      No folders match “{text.trim()}”.{' '}
                      <button type="button" className="text-primary underline-offset-2 hover:underline" onClick={() => setText('')}>
                        Clear filter
                      </button>
                    </p>
                  )}
                  {/* The tree stays mounted, so its open folders come back when the filter is cleared. It shows no row with no match. */}
                  <div className={cn(busy && 'pointer-events-none')}>
                    <FolderTree
                      projectKey={props.projectKey}
                      folders={list}
                      active={typeof chosen === 'number' ? String(chosen) : ''}
                      onPick={setTarget}
                      onConfirm={(id) => move(id)}
                      heading={false}
                      remember={false}
                      counts={false}
                      filter={filter}
                      currentId={props.currentId}
                      disabledId={props.moving}
                    />
                  </div>
                </>
              )}
            </>
          )}
        </div>
        {props.unsaved && <p className="text-[13px] text-muted-foreground">Your unsaved changes stay in the editor. The move does not save them.</p>}
        {error && (
          <p role="alert" className="text-[13px] text-red">
            {error}
          </p>
        )}
        <DialogFooter>
          <Button type="button" variant="outline" disabled={busy} onClick={props.onClose}>
            Cancel
          </Button>
          <Button type="button" loading={busy} disabled={!canMove} onClick={() => move()}>
            Move here
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

/** The folder shows with this filter: its name or the name of a folder inside it has the text. */
function shownByFilter(list: { id: number; name: string; parent_id: number | null }[], filter: string, id: number): boolean {
  const f = list.find((x) => x.id === id)
  if (!f) return false
  if (f.name.toLowerCase().includes(filter)) return true
  return list.some((x) => x.parent_id === id && shownByFilter(list, filter, x.id))
}
