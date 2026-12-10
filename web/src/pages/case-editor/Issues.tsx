import { Loader2, Sparkles, X } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'

import { errorText } from '@/api/client'
import { useAIStatus, useCaseIssueActions, useCaseIssues } from '@/api/hooks'
import type { CaseIssue } from '@/api/types'
import { Pill } from '@/components/case-bits'
import { SkeletonList } from '@/components/Loading'
import { DraftDialog } from '@/components/DraftDialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { cn } from '@/lib/utils'
import { ago } from '@/lib/helpers'

/** The GitHub issues that a case tests. */
export function Issues(props: { projectKey: string; number: number; readOnly: boolean }) {
  const issues = useCaseIssues(props.projectKey, props.number)
  const { link, unlink } = useCaseIssueActions(props.projectKey, props.number)
  const aiOn = useAIStatus().data?.state !== 'off'
  // The issue number for the draft dialog, or null.
  const [drafting, setDrafting] = useState<string | null>(null)
  const [text, setText] = useState('')

  // This block is inside the form of the case, and a form cannot be inside a
  // form. So it has no form of its own: the button and the Enter key add the link.
  function add() {
    if (text.trim() !== '' && !link.isPending) link.mutate(text, { onSuccess: () => setText('') })
  }

  return (
    <div className="flex flex-col gap-2">
      {issues.isPending && <SkeletonList rows={2} row="py-3" className="gap-2" label="Loading the linked issues" />}
      {issues.isError && <p className="text-[13px] text-red">{errorText(issues.error)}</p>}
      {issues.data?.length === 0 && props.readOnly && <p className="text-[13px] text-muted-foreground">No linked issues.</p>}
      {issues.data?.map((i) => (
        <IssueRow
          key={`${i.repo}#${i.number}`}
          projectKey={props.projectKey}
          number={props.number}
          issue={i}
          readOnly={props.readOnly}
          aiOn={aiOn}
          // One remove at a time: each answer is the whole list, so two at once could bring back a removed link.
          unlink={unlink}
          onDraft={() => setDrafting(String(i.number))}
        />
      ))}
      {!props.readOnly && (
        <div className="flex flex-wrap gap-2">
          <Input
            aria-label="Issue to link"
            placeholder="Paste a GitHub issue link, or type #12"
            className="h-9 max-w-sm flex-1"
            value={text}
            onChange={(e) => setText(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') {
                e.preventDefault() // do not save the case
                add()
              }
            }}
          />
          <Button type="button" variant="outline" size="sm" className="h-9" disabled={text.trim() === ''} loading={link.isPending} onClick={add}>
            Add link
          </Button>
        </div>
      )}
      {link.error && <p className="text-[13px] text-red">{errorText(link.error)}</p>}
      {issues.data && issues.data.length > 0 && (
        <p className="text-xs text-muted-foreground">When the text of a linked issue changes, the AI checks this case and puts a proposal in the AI inbox.</p>
      )}
      {drafting && <DraftDialog projectKey={props.projectKey} folderId={null} issue={`#${drafting}`} onClose={() => setDrafting(null)} />}
    </div>
  )
}

type UnlinkMutation = ReturnType<typeof useCaseIssueActions>['unlink']

/** One linked issue. "Check acceptance criteria" has its own request, so its spinner and its error stay on this issue. */
function IssueRow(props: { projectKey: string; number: number; issue: CaseIssue; readOnly: boolean; aiOn: boolean; unlink: UnlinkMutation; onDraft: () => void }) {
  const i = props.issue
  const { check } = useCaseIssueActions(props.projectKey, props.number)
  const { unlink } = props
  const mine = unlink.variables?.repo === i.repo && unlink.variables?.number === i.number
  const removing = unlink.isPending && mine
  const error = check.error ?? (unlink.isError && mine ? unlink.error : null)
  return (
    <div role="group" aria-label={`Issue ${i.number}`} className="flex flex-col rounded-lg border text-sm">
      <div className="flex flex-wrap items-center gap-2 px-3 py-2">
        <span className="text-[11px] font-semibold tracking-wider text-muted-foreground">GITHUB</span>
        <a href={i.url} target="_blank" rel="noreferrer" className="font-mono text-[13px] text-blue hover:underline">
          #{i.number}
        </a>
        <span className="min-w-0 flex-1 truncate">{i.title}</span>
        <Pill className={i.state === 'open' ? 'bg-green-soft text-green' : 'bg-accent text-ink-soft'}>{i.state === 'open' ? 'Open' : 'Closed'}</Pill>
        {!props.readOnly && props.aiOn && (
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={i.checking}
            loading={check.isPending}
            title="The AI reads the acceptance criteria of the issue, and says which step of this case covers each one."
            onClick={() => check.mutate(i, { onSuccess: (q) => toast.success(q.message) })}
          >
            <Sparkles aria-hidden /> {i.checking ? 'The AI reads the issue…' : i.criteria ? 'Check again' : 'Check acceptance criteria'}
          </Button>
        )}
        {!props.readOnly && (
          <button
            type="button"
            aria-label={`Remove the link to issue ${i.number}`}
            aria-busy={removing || undefined}
            disabled={unlink.isPending && !removing}
            className="text-muted-foreground hover:text-foreground disabled:opacity-50"
            onClick={() => {
              if (!unlink.isPending) unlink.mutate(i)
            }}
          >
            {removing ? <Loader2 className="size-4 animate-spin motion-reduce:animate-none" aria-hidden /> : <X className="size-4" aria-hidden />}
          </button>
        )}
      </div>
      {i.criteria && (
        <div className="flex flex-col gap-2 border-t bg-surface-soft px-3 py-2.5">
          <span className="text-xs font-medium text-muted-foreground">
            {i.criteria.length === 0
              ? 'The AI found no acceptance criteria in this issue.'
              : `The AI read ${i.criteria.length} acceptance ${i.criteria.length === 1 ? 'criterion' : 'criteria'}${i.checked_at ? ` · ${ago(i.checked_at)}` : ''}`}
          </span>
          <ul aria-label={`Acceptance criteria of issue ${i.number}`} className="flex flex-col gap-1.5">
            {i.criteria.map((c, n) => (
              <li key={n} className="flex items-start gap-2 text-[13px]">
                <span className={cn('mt-1.5 size-2 shrink-0 rounded-full', c.step > 0 ? 'bg-green' : 'bg-amber')} aria-hidden />
                <span>
                  {c.text}{' '}
                  <span className={c.step > 0 ? 'text-muted-foreground' : 'text-amber'}>
                    · {c.step > 0 ? `this case, step ${c.step}` : 'no step of this case covers it'}
                    {c.note && ` · ${c.note}`}
                  </span>
                </span>
              </li>
            ))}
          </ul>
          {i.stale && <p className="text-[13px] text-amber">The case or the issue changed after this check. Check again to see the state of today.</p>}
          {!props.readOnly && i.criteria.some((c) => c.step === 0) && (
            <div>
              <Button type="button" variant="outline" size="sm" onClick={props.onDraft}>
                Draft cases for #{i.number} with AI
              </Button>
            </div>
          )}
        </div>
      )}
      {error && (
        <p role="alert" className="border-t px-3 py-2 text-[13px] text-red">
          {errorText(error)}
        </p>
      )}
    </div>
  )
}
