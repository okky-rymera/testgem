import { Inbox as InboxIcon, Sparkles } from 'lucide-react'
import { useState } from 'react'
import { Link, useParams } from 'react-router'
import { toast } from 'sonner'

import { errorText } from '@/api/client'
import { canManage, canWrite, useAIStatus, useDecide, useInbox, useMarkSeen, useMe, useProject } from '@/api/hooks'
import type { Suggestion } from '@/api/types'
import { Empty, PageBar } from '@/components/AppShell'
import { Pill } from '@/components/case-bits'
import { EditFirstDialog } from '@/components/EditFirstDialog'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { ago } from '@/lib/helpers'

const kinds: [string, string, string][] = [
  ['draft', 'Case drafts', 'Case draft'],
  ['gap', 'Coverage gaps', 'Coverage gap'],
  ['stale', 'Story changes', 'Story changed'],
  ['label', 'Failure labels', 'Failure label'],
  ['dup', 'Duplicates', 'Duplicate'],
  ['drift', 'Test code', 'Test code'],
]
const kindName = Object.fromEntries(kinds.map(([k, , one]) => [k, one]))

const statusText: Record<string, string> = {
  accepted: 'Accepted',
  auto_accepted: 'Accepted automatically',
  rejected: 'Rejected',
  undone: 'Undone',
}

export function InboxPage() {
  const key = useParams().key!
  const me = useMe()
  const project = useProject(key)
  const status = useAIStatus()
  const [show, setShow] = useState<'' | 'done'>('')
  const [kind, setKind] = useState('all')
  const inbox = useInbox(key, show)
  const decide = useDecide(key)
  const [editing, setEditing] = useState<Suggestion | null>(null)
  const seen = useMarkSeen(key)

  const all = inbox.data?.items ?? []
  const items = all.filter((i) => kind === 'all' || i.kind === kind)
  const waiting = Object.values(inbox.data?.counts ?? {}).reduce((a, b) => a + b, 0)
  const oldest = show === '' && all.length > 0 ? all[all.length - 1].created_at : null

  // A tester decides drafts of new cases and labels. The others change existing cases.
  // What counts is what the accept does: a draft for a Playwright test with no case has the kind "drift".
  const mayDecide = (s: Suggestion) => canManage(me) || (canWrite(me) && ['case', 'label'].includes(s.type))

  function act(s: Suggestion, action: 'accept' | 'reject' | 'undo') {
    decide.mutate(
      { id: s.id, action },
      {
        onSuccess: () => toast.success({ accept: 'Accepted', reject: 'Rejected', undo: 'Undone' }[action] + ': ' + s.title),
        onError: (err) => toast.error(errorText(err)),
      },
    )
  }

  return (
    <>
      <PageBar crumbs={[<Link key="c1" to="/">Projects</Link>, <b key="c2" className="font-semibold text-foreground">{project.data?.name ?? key}</b>, 'AI inbox']}>
        {me.role === 'admin' && (
          <Button asChild variant="outline">
            <Link to="/admin/ai">Auto-accept rules</Link>
          </Button>
        )}
      </PageBar>

      <div className="page-col flex flex-col gap-4 px-6 py-5 sm:px-9">
        <div className="flex flex-col gap-1">
          <h1 className="font-display text-[26px] font-semibold tracking-tight">AI inbox</h1>
          <p className="text-sm text-muted-foreground">
            {waiting} waiting
            {oldest && ` · oldest is from ${ago(oldest)}`}
            {inbox.data && inbox.data.auto_today > 0 && ` · ${inbox.data.auto_today} accepted automatically today`}
          </p>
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

        {inbox.isSuccess && items.length === 0 && (
          <Empty icon={<InboxIcon aria-hidden />} title="Nothing waiting here.">
            {status.data?.state === 'off' ? (
              <p>The AI is off. {me.role === 'admin' ? <Link className="text-blue hover:underline" to="/admin/ai">Add an AI key</Link> : 'An admin can add an AI key in Admin › AI.'}</p>
            ) : (
              <p>The AI puts its proposals here: case drafts, failure labels, and updates after code or issue changes. Nothing changes until someone accepts it, or a rule accepts it.</p>
            )}
          </Empty>
        )}

        <ul className="flex flex-col gap-4">
          {items.map((s) => (
            <li key={s.id} className="flex flex-col gap-3 rounded-xl border p-4 sm:p-5">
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
              {s.why && (
                <p className="flex gap-2 text-[13px] text-ink-soft">
                  <Sparkles className="mt-0.5 size-3.5 shrink-0 text-blue-dark" aria-hidden />
                  {s.why}
                </p>
              )}
              {s.change.length > 0 && (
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

              {s.notice ? (
                <div className="flex flex-wrap items-center gap-2">
                  <span className="flex-[1_1_240px] text-[13px] text-muted-foreground">A rule accepted this change {s.decided_at && ago(s.decided_at)}. It is done. You can undo it for 7 days.</span>
                  {mayDecide(s) && (
                    <>
                      <Button variant="outline" size="sm" disabled={decide.isPending} onClick={() => act(s, 'undo')}>
                        Undo
                      </Button>
                      <Button size="sm" disabled={seen.isPending} onClick={() => seen.mutate(s.id)}>
                        Mark as seen
                      </Button>
                    </>
                  )}
                </div>
              ) : s.status === 'pending' ? (
                <div className="flex flex-wrap items-center gap-2">
                  <span className="flex-[1_1_240px] text-[13px] text-muted-foreground">{s.after}</span>
                  {mayDecide(s) ? (
                    <>
                      <Button variant="outline" size="sm" disabled={decide.isPending} onClick={() => act(s, 'reject')}>
                        Reject
                      </Button>
                      {s.case_number !== null && s.type === 'case' && (
                        <Button asChild variant="outline" size="sm">
                          <Link to={`/p/${key}/cases/${s.case_number}`}>Edit first</Link>
                        </Button>
                      )}
                      {s.editable && (
                        <Button variant="outline" size="sm" aria-label={`Edit first: ${s.title}`} onClick={() => setEditing(s)}>
                          Edit first
                        </Button>
                      )}
                      {s.run_number !== null && (
                        <Button asChild variant="outline" size="sm">
                          <Link to={`/p/${key}/runs/${s.run_number}`}>Open run</Link>
                        </Button>
                      )}
                      <Button size="sm" disabled={decide.isPending} onClick={() => act(s, 'accept')}>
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
                  {(s.status === 'accepted' || s.status === 'auto_accepted') && s.undo_until && new Date(s.undo_until) > new Date() && s.kind !== 'dup' && mayDecide(s) && (
                    <Button variant="outline" size="sm" disabled={decide.isPending} onClick={() => act(s, 'undo')}>
                      Undo
                    </Button>
                  )}
                </div>
              )}
            </li>
          ))}
        </ul>
      </div>
      {editing?.editable && <EditFirstDialog projectKey={key} suggestion={editing} start={editing.editable} onClose={() => setEditing(null)} />}
    </>
  )
}
