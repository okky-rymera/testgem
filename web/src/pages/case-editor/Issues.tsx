import { X } from 'lucide-react'
import { useState } from 'react'

import { errorText } from '@/api/client'
import { useCaseIssueActions, useCaseIssues } from '@/api/hooks'
import { Pill } from '@/components/case-bits'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'

/** The GitHub issues that a case tests. */
export function Issues(props: { projectKey: string; number: number; readOnly: boolean }) {
  const issues = useCaseIssues(props.projectKey, props.number)
  const { link, unlink } = useCaseIssueActions(props.projectKey, props.number)
  const [text, setText] = useState('')

  // This block is inside the form of the case, and a form cannot be inside a
  // form. So it has no form of its own: the button and the Enter key add the link.
  function add() {
    if (text.trim() !== '' && !link.isPending) link.mutate(text, { onSuccess: () => setText('') })
  }

  return (
    <div className="flex flex-col gap-2">
      {issues.data?.length === 0 && props.readOnly && <p className="text-[13px] text-muted-foreground">No linked issues.</p>}
      {issues.data?.map((i) => (
        <div key={i.number} className="flex flex-wrap items-center gap-2 rounded-lg border px-3 py-2 text-sm">
          <span className="text-[11px] font-semibold tracking-wider text-muted-foreground">GITHUB</span>
          <a href={i.url} target="_blank" rel="noreferrer" className="font-mono text-[13px] text-blue hover:underline">
            #{i.number}
          </a>
          <span className="min-w-0 flex-1 truncate">{i.title}</span>
          <Pill className={i.state === 'open' ? 'bg-green-soft text-green' : 'bg-[#EEEDE8] text-ink-soft'}>{i.state === 'open' ? 'Open' : 'Closed'}</Pill>
          {!props.readOnly && (
            <button type="button" aria-label={`Remove the link to issue ${i.number}`} className="text-muted-foreground hover:text-foreground" onClick={() => unlink.mutate(i.number)}>
              <X className="size-4" aria-hidden />
            </button>
          )}
        </div>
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
          <Button type="button" variant="outline" size="sm" className="h-9" disabled={text.trim() === '' || link.isPending} onClick={add}>
            Add link
          </Button>
        </div>
      )}
      {link.error && <p className="text-[13px] text-red">{errorText(link.error)}</p>}
      {issues.data && issues.data.length > 0 && (
        <p className="text-xs text-muted-foreground">When the text of a linked issue changes, the AI checks this case and puts a proposal in the AI inbox.</p>
      )}
    </div>
  )
}
