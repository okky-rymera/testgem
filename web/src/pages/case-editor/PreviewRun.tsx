import { ChevronLeft, ChevronRight } from 'lucide-react'
import { type KeyboardEvent, useMemo, useRef, useState } from 'react'

import { errorText } from '@/api/client'
import { useCasePreview } from '@/api/hooks'
import type { CaseContent } from '@/api/types'
import { Pill } from '@/components/case-bits'
import { SkeletonBlock, SkeletonLines } from '@/components/Loading'
import { Filled, RunCaseHead, RunPreconditions, RunStepList } from '@/components/RunCase'
import { RunShotDialog } from '@/components/StepImages'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { caseId, priorityName, rowId, rowSummary, stepImageURL } from '@/lib/helpers'
import { CopyIdButton } from '@/components/CopyId'
import { RunDefsContext } from '@/lib/mentions'

/**
 * "Preview run" of the case editor: the draft of the case as a tester sees it in a run, one page for each data row.
 * It uses the parts of the run page, with no marks, no results and no uploads. Nothing is saved.
 */
export function PreviewRunDialog(props: {
  projectKey: string
  /** The case of the editor, null for a new case. */
  number: number | null
  folderId: number | null
  draft: CaseContent
  /** The saved version, 0 for a new case. */
  savedVersion: number
  /** The draft has changes that are not saved. */
  unsaved: boolean
  onClose: () => void
}) {
  const { projectKey: key, draft } = props
  const input = useMemo(() => ({ number: props.number, folder_id: props.folderId, ...draft }), [props.number, props.folderId, draft])
  const preview = useCasePreview(key, input, true)
  const [at, setAt] = useState(0)
  const [viewing, setViewing] = useState<number | null>(null)
  const body = useRef<HTMLDivElement>(null)

  const item = preview.data
  const count = item?.results.length ?? 0
  const row = Math.min(at, Math.max(0, count - 1))
  const result = item?.results[row]
  const many = count > 1
  const rowName = many ? `row ${row + 1}` : 'this case'
  // A value of the data row wins over the default of a shared step parameter.
  const values = { ...item?.defaults, ...result?.values }

  function go(to: number) {
    if (to < 0 || to >= count || to === row) return
    setAt(to)
    body.current?.scrollTo({ top: 0 })
  }

  // ← and → go through the rows. A key of a layer on top (a screenshot, the card of a mention) is not for the rows:
  // React sends the events of its portal here too, so the target must be inside this dialog.
  function onKeyDown(e: KeyboardEvent<HTMLDivElement>) {
    if (e.defaultPrevented || !e.currentTarget.contains(e.target as Node) || viewing !== null) return
    if (e.target instanceof HTMLElement && e.target.closest('input, textarea, select, [contenteditable="true"]')) return
    if (e.key === 'ArrowLeft') go(row - 1)
    else if (e.key === 'ArrowRight') go(row + 1)
    else return
    e.preventDefault()
  }

  // aria-disabled, not disabled: a button at the end of the rows keeps the focus, so the arrow keys still work.
  const edge = 'aria-disabled:pointer-events-none aria-disabled:opacity-50'
  const idText = props.number !== null ? caseId(key, props.number) : 'New case'
  const step = viewing !== null ? item?.steps[viewing - 1] : undefined

  return (
    <Dialog open onOpenChange={(open) => !open && props.onClose()}>
      <DialogContent onKeyDown={onKeyDown} className="flex max-h-[88vh] w-[min(920px,calc(100vw-32px))] max-w-none flex-col gap-0 p-0 sm:max-w-none">
        <DialogHeader className="border-b px-6 pt-5 pb-3 pr-12">
          <DialogTitle className="flex flex-wrap items-center gap-2">
            Preview run
            {props.unsaved && <Pill className="bg-amber-soft text-amber">Unsaved changes</Pill>}
          </DialogTitle>
          <DialogDescription>How a tester sees this case in a run. Nothing is saved.</DialogDescription>
        </DialogHeader>

        <div ref={body} className="flex min-h-0 flex-1 flex-col gap-5 overflow-y-auto px-6 py-5">
          {preview.isPending && (
            <div className="flex flex-col gap-5" aria-label="Loading the preview">
              <SkeletonLines lines={2} label="Loading the case" />
              <SkeletonBlock className="h-20" />
              <SkeletonBlock className="h-48" />
            </div>
          )}
          {preview.isError && (
            <div role="alert" className="flex flex-col items-start gap-3">
              <p className="text-sm leading-normal text-red">The preview cannot show. {errorText(preview.error)}</p>
              <Button type="button" variant="outline" size="sm" loading={preview.isFetching} onClick={() => preview.refetch()}>
                Try again
              </Button>
            </div>
          )}
          {item && result && (
            <RunDefsContext value={item.definitions ?? []}>
              <RunCaseHead
                id={
                  <span className="inline-flex items-center gap-0.5">
                    <span className="font-mono">{idText}</span>
                    {props.number !== null && <CopyIdButton id={idText} className="-my-1 size-5" />}
                  </span>
                }
                meta={`${props.unsaved ? 'Unsaved changes' : `version ${props.savedVersion}`} · ${priorityName[item.priority]} priority`}
                title={item.title || <span className="text-muted-foreground">Untitled case</span>}
              />
              {item.preconditions.length > 0 && (
                <RunPreconditions key={row} projectKey={key} preconditions={item.preconditions} values={values} rowName={rowName} />
              )}
              <RunStepList steps={item.steps} values={values} onOpenExpected={setViewing} />
              {step && (
                <RunShotDialog
                  title={many ? `Step ${viewing} · row ${row + 1}` : `Step ${viewing}`}
                  action={<Filled text={step.action} values={values} />}
                  expected={step.expected ? <Filled text={step.expected} values={values} /> : undefined}
                  expectedImage={step.image ? { image: step.image, src: stepImageURL(key, step.image.id) } : null}
                  files={[]}
                  start={0}
                  onClose={() => setViewing(null)}
                />
              )}
            </RunDefsContext>
          )}
        </div>

        {item && many && (
          <nav aria-label="Data rows" className="flex items-center gap-3 border-t px-6 py-3">
            <Button type="button" variant="outline" size="sm" aria-label="Previous row" aria-disabled={row === 0} className={edge} onClick={() => go(row - 1)}>
              <ChevronLeft aria-hidden />
              Previous
            </Button>
            <span aria-live="polite" className="text-sm font-medium whitespace-nowrap">
              Row {row + 1} of {count}
            </span>
            {props.number !== null && result && result.row_number > 0 && (
              <span className="font-mono text-xs whitespace-nowrap text-muted-foreground">{rowId(key, props.number, result.row_number)}</span>
            )}
            <span className="min-w-0 flex-1 truncate text-[13px] text-muted-foreground" title={rowSummary(item, result!) || undefined}>
              {rowSummary(item, result!) || 'No values'}
            </span>
            <Button type="button" variant="outline" size="sm" aria-label="Next row" aria-disabled={row === count - 1} className={edge} onClick={() => go(row + 1)}>
              Next
              <ChevronRight aria-hidden />
            </Button>
          </nav>
        )}
      </DialogContent>
    </Dialog>
  )
}
