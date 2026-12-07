import { useState } from 'react'
import { toast } from 'sonner'

import { errorText } from '@/api/client'
import { useDecide, useStepImageUploading } from '@/api/hooks'
import type { Suggestion, SuggestionEdit } from '@/api/types'
import { Field } from '@/components/Field'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { applyChange, caseId } from '@/lib/helpers'
import { GrowText, StepsEditor } from '@/pages/case-editor/Steps'

/** "Edit first": a person changes the text that the AI proposes for a case, then accepts it. */
export function EditFirstDialog(props: { projectKey: string; suggestion: Suggestion; start: SuggestionEdit; onClose: () => void }) {
  const decide = useDecide(props.projectKey)
  const uploading = useStepImageUploading()
  const [draft, setDraft] = useState<SuggestionEdit>(props.start)
  // The text of the field, with the empty lines that the person types. The edit has one precondition for each line with text.
  const [preText, setPreText] = useState(props.start.preconditions.join('\n'))
  const steps = draft.steps.filter((s) => s.kind === 'shared' || s.action.trim() || s.expected.trim() || s.image)
  // Only a proposal that updates a case opens this dialog, so it has a case number.
  const id = props.suggestion.case_number === null ? 'the case' : caseId(props.projectKey, props.suggestion.case_number)
  return (
    <Dialog open onOpenChange={(open) => !open && props.onClose()}>
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-3xl">
        <DialogHeader>
          <DialogTitle>Edit the proposal for {id}</DialogTitle>
          <DialogDescription>
            This is the text that the AI proposes. Change it, then accept. The case gets one new version with your text. The test data of the case does not change.
          </DialogDescription>
        </DialogHeader>
        <Field id="ef-title" label="Title">
          <Input id="ef-title" value={draft.title} onChange={(e) => setDraft({ ...draft, title: e.target.value })} />
        </Field>
        <div className="flex flex-col gap-1.5">
          <label htmlFor="ef-pre" className="text-[13px] font-medium">
            Preconditions
          </label>
          <span id="ef-pre-hint" className="text-xs text-muted-foreground">
            One state on each line. A precondition that keeps its text keeps its setup steps.
          </span>
          <GrowText
            id="ef-pre"
            aria-describedby="ef-pre-hint"
            className="border-border"
            value={preText}
            onChange={(e) => {
              setPreText(e.target.value)
              setDraft({ ...draft, preconditions: e.target.value.split('\n').map((l) => l.trim()).filter(Boolean) })
            }}
          />
        </div>
        <StepsEditor projectKey={props.projectKey} steps={draft.steps} readOnly={false} onChange={(next) => setDraft((d) => ({ ...d, steps: applyChange(d.steps, next) }))} />
        {decide.isError && (
          <p role="alert" className="text-[13px] text-red">
            {errorText(decide.error)}
          </p>
        )}
        <DialogFooter>
          {uploading && <span className="mr-auto self-center text-xs text-muted-foreground">Wait for the screenshot to upload.</span>}
          <Button type="button" variant="outline" onClick={props.onClose}>
            Cancel
          </Button>
          <Button
            type="button"
            disabled={decide.isPending || uploading || draft.title.trim() === '' || steps.length === 0}
            onClick={() =>
              decide.mutate(
                { id: props.suggestion.id, action: 'accept', edit: { ...draft, steps: steps.map((s) => ({ ...s, shared: null })) } },
                {
                  onSuccess: () => {
                    toast.success(`Updated ${id} with your changes`)
                    props.onClose()
                  },
                },
              )
            }
          >
            Accept with these changes
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
