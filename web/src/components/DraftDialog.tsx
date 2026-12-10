import { Sparkles } from 'lucide-react'
import { type FormEvent, useState } from 'react'
import { Link } from 'react-router'
import { toast } from 'sonner'

import { ApiError } from '@/api/client'
import { useDraftWithAI } from '@/api/hooks'
import { Field } from '@/components/Field'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'

/** Asks the AI to draft test cases from a pasted text or from a GitHub issue. */
/** issue: the dialog starts on "From a GitHub issue", with this issue filled in. */
export function DraftDialog(props: { projectKey: string; folderId: number | null; issue?: string; onClose: () => void }) {
  const draft = useDraftWithAI(props.projectKey)
  const [from, setFrom] = useState(props.issue ? 'issue' : 'text')
  const [text, setText] = useState('')
  const [issue, setIssue] = useState(props.issue ?? '')
  const error = draft.error instanceof ApiError ? draft.error : null

  function submit(e: FormEvent) {
    e.preventDefault()
    e.stopPropagation() // the dialog can be inside the form of a case
    draft.mutate(
      { text: from === 'text' ? text : '', issue: from === 'issue' ? issue : '', folder_id: props.folderId },
      {
        onSuccess: (r) => {
          toast.success(r.message)
          props.onClose()
        },
      },
    )
  }

  return (
    <Dialog open onOpenChange={(open) => !open && props.onClose()}>
      <DialogContent className="sm:max-w-xl">
        <form onSubmit={submit} className="flex flex-col gap-4">
          <DialogHeader>
            <DialogTitle className="flex items-center gap-2">
              <Sparkles className="size-4 text-blue-dark" aria-hidden /> Draft cases with AI
            </DialogTitle>
            <DialogDescription>
              The AI writes one case for each behavior it finds. The drafts wait in the{' '}
              <Link to={`/p/${props.projectKey}/inbox`} className="text-blue hover:underline">
                AI inbox
              </Link>{' '}
              until someone accepts them.
            </DialogDescription>
          </DialogHeader>
          <Tabs value={from} onValueChange={setFrom}>
            <TabsList>
              <TabsTrigger value="text">From a text</TabsTrigger>
              <TabsTrigger value="issue">From a GitHub issue</TabsTrigger>
            </TabsList>
            <TabsContent value="text" className="pt-3">
              <Field id="dtext" label="Story or feature description" error={error?.field === 'text' ? error.message : undefined}>
                <textarea
                  id="dtext"
                  rows={8}
                  value={text}
                  onChange={(e) => setText(e.target.value)}
                  placeholder="Paste a user story, acceptance criteria or a feature description."
                  className="rounded-lg border border-input px-3 py-2 text-sm placeholder:text-muted-foreground/70 focus:outline-2 focus:outline-ring/40"
                />
              </Field>
            </TabsContent>
            <TabsContent value="issue" className="pt-3">
              <Field id="dissue" label="Issue" hint="The number or the address of an issue in the repository of this project." error={error?.field === 'issue' ? error.message : undefined}>
                <Input id="dissue" value={issue} onChange={(e) => setIssue(e.target.value)} placeholder="#128" />
              </Field>
            </TabsContent>
          </Tabs>
          {error && !error.field && (
            <p role="alert" className="rounded-lg bg-red-soft px-3 py-2 text-[13px] text-red">
              {error.message}
            </p>
          )}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={props.onClose}>
              Cancel
            </Button>
            <Button type="submit" loading={draft.isPending} disabled={from === 'text' ? text.trim() === '' : issue.trim() === ''}>
              Draft cases
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
