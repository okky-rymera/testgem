import { Sparkles } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'

import { errorText } from '@/api/client'
import { useCaseVersions, useRestoreCase, useUndoVersion } from '@/api/hooks'
import type { Version } from '@/api/types'
import { Avatar, Pill } from '@/components/case-bits'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { ago, daysLeft, formatDateTime } from '@/lib/helpers'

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
  const restore = useRestoreCase(props.projectKey, props.number)
  const undo = useUndoVersion(props.projectKey, props.number)
  const [filter, setFilter] = useState<'all' | 'ai' | 'user'>('all')
  const [open, setOpen] = useState<number | null>(null)
  const [confirm, setConfirm] = useState<Version | null>(null)

  if (versions.isPending) return <p className="text-sm text-muted-foreground">Loading…</p>
  if (versions.isError) return <p className="text-sm text-red">{errorText(versions.error)}</p>

  const all = versions.data
  const shown = all.filter((v) => filter === 'all' || v.author_kind === filter)
  const next = all[0].version + 1

  return (
    <div className="flex max-w-3xl flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="text-[13px] text-muted-foreground">Every save is a version. Restoring adds a new version, so nothing is lost.</p>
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

      {shown.length === 0 && <p className="py-8 text-center text-sm text-muted-foreground">No changes match this filter.</p>}

      <ol className="flex flex-col">
        {shown.map((v) => {
          const expanded = open === v.version
          return (
            <li key={v.version} className="border-b border-line-soft last:border-b-0">
              <button
                type="button"
                aria-expanded={expanded}
                onClick={() => setOpen(expanded ? null : v.version)}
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
                    <dl className="flex flex-col gap-2 rounded-lg border bg-surface-soft p-3 text-[13px]">
                      {v.changes.map((ch, i) => (
                        <div key={i} className="grid gap-x-3 gap-y-0.5 sm:grid-cols-[130px_1fr]">
                          <dt className="font-medium text-muted-foreground">{ch.field}</dt>
                          <dd className="flex min-w-0 flex-col gap-0.5">
                            {ch.old && <span className={cn('break-words text-red', 'line-through decoration-red/50')}>{ch.old}</span>}
                            {ch.new && <span className="break-words text-green">{ch.new}</span>}
                          </dd>
                        </div>
                      ))}
                    </dl>
                  )}
                  {props.canRestore && v.current && v.author_kind === 'ai' && v.undo_until && daysLeft(v.undo_until) > 0 && (
                    <div className="flex flex-wrap items-center gap-3">
                      <Button
                        variant="outline"
                        size="sm"
                        disabled={undo.isPending}
                        onClick={() => {
                          if (!window.confirm(`Undo this AI change? The case goes back to its v${v.version - 1} content, as a new version.`)) return
                          // The promise is used, not the callbacks of mutate: the editor shows again with
                          // the new version, and the callbacks of a part that is gone do not run.
                          undo
                            .mutateAsync(v.version)
                            .then(() => toast.success('The change is undone'))
                            .catch((err) => toast.error(errorText(err)))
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
                      <Button variant="outline" size="sm" onClick={() => setConfirm(v)}>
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
          <AlertDialogFooter>
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            <AlertDialogAction
              onClick={() =>
                restore.mutate(confirm!.version, {
                  onSuccess: (c) => toast.success(`Restored as v${c.version}`),
                  onError: (err) => toast.error(errorText(err)),
                })
              }
            >
              Restore as v{next}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  )
}
