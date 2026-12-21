import { ArrowDown, Sparkles } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'

import { canManage, canWrite, useCaseProposals, useDecide, useMe } from '@/api/hooks'
import type { Suggestion } from '@/api/types'
import { Pill } from '@/components/case-bits'
import { EditFirstDialog } from '@/components/EditFirstDialog'
import { Button } from '@/components/ui/button'
import { showError } from '@/lib/helpers'
import { cn } from '@/lib/utils'

const kindName: Record<string, string> = { draft: 'AI draft', gap: 'Coverage gap', stale: 'Story changed', label: 'Failure label', dup: 'Duplicate steps', drift: 'Test code' }

const panelId = 'ai-suggestions'

/**
 * A chip at the top of the case that says how many AI suggestions wait, and goes to the
 * panel at the end of the page. The panel is at the end, so that it does not push the case down.
 */
export function AIJump(props: { projectKey: string; number: number }) {
  const list = useCaseProposals(props.projectKey, props.number)
  // A warning about the test code is not a suggestion: the line at the top of the case and its Automation tab show it.
  const n = list.data?.items.filter((s) => s.type !== 'review').length ?? 0
  if (n === 0) return null
  const go = (e: React.MouseEvent) => {
    e.preventDefault()
    const panel = document.getElementById(panelId)
    if (!panel) return
    const still = window.matchMedia('(prefers-reduced-motion: reduce)').matches
    panel.scrollIntoView({ behavior: still ? 'auto' : 'smooth', block: 'start' })
    panel.focus({ preventScroll: true })
  }
  return (
    <a
      href={`#${panelId}`}
      onClick={go}
      title="Go to the AI suggestions at the end of the page"
      className="inline-flex items-center gap-1 rounded-full bg-blue-soft px-2 py-0.5 text-[11px] font-semibold whitespace-nowrap text-blue-dark underline-offset-2 hover:underline focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
    >
      <Sparkles className="size-3" aria-hidden />
      {n} AI {n === 1 ? 'suggestion' : 'suggestions'}
      <ArrowDown className="size-3" aria-hidden />
    </a>
  )
}

/**
 * The AI panel of a case: the proposals of the AI that wait for this case.
 * A person decides them here, as in the AI inbox. Nothing changes before that.
 */
export function AIPanel(props: { projectKey: string; number: number; dirty: boolean }) {
  const key = props.projectKey
  const me = useMe()
  const list = useCaseProposals(key, props.number)
  const decide = useDecide(key)
  const [editing, setEditing] = useState<Suggestion | null>(null)
  // A warning about the test code has its own place, with its three answers: the Automation tab of the case.
  const items = (list.data?.items ?? []).filter((s) => s.type !== 'review')
  if (items.length === 0) return null
  // The proposals change the same case, so one decision runs at a time: the clicked button shows
  // the spinner, and the buttons of the other proposals wait.
  const busy = decide.isPending ? decide.variables : undefined
  const isBusy = (s: Suggestion, action: 'accept' | 'reject') => busy?.id === s.id && busy.action === action

  // The same rule as in the AI inbox: a tester decides new cases and failure labels.
  const mayDecide = (s: Suggestion) => canManage(me) || (canWrite(me) && ['case', 'label'].includes(s.type))
  // The promise is used, not the callbacks of mutate: a reject of a draft archives the
  // case, the panel leaves the page, and the callbacks of a part that is gone do not run.
  const act = (s: Suggestion, action: 'accept' | 'reject') =>
    decide
      .mutateAsync({ id: s.id, action })
      .then(() => toast.success(`${action === 'accept' ? 'Accepted' : 'Rejected'}: ${s.title}`))
      .catch((err) => showError(err))

  return (
    <section
      id={panelId}
      tabIndex={-1}
      aria-label="AI suggestions for this case"
      className="flex scroll-mt-4 flex-col gap-3 rounded-xl border border-blue-line bg-blue-faint p-4 outline-none"
    >
      <div className="flex flex-wrap items-center gap-2 text-[13px] text-blue-dark">
        <Sparkles className="size-4" aria-hidden />
        <b className="text-sm font-semibold">The AI suggests</b>
        <span>Nothing changes until you accept.</span>
      </div>
      <ul className="flex flex-col gap-2">
        {items.map((s) => (
          <li key={s.id} className="flex flex-col gap-2 rounded-lg border bg-card p-3">
            <div className="flex flex-wrap items-center gap-2">
              <Pill className="bg-blue-soft text-blue-dark">{kindName[s.kind] ?? s.kind}</Pill>
              {s.confidence !== null && <Pill className="bg-accent text-ink-soft">{s.confidence}% sure</Pill>}
              <span className="text-sm font-semibold">{s.title}</span>
            </div>
            {s.why && <p className="text-[13px] text-ink-soft">{s.why}</p>}
            {s.change.length > 0 && (
              <div className="max-h-56 overflow-auto rounded-lg border bg-surface-soft py-2 text-[13px]">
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
            <div className="flex flex-wrap items-center gap-2">
              <span className="flex-[1_1_220px] text-[13px] text-muted-foreground">{s.after}</span>
              {mayDecide(s) ? (
                <>
                  <Button type="button" variant="outline" size="sm" loading={isBusy(s, 'reject')} disabled={busy !== undefined && !isBusy(s, 'reject')} onClick={() => act(s, 'reject')}>
                    Reject
                  </Button>
                  {s.editable && (
                    <Button type="button" variant="outline" size="sm" disabled={busy !== undefined} onClick={() => setEditing(s)}>
                      Edit first
                    </Button>
                  )}
                  <Button
                    type="button"
                    size="sm"
                    loading={isBusy(s, 'accept')}
                    disabled={(busy !== undefined && !isBusy(s, 'accept')) || (props.dirty && s.type !== 'label')}
                    title={props.dirty && s.type !== 'label' ? 'Save or discard your changes to the case first.' : undefined}
                    onClick={() => act(s, 'accept')}
                  >
                    {s.accept_label}
                  </Button>
                </>
              ) : (
                <span className="text-[13px] text-muted-foreground">A lead or an admin decides this kind.</span>
              )}
            </div>
          </li>
        ))}
      </ul>
      {editing?.editable && <EditFirstDialog projectKey={key} suggestion={editing} start={editing.editable} onClose={() => setEditing(null)} />}
    </section>
  )
}
