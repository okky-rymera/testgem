import { ChevronRight, Repeat2, Sparkles, Trash2 } from 'lucide-react'
import { type FormEvent, type ReactNode, type RefObject, useContext, useEffect, useId, useImperativeHandle, useRef, useState } from 'react'
import { Link } from 'react-router'
import { toast } from 'sonner'

import { errorText } from '@/api/client'
import { useAIStatus, useStepSuggestionActions, useStepSuggestions } from '@/api/hooks'
import type { SharedLine, SharedPick, Step } from '@/api/types'
import { MentionProvider, MentionTextarea, TextChips } from '@/components/Mentions'
import { SharedPickerDialog } from '@/components/SharedPicker'
import { OpenImageButton, StepImageDialog, StepImageTool, StepNote } from '@/components/StepImages'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { DragHandle, DropLine, MoveStatus } from '@/components/DragHandle'
import { cn } from '@/lib/utils'
import { addAtEnd, emptyStep, sharedStepOf, stepImageURL, type ListChange } from '@/lib/helpers'
import { MentionContext, MentionInfoContext } from '@/lib/mentions'
import { moveItem, useReorder, withHandlers } from '@/lib/reorder'
import { type useStepImageEditing as UseEditing, useStepImageEditing, type Viewing } from '@/lib/stepImages'

/** A text box that grows with its text. Inside a MentionProvider, "[[" offers the definitions. */
export function GrowText(props: React.ComponentProps<'textarea'>) {
  return (
    <MentionTextarea
      rows={1}
      {...props}
      className={cn(
        'field-sizing-content min-h-9 w-full resize-none rounded-md border border-transparent bg-transparent px-2.5 py-2 text-sm leading-snug',
        'placeholder:text-muted-foreground/70 hover:border-border focus:border-input focus:bg-card focus:outline-2 focus:outline-ring/40',
        'disabled:hover:border-transparent',
        props.className,
      )}
    />
  )
}

/**
 * A shared step in a list of steps: its title (a link to the shared step), its ID, and at the right end of the row
 * a small toggle with the count of its lines. The lines are closed each time the list shows. The row has no version:
 * a case always uses the newest version of a shared step.
 */
function SharedRow(props: {
  projectKey: string
  step: Step
  open: boolean
  onToggle: () => void
  lineImage: (line: SharedLine, title: string, j: number) => ReactNode
}) {
  const { step, open } = props
  const linesId = useId()
  const id = `${props.projectKey}-S${step.shared_number}`
  const title = step.shared?.title ?? 'Shared step'
  const lines = step.shared?.steps ?? []
  const count = `${lines.length} ${lines.length === 1 ? 'step' : 'steps'}`
  // A shared step is for many cases: its lines mention the definitions of the project only.
  const options = useContext(MentionContext)
  const mentions = useContext(MentionInfoContext).project ?? options?.filter((o) => o.level === 'project') ?? null
  return (
    <div className="col-span-1 m-2 flex flex-col gap-1.5 rounded-lg border border-blue-line bg-blue-faint px-3 py-2 sm:col-span-2">
      <div className="flex min-h-7 flex-wrap items-center gap-x-2 gap-y-1 text-[13px]">
        <span className="flex min-w-0 items-start gap-2">
          <Repeat2 className="mt-[3px] size-3.5 flex-none text-blue-dark" aria-hidden />
          <Link to={`/p/${props.projectKey}/shared/${step.shared_number}`} className="font-semibold text-blue-dark hover:underline">
            {title}
          </Link>
        </span>
        <span className="flex flex-auto items-center gap-2 whitespace-nowrap">
          <span className="font-mono text-xs text-muted-foreground">{id}</span>
          {step.shared && (
            <button
              type="button"
              aria-expanded={open}
              aria-controls={linesId}
              aria-label={`${count} of ${id}`}
              onClick={props.onToggle}
              className="ml-auto flex h-6 items-center gap-1 rounded-[5px] pr-1 pl-1.5 text-xs text-muted-foreground transition-colors hover:bg-accent hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none motion-reduce:transition-none"
            >
              {count}
              <ChevronRight className={cn('size-3 transition-transform motion-reduce:transition-none', open && 'rotate-90')} aria-hidden />
            </button>
          )}
        </span>
      </div>
      {/* The list stays in the page while it is closed, so that the toggle always names a list that exists. */}
      {step.shared && (
        <MentionProvider options={mentions}>
          <ol id={linesId} hidden={!open} className="flex list-decimal flex-col gap-1 pl-[42px] text-[13px] text-ink-soft">
            {lines.map((line, j) => (
              <li key={j}>
                <TextChips text={line.action} />
                {line.expected && (
                  <span className="text-muted-foreground">
                    {' '}
                    → <TextChips text={line.expected} />
                  </span>
                )}
                {props.lineImage(line, id, j)}
              </li>
            ))}
          </ol>
        </MentionProvider>
      )}
    </div>
  )
}

export function StepsEditor(props: {
  projectKey: string
  steps: Step[]
  readOnly: boolean
  /** A new list, or a function of the newest list (for a change that ends after a wait). */
  onChange: (next: ListChange<Step>) => void
  /** "Ask AI for steps" for a saved case. unsaved: the case has changes that the AI cannot see yet. */
  ask?: { number: number; unsaved: boolean }
  /**
   * Inside a dialog: the dialog shows the picker "Insert shared steps" in the place of its content and inserts the
   * shared step, because a dialog does not open a second dialog. picking: the picker shows now. insert: the editor
   * puts its insert here, because only the editor knows which step has a screenshot that uploads.
   */
  sharedView?: {
    picking: boolean
    open: () => void
    insert: RefObject<((x: SharedPick) => void) | null>
  }
}) {
  const { steps, onChange, readOnly } = props
  const [picking, setPicking] = useState(false)
  const [asking, setAsking] = useState(false)
  const aiOn = useAIStatus().data?.state !== 'off'
  const canAsk = !readOnly && props.ask !== undefined && aiOn

  // After the picker closes: the focus goes back to "+ Insert shared steps", and a new last step comes into view.
  const listRef = useRef<HTMLDivElement>(null)
  const insertRef = useRef<HTMLButtonElement>(null)
  const viewPicking = props.sharedView?.picking ?? false
  const wasPicking = useRef(viewPicking)
  useEffect(() => {
    if (wasPicking.current && !viewPicking) revealEnd(listRef.current, insertRef.current)
    wasPicking.current = viewPicking
  }, [viewPicking])

  const img = useStepImageEditing({ projectKey: props.projectKey, items: steps, readOnly, onChange })
  const { problems, dropAt, anyUploading } = img
  // The shared step takes the place of an empty last step, but not of one whose screenshot uploads.
  const insertShared = (x: SharedPick) => {
    const busy = img.uploadingNow()
    onChange((cur) => addAtEnd(cur, sharedStepOf(x), busy.has(cur.length - 1)))
  }
  useImperativeHandle(props.sharedView?.insert, () => insertShared)
  const update = (i: number, patch: Partial<Step>) => {
    if (problems[i] && ('action' in patch || 'expected' in patch)) img.setProblem(i, null)
    onChange(steps.map((s, j) => (j === i ? { ...s, ...patch } : s)))
  }
  // A screenshot uploads to the place of its step, so the steps keep their places until it is done.
  const reorder = useReorder({
    count: steps.length,
    disabled: readOnly || anyUploading,
    name: (i) => `step ${i + 1}`,
    onMove: (from, to) => {
      img.clearProblems()
      onChange((cur) => moveItem(cur, from, to))
    },
  })
  const grips = !readOnly && steps.length > 1
  // The open shared step rows, by the step itself: a move and a delete keep the other steps as they are, so the
  // state follows each step, also when a case has the same shared step two times. A list from the server is new.
  const [openRows, setOpenRows] = useState<ReadonlySet<Step>>(() => new Set())
  const toggleRow = (st: Step) =>
    setOpenRows((cur) => {
      const next = new Set(cur)
      if (!next.delete(st)) next.add(st)
      return next
    })
  const setViewing = img.setViewing
  const lineImage = (line: SharedLine, title: string, j: number) =>
    line.image && (
      <OpenImageButton
        small
        label={`Open the screenshot of ${title}, step ${j + 1}`}
        onClick={() => setViewing({ title: `${title} · step ${j + 1} · screenshot`, action: line.action, expected: line.expected, image: line.image! })}
      />
    )

  return (
    <div className="flex flex-col gap-2">
      <div ref={listRef} className="overflow-hidden rounded-xl border">
        <div
          className={cn(
            'hidden border-b bg-surface-soft text-xs font-semibold text-muted-foreground sm:grid [&>span]:px-3 [&>span]:py-2.5',
            readOnly ? 'grid-cols-[44px_1fr_1fr_44px]' : 'grid-cols-[60px_1fr_1fr_72px]',
          )}
        >
          {/* The number of a step in edit is after its handle. */}
          <span className={cn(!readOnly && 'pl-9!')}>#</span>
          <span>Action</span>
          <span>Expected result</span>
          <span />
        </div>
        {steps.length === 0 && <p className="px-4 py-6 text-center text-sm text-muted-foreground">No steps yet.</p>}
        {steps.map((st, i) => (
          <div
            key={i}
            role="group"
            aria-label={`Step ${i + 1}`}
            {...withHandlers(st.kind === 'inline' ? img.dropProps(i) : {}, reorder.itemProps(i))}
            className={cn(
              'group/step relative grid items-start border-b border-line-soft last:border-b-0',
              readOnly ? 'grid-cols-[44px_1fr] sm:grid-cols-[44px_1fr_1fr_44px]' : 'grid-cols-[60px_1fr] sm:grid-cols-[60px_1fr_1fr_72px]',
              dropAt === i && 'rounded-[10px] bg-blue-faint outline-2 -outline-offset-4 outline-blue outline-dashed',
              reorder.dragging === i && 'opacity-50',
            )}
          >
            <DropLine at={reorder.lineAt(i)} />
            {readOnly ? (
              <span className="px-3 py-3.5 text-[13px] text-muted-foreground">{i + 1}</span>
            ) : (
              <span className="flex items-center py-2.5 pl-1 text-[13px] text-muted-foreground">
                {grips ? (
                  <DragHandle
                    reorder={reorder}
                    index={i}
                    label={`Move step ${i + 1}`}
                    className="opacity-0 group-hover/step:opacity-100 group-has-[:focus-visible]/step:opacity-100 [@media(hover:none)]:opacity-100"
                  />
                ) : (
                  <span className="size-7 shrink-0" />
                )}
                <span className="pl-1">{i + 1}</span>
              </span>
            )}
            {st.kind === 'shared' ? (
              <SharedRow projectKey={props.projectKey} step={st} open={openRows.has(st)} onToggle={() => toggleRow(st)} lineImage={lineImage} />
            ) : (
              <>
                <div className="p-1.5">
                  <GrowText
                    aria-label={`Step ${i + 1} action`}
                    placeholder="What to do"
                    value={st.action}
                    disabled={readOnly}
                    onPaste={img.onPaste(i)}
                    onKeyDown={(e) => {
                      // "/" as the first character of an empty action asks the AI for steps.
                      // A "/" inside a text is text, as in "{base_url}/login".
                      if (canAsk && e.key === '/' && st.action === '' && !e.ctrlKey && !e.metaKey && !e.altKey) {
                        e.preventDefault()
                        setAsking(true)
                      }
                    }}
                    onChange={(e) => update(i, { action: e.target.value })}
                  />
                </div>
                <div className="col-start-2 p-1.5 sm:col-start-auto">
                  <GrowText
                    aria-label={`Step ${i + 1} expected result`}
                    placeholder="What must happen"
                    value={st.expected}
                    disabled={readOnly}
                    onPaste={img.onPaste(i)}
                    onChange={(e) => update(i, { expected: e.target.value })}
                  />
                </div>
              </>
            )}
            {readOnly ? (
              st.kind === 'inline' &&
              st.image && (
                <div className="col-start-2 flex justify-end p-2 sm:col-start-auto">
                  <OpenImageButton label={`Open the screenshot of step ${i + 1}`} onClick={() => setViewing({ title: `Step ${i + 1} · screenshot`, action: st.action, expected: st.expected, image: st.image! })} />
                </div>
              )
            ) : (
              <div className="col-start-2 flex justify-end gap-0.5 p-2 text-muted-foreground sm:col-start-auto">
                {st.kind === 'inline' ? (
                  <StepImageTool
                    n={i + 1}
                    image={st.image}
                    uploading={!!img.uploading[i]}
                    onAdd={() => img.pick(i)}
                    onOpen={() => st.image && setViewing({ title: `Step ${i + 1} · screenshot`, action: st.action, expected: st.expected, image: st.image, step: i })}
                  />
                ) : (
                  <span className="size-7 shrink-0" />
                )}
                <IconButton
                  label={`Delete step ${i + 1}`}
                  disabled={anyUploading}
                  onClick={() => {
                    img.clearProblems()
                    onChange(steps.filter((_, j) => j !== i))
                  }}
                >
                  <Trash2 />
                </IconButton>
              </div>
            )}
            {st.kind === 'inline' && <StepNote n={i + 1} drop={dropAt === i} replace={!!st.image} problem={problems[i]} />}
          </div>
        ))}
      </div>
      <MoveStatus text={reorder.liveText} />

      {!readOnly && (
        <div className="flex flex-wrap items-center gap-2">
          <Button type="button" variant="outline" size="sm" onClick={() => onChange([...steps, emptyStep()])}>
            + Add step
          </Button>
          <Button ref={insertRef} type="button" variant="outline" size="sm" onClick={props.sharedView?.open ?? (() => setPicking(true))}>
            + Insert shared steps
          </Button>
          {canAsk && (
            <Button
              type="button"
              variant="outline"
              size="sm"
              className="border-blue-line bg-blue-soft text-blue-dark hover:bg-blue-soft-hover hover:text-blue-dark"
              onClick={() => setAsking(true)}
            >
              <Sparkles aria-hidden /> Ask AI for steps
            </Button>
          )}
          <span className="text-xs text-muted-foreground">
            Write <span className="font-mono">{'{name}'}</span> in a step to use a test data column. Paste or drop a picture on a step to add its screenshot.
            {canAsk && (
              <>
                {' '}
                Type <span className="font-mono">/</span> in an empty action to ask the AI.
              </>
            )}
          </span>
        </div>
      )}

      {props.ask && !readOnly && (
        <SuggestedSteps
          projectKey={props.projectKey}
          number={props.ask.number}
          wait={img.anyUploading}
          onAdd={(lines) => {
            // The steps go in when the server answers, on the newest steps: the person can type during the request.
            const busy = img.uploadingNow()
            onChange((cur) => [
              // The new steps take the place of an empty last step, but not of one whose picture uploads.
              ...cur.filter((s, i) => !(i === cur.length - 1 && s.kind === 'inline' && s.action.trim() === '' && s.expected.trim() === '' && !s.image && !busy.has(i))),
              ...lines.map((l) => ({ ...emptyStep(), action: l.action, expected: l.expected })),
            ])
          }}
        />
      )}
      {asking && props.ask && <AskSteps projectKey={props.projectKey} number={props.ask.number} unsaved={props.ask.unsaved} onClose={() => setAsking(false)} />}

      <input {...img.inputProps} />
      {img.viewing && <ImageView projectKey={props.projectKey} viewing={img.viewing} readOnly={readOnly} img={img} />}

      {picking && (
        <SharedPickerDialog
          projectKey={props.projectKey}
          onClose={() => setPicking(false)}
          onInsert={(x) => {
            insertShared(x)
            setPicking(false)
            // After the dialog gives the focus back.
            requestAnimationFrame(() => revealEnd(listRef.current, insertRef.current))
          }}
        />
      )}
    </div>
  )
}

/** Puts the focus on "+ Insert shared steps", and brings the last step into view. */
function revealEnd(list: HTMLDivElement | null, insert: HTMLButtonElement | null) {
  insert?.focus({ preventScroll: true })
  list?.lastElementChild?.scrollIntoView({ block: 'nearest' })
}

/** The screenshot of a step at full size. Replace and Remove are there while the steps are in edit. */
export function ImageView(props: { projectKey: string; viewing: Viewing; readOnly: boolean; img: ReturnType<typeof UseEditing> }) {
  const { viewing, img } = props
  const at = props.readOnly ? undefined : viewing.step
  return (
    <StepImageDialog
      title={viewing.title}
      action={viewing.action}
      expected={viewing.expected}
      image={viewing.image}
      src={stepImageURL(props.projectKey, viewing.image.id)}
      onClose={() => img.setViewing(null)}
      onReplace={
        at === undefined
          ? undefined
          : () => {
              img.setViewing(null)
              img.pick(at)
            }
      }
      onRemove={at === undefined ? undefined : () => img.remove(at)}
    />
  )
}

/** The dialog of the "/" command: the member says what the new steps must do. */
function AskSteps(props: { projectKey: string; number: number; unsaved: boolean; onClose: () => void }) {
  const { ask } = useStepSuggestionActions(props.projectKey, props.number)
  const [text, setText] = useState('')
  function submit(e: FormEvent) {
    e.preventDefault()
    e.stopPropagation() // this form is inside the form of the case
    ask.mutate(text, {
      onSuccess: (q) => {
        toast.success(q.message)
        props.onClose()
      },
    })
  }
  return (
    <Dialog open onOpenChange={(open) => !open && props.onClose()}>
      <DialogContent className="sm:max-w-md">
        <form onSubmit={submit} className="flex flex-col gap-4">
          <DialogHeader>
            <DialogTitle>Ask AI for steps</DialogTitle>
            <DialogDescription>
              Say what the new steps must do. The AI reads the saved case and the names of its parameters, not its test data rows. You add the steps to the case, or dismiss them.
            </DialogDescription>
          </DialogHeader>
          <textarea
            aria-label="What the steps must do"
            rows={3}
            autoFocus
            value={text}
            onChange={(e) => setText(e.target.value)}
            placeholder="For example: the customer pays with an expired card"
            className="rounded-lg border border-input px-3 py-2 text-sm placeholder:text-muted-foreground/70 focus:outline-2 focus:outline-ring/40"
          />
          {props.unsaved && <p className="text-[13px] text-amber">The case has changes that are not saved. The AI reads the saved case.</p>}
          {ask.isError && (
            <p role="alert" className="text-[13px] text-red">
              {errorText(ask.error)}
            </p>
          )}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={props.onClose}>
              Cancel
            </Button>
            <Button type="submit" disabled={text.trim().length < 5} loading={ask.isPending}>
              Ask the AI
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

/** The steps that the AI wrote. They go into the case only when the person adds them, and saves the case. */
/** wait: a screenshot uploads. The new steps can take the place of the empty last step, so its upload must end first. */
function SuggestedSteps(props: { projectKey: string; number: number; wait: boolean; onAdd: (lines: { action: string; expected: string }[]) => void }) {
  const list = useStepSuggestions(props.projectKey, props.number)
  const { decide } = useStepSuggestionActions(props.projectKey, props.number)
  const items = list.data?.items ?? []
  if (items.length === 0 && !list.data?.waiting) return null
  // One request at a time: each answer is the whole list, so two at once could bring back a decided group.
  // The clicked button shows the spinner; the others wait.
  const busy = decide.isPending ? decide.variables : undefined
  const failed = decide.isError ? decide.variables?.id : undefined
  const isBusy = (id: number, status: 'added' | 'dismissed') => busy?.id === id && busy.status === status
  return (
    <section aria-label="Steps that the AI suggests" className="flex flex-col gap-2 rounded-xl border border-blue-line bg-blue-faint p-3">
      <div className="flex flex-wrap items-center gap-2 text-[13px] text-blue-dark">
        <Sparkles className="size-4" aria-hidden />
        {list.data?.waiting ? <b className="font-semibold">The AI writes steps…</b> : <b className="font-semibold">The AI suggests these steps</b>}
        {items.length > 0 && <span>Nothing is saved until you add the steps and save the case.</span>}
      </div>
      {items.map((g) => (
        <div key={g.id} role="group" aria-label={`Steps for: ${g.request}`} className="flex flex-col gap-2 rounded-lg border bg-card p-3 text-sm">
          <span className="text-[13px] text-muted-foreground">You asked: {g.request}</span>
          <ol className="flex list-decimal flex-col gap-1 pl-5">
            {g.steps.map((l, i) => (
              <li key={i}>
                {l.action}
                {l.expected && <span className="text-muted-foreground"> → {l.expected}</span>}
              </li>
            ))}
          </ol>
          <div className="flex gap-2">
            <Button
              type="button"
              size="sm"
              loading={isBusy(g.id, 'added')}
              disabled={(busy !== undefined && !isBusy(g.id, 'added')) || props.wait}
              onClick={() =>
                decide
                  .mutateAsync({ id: g.id, status: 'added' })
                  .then(() => props.onAdd(g.steps))
                  .catch(() => {}) // the group shows the error
              }
            >
              Add {g.steps.length} {g.steps.length === 1 ? 'step' : 'steps'}
            </Button>
            <Button
              type="button"
              variant="outline"
              size="sm"
              loading={isBusy(g.id, 'dismissed')}
              disabled={busy !== undefined && !isBusy(g.id, 'dismissed')}
              onClick={() => decide.mutate({ id: g.id, status: 'dismissed' })}
            >
              Dismiss
            </Button>
            {props.wait && <span className="self-center text-xs text-muted-foreground">Wait for the screenshot to upload.</span>}
          </div>
          {failed === g.id && (
            <p role="alert" className="text-[13px] text-red">
              {errorText(decide.error)}
            </p>
          )}
        </div>
      ))}
    </section>
  )
}

export function IconButton(props: { label: string; disabled?: boolean; onClick: () => void; children: React.ReactNode }) {
  return (
    <button
      type="button"
      aria-label={props.label}
      title={props.label}
      disabled={props.disabled}
      onClick={props.onClick}
      className="flex size-7 items-center justify-center rounded-md hover:bg-accent hover:text-foreground disabled:opacity-30 disabled:hover:bg-transparent [&_svg]:size-3.5"
    >
      {props.children}
    </button>
  )
}
