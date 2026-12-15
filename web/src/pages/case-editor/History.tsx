import { CircleAlert, Sparkles } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { Link } from 'react-router'
import { toast } from 'sonner'

import { errorText } from '@/api/client'
import { useCaseFolderChanges, useCaseSharedChanges, useCaseVersions, useRestoreCase, useUndoVersion } from '@/api/hooks'
import type { FieldChange, FolderChange, SharedChange, Version } from '@/api/types'
import { Avatar, Pill } from '@/components/case-bits'
import { CompareImagesDialog, OpenImageButton } from '@/components/StepImages'
import { SkeletonList } from '@/components/Loading'
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { ago, daysLeft, formatDateTime, showError, stepImageURL } from '@/lib/helpers'

const sourceName: Record<string, string> = {
  edit: 'Edit',
  case_draft: 'Case draft',
  code_drift: 'Update from the code',
  story_change: 'Story change',
  shared_step: 'Shared step',
  restore: 'Restore',
  undo: 'Undo',
}

function who(v: Version) {
  if (v.author_kind === 'ai') {
    if (v.acceptance === 'auto_accepted') return 'AI · accepted automatically'
    return `AI suggestion · accepted by ${v.accepted_by?.name ?? 'a member'}`
  }
  return v.author?.name ?? 'A removed member'
}

export function History(props: { projectKey: string; number: number; canRestore: boolean }) {
  const versions = useCaseVersions(props.projectKey, props.number, true)
  const sharedChanges = useCaseSharedChanges(props.projectKey, props.number)
  const folderChanges = useCaseFolderChanges(props.projectKey, props.number)
  const restore = useRestoreCase(props.projectKey, props.number)
  const undo = useUndoVersion(props.projectKey, props.number)
  const [filter, setFilter] = useState<'all' | 'ai' | 'user'>('all')
  // "v3" for a version, "s2.4" for version 4 of the shared step S2.
  const [open, setOpen] = useState<string | null>(null)
  const [confirm, setConfirm] = useState<Version | null>(null)
  // True while the restore dialog is open. After a Cancel, an error of the restore shows as a message.
  const dialogOpen = useRef(false)
  useEffect(() => {
    dialogOpen.current = confirm !== null
  }, [confirm])

  if (versions.isError) return <p className="text-sm text-red">{errorText(versions.error)}</p>
  // The list waits for the changes of shared steps and folders too, so no line jumps in after it shows.
  const loading = versions.isPending || sharedChanges.isPending || folderChanges.isPending

  const all = versions.data ?? []
  const next = (all[0]?.version ?? 0) + 1
  // The version that a restore sends now. The dialog stays open until it is done; a Cancel only hides the dialog.
  const restoring = restore.isPending ? restore.variables : null
  function doRestore(v: number) {
    // The promise is used, not the callbacks of mutate: the editor shows again with the new version.
    restore
      .mutateAsync(v)
      .then((c) => {
        toast.success(`Restored as v${c.version}`)
        setConfirm(null)
      })
      .catch((err) => {
        // The open dialog shows the error itself.
        if (!dialogOpen.current) showError(err)
      })
  }
  // The versions of the case and the changes of its shared steps, newest first.
  const items: ({ kind: 'version'; at: string; v: Version } | { kind: 'shared'; at: string; c: SharedChange } | { kind: 'folder'; at: string; f: FolderChange })[] = [
    ...all.map((v) => ({ kind: 'version' as const, at: v.created_at, v })),
    ...(sharedChanges.data ?? []).map((c) => ({ kind: 'shared' as const, at: c.created_at, c })),
    ...(folderChanges.data ?? []).map((f) => ({ kind: 'folder' as const, at: f.created_at, f })),
    // Sorted as times, not as text: the server writes no zeros at the end of the fraction of a
    // second, so "10:00:00.12Z" is later than "10:00:00.123Z" as text.
  ].sort((a, b) => Date.parse(b.at) - Date.parse(a.at))
  // With the shared step changes not loaded, the list has only the versions. The line above
  // the list says so, so nobody reads it as "no shared step changed this case".
  // A change of the preconditions of a folder is always by a person.
  const shown = items.filter((it) => filter === 'all' || (it.kind === 'version' ? it.v.author_kind : it.kind === 'folder' ? 'user' : it.c.by_ai ? 'ai' : 'user') === filter)

  return (
    <div className="flex max-w-3xl flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="text-[13px] text-muted-foreground">
          Every save is a version. A restore adds a new version. A change to a shared step, or to the preconditions of a folder, shows here, but is not a version.
        </p>
        <div role="radiogroup" aria-label="Filter changes" className="flex rounded-lg border p-0.5 text-[13px]">
          {(['all', 'ai', 'user'] as const).map((f) => (
            <button
              key={f}
              type="button"
              role="radio"
              aria-checked={filter === f}
              onClick={() => setFilter(f)}
              className="rounded-md px-2.5 py-1 text-ink-soft aria-checked:bg-accent aria-checked:font-semibold aria-checked:text-foreground"
            >
              {{ all: 'All changes', ai: 'By AI', user: 'By people' }[f]}
            </button>
          ))}
        </div>
      </div>

      {sharedChanges.isError && (
        <div role="alert" className="flex flex-wrap items-center gap-2 text-[13px]">
          <CircleAlert className="size-4 shrink-0 text-red" aria-hidden />
          <span className="text-red">The changes of shared steps did not load, so this list can miss some.</span>
          {/* type="button": the History tab is inside the form of the case, and a submit would save it. */}
          <Button type="button" variant="outline" size="sm" loading={sharedChanges.isFetching} onClick={() => void sharedChanges.refetch()}>
            Try again
          </Button>
        </div>
      )}

      {folderChanges.isError && (
        <div role="alert" className="flex flex-wrap items-center gap-2 text-[13px]">
          <CircleAlert className="size-4 shrink-0 text-red" aria-hidden />
          <span className="text-red">The changes of the folder preconditions did not load, so this list can miss some.</span>
          <Button type="button" variant="outline" size="sm" loading={folderChanges.isFetching} onClick={() => void folderChanges.refetch()}>
            Try again
          </Button>
        </div>
      )}

      {loading && <SkeletonList rows={4} row="py-4" label="Loading the history" />}
      {!loading && shown.length === 0 && <p className="py-8 text-center text-sm text-muted-foreground">No changes match this filter.</p>}

      <ol className="flex flex-col">
        {!loading && shown.map((it) => {
          if (it.kind === 'folder') {
            const id = `f${it.f.folder_id}.${it.f.created_at}`
            return <FolderLine key={id} projectKey={props.projectKey} change={it.f} expanded={open === id} onToggle={() => setOpen(open === id ? null : id)} />
          }
          if (it.kind === 'shared') {
            const id = `s${it.c.shared_number}.${it.c.version}`
            return <SharedLine key={id} projectKey={props.projectKey} change={it.c} expanded={open === id} onToggle={() => setOpen(open === id ? null : id)} />
          }
          const v = it.v
          const expanded = open === `v${v.version}`
          return (
            <li key={v.version} className="border-b border-line-soft last:border-b-0">
              <button
                type="button"
                aria-expanded={expanded}
                onClick={() => setOpen(expanded ? null : `v${v.version}`)}
                className="flex w-full items-start gap-3 px-1 py-3.5 text-left hover:bg-surface-soft"
              >
                <span className="w-9 shrink-0 pt-0.5 font-mono text-xs text-muted-foreground">v{v.version}</span>
                {v.author_kind === 'ai' ? (
                  <span className="flex size-6 shrink-0 items-center justify-center rounded-full bg-blue-soft text-blue-dark">
                    <Sparkles className="size-3.5" aria-hidden />
                  </span>
                ) : (
                  <Avatar name={v.author?.name ?? '?'} id={v.author?.id} />
                )}
                <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                  <span className="flex flex-wrap items-center gap-2 text-sm font-medium">
                    {v.summary || sourceName[v.source]}
                    {v.current && <Pill className="bg-green-soft text-green">Current</Pill>}
                  </span>
                  <span className="text-[13px] text-muted-foreground">
                    {who(v)} · <time dateTime={v.created_at} title={formatDateTime(v.created_at)}>{ago(v.created_at)}</time>
                  </span>
                </span>
                <span className="rounded bg-muted px-2 py-0.5 text-xs text-ink-soft">{sourceName[v.source] ?? v.source}</span>
              </button>

              {expanded && (
                <div className="mb-4 ml-[84px] flex flex-col gap-3">
                  {v.why && <p className="text-[13px] text-ink-soft">{v.why}</p>}
                  {v.changes.length === 0 ? (
                    <p className="text-[13px] text-muted-foreground">{v.version === 1 ? 'The first version of the case.' : 'The content is the same as the version before.'}</p>
                  ) : (
                    <Changes projectKey={props.projectKey} changes={v.changes} />
                  )}
                  {props.canRestore && v.current && v.author_kind === 'ai' && v.undo_until && daysLeft(v.undo_until) > 0 && (
                    <div className="flex flex-wrap items-center gap-3">
                      <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        loading={undo.isPending}
                        onClick={() => {
                          if (!window.confirm(`Undo this AI change? The case goes back to its v${v.version - 1} content, as a new version.`)) return
                          // The promise is used, not the callbacks of mutate: the editor shows again with
                          // the new version, and the callbacks of a part that is gone do not run.
                          undo
                            .mutateAsync(v.version)
                            .then(() => toast.success('The change is undone'))
                            .catch((err) => showError(err))
                        }}
                      >
                        Undo this change
                      </Button>
                      <span className="text-xs text-muted-foreground">
                        Can be undone for {daysLeft(v.undo_until)} more {daysLeft(v.undo_until) === 1 ? 'day' : 'days'}
                      </span>
                    </div>
                  )}
                  {props.canRestore && !v.current && (
                    <div>
                      <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        loading={restoring === v.version}
                        disabled={restoring !== null && restoring !== v.version}
                        onClick={() => {
                          restore.reset()
                          setConfirm(v)
                        }}
                      >
                        Restore this version
                      </Button>
                    </div>
                  )}
                </div>
              )}
            </li>
          )
        })}
      </ol>

      <AlertDialog open={confirm !== null} onOpenChange={(o) => !o && setConfirm(null)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Restore v{confirm?.version}?</AlertDialogTitle>
            <AlertDialogDescription>
              This adds v{next} with the content of v{confirm?.version}. The versions between them stay in the history.
            </AlertDialogDescription>
          </AlertDialogHeader>
          {restore.isError && (
            <p role="alert" className="text-[13px] text-red">
              {errorText(restore.error)}
            </p>
          )}
          <AlertDialogFooter>
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            {/* A plain button, not AlertDialogAction: the dialog stays open while the restore runs, and shows its error. */}
            <Button type="button" loading={restore.isPending} onClick={() => confirm && doRestore(confirm.version)}>
              Restore as v{next}
            </Button>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  )
}

function Changes({ projectKey, changes }: { projectKey: string; changes: FieldChange[] }) {
  const [shown, setShown] = useState<FieldChange | null>(null)
  return (
    <dl className="flex flex-col gap-2 rounded-lg border bg-surface-soft p-3 text-[13px]">
      {changes.map((ch, i) => (
        <div key={i} className="grid gap-x-3 gap-y-0.5 sm:grid-cols-[130px_1fr]">
          <dt className="font-medium text-muted-foreground">{ch.field}</dt>
          {ch.old_image || ch.new_image ? (
            <dd className="flex min-w-0 flex-wrap items-center gap-2">
              {/* A screenshot shows by its name; the picture opens on a click. The buttons are inside the form of the case: type="button". */}
              {!ch.old_image ? (
                <>
                  <Pill className="bg-green-soft text-green">Added</Pill>
                  <span className="break-words">{ch.new}</span>
                  <OpenImageButton small label={`Open the screenshot of ${ch.field}`} onClick={() => setShown(ch)} />
                </>
              ) : !ch.new_image ? (
                <>
                  <Pill className="bg-red-soft text-red">Removed</Pill>
                  <span className="break-words">{ch.old}</span>
                  <button type="button" className="font-medium text-blue hover:underline" onClick={() => setShown(ch)}>
                    See the old one
                  </button>
                </>
              ) : (
                <>
                  <Pill className="bg-blue-soft text-blue-dark">Changed</Pill>
                  <span className="break-words">
                    {ch.old === ch.new ? ch.new : `${ch.old} → ${ch.new}`}
                  </span>
                  <button type="button" className="font-medium text-blue hover:underline" onClick={() => setShown(ch)}>
                    Compare
                  </button>
                </>
              )}
            </dd>
          ) : ch.old && ch.old === ch.new ? (
            // A line that moved: the field names its old and new place, and the text shows once.
            <dd className="flex min-w-0 flex-wrap items-start gap-2">
              <Pill className="bg-blue-soft text-blue-dark">Moved</Pill>
              <span className="min-w-0 break-words whitespace-pre-wrap">{ch.new}</span>
            </dd>
          ) : (
            <dd className="flex min-w-0 flex-col gap-0.5">
              {ch.old && <span className={cn('break-words whitespace-pre-wrap text-red', 'line-through decoration-red/50')}>{ch.old}</span>}
              {ch.new && <span className="break-words whitespace-pre-wrap text-green">{ch.new}</span>}
            </dd>
          )}
        </div>
      ))}
      {shown && (
        <CompareImagesDialog
          title={shown.field}
          old={shown.old_image ?? null}
          cur={shown.new_image ?? null}
          srcOf={(img) => stepImageURL(projectKey, img.id)}
          onClose={() => setShown(null)}
        />
      )}
    </dl>
  )
}

/** A change of the preconditions of a folder of this case. It is not a version of the case, so it has no number and no restore. */
function FolderLine(props: { projectKey: string; change: FolderChange; expanded: boolean; onToggle: () => void }) {
  const c = props.change
  return (
    <li className="border-b border-line-soft last:border-b-0">
      <button type="button" aria-expanded={props.expanded} onClick={props.onToggle} className="flex w-full items-start gap-3 px-1 py-3.5 text-left hover:bg-surface-soft">
        <span className="w-9 shrink-0" />
        <Avatar name={c.author?.name ?? '?'} id={c.author?.id} />
        <span className="flex min-w-0 flex-1 flex-col gap-0.5">
          <span className="text-sm font-medium">The preconditions of the folder {c.folder_name} changed, and this case changed with it</span>
          <span className="text-[13px] text-muted-foreground">
            {c.author?.name ?? 'A removed member'}, in Test cases · <time dateTime={c.created_at} title={formatDateTime(c.created_at)}>{ago(c.created_at)}</time>
          </span>
        </span>
        <span className="rounded bg-muted px-2 py-0.5 text-xs whitespace-nowrap text-ink-soft">Folder · not a version</span>
      </button>
      {props.expanded && (
        <div className="mb-4 ml-[84px] flex flex-col gap-3">
          <p className="text-[13px] text-ink-soft">
            Each case in the folder {c.folder_name} starts with the preconditions of the folder. A change to them makes no version of the case. Open runs
            keep the preconditions that they started with.
          </p>
          <Changes projectKey={props.projectKey} changes={c.changes} />
          <div>
            <Button variant="outline" size="sm" asChild>
              <Link to={`/p/${props.projectKey}/cases?folder=${c.folder_id}`}>Open the folder {c.folder_name}</Link>
            </Button>
          </div>
        </div>
      )}
    </li>
  )
}

/** A new version of a shared step that changed this case. It is not a version of the case, so it has no number and no restore. */
function SharedLine(props: { projectKey: string; change: SharedChange; expanded: boolean; onToggle: () => void }) {
  const c = props.change
  const id = `${props.projectKey}-S${c.shared_number}`
  return (
    <li className="border-b border-line-soft last:border-b-0">
      <button type="button" aria-expanded={props.expanded} onClick={props.onToggle} className="flex w-full items-start gap-3 px-1 py-3.5 text-left hover:bg-surface-soft">
        <span className="w-9 shrink-0" />
        {c.by_ai ? (
          <span className="flex size-6 shrink-0 items-center justify-center rounded-full bg-blue-soft text-blue-dark">
            <Sparkles className="size-3.5" aria-hidden />
          </span>
        ) : (
          <Avatar name={c.author?.name ?? '?'} id={c.author?.id} />
        )}
        <span className="flex min-w-0 flex-1 flex-col gap-0.5">
          <span className="text-sm font-medium">Shared step {id} changed, and this case changed with it</span>
          <span className="text-[13px] text-muted-foreground">
            {c.by_ai ? 'AI' : (c.author?.name ?? 'A removed member')}, in Shared steps · <time dateTime={c.created_at} title={formatDateTime(c.created_at)}>{ago(c.created_at)}</time>
          </span>
        </span>
        <span className="rounded bg-purple-soft px-2 py-0.5 text-xs text-purple">Shared step · not a version</span>
      </button>
      {props.expanded && (
        <div className="mb-4 ml-[84px] flex flex-col gap-3">
          {c.gone ? (
            // The shared step was deleted or converted back to steps: its page does not open.
            <p className="text-[13px] text-ink-soft">
              This case used the shared step “{c.title}” (version {c.version}), so its steps changed too. {id} was deleted or converted back to steps later, so it has no
              history to open.
            </p>
          ) : (
            <p className="text-[13px] text-ink-soft">
              This case uses the shared step “{c.title}” (version {c.version}), so its steps changed too. A change to a shared step makes no version of the case. To undo
              it, restore an older version of {id}.
            </p>
          )}
          {c.changes.length > 0 ? <Changes projectKey={props.projectKey} changes={c.changes} /> : <p className="text-[13px] text-muted-foreground">{c.summary || 'The default values of the parameters changed.'}</p>}
          {!c.gone && (
            <div>
              <Button variant="outline" size="sm" asChild>
                <Link to={`/p/${props.projectKey}/shared/${c.shared_number}?tab=history`}>Open the history of {id}</Link>
              </Button>
            </div>
          )}
        </div>
      )}
    </li>
  )
}
