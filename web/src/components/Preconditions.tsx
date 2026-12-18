import { Check, ChevronRight, CircleAlert, CircleCheck, ListPlus, ListTodo, Loader2, type LucideIcon, Pencil, Plus, Repeat2, Trash2 } from 'lucide-react'
import { type KeyboardEvent, type ReactNode, type Ref, useEffect, useId, useImperativeHandle, useRef, useState } from 'react'
import { Link } from 'react-router'

import { errorText } from '@/api/client'
import { useStepImageUploading } from '@/api/hooks'
import type { FolderPrecondition, Precondition, SharedPick, Step } from '@/api/types'
import type { MentionOption } from '@/lib/mentions'
import { DragHandle, DropLine, MoveStatus } from '@/components/DragHandle'
import { MentionProvider, MentionTextarea, TextChips } from '@/components/Mentions'
import { SharedPickerDialog, SharedPickerView } from '@/components/SharedPicker'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { cn } from '@/lib/utils'
import { emptyStep, pickerFrame, showError } from '@/lib/helpers'
import { moveItem, useReorder } from '@/lib/reorder'
import { StepsEditor } from '@/pages/case-editor/Steps'

const stepWord = (n: number) => `${n} setup ${n === 1 ? 'step' : 'steps'}`

/** "Checkout", "Checkout and Payment", "A, B and C". */
function names(list: string[]) {
  return list.length <= 1 ? list.join('') : `${list.slice(0, -1).join(', ')} and ${list[list.length - 1]}`
}

/**
 * A line has the same parts at rest, in a list of a case and of a folder: the icon, the text, the pencil. The rhythm
 * and the icon column are the ones of the definitions (DefinitionLines).
 */
const lineInner = 'flex w-fit min-w-0 items-start gap-2 rounded-lg border border-transparent px-2 py-1 text-left text-sm leading-normal'
const lineBox = cn(lineInner, '-ml-[9px] max-w-[calc(100%+8px)]')

/** The icon of a precondition: a state, marked met or not met in a run. A shared step has its own icon in this place. */
function PreIcon(props: { className?: string }) {
  return <CircleCheck className={cn('mt-[3.5px] size-3.5 shrink-0 text-muted-foreground', props.className)} aria-hidden />
}

/**
 * A muted link that adds an empty value, for example "Add a description" or
 * "Add a precondition". It is 13 px, smaller than the text that it adds, with
 * the height of one line of that text, so the field opens at the same place.
 * Another icon and a label make the same link for another action, for example "Expand".
 */
export function AddLink(props: { ref?: Ref<HTMLButtonElement>; onClick: () => void; children: ReactNode; icon?: LucideIcon; label?: string }) {
  const Icon = props.icon ?? Plus
  return (
    <button
      ref={props.ref}
      type="button"
      aria-label={props.label}
      title={props.label}
      className="flex min-h-[31px] w-fit items-center gap-1.5 rounded py-[5px] text-[13px] leading-normal text-muted-foreground underline-offset-3 hover:text-foreground hover:underline focus-visible:text-foreground focus-visible:underline focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
      onClick={props.onClick}
    >
      <Icon className="size-3.5 shrink-0" aria-hidden />
      {props.children}
    </button>
  )
}

/** "N setup steps": it opens the popup with the setup steps. */
function StepsLink(props: { count: number; text: string; onClick: () => void }) {
  return (
    <button
      type="button"
      aria-label={`${stepWord(props.count)} for “${props.text}”`}
      onClick={props.onClick}
      className="mt-1 inline-flex h-6 shrink-0 items-center gap-1.5 rounded-md px-1.5 text-xs font-medium whitespace-nowrap text-blue hover:bg-blue-soft focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
    >
      <ListTodo className="size-3.5" aria-hidden />
      {stepWord(props.count)}
    </button>
  )
}

/** busy: its request runs. A spinner takes the place of the icon, and a click does nothing more. */
function ToolButton(props: { label: string; title: string; busy?: boolean; onClick: () => void; children: ReactNode }) {
  return (
    <button
      type="button"
      aria-label={props.label}
      aria-busy={props.busy || undefined}
      title={props.title}
      onClick={props.busy ? undefined : props.onClick}
      className={cn(
        'flex size-7 items-center justify-center rounded-md text-muted-foreground hover:bg-border hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none [&_svg]:size-3.5',
        props.busy && 'cursor-default',
      )}
    >
      {props.busy ? <Loader2 className="animate-spin motion-reduce:animate-none" aria-hidden /> : props.children}
    </button>
  )
}

/** The text and the setup steps of a line, to find it again after other saves moved the lines. */
const lineKey = (p: Precondition) => `${p.text}\u0000${JSON.stringify(p.steps)}`

/** "Saving…" or "Saved" after the text of a line. */
function LineStatus({ saved }: { saved: boolean }) {
  const Icon = saved ? Check : Loader2
  return (
    <span role="status" className={cn('ml-2.5 text-xs font-medium whitespace-nowrap', saved ? 'text-green' : 'text-muted-foreground')}>
      <Icon className={cn('mr-1 inline-block size-3.5 align-[-2px]', !saved && 'animate-spin motion-reduce:animate-none')} aria-hidden />
      {saved ? 'Saved' : 'Saving…'}
    </span>
  )
}

/**
 * A precondition that is a shared step: the icon of a precondition and the icon of a shared step, the title as a link to the shared step,
 * its ID, and "N steps", which opens its lines below the line (as the shared step row in a list of steps). It has no
 * pencil: its text is the title of the shared step. before: the handle of a list in a new order. after: the parts at
 * the end of the line (the folder, "Delete").
 * row: the classes of the line, with its hover background. The lines are below the row, out of that background, so it
 * holds only the line. iconClass: hides the icon while the handle shows in its place.
 */
function SharedPrecondLine(props: {
  projectKey: string
  p: Precondition
  row: string
  status?: ReactNode
  soft?: boolean
  before?: ReactNode
  after?: ReactNode
  iconClass?: string
}) {
  const [open, setOpen] = useState(false)
  const linesId = useId()
  const st = props.p.steps[0]
  const id = `${props.projectKey}-S${st?.shared_number}`
  const lines = st?.shared?.steps ?? []
  const count = `${lines.length} ${lines.length === 1 ? 'step' : 'steps'}`
  return (
    <>
      <div className={cn('relative', props.row)}>
        {props.before}
        <span className={cn(lineInner, 'cursor-default', props.soft && 'text-ink-soft')}>
          <PreIcon className={props.iconClass} />
          <Repeat2 className="mt-[3.5px] -ml-0.5 size-3.5 shrink-0 text-blue-dark" role="img" aria-label="Shared step" />
          <span className="min-w-0 wrap-anywhere">
            <Link
              to={`/p/${props.projectKey}/shared/${st?.shared_number}`}
              className="rounded-sm font-medium text-blue-dark underline-offset-3 hover:underline focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
            >
              {props.p.text}
            </Link>
            <span className="ml-2 font-mono text-xs whitespace-nowrap text-muted-foreground">{id}</span>
            {props.status}
          </span>
        </span>
        {st?.shared && (
          <button
            type="button"
            aria-expanded={open}
            aria-controls={linesId}
            aria-label={`${count} of ${id}`}
            onClick={() => setOpen(!open)}
            className="mt-1 flex h-6 shrink-0 items-center gap-1 rounded-[5px] pr-1 pl-1.5 text-xs whitespace-nowrap text-muted-foreground transition-colors hover:bg-accent hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none motion-reduce:transition-none"
          >
            {count}
            <ChevronRight className={cn('size-3 transition-transform motion-reduce:transition-none', open && 'rotate-90')} aria-hidden />
          </button>
        )}
        {props.after}
      </div>
      {/* The list stays in the page while it is closed, so that the toggle always names a list that exists. Its lines
          are indented: their numbers start under the title. The handle is on top of the icon, so it moves nothing. */}
      <ol id={linesId} hidden={!open} className="mb-1.5 flex list-decimal flex-col gap-1 pl-[58px] text-[13px] leading-normal text-ink-soft">
        {lines.map((line, j) => (
          <li key={j}>
            {line.action}
            {line.expected && <span className="text-muted-foreground"> → {line.expected}</span>}
          </li>
        ))}
      </ol>
    </>
  )
}

/** One hover background holds the whole line, across the full width: the text, the pencil, the setup steps, and the icons at the right edge. */
const editRow = 'group/item -ml-[9px] w-[calc(100%+9px)] gap-1 rounded-lg pr-0.5 focus-within:bg-accent/60 hover:bg-accent/60'
/** The same row for a line that a person cannot edit: a line of a folder, or of a viewer. */
const readRow = '-ml-[9px] w-[calc(100%+9px)] gap-1 rounded-lg pr-0.5 hover:bg-accent/60'

/** A line that is open: its place (the length of the list for a new one), its text, and if its last save failed. */
type Open = { index: number; draft: string; error: string }
/** The save of a line: its place, and "Saving…" or "Saved". */
type Saving = { index: number; saved: boolean }
/** A new line that saves: it shows lighter below the list until the save gives its place. */
type Pending = { id: number; text: string; shared: boolean }

/**
 * The preconditions of a case or of a folder, as a list that a person edits in
 * place. Each precondition is one line: a state, not an action. A click on a
 * line opens it in a field. Enter or a click outside keeps the text, Esc puts
 * the old text back, and an empty line is a delete. "N setup steps" opens the
 * setup steps in a popup. A person who cannot edit sees plain lines.
 *
 * onCommit and onDelete can give a promise (a folder saves each line on its
 * own). Then the line shows "Saving…" and "Saved", and a failed save opens the
 * field again with the text and the message.
 *
 * The parent shows the links "Add a precondition" and "Add a shared step",
 * and calls ref.addNew() or ref.addShared(). The picker of a shared step gives
 * it to onAddShared as a new precondition. A failed save shows its message
 * below the list. After a keyboard end on a line that is gone, focusAdd puts
 * the focus on a link of the parent.
 *
 * With more than one line, each line has a handle: a drag or its menu puts the
 * line at a new place (onMove). When onMove gives a promise (a folder), the new
 * order shows at once with "Saving…" on the line; the handles and the lines
 * wait until the save ends, and a failed save puts the old order back.
 */
export function PreconditionList(props: {
  projectKey: string
  items: Precondition[]
  canEdit: boolean
  /** Where the new precondition of "Add a shared step" goes, for the description of the picker: "this case", a folder name. */
  addSharedTo: string
  /** A folder saves at once: the promise gives the place of the new line in the saved list. */
  onAddShared: (x: SharedPick) => void | Promise<number>
  /** The name of the list for a screen reader. */
  label: string
  ref?: Ref<{ addNew: () => void; addShared: () => void }>
  /** Put the focus on the link "Add a precondition" (new) or "Add a shared step" (shared) of the parent. */
  focusAdd?: (kind: 'new' | 'shared') => void
  /** A new line closed with no saved text, or its text was saved. */
  onNewClosed?: () => void
  /** What shows when the list has no line, none that saves, and no new line open. */
  empty?: ReactNode
  onCommit: (index: number, text: string) => void | Promise<unknown>
  onDelete: (index: number) => void | Promise<unknown>
  onSteps: (index: number) => void
  /** A line goes to a new place. */
  onMove?: (from: number, to: number) => void | Promise<unknown>
}) {
  const { canEdit } = props
  // The new order of a folder shows while it saves.
  const [moving, setMoving] = useState<Precondition[] | null>(null)
  const items = moving ?? props.items
  const [open, setOpen] = useState<Open | null>(null)
  const [saving, setSaving] = useState<Saving | null>(null)
  // A line that ends by Enter or Esc must not end again when it loses the focus.
  const closing = useRef(false)
  const timer = useRef<number | undefined>(undefined)
  const lineRefs = useRef<(HTMLButtonElement | null)[]>([])
  useEffect(() => () => window.clearTimeout(timer.current), [])
  // The picker of "Add a shared step", and the message of a failed add.
  const [picking, setPicking] = useState(false)
  const [addError, setAddError] = useState('')
  // The lines whose delete runs (by lineKey), and the new lines that save.
  const [deleting, setDeleting] = useState<string[]>([])
  const [pending, setPending] = useState<Pending[]>([])
  const nextPending = useRef(0)
  const addPending = (text: string, shared: boolean) => {
    const id = ++nextPending.current
    setPending((list) => [...list, { id, text, shared }])
    return () => setPending((list) => list.filter((x) => x.id !== id))
  }
  // A click on "Delete": the button shows the spinner until the line is gone. A failed delete says why.
  const del = (i: number) => {
    if (moving) return
    const done = props.onDelete(i)
    if (!(done instanceof Promise)) return
    const k = lineKey(items[i])
    setDeleting((list) => [...list, k])
    done.catch(showError).finally(() => setDeleting((list) => list.filter((x) => x !== k)))
  }

  const start = (index: number, text: string) => {
    if (moving) return
    window.clearTimeout(timer.current)
    closing.current = false
    setSaving(null)
    setAddError('')
    setOpen({ index, draft: text, error: '' })
  }
  const pickShared = () => {
    setAddError('')
    setPicking(true)
  }
  // The parent opens a new line, or the picker, from its own links.
  useImperativeHandle(props.ref, () => ({ addNew: () => start(items.length, ''), addShared: pickShared }))

  async function addShared(x: SharedPick) {
    setPicking(false)
    const done = props.onAddShared(x)
    if (!(done instanceof Promise)) return
    const settle = addPending(x.title, true)
    try {
      // The line is on the page only after the save, at the place that the save gives: other saves can run first.
      const index = await done
      window.clearTimeout(timer.current)
      setSaving({ index, saved: true })
      timer.current = window.setTimeout(() => setSaving(null), 2000)
      // The links of the folder heading go away with the first precondition: the focus goes to the link of the title.
      requestAnimationFrame(() => {
        if (!document.activeElement || document.activeElement === document.body) props.focusAdd?.('shared')
      })
    } catch (err) {
      setAddError(`The shared step was not added. ${errorText(err)}`)
    } finally {
      settle()
    }
  }
  // After a keyboard end, the focus goes back to the line, or to "Add a precondition" for a line that is gone.
  const back = (index: number) =>
    requestAnimationFrame(() => {
      const el = lineRefs.current[index]
      if (el && el.isConnected) el.focus()
      else props.focusAdd?.('new')
    })

  async function finish(keyboard: boolean) {
    const cur = open
    if (closing.current || !cur) return
    closing.current = true
    const text = cur.draft.replace(/\s+/g, ' ').trim()
    const isNew = cur.index >= items.length
    setOpen(null)
    if (keyboard) back(cur.index)
    if (!isNew && text === items[cur.index].text) return
    if (isNew && text === '') {
      props.onNewClosed?.()
      return
    }
    const done = text === '' ? props.onDelete(cur.index) : props.onCommit(cur.index, text)
    if (!(done instanceof Promise)) return
    // The line shows "Saving…"; a new line shows lighter below the list until it has its place.
    setSaving({ index: cur.index, saved: false })
    const settle = isNew ? addPending(text, false) : () => undefined
    try {
      await done
      settle()
      // A delete shows no "Saved": the line is gone, and the parent says it with Undo.
      if (text === '') {
        setSaving(null)
        return
      }
      if (isNew) {
        props.onNewClosed?.()
        // The new line is on the page now: the focus goes to it.
        if (keyboard) back(cur.index)
      }
      setSaving({ index: cur.index, saved: true })
      window.clearTimeout(timer.current)
      timer.current = window.setTimeout(() => setSaving(null), 2000)
    } catch (err) {
      settle()
      setSaving(null)
      closing.current = false
      setOpen({ index: cur.index, draft: cur.draft, error: `The precondition was not saved. ${errorText(err)}` })
    }
  }
  const keys = (e: KeyboardEvent) => {
    // Enter and Esc also pick or drop a word in an input method (Chinese, Japanese, Korean).
    if (e.nativeEvent.isComposing || e.keyCode === 229) return
    if (e.key === 'Escape') {
      e.preventDefault()
      closing.current = true
      const index = open?.index ?? 0
      setOpen(null)
      back(index)
      if (index >= items.length) props.onNewClosed?.()
    } else if (e.key === 'Enter') {
      // A precondition is one line: Shift+Enter makes no new line either.
      e.preventDefault()
      void finish(true)
    }
  }
  // A drag that selects text in a line does not open the field.
  const selecting = (el: HTMLElement) => {
    const sel = window.getSelection()
    return !!sel && !sel.isCollapsed && el.contains(sel.anchorNode)
  }

  const reorder = useReorder({
    count: items.length,
    disabled: moving !== null,
    name: (i) => `the precondition “${items[i].text}”`,
    onMove: (from, to) => {
      const done = props.onMove?.(from, to)
      if (!(done instanceof Promise)) return
      window.clearTimeout(timer.current)
      setMoving(moveItem(items, from, to))
      setSaving({ index: to, saved: false })
      done.then(
        () => {
          setMoving(null)
          setSaving({ index: to, saved: true })
          timer.current = window.setTimeout(() => setSaving(null), 2000)
        },
        (err) => {
          setMoving(null)
          setSaving(null)
          showError(err)
        },
      )
    },
  })
  const grips = canEdit && props.onMove !== undefined && items.length > 1
  const busyAt = (i: number) => moving !== null && saving?.index === i
  // The handle of a line: off while a new order saves, gone while the line is open. It shows in the place of the icon
  // (on hover, on focus, on a touch screen, and with its spinner), so it takes no room and each line starts at one edge.
  const grip = (i: number, p: Precondition) =>
    grips && (
      <DragHandle
        reorder={reorder}
        index={i}
        label={`Move the precondition “${p.text}”`}
        busy={busyAt(i)}
        className={cn(
          'absolute top-[1.5px] left-[2px] z-10 opacity-0 group-hover/item:opacity-100 group-has-[:focus-visible]/item:opacity-100 [@media(hover:none)]:opacity-100',
          busyAt(i) && 'opacity-100',
        )}
      />
    )
  // The icon of a line with a handle: hidden while the handle shows.
  const iconFor = (i: number) =>
    grips ? cn('group-hover/item:opacity-0 group-has-[:focus-visible]/item:opacity-0 [@media(hover:none)]:opacity-0', busyAt(i) && 'opacity-0') : undefined

  const status = (index: number) => (saving?.index === index && index < items.length ? <LineStatus saved={saving.saved} /> : null)
  // The delete of a line runs: its icons stay in view, with the spinner on "Delete".
  const isDeleting = (p: Precondition) => deleting.includes(lineKey(p))

  const field = (o: Open) => (
    <div className="flex flex-col gap-1">
      {/* The field takes the full width. Its text is at the place of the text at rest. */}
      <div className="relative -ml-[9px] w-[calc(100%+9px)]">
        <PreIcon className="absolute top-[8.5px] left-[9px] mt-0" />
        <MentionTextarea
          aria-label={o.index < items.length ? `Precondition ${o.index + 1}` : 'New precondition'}
          aria-invalid={o.error !== ''}
          rows={1}
          autoFocus
          placeholder="A state, for example “The customer is signed in”"
          className={cn(
            'field-sizing-content block min-h-[31px] w-full resize-none rounded-lg border bg-card py-1 pr-2 pl-[30px] text-sm leading-normal ring-3 outline-none placeholder:text-muted-foreground',
            o.error ? 'border-red ring-red/20' : 'border-ring ring-ring/30',
          )}
          value={o.draft}
          onFocus={(e) => e.currentTarget.setSelectionRange(e.currentTarget.value.length, e.currentTarget.value.length)}
          onChange={(e) => setOpen({ ...o, draft: e.target.value })}
          onKeyDown={keys}
          onBlur={() => void finish(false)}
        />
      </div>
      {o.error && (
        <p role="alert" className="text-[13px] text-red">
          {o.error}
        </p>
      )}
    </div>
  )

  // A shared step line keeps its open lines when it moves: its key goes with its content (and a count for a repeat).
  // The other lines keep the key of their place, so a line that a person edits stays the same element.
  const seen = new Map<string, number>()
  const lineKeys = items.map((p, i) => {
    if (!p.shared_step) return String(i)
    const k = lineKey(p)
    const n = (seen.get(k) ?? 0) + 1
    seen.set(k, n)
    return `shared:${k}:${n}`
  })

  return (
    <div className="flex flex-col">
      {items.length === 0 && pending.length === 0 && !(open && open.index >= items.length) && props.empty}
      {items.length > 0 && (
        <ul aria-label={props.label} className="flex flex-col gap-0.5">
          {items.map((p, i) => (
            <li
              key={lineKeys[i]}
              {...reorder.itemProps(i)}
              className={cn(
                'relative flex min-w-0',
                reorder.dragging === i && 'opacity-50',
                p.shared_step && open?.index !== i
                  ? // The line has the hover background, and its lines are below it.
                    'flex-col'
                  : cn('items-start', open?.index === i ? '' : canEdit ? cn(editRow, 'cursor-text') : readRow),
              )}
              // A click on the empty part of the row, between the text and the icons, opens the line too. The keyboard has the text button.
              onClick={
                canEdit && !p.shared_step && open?.index !== i
                  ? (e) => e.target === e.currentTarget && !selecting(e.currentTarget) && start(i, p.text)
                  : undefined
              }
            >
              {p.shared_step && open?.index !== i ? (
                <SharedPrecondLine
                  projectKey={props.projectKey}
                  p={p}
                  row={cn('flex min-w-0 items-start', canEdit ? editRow : readRow)}
                  status={status(i)}
                  before={grip(i, p)}
                  iconClass={iconFor(i)}
                  after={
                    canEdit && (
                      <span className={cn('mt-0.5 ml-auto flex shrink-0 gap-0.5 opacity-0 group-hover/item:opacity-100 group-has-[:focus-visible]/item:opacity-100 [@media(hover:none)]:opacity-100', isDeleting(p) && 'opacity-100')}>
                        <ToolButton label={`Delete the precondition “${p.text}”`} title="Delete" busy={isDeleting(p)} onClick={() => del(i)}>
                          <Trash2 />
                        </ToolButton>
                      </span>
                    )
                  }
                />
              ) : open?.index === i ? (
                <>
                  {/* The open line has no handle. Its icon and its text stay at their place. */}
                  <div className="min-w-0 flex-1">{field(open)}</div>
                </>
              ) : canEdit ? (
                <>
                  {grip(i, p)}
                  <button
                    ref={(el) => {
                      lineRefs.current[i] = el
                    }}
                    type="button"
                    title="Edit this precondition"
                    className={cn(lineInner, 'group/line cursor-text select-text focus-visible:border-ring focus-visible:outline-none')}
                    onClick={(e) => !selecting(e.currentTarget) && start(i, p.text)}
                  >
                    <PreIcon className={iconFor(i)} />
                    <span className="min-w-0 wrap-anywhere">
                      <TextChips text={p.text} />
                      {status(i)}
                    </span>
                    <Pencil
                      className="mt-[3.5px] size-3.5 shrink-0 text-muted-foreground opacity-0 group-hover/item:opacity-100 group-focus-visible/line:opacity-100 [@media(hover:none)]:opacity-100"
                      aria-hidden
                    />
                  </button>
                  {p.steps.length > 0 && <StepsLink count={p.steps.length} text={p.text} onClick={() => props.onSteps(i)} />}
                  <span className={cn('mt-0.5 ml-auto flex shrink-0 gap-0.5 opacity-0 group-hover/item:opacity-100 group-has-[:focus-visible]/item:opacity-100 [@media(hover:none)]:opacity-100', isDeleting(p) && 'opacity-100')}>
                    {p.steps.length === 0 && (
                      <ToolButton label={`Add setup steps to “${p.text}”`} title="Add setup steps: how a tester makes this true" onClick={() => props.onSteps(i)}>
                        <ListPlus />
                      </ToolButton>
                    )}
                    <ToolButton label={`Delete the precondition “${p.text}”`} title="Delete" busy={isDeleting(p)} onClick={() => del(i)}>
                      <Trash2 />
                    </ToolButton>
                  </span>
                </>
              ) : (
                <>
                  <span className={lineInner}>
                    <PreIcon />
                    <span className="min-w-0 wrap-anywhere">
                      <TextChips text={p.text} />
                    </span>
                  </span>
                  {p.steps.length > 0 && <StepsLink count={p.steps.length} text={p.text} onClick={() => props.onSteps(i)} />}
                </>
              )}
              <DropLine at={reorder.lineAt(i)} />
            </li>
          ))}
        </ul>
      )}
      <MoveStatus text={reorder.liveText} />
      {/* New lines that save. They are not in the list yet: their place comes with the save. */}
      {pending.length > 0 && (
        <div className="flex flex-col gap-0.5">
          {pending.map((x) => (
            <div key={x.id} className={cn(lineBox, 'text-muted-foreground')}>
              <PreIcon />
              {x.shared && <Repeat2 className="mt-[3.5px] -ml-0.5 size-3.5 shrink-0" aria-hidden />}
              <span className="min-w-0 wrap-anywhere">
                {x.text}
                <LineStatus saved={false} />
              </span>
            </div>
          ))}
        </div>
      )}
      {canEdit && open && open.index >= items.length && <div>{field(open)}</div>}
      {addError && (
        <p role="alert" className="flex items-start gap-1.5 text-[13px] leading-normal text-red">
          <CircleAlert className="mt-[3px] size-3.5 shrink-0" aria-hidden />
          {addError}
        </p>
      )}
      {picking && (
        <SharedPickerDialog
          projectKey={props.projectKey}
          words={{
            title: 'Add a shared step as a precondition',
            description: `The shared step becomes a new precondition of ${props.addSharedTo}.`,
            button: 'Add precondition',
            verb: 'add',
          }}
          onInsert={(x) => void addShared(x)}
          onClose={() => setPicking(false)}
        />
      )}
    </div>
  )
}

/**
 * The preconditions that come from the folders, in one closed line above the
 * own preconditions: "2 from the folders Checkout and Payment", the top folder
 * first. Open, each line ends with the name of its folder in gray text at the
 * right edge, a link to the folder where it changes. The lines are read-only.
 */
export function FolderPreconditionList(props: {
  projectKey: string
  items: FolderPrecondition[]
  onSteps: (index: number) => void
  /** The definitions that a text of the folder can mention: a mention in a line finds them, not the ones of the case. */
  mentionsFor: (folderId: number) => MentionOption[] | null
}) {
  const [open, setOpen] = useState(false)
  const { items } = props
  if (items.length === 0) return null
  const folders = [...new Set(items.map((p) => p.folder_name))]
  const label = `${items.length} from the ${folders.length === 1 ? 'folder' : 'folders'} ${names(folders)}`
  return (
    <div className="flex flex-col">
      <button
        type="button"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        className="mt-0.5 -ml-1.5 flex min-h-7 w-fit items-start gap-1.5 rounded-md px-1.5 py-[3px] text-left text-[13px] leading-[21px] text-muted-foreground hover:bg-accent/60 hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
      >
        <ChevronRight className={cn('mt-[3.5px] size-3.5 shrink-0 transition-transform duration-150', open && 'rotate-90')} aria-hidden />
        {label}
      </button>
      {open && (
        <ul aria-label="Preconditions from the folders" className="flex flex-col gap-0.5">
          {items.map((p, i) => (
            <li key={i} className={cn('flex min-w-0', p.shared_step ? 'flex-col' : cn('items-start', readRow))}>
              {p.shared_step ? (
                <SharedPrecondLine
                  projectKey={props.projectKey}
                  p={p}
                  row={cn('flex min-w-0 items-start', readRow)}
                  soft
                  after={<FolderLink projectKey={props.projectKey} p={p} />}
                />
              ) : (
                <>
                  <span className={cn(lineInner, 'text-ink-soft')}>
                    <PreIcon />
                    <span className="min-w-0 wrap-anywhere">
                      <MentionProvider options={props.mentionsFor(p.folder_id)}>
                        <TextChips text={p.text} />
                      </MentionProvider>
                    </span>
                  </span>
                  {p.steps.length > 0 && <StepsLink count={p.steps.length} text={p.text} onClick={() => props.onSteps(i)} />}
                  <FolderLink projectKey={props.projectKey} p={p} />
                </>
              )}
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}

/** The folder of a precondition of a folder: gray text at the right edge of the line, a link to the folder where it changes. */
function FolderLink(props: { projectKey: string; p: FolderPrecondition }) {
  return (
    <Link
      to={`/p/${props.projectKey}/cases?folder=${props.p.folder_id}`}
      title={`Open the folder ${props.p.folder_name}. Change it there.`}
      className="mt-[5px] ml-auto shrink-0 pl-2 text-xs leading-[21px] whitespace-nowrap text-muted-foreground underline-offset-3 hover:text-foreground hover:underline"
    >
      {props.p.folder_name}
    </Link>
  )
}

/**
 * The setup steps of one precondition, in a popup. mode "case": the steps
 * change with the case, and "Done" closes. "folder": "Save setup steps" saves
 * the folder. "read": a viewer, or a precondition of a folder seen from a case.
 */
export function SetupStepsDialog(props: {
  projectKey: string
  text: string
  steps: Step[]
  mode: 'case' | 'folder' | 'read'
  /** The folder of a precondition seen from a case (read mode): a link to change it there. */
  folder?: { id: number; name: string }
  /** For "folder": where a save goes, for the hint. */
  folderName?: string
  onDone?: (steps: Step[]) => void | Promise<unknown>
  onClose: () => void
}) {
  const editing = props.mode !== 'read'
  const [steps, setSteps] = useState<Step[]>(props.steps.length === 0 && editing ? [emptyStep()] : props.steps)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  // The picker "Insert shared steps" shows in the place of the setup steps.
  const [picking, setPicking] = useState(false)
  // The steps editor puts its insert here: it knows which step has a screenshot that uploads.
  const insertShared = useRef<((x: SharedPick) => void) | null>(null)
  const uploading = useStepImageUploading()
  // Lines with no text go away, as in the steps of a case. A line with only a screenshot stays.
  const kept = () => steps.filter((s) => s.kind === 'shared' || s.action.trim() || s.expected.trim() || s.image)

  async function done() {
    if (!props.onDone) return props.onClose()
    const out = props.onDone(kept())
    if (!(out instanceof Promise)) return props.onClose()
    setBusy(true)
    setError('')
    try {
      await out
      props.onClose()
    } catch (err) {
      setError(errorText(err))
    } finally {
      setBusy(false)
    }
  }

  const note = props.folder
    ? `This precondition comes from the folder ${props.folder.name}. Change it there.`
    : props.mode === 'folder'
      ? `Each case in ${props.folderName} and in its folders starts with this precondition. In a run, the tester sees these steps below it.`
      : 'In a run, the tester sees these steps below the precondition.'

  return (
    <Dialog open onOpenChange={(o) => !o && props.onClose()}>
      <DialogContent
        className={cn('max-h-[min(720px,calc(100vh-64px))] gap-3 overflow-y-auto sm:max-w-[680px]', picking && pickerFrame)}
        onEscapeKeyDown={(e) => {
          // Esc in the picker goes back to the setup steps.
          if (picking) {
            e.preventDefault()
            setPicking(false)
          }
        }}
      >
        {picking && (
          <SharedPickerView
            projectKey={props.projectKey}
            description={`Into the setup steps of “${props.text.replace(/[.!?]+$/, '')}”.`}
            backLabel="Back to the setup steps"
            onBack={() => setPicking(false)}
            onInsert={(x) => {
              insertShared.current?.(x)
              setPicking(false)
            }}
          />
        )}
        {/* The setup steps stay while the picker shows, so a screenshot that uploads goes on. */}
        <div className={picking ? 'hidden' : 'contents'}>
          {!picking && (
            <DialogHeader>
              <DialogTitle>Setup steps</DialogTitle>
              <DialogDescription>How a tester makes this precondition true:</DialogDescription>
              <p className="flex items-start gap-2 text-sm leading-normal font-medium">
                <PreIcon />
                <span className="min-w-0 wrap-anywhere">
                  <TextChips text={props.text} />
                </span>
              </p>
            </DialogHeader>
          )}
          {steps.length === 0 ? (
            <p className="text-sm text-muted-foreground">No setup steps.</p>
          ) : (
            <StepsEditor
              projectKey={props.projectKey}
              steps={steps}
              readOnly={!editing}
              onChange={setSteps}
              sharedView={{ picking, open: () => setPicking(true), insert: insertShared }}
            />
          )}
          <p className="text-xs text-muted-foreground">{note}</p>
          {error && (
            <p role="alert" className="text-[13px] text-red">
              {error}
            </p>
          )}
          <DialogFooter className="items-center gap-2 sm:justify-end">
            {props.mode === 'case' && (
              <>
                <span className="mr-auto text-xs text-muted-foreground">{uploading ? 'Wait for the screenshot to upload.' : 'Saved with the case.'}</span>
                <Button type="button" disabled={uploading} onClick={() => void done()}>
                  Done
                </Button>
              </>
            )}
            {props.mode === 'folder' && (
              <>
                {uploading && <span className="mr-auto text-xs text-muted-foreground">Wait for the screenshot to upload.</span>}
                <Button type="button" variant="outline" onClick={props.onClose}>
                  Cancel
                </Button>
                <Button type="button" loading={busy} disabled={uploading} onClick={() => void done()}>
                  Save setup steps
                </Button>
              </>
            )}
            {props.mode === 'read' && (
              <>
                {props.folder && (
                  <Link to={`/p/${props.projectKey}/cases?folder=${props.folder.id}`} className="mr-auto text-[13px] text-blue hover:underline">
                    Open the folder {props.folder.name}
                  </Link>
                )}
                <Button type="button" variant="outline" onClick={props.onClose}>
                  Close
                </Button>
              </>
            )}
          </DialogFooter>
        </div>
      </DialogContent>
    </Dialog>
  )
}
