import { Inbox as InboxIcon, Sparkles } from 'lucide-react'
import { useState } from 'react'
import { Link, useParams } from 'react-router'
import { toast } from 'sonner'

import { errorText } from '@/api/client'
import { canManage, canWrite, useAIStatus, useCaseCode, useDecide, useInbox, useMarkSeen, useMe, useRejectAll } from '@/api/hooks'
import type { Suggestion } from '@/api/types'
import { Empty, PageBar } from '@/components/AppShell'
import { Pill } from '@/components/case-bits'
import { CodeChange, CodeFindings, ReviewActions } from '@/components/CodeReview'
import { EditFirstDialog } from '@/components/EditFirstDialog'
import { Bar, Late, Reloading, SkeletonCount, SkeletonLines } from '@/components/Loading'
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
import { ago, caseId, showError } from '@/lib/helpers'

const kinds: [string, string, string][] = [
  ['draft', 'Case drafts', 'Case draft'],
  ['gap', 'Coverage gaps', 'Coverage gap'],
  ['stale', 'Story changes', 'Story changed'],
  ['label', 'Failure labels', 'Failure label'],
  ['dup', 'Duplicates', 'Duplicate'],
  ['drift', 'Test code', 'Test code'],
]
const kindName = Object.fromEntries(kinds.map(([k, , one]) => [k, one]))

/** The kinds that a person can reject all at once, with what the reject does. Each test code proposal needs its own decision. */
const rejectAllText: Record<string, string> = {
  draft: 'The draft cases go to the archive.',
  gap: 'The draft cases go to the archive.',
  stale: 'No case changes.',
  label: 'No failure gets a label.',
  dup: 'No case changes. testgem does not propose the same steps again while the cases stay the same.',
}

interface RejectAll {
  kind: string
  name: string
  count: number
  /** How many of them are too old for the list, so the person did not see them. */
  hidden: number
  upTo: number
}

/** True when the time is still to come. */
const isFuture = (at: string) => new Date(at) > new Date()

const statusText: Record<string, string> = {
  accepted: 'Accepted',
  auto_accepted: 'Accepted automatically',
  rejected: 'Rejected',
  undone: 'Undone',
}

export function InboxPage() {
  const key = useParams().key!
  const me = useMe()
  const status = useAIStatus()
  const [show, setShow] = useState<'' | 'done'>('')
  const [kind, setKind] = useState('all')
  const inbox = useInbox(key, show, kind)
  const [editing, setEditing] = useState<Suggestion | null>(null)
  const [rejecting, setRejecting] = useState<RejectAll | null>(null)

  const all = inbox.data?.items ?? []
  const items = all.filter((i) => kind === 'all' || i.kind === kind)
  const waiting = Object.values(inbox.data?.counts ?? {}).reduce((a, b) => a + b, 0)
  // The list has the newest 200 proposals of the tab. While a new tab loads, the old cards stay, and they say nothing about it.
  const loaded = show === '' && !inbox.isPlaceholderData ? items.filter((i) => i.status === 'pending') : []
  const ofTab = kind === 'all' ? waiting : (inbox.data?.counts[kind] ?? 0)
  const hidden = loaded.length > 0 ? Math.max(0, ofTab - loaded.length) : 0
  const oldest = loaded.length > 0 && hidden === 0 ? loaded[loaded.length - 1].created_at : null

  // A tester decides drafts of new cases and labels. The others change existing cases.
  // What counts is what the accept does: a draft for a Playwright test with no case has the kind "drift".
  const mayDecide = (s: Suggestion) => canManage(me) || (canWrite(me) && ['case', 'label'].includes(s.type))

  // "Reject all" is for one kind. For one proposal, the button of its card is enough.
  const mayRejectAll =
    loaded.length > 0 && ofTab > 1 && kind in rejectAllText && (canManage(me) || (canWrite(me) && ['draft', 'gap', 'label'].includes(kind)))

  return (
    <>
      <PageBar title="AI inbox">
        {me.role === 'admin' && (
          <Button asChild variant="outline">
            <Link to="/admin/ai">Auto-accept rules</Link>
          </Button>
        )}
      </PageBar>

      <div className="page-col flex flex-col gap-4 px-6 py-5">
        {/* The row keeps the height of the button, so a tab with no button does not move the tabs. */}
        <div className="flex min-h-9 flex-wrap items-center gap-2">
          <p className="flex-1 text-sm text-muted-foreground">
            {inbox.data === undefined ? <SkeletonCount /> : ofTab} waiting
            {hidden > 0 && ` · the newest ${loaded.length} are shown`}
            {oldest && ` · oldest is from ${ago(oldest)}`}
            {inbox.data && inbox.data.auto_today > 0 && ` · ${inbox.data.auto_today} accepted automatically today`}
          </p>
          {mayRejectAll && (
            <Button
              variant="outline"
              // The list starts with the newest proposal: one that comes later stays.
              onClick={() => setRejecting({ kind, name: (kinds.find(([k]) => k === kind)?.[1] ?? '').toLowerCase(), count: ofTab, hidden, upTo: loaded[0].id })}
            >
              Reject all {ofTab}
            </Button>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-x-4 gap-y-2 border-b">
          <div role="tablist" aria-label="Kind of proposal" className="flex flex-wrap gap-x-4">
            {[['all', 'All', ''] as const, ...kinds].map(([k, name]) => {
              const n = k === 'all' ? waiting : (inbox.data?.counts[k] ?? 0)
              return (
                <button
                  key={k}
                  type="button"
                  role="tab"
                  aria-selected={kind === k}
                  onClick={() => setKind(k)}
                  className="-mb-px border-b-2 border-transparent py-2.5 text-[13px] text-muted-foreground aria-selected:border-foreground aria-selected:font-semibold aria-selected:text-foreground"
                >
                  {name}
                  {show === '' && n > 0 && <span className="ml-1.5 rounded-full bg-blue-soft px-1.5 py-px text-[11px] font-semibold text-blue-dark">{n}</span>}
                </button>
              )
            })}
          </div>
          <span className="flex-1" />
          <div role="radiogroup" aria-label="Which proposals" className="mb-1.5 flex rounded-lg border p-0.5 text-[13px]">
            {(['', 'done'] as const).map((v) => (
              <button
                key={v}
                type="button"
                role="radio"
                aria-checked={show === v}
                onClick={() => setShow(v)}
                className="rounded-md px-2.5 py-1 text-ink-soft aria-checked:bg-accent aria-checked:font-semibold aria-checked:text-foreground"
              >
                {v === '' ? 'Waiting' : 'Decided, last 7 days'}
              </button>
            ))}
          </div>
        </div>

        {inbox.isError && <p className="text-sm text-red">{errorText(inbox.error)}</p>}

        {inbox.data && inbox.data.failed.length > 0 && (
          <div role="alert" className="flex flex-col gap-1.5 rounded-xl border border-red/30 bg-red-soft px-4 py-3 text-[13px]">
            <b className="font-semibold text-red">
              {inbox.data.failed.length === 1 ? 'An AI task did not finish.' : `${inbox.data.failed.length} AI tasks did not finish.`}
            </b>
            {inbox.data.failed.map((f) => (
              <span key={f.id} className="text-ink-soft">
                {f.what}, {ago(f.created_at)}: <span className="font-mono text-xs">{f.error}</span>
              </span>
            ))}
            <span className="text-ink-soft">{me.role === 'admin' ? <Link to="/admin/ai" className="text-blue hover:underline">Open Admin › AI to try again.</Link> : 'An admin can try the task again in Admin › AI.'}</span>
          </div>
        )}

        {(inbox.isPending || (inbox.isPlaceholderData && items.length === 0)) && (
          <Late>
            <ul aria-busy="true" aria-label="Loading the proposals" className="flex flex-col gap-4">
              {[48, 62, 40].map((w, i) => (
                <li key={i} className="flex flex-col gap-3.5 rounded-xl border p-4 sm:p-5">
                  <Bar className="w-24" />
                  <Bar className="h-3.5" style={{ width: `${w}%` }} />
                  <Bar className="w-[70%]" />
                  <span className="flex justify-end gap-2">
                    <Bar className="h-8 w-20 rounded-md" />
                    <Bar className="h-8 w-20 rounded-md" />
                  </span>
                </li>
              ))}
            </ul>
          </Late>
        )}

        {inbox.isSuccess && !inbox.isPlaceholderData && items.length === 0 && (
          <Empty icon={<InboxIcon aria-hidden />} title="Nothing waiting here.">
            {status.data?.state === 'off' ? (
              <p>The AI is off. {me.role === 'admin' ? <Link className="text-blue hover:underline" to="/admin/ai">Add an AI key</Link> : 'An admin can add an AI key in Admin › AI.'}</p>
            ) : (
              <p>The AI puts its proposals here: case drafts, failure labels, and updates after code or issue changes. Nothing changes until someone accepts it, or a rule accepts it.</p>
            )}
          </Empty>
        )}

        <Reloading busy={inbox.isPlaceholderData}>
          <ul className="flex flex-col gap-4">
            {items.map((s) => (
              <Card key={s.id} projectKey={key} s={s} mayDecide={mayDecide(s)} onEdit={() => setEditing(s)} />
            ))}
          </ul>
        </Reloading>
      </div>
      {editing?.editable && <EditFirstDialog projectKey={key} suggestion={editing} start={editing.editable} onClose={() => setEditing(null)} />}
      {rejecting && <RejectAllDialog projectKey={key} what={rejecting} onClose={() => setRejecting(null)} />}
    </>
  )
}

/** Asks before all waiting proposals of one kind are rejected: a reject has no undo. */
function RejectAllDialog({ projectKey, what, onClose }: { projectKey: string; what: RejectAll; onClose: () => void }) {
  const reject = useRejectAll(projectKey)
  const run = () =>
    void reject
      .mutateAsync({ kind: what.kind, up_to: what.upTo })
      .then((done) => {
        toast.success(`Rejected ${done.rejected} ${done.rejected === 1 ? 'proposal' : 'proposals'}`)
        onClose()
      })
      .catch(() => undefined) // the dialog shows the error
  return (
    <AlertDialog open onOpenChange={(o) => !o && !reject.isPending && onClose()}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>
            Reject all {what.count} {what.name}?
          </AlertDialogTitle>
          <AlertDialogDescription>
            {what.hidden > 0 && `${what.hidden} of them are older and not on this page. `}
            {rejectAllText[what.kind]} You cannot undo this.
          </AlertDialogDescription>
        </AlertDialogHeader>
        {reject.isError && (
          <p role="alert" className="text-[13px] text-red">
            {errorText(reject.error)}
          </p>
        )}
        <AlertDialogFooter>
          <AlertDialogCancel disabled={reject.isPending}>Cancel</AlertDialogCancel>
          {/* A plain button, not AlertDialogAction: the dialog stays open while the reject runs, and shows its error. */}
          <Button type="button" variant="destructive" loading={reject.isPending} onClick={run}>
            Reject {what.count}
          </Button>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}

/**
 * One proposal. Each card has its own requests, so only the clicked button shows the spinner. The other
 * decisions on the same card are off while it runs: two decisions on one proposal would conflict.
 */
function Card({ projectKey: key, s, mayDecide, onEdit }: { projectKey: string; s: Suggestion; mayDecide: boolean; onEdit: () => void }) {
  const decide = useDecide(key)
  const seen = useMarkSeen(key)
  const running = decide.isPending || seen.isPending
  // The promise, not the callbacks of mutate: a decided card leaves the list, and the callbacks of a part that is gone do not run.
  const act = (action: 'accept' | 'reject' | 'undo') =>
    decide
      .mutateAsync({ id: s.id, action })
      .then(() => toast.success({ accept: 'Accepted', reject: 'Rejected', undo: 'Undone' }[action] + ': ' + s.title))
      .catch((err) => showError(err))
  const busy = (action: 'accept' | 'reject' | 'undo') => {
    const mine = decide.isPending && decide.variables?.action === action
    return { loading: mine, disabled: running && !mine, onClick: () => void act(action) }
  }
  const markSeen = () => void seen.mutateAsync(s.id).catch((err) => showError(err))
  // A warning about a changed test that waits: the card shows the findings and the change of the case as
  // they are now, with the same three actions as the Automation tab of the case.
  const review = s.type === 'review' && s.status === 'pending' && s.case_number !== null
  return (
    <li className="flex flex-col gap-3 rounded-xl border p-4 sm:p-5">
      <div className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
        <Pill className="bg-blue-soft text-blue-dark">{kindName[s.kind]}</Pill>
        {s.confidence !== null && <Pill className="bg-accent text-ink-soft">{s.confidence}% sure</Pill>}
        {s.status !== 'pending' && (
          <Pill className={s.status === 'rejected' || s.status === 'undone' ? 'bg-accent text-ink-soft' : 'bg-green-soft text-green'}>{statusText[s.status]}</Pill>
        )}
        <span>
          {s.source_url ? (
            <a href={s.source_url} target="_blank" rel="noreferrer" className="text-blue hover:underline">
              {s.source}
            </a>
          ) : (
            s.source
          )}
          {' · '}
          {ago(s.created_at)}
          {s.model && ` · ${s.model}`}
        </span>
      </div>
      <h2 className="text-base font-semibold">{s.title}</h2>
      {s.why && !review && (
        <p className="flex gap-2 text-[13px] text-ink-soft">
          <Sparkles className="mt-0.5 size-3.5 shrink-0 text-blue-dark" aria-hidden />
          {s.why}
        </p>
      )}
      {s.change.length > 0 && !review && (
        <div className="overflow-x-auto rounded-lg border bg-surface-soft py-2 text-[13px]">
          {s.change.map((line, i) => (
            <div
              key={i}
              className={cn('flex gap-2 px-3 py-0.5', line.op === 'add' && 'bg-green-soft text-green', line.op === 'del' && 'bg-red-soft text-red', line.op === 'ctx' && 'font-medium text-muted-foreground')}
            >
              <span aria-hidden className="w-3 shrink-0 font-mono">
                {line.op === 'add' ? '+' : line.op === 'del' ? '−' : ''}
              </span>
              <span className="sr-only">{line.op === 'add' ? 'Added: ' : line.op === 'del' ? 'Removed: ' : ''}</span>
              <span className="break-words">{line.text}</span>
            </div>
          ))}
        </div>
      )}

      {review ? (
        <ReviewPart projectKey={key} number={s.case_number!} test={s.test_id} />
      ) : s.notice ? (
        <div className="flex flex-wrap items-center gap-2">
          <span className="flex-[1_1_240px] text-[13px] text-muted-foreground">A rule accepted this change {s.decided_at && ago(s.decided_at)}. It is done. You can undo it for 7 days.</span>
          {mayDecide && (
            <>
              <Button variant="outline" size="sm" {...busy('undo')}>
                Undo
              </Button>
              <Button size="sm" loading={seen.isPending} disabled={decide.isPending} onClick={markSeen}>
                Mark as seen
              </Button>
            </>
          )}
        </div>
      ) : s.status === 'pending' ? (
        <div className="flex flex-wrap items-center gap-2">
          <span className="flex-[1_1_240px] text-[13px] text-muted-foreground">{s.after}</span>
          {mayDecide ? (
            <>
              <Button variant="outline" size="sm" {...busy('reject')}>
                Reject
              </Button>
              {s.case_number !== null && s.type === 'case' && (
                <Button asChild variant="outline" size="sm">
                  <Link to={`/p/${key}/cases/${s.case_number}`}>Edit first</Link>
                </Button>
              )}
              {s.editable && (
                <Button variant="outline" size="sm" aria-label={`Edit first: ${s.title}`} onClick={onEdit}>
                  Edit first
                </Button>
              )}
              {s.run_number !== null && (
                <Button asChild variant="outline" size="sm">
                  <Link to={`/p/${key}/runs/${s.run_number}`}>Open run</Link>
                </Button>
              )}
              <Button size="sm" {...busy('accept')}>
                {s.accept_label}
              </Button>
            </>
          ) : (
            <span className="text-[13px] text-muted-foreground">A lead or an admin decides this kind.</span>
          )}
        </div>
      ) : (
        <div className="flex flex-wrap items-center gap-2 text-[13px] text-muted-foreground">
          <span className="flex-1">
            {statusText[s.status]}
            {s.decided_by ? ` by ${s.decided_by.name}` : s.status === 'auto_accepted' ? ' by a rule' : ''}
            {s.decided_at && `, ${ago(s.decided_at)}`}
          </span>
          {(s.status === 'accepted' || s.status === 'auto_accepted') && s.undo_until && isFuture(s.undo_until) && s.kind !== 'dup' && mayDecide && (
            <Button variant="outline" size="sm" {...busy('undo')}>
              Undo
            </Button>
          )}
        </div>
      )}
    </li>
  )
}

/** The body of a warning about a changed test: why a person must look, the change, and what the person can do. */
function ReviewPart({ projectKey, number, test }: { projectKey: string; number: number; test: number | null }) {
  const code = useCaseCode(projectKey, number, true, test)
  if (code.isPending) return <SkeletonLines lines={2} className="max-w-xl" label="Loading the findings" />
  if (code.isError) return <p className="text-[13px] text-red">{errorText(code.error)}</p>
  const c = code.data
  // The test or the case changed after the warning: the list loads again without it.
  if (c.compare !== 'differs') return null
  return (
    <>
      <CodeFindings findings={c.findings} />
      <CodeChange oldCode={c.approved_code} newCode={c.code} />
      <ReviewActions projectKey={projectKey} number={number} c={c} />
      <Link to={`/p/${projectKey}/cases/${number}?tab=code${test ? `&test=${test}` : ''}`} className="w-fit text-[13px] font-medium text-blue hover:underline">
        Open {caseId(projectKey, number)}
      </Link>
    </>
  )
}
