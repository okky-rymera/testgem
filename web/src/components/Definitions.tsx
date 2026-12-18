import type { UseQueryResult } from '@tanstack/react-query'
import { BookText, ChevronRight, TriangleAlert } from 'lucide-react'
import { type FormEvent, type ReactNode, useId, useMemo, useState } from 'react'
import { Link } from 'react-router'

import { ApiError, errorText } from '@/api/client'
import { useDefinition, useDefinitions } from '@/api/hooks'
import { CategorySelect } from '@/components/CategorySelect'
import { CopyId } from '@/components/CopyId'
import type { DefinitionChange, DefinitionDetail, DefinitionEntry, DefinitionUse } from '@/api/types'
import { Field } from '@/components/Field'
import { SkeletonLines } from '@/components/Loading'
import { JsonTree } from '@/components/JsonTree'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { caseId, categoriesOf, defKey, defLabel, definitionJson, folderId, formatDate, jsonPart, looksLikeJson, oneSpace } from '@/lib/helpers'
import { cn } from '@/lib/utils'

/** The limits of the server: a name of 120 characters, a text of 10,000. */
const maxName = 120
const maxText = 10000

/** A definition as the lists show it. */
export type DefRow = { name: string; category: string; text: string }

/** The problem with a name before it goes to the server, or "". */
function nameProblem(name: string) {
  if (name.trim() === '') return 'Enter a name.'
  if (/[[\]]/.test(name)) return 'Use a name with no [ or ].'
  if ([...name.trim()].length > maxName) return `Use ${maxName} characters or less.`
  return ''
}

/**
 * Make or change a definition: its name, its category (optional, any word) and its text. The category field offers the
 * categories of the project and its folders, and ownCategories (the ones of the case that is open). "Delete definition"
 * is at the bottom left when onDelete is set. taken gives the problem of a name that the place has already. An error of the server shows at its field.
 * usageOf (the ID of a definition of a folder) adds its "Used in" and "History" below the fields: the Definitions page
 * shows the project only. A delete that a mention refuses opens "Used in" with the places loaded again.
 */
export function DefinitionDialog(props: {
  projectKey: string
  ownCategories?: string[]
  title: string
  /** One line below the title: where the definition belongs. */
  where: string
  action: string
  initial?: DefRow
  taken?: (d: { name: string; category: string }) => string
  onSubmit: (v: DefRow) => Promise<unknown> | void
  /** false: the person said no to the question of the delete. The dialog stays open. */
  onDelete?: () => Promise<unknown> | void | false
  usageOf?: number
  onClose: () => void
}) {
  const ids = useId()
  const usage = useDefinition(props.projectKey, props.usageOf ?? 0)
  const [usesOpen, setUsesOpen] = useState(false)
  const [name, setName] = useState(props.initial?.name ?? '')
  const [category, setCategory] = useState(props.initial?.category ?? '')
  const [text, setText] = useState(props.initial?.text ?? '')
  const all = useDefinitions(props.projectKey, { all: true })
  const categories = categoriesOf([...(all.data ?? []), ...(props.ownCategories ?? []).map((c) => ({ category: c }))])
  const [textFocus, setTextFocus] = useState(false)
  // JSON shows as a tree. A text that starts as JSON but does not parse shows as plain text: say so when the field is left.
  const isJson = definitionJson(text) !== undefined
  const textHint: ReactNode = isJson ? (
    'JSON: the tester sees it as a tree that opens and closes.'
  ) : looksLikeJson(text) && !textFocus ? (
    <span className="flex items-start gap-1.5 text-amber">
      <TriangleAlert className="mt-[3px] size-3.5 shrink-0" aria-hidden />
      This text starts as JSON but is not valid JSON. The tester sees it as plain text.
    </span>
  ) : (
    'The tester sees this text when a step mentions the name. JSON shows as a tree.'
  )
  const [errors, setErrors] = useState<{
    name?: string
    category?: string
    text?: string
    form?: string
  }>({})
  const [busy, setBusy] = useState<'save' | 'delete' | null>(null)

  async function run(kind: 'save' | 'delete', work: () => Promise<unknown> | void | false) {
    setBusy(kind)
    try {
      if ((await work()) === false) {
        setBusy(null)
        return
      }
      props.onClose()
    } catch (err) {
      const field = err instanceof ApiError ? err.field : undefined
      if (kind === 'delete' && err instanceof ApiError && err.status === 409 && props.usageOf) {
        // The message names 3 places at most: the list names each one.
        setUsesOpen(true)
        void usage.refetch()
      }
      setErrors(field === 'name' || field === 'category' || field === 'text' ? { [field]: errorText(err) } : { form: errorText(err) })
      setBusy(null)
    }
  }

  const values = (): DefRow => ({ name: oneSpace(name), category, text: text.replace(/\s+$/, '') })

  function submit(e: FormEvent) {
    e.preventDefault()
    // The dialog can be inside another form in the React tree (the case editor): its submit must not reach it.
    e.stopPropagation()
    const v = values()
    const problem = nameProblem(name) || props.taken?.(v) || ''
    const tooLong = [...text].length > maxText ? `Use ${maxText.toLocaleString('en-US')} characters or less.` : ''
    if (problem || tooLong) {
      setErrors({ name: problem || undefined, text: tooLong || undefined })
      document.getElementById(problem ? `${ids}-name` : `${ids}-text`)?.focus()
      return
    }
    void run('save', () => props.onSubmit(v))
  }

  return (
    <Dialog open onOpenChange={(open) => !open && busy === null && props.onClose()}>
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-lg">
        <form onSubmit={submit} className="flex flex-col gap-4">
          <DialogHeader>
            <DialogTitle>{props.title}</DialogTitle>
            <DialogDescription>{props.where}</DialogDescription>
          </DialogHeader>
          <Field id={`${ids}-name`} label="Name" error={errors.name} hint={<>A step mentions it as [[{defLabel({ name: oneSpace(name) || 'name', category })}]].</>}>
            <Input
              id={`${ids}-name`}
              value={name}
              aria-invalid={!!errors.name}
              autoFocus
              placeholder="Admin user"
              onChange={(e) => {
                setName(e.target.value)
                // The error goes as soon as the name is good.
                if (errors.name && !nameProblem(e.target.value) && !props.taken?.({ name: e.target.value, category })) setErrors((x) => ({ ...x, name: undefined }))
              }}
            />
          </Field>
          <Field id={`${ids}-category`} label="Category (optional)" error={errors.category} hint="What the object is, for example a product or a user.">
            <CategorySelect
              id={`${ids}-category`}
              value={category}
              categories={categories}
              loading={all.isPending}
              failed={all.isError}
              invalid={!!errors.category}
              onChange={(c) => {
                setCategory(c)
                setErrors((x) => ({ ...x, category: undefined }))
              }}
            />
          </Field>
          <Field id={`${ids}-text`} label="Details" error={errors.text} hint={textHint}>
            <Textarea
              id={`${ids}-text`}
              value={text}
              onFocus={() => setTextFocus(true)}
              onBlur={() => setTextFocus(false)}
              aria-invalid={!!errors.text}
              rows={7}
              className="max-h-[50vh] min-h-36 resize-y"
              placeholder={'Role: administrator\nEmail: admin@example.test\nPassword: in the test data'}
              onChange={(e) => setText(e.target.value)}
            />
          </Field>
          {props.usageOf ? <DefinitionUsage projectKey={props.projectKey} query={usage} usesOpen={usesOpen} onUsesOpen={setUsesOpen} /> : null}
          {errors.form && (
            <p role="alert" className="text-[13px] text-red">
              {errors.form}
            </p>
          )}
          <DialogFooter className="sm:justify-between">
            {props.onDelete ? (
              <Button
                type="button"
                variant="ghost"
                className="text-red hover:bg-red-soft hover:text-red"
                loading={busy === 'delete'}
                disabled={busy === 'save'}
                onClick={() => void run('delete', props.onDelete!)}
              >
                Delete definition
              </Button>
            ) : (
              <span />
            )}
            <div className="flex flex-col-reverse gap-2 sm:flex-row">
              <Button type="button" variant="outline" disabled={busy !== null} onClick={props.onClose}>
                Cancel
              </Button>
              <Button type="submit" loading={busy === 'save'} disabled={busy === 'delete'}>
                {props.action}
              </Button>
            </div>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

/** One definition to read: a definition of a folder or of the project, seen from a case or a folder below it. */
export function DefinitionViewDialog(props: { projectKey: string; def: DefinitionEntry; onClose: () => void }) {
  const d = props.def
  const usage = useDefinition(props.projectKey, d.level === 'folder' ? d.id : 0)
  const [usesOpen, setUsesOpen] = useState(false)
  const where =
    d.level === 'case' ? (
      'A definition of this case.'
    ) : d.level === 'folder' ? (
      <>
        A definition of the folder{' '}
        <Link className="underline underline-offset-3 hover:text-foreground" to={`/p/${props.projectKey}/cases?folder=${d.folder_id}`}>
          {d.folder_name}
        </Link>
        . Change it there.
      </>
    ) : (
      <>
        A definition of the project. Change it on the{' '}
        <Link className="underline underline-offset-3 hover:text-foreground" to={`/p/${props.projectKey}/definitions?id=${d.id}`}>
          Definitions
        </Link>{' '}
        page.
      </>
    )
  return (
    <Dialog open onOpenChange={(open) => !open && props.onClose()}>
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-lg">
        <DialogHeader>
          <DialogTitle className="wrap-anywhere">{defLabel(d)}</DialogTitle>
          <DialogDescription>{where}</DialogDescription>
        </DialogHeader>
        {/* A long text scrolls inside the dialog: the buttons stay on the screen. */}
        <div className="-mx-1 max-h-[min(60vh,520px)] overflow-y-auto px-1">
          <DefinitionBody text={d.text} />
        </div>
        {d.level === 'folder' && <DefinitionUsage projectKey={props.projectKey} query={usage} usesOpen={usesOpen} onUsesOpen={setUsesOpen} />}
        <DialogFooter>
          <Button type="button" variant="outline" onClick={props.onClose}>
            Close
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

/** The link to a place that mentions a definition. A data set has no page of its own: its name shows. */
function UseLink({ projectKey, use }: { projectKey: string; use: DefinitionUse }) {
  const link = 'underline-offset-3 hover:underline'
  switch (use.kind) {
    case 'case':
      return (
        <Link to={`/p/${projectKey}/cases/${use.number}`} className={link}>
          <span className="font-mono text-xs text-muted-foreground">{caseId(projectKey, use.number)}</span> {use.title}
        </Link>
      )
    case 'shared_step':
      return (
        <Link to={`/p/${projectKey}/shared/${use.number}`} className={link}>
          <span className="font-mono text-xs text-muted-foreground">
            {projectKey}-S{use.number}
          </span>{' '}
          {use.title}
        </Link>
      )
    case 'folder':
      return (
        <Link to={`/p/${projectKey}/cases?folder=${use.id}`} className={link}>
          The folder {use.title}
        </Link>
      )
    default:
      return <span>The data set {use.title}</span>
  }
}

/** Each place whose current text mentions a definition, as a link. */
export function DefinitionUses({ projectKey, uses, className }: { projectKey: string; uses: DefinitionUse[]; className?: string }) {
  if (uses.length === 0) return <p className={cn('text-[13px] text-muted-foreground', className)}>No text mentions it yet.</p>
  return (
    <ul className={cn('flex flex-col gap-1 text-[13px]', className)}>
      {uses.map((u) => (
        <li key={`${u.kind}-${u.id}-${u.number}`}>
          <UseLink projectKey={projectKey} use={u} />
        </li>
      ))}
    </ul>
  )
}

/** Each save of a definition, newest first: what changed, who and when. */
export function DefinitionHistory({ changes, className }: { changes: DefinitionChange[]; className?: string }) {
  return (
    <ul className={cn('flex flex-col gap-1 text-[13px]', className)}>
      {changes.map((h, i) => (
        <li key={i} className="flex flex-wrap gap-x-2">
          <span>{h.summary}</span>
          <span className="text-muted-foreground">
            {h.by?.name ?? 'A removed member'} · {formatDate(h.at)}
          </span>
        </li>
      ))}
    </ul>
  )
}

/** One closed part of a dialog: a title with a count, and its content when it opens. */
function UsagePart(props: { title: string; count?: number; open?: boolean; onOpen?: (open: boolean) => void; children: ReactNode }) {
  return (
    <details className="group" open={props.open} onToggle={(e) => props.onOpen?.(e.currentTarget.open)}>
      <summary className="flex w-fit list-none items-center gap-1.5 rounded text-[13px] font-medium text-muted-foreground hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none [&::-webkit-details-marker]:hidden">
        <ChevronRight className="size-3.5 transition-transform duration-150 group-open:rotate-90" aria-hidden />
        {props.title}
        {props.count !== undefined && <span className="font-normal tabular-nums">{props.count}</span>}
      </summary>
      {/* A long list scrolls inside: the buttons of the dialog stay on the screen. */}
      <div className="mt-1.5 max-h-40 overflow-y-auto pl-5">{props.children}</div>
    </details>
  )
}

/**
 * "Used in" and "History" of a definition of a folder, closed, in its dialog. The Definitions page lists the
 * definitions of the project only (owner, 2026-12-18), so this is the place where a folder definition shows them.
 * usesOpen opens "Used in": the dialog opens it when a mention refuses a delete.
 */
function DefinitionUsage(props: {
  projectKey: string
  query: UseQueryResult<DefinitionDetail>
  usesOpen: boolean
  onUsesOpen: (open: boolean) => void
}) {
  const q = props.query
  const content = (part: (d: DefinitionDetail) => ReactNode) =>
    q.data ? (
      part(q.data)
    ) : q.isError ? (
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[13px]">
        <span className="text-red">{errorText(q.error)}</span>
        <Button type="button" variant="outline" size="sm" loading={q.isFetching} onClick={() => void q.refetch()}>
          Try again
        </Button>
      </div>
    ) : (
      <SkeletonLines lines={2} label="Loading" className="max-w-60" />
    )
  return (
    <div className="flex flex-col gap-2 border-t border-line-soft pt-3">
      <UsagePart title="Used in" count={q.data?.used_in.length} open={props.usesOpen} onOpen={props.onUsesOpen}>
        {content((d) => (
          <DefinitionUses projectKey={props.projectKey} uses={d.used_in} />
        ))}
      </UsagePart>
      <UsagePart title="History" count={q.data?.history.length}>
        {content((d) => (
          <DefinitionHistory changes={d.history} />
        ))}
      </UsagePart>
    </div>
  )
}

/** The text of a definition, with its lines and indents. */
export function DefinitionBody({ text, className }: { text: string; className?: string }) {
  const json = useMemo(() => definitionJson(text), [text])
  if (json !== undefined) return <JsonTree value={json} className={className} />
  return text ? (
    <p className={cn('text-sm leading-normal wrap-anywhere whitespace-pre-wrap text-ink-soft', className)}>{text}</p>
  ) : (
    <p className={cn('text-sm text-muted-foreground', className)}>No details yet.</p>
  )
}

/**
 * The part of a definition that a mention points to: the whole text, or the value at the keys of its JSON
 * ([[name.key]]). An object or a list shows as a tree. When the keys find nothing, a note says why, and the whole text
 * follows, so the reader still finds the value.
 */
export function DefinitionPart({ text, name, keys, className }: { text: string; name: string; keys: string[]; className?: string }) {
  if (keys.length === 0) return <DefinitionBody text={text} className={className} />
  const part = jsonPart(text, keys)
  if ('value' in part) {
    const v = part.value
    if (typeof v === 'object' && v !== null) return <JsonTree value={v} className={className} />
    return (
      <p className={cn('font-mono text-sm leading-normal wrap-anywhere whitespace-pre-wrap', className)}>
        {v === '' ? <span className="font-sans text-muted-foreground">Empty text</span> : typeof v === 'string' ? v : String(v)}
      </p>
    )
  }
  return (
    <>
      <p className={cn('flex items-start gap-1.5 text-sm text-amber', className)}>
        <TriangleAlert className="mt-[3px] size-3.5 shrink-0" aria-hidden />
        {'notJson' in part ? `The details of “${name}” are not JSON, so they have no key “${keys.join('.')}”.` : `“${name}” has no key “${part.missing}”.`}
      </p>
      <DefinitionBody text={text} className={className} />
    </>
  )
}

/** The small tag that says where a definition comes from. */
export function FromTag({ children }: { children: ReactNode }) {
  return <span className="max-w-full shrink-0 truncate rounded bg-muted px-1.5 py-px text-[11px] leading-4 whitespace-nowrap text-muted-foreground">{children}</span>
}

/**
 * The definitions of one place, one line each: the name only, as a step shows it ("Category: name"). A click opens the definition with its text (to change it,
 * or to read it). A long name wraps.
 */
export function DefinitionLines(props: { items: DefRow[]; label: string; onOpen: (index: number) => void; openLabel: (name: string) => string }) {
  return (
    <ul aria-label={props.label} className="flex flex-col gap-0.5">
      {props.items.map((d, i) => (
        <li key={`${defKey(d.name)}-${i}`} className="flex min-w-0">
          <button
            type="button"
            aria-label={props.openLabel(defLabel(d))}
            onClick={() => props.onOpen(i)}
            className="-ml-[9px] flex w-[calc(100%+9px)] min-w-0 items-start gap-2 rounded-lg border border-transparent px-2 py-1 text-left hover:bg-accent/60 focus-visible:border-ring focus-visible:bg-accent/60 focus-visible:outline-none"
          >
            <BookText className="mt-[3.5px] size-3.5 shrink-0 text-muted-foreground" aria-hidden />
            <span className="min-w-0 text-sm leading-normal wrap-anywhere">{defLabel(d)}</span>
          </button>
        </li>
      ))}
    </ul>
  )
}

/** The ID of a folder, as a case shows its ID: CHK-F12. */
export function FolderIdTag({ projectKey, id }: { projectKey: string; id: number }) {
  return <CopyId id={folderId(projectKey, id)} />
}
