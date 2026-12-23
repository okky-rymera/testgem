import { Ban, ChevronRight, CircleMinus, Ellipsis, Loader2, Sparkles, TriangleAlert, UserX } from 'lucide-react'
import { type FormEvent, type ReactNode, useEffect, useId, useMemo, useState } from 'react'
import { toast } from 'sonner'

import { errorText } from '@/api/client'
import { canManage, canWrite, useAIStatus, useCodeReview, useCodeUpdate, useMe, useProject } from '@/api/hooks'
import type { CaseCode, CodeFinding } from '@/api/types'
import { Field } from '@/components/Field'
import { RepoStatus } from '@/components/GitHubNotice'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import { caseId, lineDiff, showError } from '@/lib/helpers'
import { cn } from '@/lib/utils'

// The parts that show a changed test and what a person does with it. The Automation tab of a case, the AI
// inbox and the list of checks of the Automation page use them.

const findingIcon: Record<string, ReactNode> = {
  skip: <Ban className="mt-0.5 size-3.5 shrink-0" aria-hidden />,
  check_gone: <CircleMinus className="mt-0.5 size-3.5 shrink-0" aria-hidden />,
  step_gone: <CircleMinus className="mt-0.5 size-3.5 shrink-0" aria-hidden />,
  not_ok: <UserX className="mt-0.5 size-3.5 shrink-0" aria-hidden />,
  ai: <Sparkles className="mt-0.5 size-3.5 shrink-0" aria-hidden />,
}

/** Why a person must look at a test: one line for each finding. */
export function CodeFindings({ findings, label = 'Why a person must look' }: { findings: CodeFinding[]; label?: string }) {
  if (findings.length === 0) return null
  return (
    <ul aria-label={label} className="flex flex-col gap-1.5 text-[13px] leading-normal">
      {findings.map((f, i) => (
        <li key={i} className="flex items-start gap-2">
          <span className="text-amber">{findingIcon[f.kind] ?? <TriangleAlert className="mt-0.5 size-3.5 shrink-0" aria-hidden />}</span>
          <span className="min-w-0 break-words">
            {f.step > 0 && `Step ${f.step}: `}
            {f.text}
          </span>
        </li>
      ))}
    </ul>
  )
}

/**
 * The change of a test: the lines that went away in red, the new lines in green, the other lines as they
 * are. With no old code, it shows the code now.
 */
export function CodeDiff({ oldCode, newCode, label }: { oldCode: string; newCode: string; label: string }) {
  const lines = useMemo(() => (oldCode === '' ? newCode.replace(/\n+$/, '').split('\n').map((text) => ({ op: 'same' as const, text })) : lineDiff(oldCode, newCode)), [oldCode, newCode])
  return (
    <div role="group" aria-label={label} className="overflow-x-auto rounded-[10px] border bg-surface-soft py-2 font-mono text-[13px] leading-relaxed">
      <div className="w-max min-w-full">
        {lines.map((l, i) => (
          <div key={i} className={cn('flex gap-2 px-3 whitespace-pre', l.op === 'add' && 'bg-green-soft text-green', l.op === 'del' && 'bg-red-soft text-red')}>
            <span aria-hidden className="w-3 shrink-0 select-none">
              {l.op === 'add' ? '+' : l.op === 'del' ? '−' : ''}
            </span>
            <span className="sr-only">{l.op === 'add' ? 'Added: ' : l.op === 'del' ? 'Removed: ' : ''}</span>
            <span>{l.text || ' '}</span>
          </div>
        ))}
      </div>
    </div>
  )
}

/** "Show the change": a line that opens the compare of the approved code with the code now. */
export function CodeChange({ oldCode, newCode, startOpen = false }: { oldCode: string; newCode: string; startOpen?: boolean }) {
  const [open, setOpen] = useState(startOpen)
  const id = useId()
  if (oldCode === '' || oldCode === newCode) return null
  return (
    <div className="flex flex-col gap-2">
      <button
        type="button"
        aria-expanded={open}
        aria-controls={id}
        onClick={() => setOpen(!open)}
        className="-ml-1.5 flex h-7 w-fit items-center gap-1.5 rounded-md px-1.5 text-[13px] text-ink-soft transition-colors hover:bg-accent hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
      >
        <ChevronRight className={cn('size-3.5 transition-transform', open && 'rotate-90')} aria-hidden />
        {open ? 'Hide the change' : 'Show the change'}
      </button>
      {open && (
        <div id={id} className="flex flex-col gap-1.5">
          <p className="text-xs text-muted-foreground">The approved test compared with the test now: red lines went away, green lines are new.</p>
          <CodeDiff oldCode={oldCode} newCode={newCode} label="Change of the test" />
        </div>
      )}
    </div>
  )
}

/**
 * What a person does with a test that does not follow its case. The question is which side is right: the guide
 * (raise an issue to change the test) or the test (update the guide from the code). "This is fine" is the rare
 * answer, in the menu. Each answer has its own request, and the others are off while one runs.
 */
export function ReviewActions({ projectKey, number, c, dirty = false }: { projectKey: string; number: number; c: CaseCode; dirty?: boolean }) {
  const me = useMe()
  const aiOn = useAIStatus().data?.state !== 'off'
  const update = useCodeUpdate(projectKey, number, c.test_id)
  const { accept } = useCodeReview(projectKey, number, c.test_id)
  const [issue, setIssue] = useState(false)
  if (!canWrite(me)) return null
  const id = caseId(projectKey, number)
  // The promise, not the callbacks of mutate: the part can leave the page when the request is done.
  const ask = () => update.mutateAsync().then((q) => toast.success(q.message), showError)
  const fine = () => accept.mutateAsync(c.review_rev).then(() => toast.success(`The test of ${id} is approved as it is`), showError)
  return (
    <div role="group" aria-label={`Which one is right: the guide or the test of ${id}?`} className="flex flex-col gap-2">
      {/* With no AI there is one answer, so there is no question. */}
      {aiOn && <p className="text-[13px] font-semibold">Which one is right?</p>}
      <div className="flex flex-wrap items-center gap-2">
        <Button
          type="button"
          variant="outline"
          size="sm"
          aria-label={`The guide: raise ${c.issue_url ? 'another' : 'an'} issue for the test of ${id}`}
          disabled={update.isPending || accept.isPending}
          onClick={() => setIssue(true)}
        >
          The guide: raise {c.issue_url ? 'another' : 'an'} issue
        </Button>
        {aiOn && (
          <Button type="button" variant="outline" size="sm" aria-label={`The test: update the guide of ${id}`} disabled={dirty || accept.isPending} loading={update.isPending} onClick={() => void ask()}>
            <Sparkles aria-hidden /> The test: update the guide
          </Button>
        )}
        {canManage(me) && (
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button type="button" variant="ghost" size="icon-sm" aria-label={`More answers for the test of ${id}`} disabled={update.isPending} loading={accept.isPending}>
                <Ellipsis aria-hidden />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="start">
              <DropdownMenuItem onSelect={() => void fine()}>This is fine: keep both as they are</DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        )}
      </div>
      {dirty && aiOn && <p className="text-xs text-muted-foreground">To update the guide, save the case first: the AI reads the saved case.</p>}
      {issue && <CodeIssueDialog projectKey={projectKey} number={number} test={c.test_id} onClose={() => setIssue(false)} />}
    </div>
  )
}

/** Writes a GitHub issue that asks to change the test of a case, and files it. The person can change the text first. */
function CodeIssueDialog(props: { projectKey: string; number: number; test: number; onClose: () => void }) {
  const { draftIssue, fileIssue } = useCodeReview(props.projectKey, props.number, props.test)
  const project = useProject(props.projectKey).data
  const [title, setTitle] = useState('')
  const [body, setBody] = useState('')

  const { mutate: makeDraft } = draftIssue
  useEffect(() => {
    makeDraft(undefined, {
      onSuccess: (d) => {
        setTitle(d.title)
        setBody(d.body)
      },
    })
  }, [makeDraft])

  // What stops the issue before the click: no repository, or GitHub cannot be reached with the token.
  const access = project?.repo_access ?? null
  const noRepo = project !== undefined && project.repo_url === ''
  const blocked = noRepo || (access !== null && ['no_token', 'refused', 'unseen', 'bad_address'].includes(access.state))

  function submit(e: FormEvent) {
    e.preventDefault()
    if (fileIssue.isPending) return
    fileIssue
      .mutateAsync({ title, body })
      .then(() => {
        toast.success('The issue is on GitHub')
        props.onClose()
      })
      // The message shows in the dialog.
      .catch(() => {})
  }

  return (
    <Dialog open onOpenChange={(open) => !open && props.onClose()}>
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-2xl">
        <form onSubmit={submit} className="flex flex-col gap-4">
          <DialogHeader>
            <DialogTitle>Raise an issue</DialogTitle>
            <DialogDescription className={draftIssue.isPending ? 'flex items-center gap-2' : undefined} role={draftIssue.isPending ? 'status' : undefined}>
              {draftIssue.isPending && <Loader2 aria-hidden className="size-3.5 shrink-0 animate-spin motion-reduce:animate-none" />}
              {draftIssue.isPending
                ? 'Writing the issue…'
                : 'testgem filled in what it found and what the case says. Check it, then create the issue. Secret test data is not in it. The case stays "Drifted" until the test changes.'}
            </DialogDescription>
          </DialogHeader>
          {draftIssue.error && <p className="text-[13px] text-red">{errorText(draftIssue.error)}</p>}
          {noRepo && (
            <p role="status" className="text-[13px] text-amber">
              This project has no GitHub repository. A lead or an admin adds it in the project settings.
            </p>
          )}
          {!noRepo && blocked && <RepoStatus id="issue-access" access={access} checking={false} fresh={false} />}
          <Field id="issuetitle" label="Title">
            <Input id="issuetitle" value={title} disabled={draftIssue.isPending} onChange={(e) => setTitle(e.target.value)} />
          </Field>
          <Field id="issuebody" label="Description (Markdown)">
            <textarea
              id="issuebody"
              rows={14}
              value={body}
              disabled={draftIssue.isPending}
              onChange={(e) => setBody(e.target.value)}
              className="rounded-lg border border-input px-3 py-2 font-mono text-[13px] focus:outline-2 focus:outline-ring/40 disabled:bg-muted"
            />
          </Field>
          {fileIssue.error && (
            <p role="alert" className="rounded-lg bg-red-soft px-3 py-2 text-[13px] text-red">
              {errorText(fileIssue.error)}
            </p>
          )}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={props.onClose}>
              Cancel
            </Button>
            <Button type="submit" loading={fileIssue.isPending} disabled={draftIssue.isPending || blocked || title.trim() === ''}>
              Create GitHub issue
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
