import { BookText, ChevronRight, TriangleAlert } from 'lucide-react'
import { type FormEvent, type ReactNode, useId, useMemo, useState } from 'react'
import { Link } from 'react-router'

import { ApiError, errorText } from '@/api/client'
import type { DefinitionEntry } from '@/api/types'
import { Field } from '@/components/Field'
import { JsonTree } from '@/components/JsonTree'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { defKey, definitionJson, folderId, jsonPart, looksLikeJson } from '@/lib/helpers'
import { defFrom } from '@/lib/mentions'
import { cn } from '@/lib/utils'

/** The limits of the server: a name of 120 characters, a text of 10,000. */
const maxName = 120
const maxText = 10000

/** A definition as the lists show it. */
export type DefRow = { name: string; text: string; from?: string }

/** The problem with a name before it goes to the server, or "". */
function nameProblem(name: string) {
  if (name.trim() === '') return 'Enter a name.'
  if (/[[\]]/.test(name)) return 'Use a name with no [ or ].'
  if ([...name.trim()].length > maxName) return `Use ${maxName} characters or less.`
  return ''
}

/**
 * Make or change a definition: its name and its text. "Delete definition" is at the bottom left when onDelete is set.
 * taken gives the problem of a name that the place has already. An error of the server shows at its field.
 */
export function DefinitionDialog(props: {
  title: string
  /** One line below the title: where the definition belongs. */
  where: string
  action: string
  initial?: { name: string; text: string }
  taken?: (name: string) => string
  onSubmit: (v: { name: string; text: string }) => Promise<unknown> | void
  /** false: the person said no to the question of the delete. The dialog stays open. */
  onDelete?: () => Promise<unknown> | void | false
  onClose: () => void
}) {
  const ids = useId()
  const [name, setName] = useState(props.initial?.name ?? '')
  const [text, setText] = useState(props.initial?.text ?? '')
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
  const [errors, setErrors] = useState<{ name?: string; text?: string; form?: string }>({})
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
      setErrors(field === 'name' || field === 'text' ? { [field]: errorText(err) } : { form: errorText(err) })
      setBusy(null)
    }
  }

  function submit(e: FormEvent) {
    e.preventDefault()
    // The dialog can be inside another form in the React tree (the case editor): its submit must not reach it.
    e.stopPropagation()
    const problem = nameProblem(name) || props.taken?.(name.trim().split(/\s+/).join(' ')) || ''
    const tooLong = [...text].length > maxText ? `Use ${maxText.toLocaleString('en-US')} characters or less.` : ''
    if (problem || tooLong) {
      setErrors({ name: problem || undefined, text: tooLong || undefined })
      document.getElementById(problem ? `${ids}-name` : `${ids}-text`)?.focus()
      return
    }
    void run('save', () => props.onSubmit({ name: name.trim().split(/\s+/).join(' '), text: text.replace(/\s+$/, '') }))
  }

  return (
    <Dialog open onOpenChange={(open) => !open && busy === null && props.onClose()}>
      <DialogContent className="sm:max-w-lg">
        <form onSubmit={submit} className="flex flex-col gap-4">
          <DialogHeader>
            <DialogTitle>{props.title}</DialogTitle>
            <DialogDescription>{props.where}</DialogDescription>
          </DialogHeader>
          <Field id={`${ids}-name`} label="Name" error={errors.name} hint={<>A step mentions it as [[{name.trim() || 'name'}]].</>}>
            <Input
              id={`${ids}-name`}
              value={name}
              aria-invalid={!!errors.name}
              autoFocus
              placeholder="Admin user"
              onChange={(e) => {
                setName(e.target.value)
                // The error goes as soon as the name is good.
                if (errors.name && !nameProblem(e.target.value) && !props.taken?.(e.target.value.trim())) setErrors((x) => ({ ...x, name: undefined }))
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
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle className="wrap-anywhere">{d.name}</DialogTitle>
          <DialogDescription>{where}</DialogDescription>
        </DialogHeader>
        {/* A long text scrolls inside the dialog: the buttons stay on the screen. */}
        <div className="-mx-1 max-h-[min(60vh,520px)] overflow-y-auto px-1">
          <DefinitionBody text={d.text} />
        </div>
        <DialogFooter>
          <Button type="button" variant="outline" onClick={props.onClose}>
            Close
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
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
  return <span className="shrink-0 rounded bg-muted px-1.5 py-px text-[11px] leading-4 whitespace-nowrap text-muted-foreground">{children}</span>
}

/**
 * The definitions of one place, one line each: the name only, with its place for one of another place. A click
 * opens the definition with its text (to change it, or to read it). A long name wraps.
 */
export function DefinitionLines(props: { items: DefRow[]; label: string; onOpen: (index: number) => void; openLabel: (name: string) => string }) {
  return (
    <ul aria-label={props.label} className="flex max-w-[760px] flex-col gap-0.5">
      {props.items.map((d, i) => (
        <li key={`${defKey(d.name)}-${i}`} className="flex min-w-0">
          <button
            type="button"
            aria-label={props.openLabel(d.name)}
            onClick={() => props.onOpen(i)}
            className="-ml-[9px] flex w-fit max-w-[calc(100%+9px)] min-w-0 items-start gap-2 rounded-lg border border-transparent px-2 py-1 text-left hover:bg-accent/60 focus-visible:border-ring focus-visible:bg-accent/60 focus-visible:outline-none"
          >
            <BookText className="mt-[3.5px] size-3.5 shrink-0 text-muted-foreground" aria-hidden />
            <span className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5 text-sm leading-normal">
              <span className="wrap-anywhere">{d.name}</span>
              {d.from && <FromTag>{d.from}</FromTag>}
            </span>
          </button>
        </li>
      ))}
    </ul>
  )
}

/** "the folders A and B and the project": where the inherited definitions come from. */
function sources(items: DefinitionEntry[]) {
  const folders = [...new Set(items.filter((d) => d.level === 'folder').map((d) => d.folder_name))]
  const parts: string[] = []
  if (folders.length > 0) parts.push(`the ${folders.length === 1 ? 'folder' : 'folders'} ${folders.join(', ')}`)
  if (items.some((d) => d.level === 'project')) parts.push('the project')
  return parts.join(' and ')
}

/**
 * The definitions that a case or a folder gets from the folders above it and from the project, in one closed line.
 * A definition with the name of an own one is not in the line: the own one takes its place.
 */
export function InheritedDefinitions(props: { projectKey: string; items: DefinitionEntry[]; own: string[] }) {
  const [open, setOpen] = useState(false)
  const [viewing, setViewing] = useState<DefinitionEntry | null>(null)
  const items: DefinitionEntry[] = []
  for (const d of props.items) if (!props.own.some((n) => defKey(n) === defKey(d.name)) && !items.some((x) => defKey(x.name) === defKey(d.name))) items.push(d)
  if (items.length === 0) return null
  return (
    <div className="flex flex-col">
      <button
        type="button"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        className="mt-0.5 -ml-1.5 flex min-h-7 w-fit items-start gap-1.5 rounded-md px-1.5 py-[3px] text-left text-[13px] leading-[21px] text-muted-foreground hover:bg-accent/60 hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
      >
        <ChevronRight className={cn('mt-[3.5px] size-3.5 shrink-0 transition-transform duration-150', open && 'rotate-90')} aria-hidden />
        {items.length}
        {props.own.length > 0 ? ' more' : ''} from {sources(items)}
      </button>
      {open && (
        <DefinitionLines
          items={items.map((d) => ({ name: d.name, text: d.text, from: defFrom(d) }))}
          label="Definitions from the folders and the project"
          openLabel={(name) => `Open the definition ${name}`}
          onOpen={(i) => setViewing(items[i])}
        />
      )}
      {viewing && <DefinitionViewDialog projectKey={props.projectKey} def={viewing} onClose={() => setViewing(null)} />}
    </div>
  )
}

/** The ID of a folder, as a case shows its ID: CHK-F12. */
export function FolderIdTag({ projectKey, id }: { projectKey: string; id: number }) {
  return <span className="w-fit rounded bg-muted px-2 py-0.5 font-mono text-xs text-ink-soft">{folderId(projectKey, id)}</span>
}
