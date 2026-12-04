import { ArrowDown, ArrowUp, Repeat2, Sparkles, Trash2 } from 'lucide-react'
import { type FormEvent, useState } from 'react'
import { Link } from 'react-router'
import { toast } from 'sonner'

import { errorText } from '@/api/client'
import { useAIStatus, useSharedList, useStepSuggestionActions, useStepSuggestions } from '@/api/hooks'
import type { SharedLine, Step } from '@/api/types'
import { OpenImageButton, StepImageDialog, StepImageTool, StepNote } from '@/components/StepImages'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { cn } from '@/lib/utils'
import { emptyStep, type ListChange, stepImageURL } from '@/lib/helpers'
import { type useStepImageEditing as UseEditing, useStepImageEditing, type Viewing } from '@/lib/stepImages'

/** A text box that grows with its text. */
export function GrowText(props: React.ComponentProps<'textarea'>) {
  return (
    <textarea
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

export function StepsEditor(props: {
  projectKey: string
  steps: Step[]
  readOnly: boolean
  /** A new list, or a function of the newest list (for a change that ends after a wait). */
  onChange: (next: ListChange<Step>) => void
  /** "Ask AI for steps" for a saved case. unsaved: the case has changes that the AI cannot see yet. */
  ask?: { number: number; unsaved: boolean }
  /** Inside a dialog: "Insert shared steps" is a menu, because a dialog does not open a second dialog. */
  inDialog?: boolean
}) {
  const { steps, onChange, readOnly } = props
  const [picking, setPicking] = useState(false)
  const [asking, setAsking] = useState(false)
  const aiOn = useAIStatus().data?.state !== 'off'
  const canAsk = !readOnly && props.ask !== undefined && aiOn

  const img = useStepImageEditing({ projectKey: props.projectKey, items: steps, readOnly, onChange })
  const { problems, dropAt, anyUploading } = img
  const update = (i: number, patch: Partial<Step>) => {
    if (problems[i] && ('action' in patch || 'expected' in patch)) img.setProblem(i, null)
    onChange(steps.map((s, j) => (j === i ? { ...s, ...patch } : s)))
  }
  const move = (i: number, by: number) => {
    const next = [...steps]
    ;[next[i], next[i + by]] = [next[i + by], next[i]]
    img.clearProblems()
    onChange(next)
  }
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
      <div className="overflow-hidden rounded-xl border">
        <div
          className={cn(
            'hidden border-b bg-surface-soft text-xs font-semibold text-muted-foreground sm:grid [&>span]:px-3 [&>span]:py-2.5',
            readOnly ? 'grid-cols-[44px_1fr_1fr_44px]' : 'grid-cols-[44px_1fr_1fr_128px]',
          )}
        >
          <span>#</span>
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
            {...(st.kind === 'inline' ? img.dropProps(i) : {})}
            className={cn(
              'grid grid-cols-[44px_1fr] items-start border-b border-line-soft last:border-b-0',
              readOnly ? 'sm:grid-cols-[44px_1fr_1fr_44px]' : 'sm:grid-cols-[44px_1fr_1fr_128px]',
              dropAt === i && 'rounded-[10px] bg-blue-faint outline-2 -outline-offset-4 outline-blue outline-dashed',
            )}
          >
            <span className="px-3 py-3.5 text-[13px] text-muted-foreground">{i + 1}</span>
            {st.kind === 'shared' ? (
              <div className="col-span-1 m-2 flex flex-col gap-1.5 rounded-lg border border-blue-line bg-blue-faint px-3 py-2.5 sm:col-span-2">
                <div className="flex flex-wrap items-center gap-2 text-[13px]">
                  <Repeat2 className="size-3.5 text-blue-dark" aria-hidden />
                  <Link to={`/p/${props.projectKey}/shared/${st.shared_number}`} className="font-semibold text-blue-dark hover:underline">
                    {st.shared?.title ?? 'Shared step'}
                  </Link>
                  <span className="font-mono text-xs text-muted-foreground">
                    {props.projectKey}-S{st.shared_number}
                    {st.shared && ` · version ${st.shared.version}`}
                  </span>
                </div>
                {st.shared && (
                  <ol className="flex list-decimal flex-col gap-1 pl-5 text-[13px] text-ink-soft">
                    {st.shared.steps.map((line, j) => (
                      <li key={j}>
                        {line.action}
                        {line.expected && <span className="text-muted-foreground"> → {line.expected}</span>}
                        {lineImage(line, `${props.projectKey}-S${st.shared_number}`, j)}
                      </li>
                    ))}
                  </ol>
                )}
              </div>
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
                <IconButton label={`Move step ${i + 1} up`} disabled={i === 0 || anyUploading} onClick={() => move(i, -1)}>
                  <ArrowUp />
                </IconButton>
                <IconButton label={`Move step ${i + 1} down`} disabled={i === steps.length - 1 || anyUploading} onClick={() => move(i, 1)}>
                  <ArrowDown />
                </IconButton>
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

      {!readOnly && (
        <div className="flex flex-wrap items-center gap-2">
          <Button type="button" variant="outline" size="sm" onClick={() => onChange([...steps, emptyStep()])}>
            + Add step
          </Button>
          {props.inDialog ? (
            <SharedMenu projectKey={props.projectKey} onPick={(number, title) => onChange([...steps, sharedStep(number, title)])} />
          ) : (
            <Button type="button" variant="outline" size="sm" onClick={() => setPicking(true)}>
              + Insert shared steps
            </Button>
          )}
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
        <SharedPicker
          projectKey={props.projectKey}
          onClose={() => setPicking(false)}
          onPick={(number, title) => {
            onChange([...steps, sharedStep(number, title)])
            setPicking(false)
          }}
        />
      )}
    </div>
  )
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
            <Button type="submit" disabled={text.trim().length < 5 || ask.isPending}>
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
              disabled={decide.isPending || props.wait}
              onClick={() =>
                decide
                  .mutateAsync({ id: g.id, status: 'added' })
                  .then(() => props.onAdd(g.steps))
                  .catch((err) => toast.error(errorText(err)))
              }
            >
              Add {g.steps.length} {g.steps.length === 1 ? 'step' : 'steps'}
            </Button>
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={decide.isPending}
              onClick={() => decide.mutate({ id: g.id, status: 'dismissed' }, { onError: (err) => toast.error(errorText(err)) })}
            >
              Dismiss
            </Button>
            {props.wait && <span className="self-center text-xs text-muted-foreground">Wait for the screenshot to upload.</span>}
          </div>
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

const sharedStep = (number: number, title: string): Step => ({
  kind: 'shared',
  action: '',
  expected: '',
  shared_number: number,
  shared: { number, title, version: 0, steps: [], params: [] },
  image: null,
})

/** "Insert shared steps" as a menu, for a steps editor inside a dialog. */
function SharedMenu(props: { projectKey: string; onPick: (number: number, title: string) => void }) {
  const list = useSharedList(props.projectKey)
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button type="button" variant="outline" size="sm">
          + Insert shared steps
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="max-h-72 w-80 overflow-y-auto">
        {list.isPending && <p className="px-2 py-1.5 text-sm text-muted-foreground">Loading…</p>}
        {list.data?.length === 0 && <p className="px-2 py-1.5 text-sm text-muted-foreground">This project has no shared steps yet.</p>}
        {list.data?.map((x) => (
          <DropdownMenuItem key={x.number} onSelect={() => props.onPick(x.number, x.title)} className="gap-3">
            <span className="font-mono text-xs text-muted-foreground">
              {props.projectKey}-S{x.number}
            </span>
            <span className="min-w-0 flex-1 truncate">{x.title}</span>
            <span className="text-xs text-muted-foreground">
              {x.step_count} {x.step_count === 1 ? 'step' : 'steps'}
            </span>
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

function SharedPicker(props: { projectKey: string; onPick: (number: number, title: string) => void; onClose: () => void }) {
  const list = useSharedList(props.projectKey)
  return (
    <Dialog open onOpenChange={(open) => !open && props.onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Insert shared steps</DialogTitle>
          <DialogDescription>
            The case keeps a link to the shared step. When the shared step changes, this case changes too.
          </DialogDescription>
        </DialogHeader>
        <div className="flex max-h-80 flex-col gap-1 overflow-y-auto">
          {list.data?.length === 0 && (
            <p className="text-sm text-muted-foreground">
              This project has no shared steps yet.{' '}
              <Link className="text-blue hover:underline" to={`/p/${props.projectKey}/shared`}>
                Create one
              </Link>
            </p>
          )}
          {list.data?.map((x) => (
            <button
              key={x.number}
              type="button"
              onClick={() => props.onPick(x.number, x.title)}
              className="flex items-center gap-3 rounded-lg border px-3 py-2.5 text-left text-sm hover:bg-accent/60"
            >
              <span className="font-mono text-xs text-muted-foreground">
                {props.projectKey}-S{x.number}
              </span>
              <span className="flex-1 font-medium">{x.title}</span>
              <span className="text-xs text-muted-foreground">
                {x.step_count} {x.step_count === 1 ? 'step' : 'steps'}
              </span>
            </button>
          ))}
        </div>
      </DialogContent>
    </Dialog>
  )
}
