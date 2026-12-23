import { Info, Loader2, X } from 'lucide-react'
import { useId, useState } from 'react'
import { toast } from 'sonner'

import { errorText } from '@/api/client'
import { useCaseIssueActions, useCaseIssues } from '@/api/hooks'
import type { CaseIssue } from '@/api/types'
import { SkeletonList } from '@/components/Loading'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { cn } from '@/lib/utils'

/**
 * The GitHub issues that a case tests: a row of chips above the tabs of the
 * case, so it shows on each tab. Closed issues are hidden until a click on "N closed".
 */
export function Issues(props: { projectKey: string; number: number; readOnly: boolean }) {
  const issues = useCaseIssues(props.projectKey, props.number)
  const { link, unlink } = useCaseIssueActions(props.projectKey, props.number)
  const [text, setText] = useState('')
  const [showClosed, setShowClosed] = useState(false)
  const heading = useId()

  // This block is inside the form of the case, and a form cannot be inside a
  // form. So it has no form of its own: the button and the Enter key add the link.
  function add() {
    if (text.trim() === '' || link.isPending) return
    link.mutate(text, {
      onSuccess: (list) => {
        setText('')
        // The answer is the whole list: the new link is the one that was not there before.
        const before = new Set(issues.data?.map((i) => `${i.repo}#${i.number}`))
        const added = list.find((i) => !before.has(`${i.repo}#${i.number}`))
        if (added && added.state !== 'open' && !showClosed) toast.success(`Linked #${added.number}. It is closed, so it is hidden.`)
      },
    })
  }

  const all = issues.data ?? []
  const open = all.filter((i) => i.state === 'open')
  const closed = all.filter((i) => i.state !== 'open')
  const shown = showClosed ? [...open, ...closed] : open
  // The error of a remove names its issue, because its chip is gone or hidden.
  const unlinkError = unlink.isError && unlink.variables ? `Issue #${unlink.variables.number} is still linked. ${errorText(unlink.error)}` : null

  return (
    <section aria-labelledby={heading} className="flex flex-col gap-1">
      <div className="flex items-center gap-1">
        <h2 id={heading} className="text-xs font-medium text-muted-foreground">
          Linked issues
        </h2>
        {all.length > 0 && (
          <Tooltip>
            <TooltipTrigger asChild>
              <button type="button" aria-label="About linked issues" className="text-muted-foreground hover:text-foreground">
                <Info className="size-3.5" aria-hidden />
              </button>
            </TooltipTrigger>
            <TooltipContent side="top" className="max-w-64">
              When the text of a linked issue changes, the AI checks this case and puts a proposal in the AI inbox.
            </TooltipContent>
          </Tooltip>
        )}
      </div>
      <div className="flex flex-wrap items-center gap-2">
        {issues.isPending && <SkeletonList rows={1} row="py-1.5 w-56" className="-mx-2.5" label="Loading the linked issues" />}
        {issues.isError && <p className="text-[13px] text-red">{errorText(issues.error)}</p>}
        {issues.data && props.readOnly && open.length === 0 && (
          <span className="text-[13px] text-muted-foreground">{all.length === 0 ? 'No linked issues.' : 'No open linked issues.'}</span>
        )}
        {shown.map((i) => (
          // One remove at a time: each answer is the whole list, so two at once could bring back a removed link.
          <IssueChip key={`${i.repo}#${i.number}`} issue={i} readOnly={props.readOnly} unlink={unlink} />
        ))}
        {closed.length > 0 && (
          <button
            type="button"
            aria-expanded={showClosed}
            className="text-[13px] text-muted-foreground hover:text-foreground hover:underline"
            onClick={() => setShowClosed((v) => !v)}
          >
            {showClosed ? 'Hide closed' : `${closed.length} closed`}
          </button>
        )}
        {!props.readOnly && (
          <div className="flex w-full max-w-96 min-w-0 items-center gap-2 sm:w-auto">
            <Input
              aria-label="Issue to link"
              placeholder="Paste a GitHub issue link, or type #12"
              className="h-8 w-72 min-w-0 shrink"
              value={text}
              onChange={(e) => setText(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter') {
                  e.preventDefault() // do not save the case
                  add()
                }
              }}
            />
            <Button type="button" variant="outline" size="sm" disabled={text.trim() === ''} loading={link.isPending} onClick={add}>
              Add link
            </Button>
          </div>
        )}
      </div>
      {link.error && <p className="text-[13px] text-red">{errorText(link.error)}</p>}
      {unlinkError && (
        <p role="alert" className="text-[13px] text-red">
          {unlinkError}
        </p>
      )}
    </section>
  )
}

type UnlinkMutation = ReturnType<typeof useCaseIssueActions>['unlink']

/** One linked issue: its state as a dot, its number and title as a link, and the remove button. */
function IssueChip(props: { issue: CaseIssue; readOnly: boolean; unlink: UnlinkMutation }) {
  const i = props.issue
  const { unlink } = props
  const isOpen = i.state === 'open'
  const removing = unlink.isPending && unlink.variables?.repo === i.repo && unlink.variables?.number === i.number
  return (
    <span
      role="group"
      aria-label={`Issue ${i.number}`}
      className={cn('inline-flex h-7 max-w-full items-center gap-1.5 rounded-full border pr-2 pl-2.5 text-[13px]', !isOpen && 'bg-surface-soft text-muted-foreground')}
    >
      <span className={cn('size-2 shrink-0 rounded-full', isOpen ? 'bg-green' : 'bg-muted-foreground')} aria-hidden />
      <a
        href={i.url}
        target="_blank"
        rel="noreferrer"
        title={`${i.title}${isOpen ? '' : ' · Closed'}`}
        className="inline-flex min-w-0 items-center gap-1.5 hover:underline"
      >
        <span className={cn('font-mono', isOpen ? 'text-blue' : 'text-muted-foreground')}>#{i.number}</span>
        <span className="max-w-64 truncate">{i.title}</span>
        {!isOpen && <span className="sr-only">(closed)</span>}
      </a>
      {!props.readOnly && (
        <button
          type="button"
          aria-label={`Remove the link to issue ${i.number}`}
          aria-busy={removing || undefined}
          disabled={unlink.isPending && !removing}
          className="-mr-0.5 rounded-full text-muted-foreground hover:text-foreground disabled:opacity-50"
          onClick={() => {
            if (!unlink.isPending) unlink.mutate(i)
          }}
        >
          {removing ? <Loader2 className="size-3.5 animate-spin motion-reduce:animate-none" aria-hidden /> : <X className="size-3.5" aria-hidden />}
        </button>
      )}
    </span>
  )
}
