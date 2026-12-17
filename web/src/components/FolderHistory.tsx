import { CircleAlert } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'

import { errorText } from '@/api/client'
import { useFolderChange, useFolderHistory, useRestoreFolderText } from '@/api/hooks'
import type { Folder, FolderHistoryItem, TextLine } from '@/api/types'
import { Avatar } from '@/components/case-bits'
import { Changes } from '@/components/Changes'
import { SkeletonLines, SkeletonList } from '@/components/Loading'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { ago, formatDateTime } from '@/lib/helpers'
import { cn } from '@/lib/utils'

/** The server gives the newest 200 changes. */
const MOST = 200

/**
 * The history of a folder: each change of its name, its description and its preconditions, the newest first.
 * A click on a change opens what it removed and added. An old name or description can come back; the
 * restore is a new change, so it needs no confirmation.
 */
export function FolderHistoryDialog(props: { projectKey: string; folder: Folder; onClose: () => void }) {
  const history = useFolderHistory(props.projectKey, props.folder.id)
  const [open, setOpen] = useState<string | null>(null)
  return (
    <Dialog open onOpenChange={(o) => !o && props.onClose()}>
      <DialogContent className="max-h-[85vh] grid-cols-[minmax(0,1fr)] grid-rows-[auto_minmax(0,1fr)] sm:max-w-3xl">
        <DialogHeader className="pr-6">
          <DialogTitle className="leading-tight wrap-anywhere">History of {props.folder.name}</DialogTitle>
          <DialogDescription>Open a change to see it, and to put back the old name or description.</DialogDescription>
        </DialogHeader>
        <div className="-mx-2 overflow-y-auto px-2">
          {history.isPending && <SkeletonList rows={4} row="py-4" label="Loading the history" />}
          {history.isError && (
            <div role="alert" className="flex flex-wrap items-center gap-2 text-[13px]">
              <CircleAlert className="size-4 shrink-0 text-red" aria-hidden />
              <span className="text-red">{errorText(history.error)}</span>
              <Button type="button" variant="outline" size="sm" loading={history.isFetching} onClick={() => void history.refetch()}>
                Try again
              </Button>
            </div>
          )}
          {history.data?.length === 0 && (
            <p className="py-8 text-center text-sm text-muted-foreground">No changes yet. The next change of the name or the description shows here.</p>
          )}
          <ol className="flex flex-col">
            {history.data?.map((c) => {
              const id = `${c.kind}-${c.id}-${c.created_at}`
              const expanded = open === id
              return (
                <li key={id} className="border-b border-line-soft last:border-b-0">
                  <button
                    type="button"
                    aria-expanded={expanded}
                    onClick={() => setOpen(expanded ? null : id)}
                    className="flex w-full items-start gap-3 rounded-md px-1 py-3 text-left hover:bg-surface-soft focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none focus-visible:ring-inset"
                  >
                    <Avatar name={c.author?.name ?? '?'} id={c.author?.id} />
                    <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                      <span className="text-sm font-medium">{c.summary}</span>
                      <span className="text-[13px] text-muted-foreground">
                        {c.author?.name ?? 'A removed member'} ·{' '}
                        <time dateTime={c.created_at} title={formatDateTime(c.created_at)}>
                          {ago(c.created_at)}
                        </time>
                      </span>
                    </span>
                  </button>
                  {expanded && (
                    <div className="mb-4 flex flex-col gap-3 pl-1 sm:pl-10">
                      {c.kind === 'description' ? (
                        <DescriptionChange projectKey={props.projectKey} folderId={props.folder.id} change={c} />
                      ) : (
                        <>
                          <Changes projectKey={props.projectKey} changes={c.changes} />
                          {c.kind === 'name' && <Restore projectKey={props.projectKey} folderId={props.folder.id} change={c} what="name" />}
                        </>
                      )}
                    </div>
                  )}
                </li>
              )
            })}
          </ol>
          {history.data?.length === MOST && <p className="py-3 text-[13px] text-muted-foreground">These are the newest {MOST} changes.</p>}
        </div>
      </DialogContent>
    </Dialog>
  )
}

function DescriptionChange(props: { projectKey: string; folderId: number; change: FolderHistoryItem }) {
  const change = useFolderChange(props.projectKey, props.folderId, props.change.id)
  if (change.isPending) return <SkeletonLines lines={4} label="Loading the change" />
  if (change.isError) {
    return (
      <div role="alert" className="flex flex-wrap items-center gap-2 text-[13px]">
        <span className="text-red">{errorText(change.error)}</span>
        <Button type="button" variant="outline" size="sm" loading={change.isFetching} onClick={() => void change.refetch()}>
          Try again
        </Button>
      </div>
    )
  }
  return (
    <>
      <DiffLines lines={change.data.lines} />
      <Restore {...props} what={change.data.lines.every((l) => l.op === 'added') ? 'empty description' : 'description'} />
    </>
  )
}

/** Puts back the text from before the change. With nothing to restore, it says why. */
function Restore(props: { projectKey: string; folderId: number; change: FolderHistoryItem; what: 'name' | 'description' | 'empty description' }) {
  const restore = useRestoreFolderText(props.projectKey, props.folderId)
  const field = props.change.kind === 'name' ? 'name' : 'description'
  if (!props.change.can_restore) return <p className="text-[13px] text-muted-foreground">The old {field} is the current one.</p>
  return (
    <div className="flex flex-wrap items-center gap-3">
      <Button
        type="button"
        variant="outline"
        size="sm"
        loading={restore.isPending}
        onClick={() =>
          restore.mutateAsync(props.change.id).then(
            () => toast.success(field === 'name' ? 'Name restored' : 'Description restored'),
            () => undefined, // the error shows next to the button
          )
        }
      >
        Restore the {props.what === 'empty description' ? props.what : `old ${props.what}`}
      </Button>
      {restore.isError && (
        <p role="alert" className="text-[13px] text-red">
          {errorText(restore.error)}
        </p>
      )}
    </div>
  )
}

/** How many lines with no change show before and after a change. */
const AROUND = 2

/** The lines of a change. Long parts with no change are one line with their count. */
function DiffLines({ lines }: { lines: TextLine[] }) {
  const near = (i: number) => lines.slice(Math.max(0, i - AROUND), i + AROUND + 1).some((l) => l.op !== 'same')
  const rows: ({ kind: 'line'; line: TextLine } | { kind: 'gap'; count: number })[] = []
  lines.forEach((line, i) => {
    const last = rows.at(-1)
    if (near(i)) rows.push({ kind: 'line', line })
    else if (last?.kind === 'gap') last.count++
    else rows.push({ kind: 'gap', count: 1 })
  })
  return (
    <ul aria-label="Changed lines" className="flex flex-col overflow-hidden rounded-lg border bg-surface-soft py-1.5 text-[13px] leading-normal">
      {rows.map((r, i) =>
        r.kind === 'gap' ? (
          <li key={i} className="px-3 py-1 text-xs text-muted-foreground">
            {r.count === 1 ? '1 line with no change' : `${r.count} lines with no change`}
          </li>
        ) : (
          <li
            key={i}
            className={cn(
              'flex gap-2 px-3 py-px',
              r.line.op === 'added' && 'bg-green-soft text-green',
              r.line.op === 'removed' && 'bg-red-soft text-red',
              r.line.op === 'same' && 'text-ink-soft',
            )}
          >
            <span aria-hidden className="w-2.5 shrink-0 text-center font-mono select-none">
              {r.line.op === 'added' ? '+' : r.line.op === 'removed' ? '−' : ''}
            </span>
            {r.line.op !== 'same' && <span className="sr-only">{r.line.op === 'added' ? 'Added:' : 'Removed:'}</span>}
            <span className="min-h-[1lh] min-w-0 wrap-anywhere whitespace-pre-wrap">{r.line.text}</span>
          </li>
        ),
      )}
    </ul>
  )
}
