import { Loader2 } from 'lucide-react'
import { type FormEvent, useEffect, useState } from 'react'
import { toast } from 'sonner'

import { errorText } from '@/api/client'
import { useFailureActions } from '@/api/hooks'
import { Field } from '@/components/Field'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'

/** Drafts a bug report for a failed result and files it as a GitHub issue. */
export function BugDialog(props: { projectKey: string; run: number; resultId: number; onClose: () => void }) {
  const { draftBug, fileBug } = useFailureActions(props.projectKey, props.run)
  const [title, setTitle] = useState('')
  const [body, setBody] = useState('')
  const [byAI, setByAI] = useState(false)

  const { mutate: makeDraft } = draftBug
  useEffect(() => {
    makeDraft(props.resultId, {
      onSuccess: (d) => {
        setTitle(d.title)
        setBody(d.body)
        setByAI(d.by_ai)
      },
    })
  }, [makeDraft, props.resultId])

  function submit(e: FormEvent) {
    e.preventDefault()
    if (fileBug.isPending) return
    fileBug
      .mutateAsync({ id: props.resultId, title, body, by_ai: byAI })
      .then(() => {
        toast.success('The bug is filed on GitHub')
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
            <DialogTitle>File a bug</DialogTitle>
            <DialogDescription className={draftBug.isPending ? 'flex items-center gap-2' : undefined} role={draftBug.isPending ? 'status' : undefined}>
              {draftBug.isPending && <Loader2 aria-hidden className="size-3.5 shrink-0 animate-spin motion-reduce:animate-none" />}
              {draftBug.isPending
                ? 'Writing the bug report…'
                : byAI
                  ? 'The AI wrote this report from the steps, the test data and the result. Check it, then file it. Secret test data is not in it.'
                  : 'testgem filled in the facts of the failed test. Secret test data is not in it.'}
            </DialogDescription>
          </DialogHeader>
          {draftBug.error && <p className="text-[13px] text-red">{errorText(draftBug.error)}</p>}
          <Field id="bugtitle" label="Title">
            <Input id="bugtitle" value={title} disabled={draftBug.isPending} onChange={(e) => setTitle(e.target.value)} />
          </Field>
          <Field id="bugbody" label="Description (Markdown)">
            <textarea
              id="bugbody"
              rows={14}
              value={body}
              disabled={draftBug.isPending}
              onChange={(e) => setBody(e.target.value)}
              className="rounded-lg border border-input px-3 py-2 font-mono text-[13px] focus:outline-2 focus:outline-ring/40 disabled:bg-muted"
            />
          </Field>
          {fileBug.error && (
            <p role="alert" className="rounded-lg bg-red-soft px-3 py-2 text-[13px] text-red">
              {errorText(fileBug.error)}
            </p>
          )}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={props.onClose}>
              Cancel
            </Button>
            <Button type="submit" loading={fileBug.isPending} disabled={draftBug.isPending || title.trim() === ''}>
              Create GitHub issue
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
