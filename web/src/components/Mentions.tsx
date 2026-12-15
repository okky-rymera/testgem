import { BookText } from 'lucide-react'
import { Popover } from 'radix-ui'
import {
  type ComponentProps,
  type KeyboardEvent,
  type MouseEvent,
  type PointerEvent,
  type ReactNode,
  type Ref,
  useContext,
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
} from 'react'

import { DefinitionPart, FromTag } from '@/components/Definitions'
import { defKey, definitionPreview, findMention, jsonPart, jsonPreview, mentionTitle } from '@/lib/helpers'
import { MentionContext, MentionInfoContext, type MentionOption } from '@/lib/mentions'
import { cn } from '@/lib/utils'

/**
 * The text fields inside can mention these definitions with [[name]]. project: the definitions of the project, for the
 * lines of a shared step. ready: false while the definitions load or when their load failed. With no value, both are
 * the ones of the MentionProvider around this one.
 */
export function MentionProvider(props: { options: MentionOption[] | null; project?: MentionOption[] | null; ready?: boolean; children: ReactNode }) {
  const outer = useContext(MentionInfoContext)
  const info = { project: props.project === undefined ? outer.project : props.project, ready: props.ready ?? outer.ready }
  return (
    <MentionContext value={props.options}>
      <MentionInfoContext value={info}>{props.children}</MentionInfoContext>
    </MentionContext>
  )
}

/** The text before the caret that starts a mention: "[[" and what follows it on the line. */
const openMention = /\[\[([^[\]\n]{0,200})$/

function setRef<T>(ref: Ref<T> | undefined, value: T) {
  if (typeof ref === 'function') ref(value)
  else if (ref) ref.current = value
}

/** The styles that place the text in a text field: a copy with these styles wraps at the same letters. */
const textStyles = [
  'paddingTop',
  'paddingRight',
  'paddingBottom',
  'paddingLeft',
  'borderTopWidth',
  'borderRightWidth',
  'borderBottomWidth',
  'borderLeftWidth',
  'borderTopStyle',
  'borderRightStyle',
  'borderBottomStyle',
  'borderLeftStyle',
  'fontFamily',
  'fontSize',
  'fontWeight',
  'fontStyle',
  'lineHeight',
  'letterSpacing',
  'wordSpacing',
  'textIndent',
  'textTransform',
  'tabSize',
  'boxSizing',
] as const

const mentionSplit = /(\[\[[^[\]\n]{1,200}\]\])/g
const hasMention = /\[\[[^[\]\n]{1,200}\]\]/

/** The whole mention around the caret: the caret is after its first "[" and before its last "]". */
function mentionAt(text: string, pos: number) {
  for (const m of text.matchAll(mentionSplit)) {
    const start = m.index
    const end = start + m[0].length
    if (start < pos && pos < end) return { start, end, name: m[0].slice(2, -2) }
  }
  return null
}

/**
 * The place in the text of a mention under the pointer, from the start of the mention ("[[" included): inside the name.
 * The tag shows the name with no brackets, so a place in the name is 2 more.
 */
function placeInMention(e: MouseEvent<HTMLSpanElement>, length: number) {
  const name = e.currentTarget.querySelector('[data-name]')?.firstChild
  let node: Node | null = null
  let offset = length - 4
  if ('caretPositionFromPoint' in document) {
    const p = document.caretPositionFromPoint(e.clientX, e.clientY)
    if (p) [node, offset] = [p.offsetNode, p.offset]
  } else if ('caretRangeFromPoint' in document) {
    const r = (document as Document).caretRangeFromPoint(e.clientX, e.clientY)
    if (r) [node, offset] = [r.startContainer, r.startOffset]
  }
  if (!name || node !== name) offset = length - 4
  return Math.min(Math.max(offset + 2, 2), length - 2)
}

/** The definition that a mention finds, and if it is there: a key that the JSON of the definition does not have is not. */
function lookUp(name: string, options: MentionOption[]) {
  const found = findMention(name, options)
  const option = found?.def
  const keys = found?.keys ?? []
  const ok = option !== undefined && (keys.length === 0 || 'value' in jsonPart(option.text, keys))
  return {
    option,
    keys,
    ok,
    title: option ? mentionTitle(option.name, keys) : '',
  }
}

/**
 * A mention with the card of its definition. The pointer on it for 0.3 s opens the card below it; the card stays while
 * the pointer is on the mention or the card, and closes with Esc. The card does not take the focus: it is a preview.
 */
function MentionHover({ name, options, ...span }: { name: string; options: MentionOption[] } & ComponentProps<'span'>) {
  const { option, keys, title } = lookUp(name, options)
  const [open, setOpen] = useState(false)
  const timer = useRef<number | undefined>(undefined)
  useEffect(() => () => window.clearTimeout(timer.current), [])
  const later = (fn: () => void, ms: number) => {
    window.clearTimeout(timer.current)
    timer.current = window.setTimeout(fn, ms)
  }
  const leave = (e: PointerEvent) => e.pointerType === 'mouse' && later(() => setOpen(false), 200)
  return (
    <Popover.Root open={open} onOpenChange={setOpen}>
      <Popover.Anchor asChild>
        <span
          {...span}
          onPointerEnter={(e) => e.pointerType === 'mouse' && later(() => setOpen(true), open ? 0 : 300)}
          onPointerLeave={leave}
          onPointerDown={() => window.clearTimeout(timer.current)}
        />
      </Popover.Anchor>
      <Popover.Portal>
        <Popover.Content
          side="bottom"
          align="start"
          sideOffset={6}
          collisionPadding={8}
          onOpenAutoFocus={(e) => e.preventDefault()}
          onCloseAutoFocus={(e) => e.preventDefault()}
          onPointerEnter={() => window.clearTimeout(timer.current)}
          onPointerLeave={leave}
          // React passes a click in the card to the parents of the mention, also through the portal: a click on a toggle
          // of the tree must not start the edit of the precondition line around the mention.
          onClick={(e) => e.stopPropagation()}
          aria-label={option ? `Definition ${title}` : 'No definition'}
          className="z-50 flex max-h-[min(420px,70vh,var(--radix-popover-content-available-height))] w-[min(420px,calc(100vw-16px))] flex-col gap-2 overflow-y-auto rounded-lg border bg-popover p-3.5 text-popover-foreground shadow-md outline-none data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:animate-in data-[state=open]:fade-in-0"
        >
          {option ? (
            <>
              <div className="flex flex-wrap items-center gap-2">
                <span className="text-sm font-semibold wrap-anywhere">{title}</span>
                <FromTag>{option.from}</FromTag>
              </div>
              <DefinitionPart text={option.text} name={option.name} keys={keys} className="text-[13px]" />
            </>
          ) : (
            <p className="text-[13px] text-muted-foreground">There is no definition named “{name}” here.</p>
          )}
        </Popover.Content>
      </Popover.Portal>
    </Popover.Root>
  )
}

/** The colours of a mention tag: blue for a definition that the text can mention, amber for a name with no definition. */
const tagColors = (ok: boolean) => (ok ? 'bg-blue-soft text-blue-dark' : 'bg-amber-soft text-amber')

/**
 * One mention in the coloured copy of a field, as a tag: the book and the name, with no brackets. The brackets keep
 * their room with no colour, so the copy wraps at the same letters as the field: the book is in the room of "[[",
 * and the name moves right (a move that takes no room) into the room of "]]". A click puts the caret in the name.
 *
 * A name that wraps to the next line does not move: the move would push the end of its first line past the text, and
 * start its next line after the left edge. That tag has no book: the brackets keep their room as space around it.
 */
function ColorMention(props: { text: string; options: MentionOption[]; editable: boolean; onClick: (offset: number) => void }) {
  const name = props.text.slice(2, -2)
  const { ok } = lookUp(name, props.options)
  const nameRef = useRef<HTMLSpanElement>(null)
  const [wrapped, setWrapped] = useState(false)
  useLayoutEffect(() => {
    const el = nameRef.current
    if (!el) return
    // A name on more than one line has more than one box. A new width of the field can wrap it, with the same text.
    const check = () => setWrapped(el.getClientRects().length > 1)
    check()
    const layer = el.parentElement?.parentElement
    if (!layer) return
    const watch = new ResizeObserver(check)
    watch.observe(layer)
    return () => watch.disconnect()
  }, [props.text])
  return (
    <MentionHover
      name={name}
      options={props.options}
      // The press does not start a selection in the copy: the click puts the caret in the field.
      onMouseDown={(e) => e.preventDefault()}
      onClick={(e) => props.onClick(placeInMention(e, props.text.length))}
      className={cn(
        'pointer-events-auto rounded-[5px]',
        props.editable ? 'cursor-text' : 'cursor-default',
        tagColors(ok),
        // A ring paints the space around the tag and takes no room.
        ok ? 'shadow-[0_0_0_1.5px_var(--blue-soft)]' : 'shadow-[0_0_0_1.5px_var(--amber-soft)]',
      )}
    >
      <span className="relative text-transparent">
        [[
        {!wrapped && (
          <BookText className={cn('absolute top-1/2 left-[2.5px] size-3 -translate-y-1/2', ok ? 'text-blue-dark' : 'text-amber')} aria-hidden />
        )}
      </span>
      <span ref={nameRef} data-name className={cn('relative', !wrapped && 'left-[7.5px]')}>
        {name}
      </span>
      <span className="text-transparent">]]</span>
    </MentionHover>
  )
}

/**
 * A mention in a text at rest (a precondition, a line of a shared step): a tag with a book and the name. Inside a
 * MentionProvider the pointer on it opens the card of its definition, and a name with no definition is amber.
 */
function MentionTag({ name }: { name: string }) {
  const found = useContext(MentionContext)
  // Before the definitions are there, the tag is blue with no card.
  const options = useContext(MentionInfoContext).ready ? found : null
  const className = cn('rounded-[5px] px-1.5 py-px', tagColors(!options || lookUp(name, options).ok))
  const inner = (
    <>
      <BookText className="mr-1 inline size-3 align-[-1px]" aria-hidden />
      {name}
    </>
  )
  if (!options) return <span className={className}>{inner}</span>
  return (
    <MentionHover name={name} options={options} className={className}>
      {inner}
    </MentionHover>
  )
}

/** A text of a step or a precondition at rest: each {name} as a small code chip, and each [[name]] as a mention tag. */
export function TextChips({ text }: { text: string }): ReactNode[] {
  return text.split(/(\{[a-z][a-z0-9_]*\}|\[\[[^[\]\n]{1,200}\]\])/g).map((part, i) =>
    /^\{[a-z][a-z0-9_]*\}$/.test(part) ? (
      <span key={i} className="rounded-[5px] bg-green-soft px-1.5 py-px font-mono text-xs text-green">
        {part}
      </span>
    ) : /^\[\[.*\]\]$/.test(part) ? (
      <MentionTag key={i} name={part.slice(2, -2)} />
    ) : (
      part
    ),
  )
}

/**
 * The text of a field that is not in use, with each [[name]] as a tag: blue for a definition that the field can
 * mention, amber for a name with no definition. It lies over the field with the same letters, size and wrap, so nothing
 * moves when the field takes the focus and shows its own text again. A click on the plain text goes through it to the
 * field; a click on a name puts the caret in the name (onMention). A field that cannot change (editable false) shows
 * the tags and their cards only.
 */
function MentionColors(props: { text: string; options: MentionOption[]; editable: boolean; scroll: number; onMention: (pos: number) => void }) {
  const layer = useRef<HTMLDivElement | null>(null)
  useLayoutEffect(() => {
    const el = layer.current
    // The field is the cell before this one.
    const field = el?.previousElementSibling
    if (!el || !(field instanceof HTMLTextAreaElement)) return
    const cs = getComputedStyle(field)
    for (const k of textStyles) el.style[k] = cs[k]
    el.style.borderColor = 'transparent'
    el.scrollTop = props.scroll
  })
  const parts = props.text.split(mentionSplit)
  // Where each part starts in the text.
  const starts = parts.map((_, i) => parts.slice(0, i).join('').length)
  return (
    <div ref={layer} aria-hidden className="pointer-events-none overflow-hidden wrap-break-word whitespace-pre-wrap [grid-area:1/1]">
      {parts.map((part, i) => {
        if (i % 2 === 0) return part
        return <ColorMention key={i} text={part} options={props.options} editable={props.editable} onClick={(offset) => props.onMention(starts[i] + offset)} />
      })}
      {/* A last empty line keeps its height, as in the field. */}
      {props.text.endsWith('\n') && '\u200b'}
    </div>
  )
}

/** One line of the mention list: a definition, or a key of the JSON of a definition (key). insert: the text of the mention. */
type Choice = {
  label: string
  insert: string
  side: string
  preview: string
  key: boolean
}

/**
 * The lines of the mention list for the text of a mention. After the name of a definition whose text is a JSON object
 * or list, and a dot, the list has the keys at that place ([[Order.items.0.]]), then the names that match. Else the
 * definitions whose name has the text. A whole mention (whole) has its own definition or key first, then the others:
 * a pick changes it.
 */
function choices(text: string, whole: boolean, options: MentionOption[]): { items: Choice[]; label: string; empty: string } {
  const named = (o: MentionOption): Choice => ({ label: o.name, insert: o.name, side: o.from, preview: o.text ? definitionPreview(o.text) : '', key: false })
  const k = defKey(text)
  // The names that have the text: the ones that start with it first; else the order of the list (the nearest first).
  const byName = options.filter((o) => defKey(o.name).includes(k)).sort((a, b) => Number(defKey(b.name).startsWith(k)) - Number(defKey(a.name).startsWith(k)))
  const exact = findMention(text, options)
  if (exact && exact.keys.length === 0) {
    // A whole mention of a definition: that definition first, then all the others, to change it to another one.
    const rest = whole ? options.filter((o) => o !== exact.def) : byName.filter((o) => o !== exact.def)
    return { items: [exact.def, ...rest].slice(0, 8).map(named), label: 'Definitions', empty: '' }
  }
  const dot = text.lastIndexOf('.')
  const base = dot > 0 ? findMention(text.slice(0, dot), options) : undefined
  const part = base && jsonPart(base.def.text, base.keys)
  const v = part && 'value' in part ? part.value : undefined
  if (base && typeof v === 'object' && v !== null) {
    const typed = text.slice(dot + 1)
    const t = typed.toLowerCase()
    const all: [string, unknown][] = Array.isArray(v) ? v.map((x, i) => [String(i), x]) : Object.entries(v)
    const own = whole ? all.find(([key]) => key === typed) : undefined
    const keys = own
      ? [own, ...all.filter((e) => e !== own)]
      : all.filter(([key]) => key.toLowerCase().includes(t)).sort((a, b) => Number(b[0].toLowerCase().startsWith(t)) - Number(a[0].toLowerCase().startsWith(t)))
    const path = [base.def.name, ...base.keys]
    const items: Choice[] = keys.map(([key, x]) => ({ label: key, insert: [...path, key].join('.'), side: '', preview: jsonPreview(x), key: true }))
    // All the keys of an object (up to 50, the list scrolls), then a few names.
    return {
      items: [...items.slice(0, 50), ...byName.slice(0, 8).map(named)],
      label: `Keys of ${mentionTitle(base.def.name, base.keys)}`,
      empty: `“${mentionTitle(base.def.name, base.keys)}” has no key “${typed}”.`,
    }
  }
  return {
    items: byName.slice(0, 8).map(named),
    label: 'Definitions',
    empty:
      options.length === 0
        ? 'No definitions here yet.'
        : base
          ? `“${mentionTitle(base.def.name, base.keys)}” has no keys: only JSON objects and lists have keys.`
          : `No definition named “${text}”.`,
  }
}

/**
 * A text field that offers the definitions of its MentionProvider. "[[" opens a list of the names below the field;
 * the next letters filter it. A click in a whole mention opens the list too, with that definition first: a pick
 * takes the place of the whole mention. After the name of a JSON definition, a dot lists its keys: a pick inserts
 * "[[name.key]]". Up and Down move in the list, Enter or Tab inserts "[[name]]", Esc closes the list. The
 * focus stays in the field (the list is named by aria-activedescendant). A field that is disabled or read-only shows
 * the mention tags and their cards, with no list. Outside a MentionProvider it is a plain text field.
 */
export function MentionTextarea({ ref, onKeyDown, onChange, onSelect, onClick, onFocus, onBlur, className, ...props }: ComponentProps<'textarea'>) {
  const options = useContext(MentionContext)
  const field = useRef<HTMLTextAreaElement | null>(null)
  // The mention that the list completes: "[[" and the text after it, or a whole mention (whole: its end is known).
  const [query, setQuery] = useState<{
    start: number
    end: number | null
    text: string
    whole: boolean
  } | null>(null)
  // The start of the mention whose list Esc closed: it opens again when the caret goes to another mention.
  const dismissed = useRef<number | null>(null)
  const [active, setActive] = useState(0)
  const listId = useId()
  // The keys move the active line: a long list scrolls to it.
  useEffect(() => {
    document.getElementById(`${listId}-${active}`)?.scrollIntoView({ block: 'nearest' })
  }, [active, listId])
  // A field with the focus shows its own text; a field without it shows the mentions in colour.
  const [focused, setFocused] = useState(props.autoFocus ?? false)
  const [scroll, setScroll] = useState(0)

  /**
   * Finds the mention at the caret. how: what moved the caret. A whole mention opens the list on a click or on
   * typing in it; a move of the caret with the keys keeps a list that is open, and opens none.
   */
  const look = (el: HTMLTextAreaElement, how: 'type' | 'click' | 'select') => {
    if (!options || el.disabled || el.readOnly) return
    const pos = el.selectionStart
    const one = pos === el.selectionEnd
    const whole = one ? mentionAt(el.value, pos) : null
    const m = one && !whole ? openMention.exec(el.value.slice(0, pos)) : null
    const found = whole
      ? { start: whole.start, end: whole.end, text: whole.name, whole: true }
      : m
        ? { start: pos - m[0].length, end: null, text: m[1], whole: false }
        : null
    if (found?.start !== dismissed.current) dismissed.current = null
    setQuery((q) => {
      let next = found
      if (next?.whole && how === 'select' && q?.start !== next.start) next = null
      if (next && next.start === dismissed.current) next = null
      if (next?.text !== q?.text || next?.start !== q?.start) setActive(0)
      return next
    })
  }

  /** A click on a name in the coloured copy: the field takes the focus with the caret there, and the list opens. */
  const clickMention = (pos: number) => {
    const el = field.current
    if (!el || el.disabled || el.readOnly) return
    el.focus()
    el.setSelectionRange(pos, pos)
    look(el, 'click')
  }

  const list = query && options ? choices(query.text, query.whole, options) : null
  const matches = list?.items ?? []
  const open = query !== null && options !== null

  function pick(o: Choice) {
    const el = field.current
    if (!el || !query) return
    const pos = el.selectionStart
    // A whole mention: the pick takes its place. Else the brackets that close the mention, when they are there.
    const end = query.end ?? (el.value.slice(pos).startsWith(']]') ? pos + 2 : pos)
    const text = `[[${o.insert}]]`
    el.focus()
    el.setSelectionRange(query.start, end)
    // insertText keeps the undo of the browser. It changes the field as typing does, so its onChange runs.
    if (!document.execCommand('insertText', false, text)) {
      const value = el.value.slice(0, query.start) + text + el.value.slice(end)
      Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value')?.set?.call(el, value)
      el.dispatchEvent(new Event('input', { bubbles: true }))
      el.setSelectionRange(query.start + text.length, query.start + text.length)
    }
    setQuery(null)
  }

  function keys(e: KeyboardEvent<HTMLTextAreaElement>) {
    // A key that picks a word in an input method (Chinese, Japanese, Korean) is part of the typing.
    if (open && matches.length > 0 && !e.nativeEvent.isComposing) {
      if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
        e.preventDefault()
        setActive((i) => (i + (e.key === 'ArrowDown' ? 1 : matches.length - 1)) % matches.length)
        return
      }
      if (e.key === 'Enter' || e.key === 'Tab') {
        e.preventDefault()
        pick(matches[Math.min(active, matches.length - 1)])
        return
      }
    }
    if (open && e.key === 'Escape') {
      // The list closes; a dialog around the field stays open.
      e.preventDefault()
      e.stopPropagation()
      dismissed.current = query.start
      setQuery(null)
      return
    }
    onKeyDown?.(e)
  }

  const value = String(props.value ?? props.defaultValue ?? '')
  // Before the definitions are there, the field shows its own text: a name is not marked "no definition" by mistake.
  const { ready } = useContext(MentionInfoContext)
  const colors = options !== null && ready && !focused && hasMention.test(value)

  const textarea = (
    <textarea
      {...props}
      className={cn(className, options && '[grid-area:1/1]', colors && 'text-transparent!')}
      onFocus={(e) => {
        setFocused(true)
        onFocus?.(e)
      }}
      onBlur={(e) => {
        setFocused(false)
        setScroll(e.currentTarget.scrollTop)
        onBlur?.(e)
      }}
      ref={(el) => {
        field.current = el
        setRef(ref, el)
      }}
      aria-autocomplete={options ? 'list' : undefined}
      aria-controls={open ? listId : undefined}
      aria-activedescendant={open && matches.length > 0 ? `${listId}-${Math.min(active, matches.length - 1)}` : undefined}
      onKeyDown={keys}
      onChange={(e) => {
        onChange?.(e)
        look(e.currentTarget, 'type')
      }}
      onSelect={(e) => {
        onSelect?.(e)
        look(e.currentTarget, 'select')
      }}
      onClick={(e) => {
        onClick?.(e)
        look(e.currentTarget, 'click')
      }}
    />
  )
  if (!options)
    return (
      <textarea
        {...props}
        ref={ref}
        className={className}
        onKeyDown={onKeyDown}
        onChange={onChange}
        onSelect={onSelect}
        onClick={onClick}
        onFocus={onFocus}
        onBlur={onBlur}
      />
    )

  return (
    <Popover.Root open={open} onOpenChange={(o) => !o && setQuery(null)}>
      {/* The field and its coloured copy share one cell of a grid, so they have the same size. */}
      <div className="grid min-w-0">
        <Popover.Anchor asChild>{textarea}</Popover.Anchor>
        {colors && <MentionColors text={value} options={options} editable={!props.disabled && !props.readOnly} scroll={scroll} onMention={clickMention} />}
      </div>
      <Popover.Portal>
        <Popover.Content
          side="bottom"
          align="start"
          sideOffset={4}
          collisionPadding={8}
          // The focus stays in the text field.
          onOpenAutoFocus={(e) => e.preventDefault()}
          onCloseAutoFocus={(e) => e.preventDefault()}
          onInteractOutside={(e) => e.target === field.current && e.preventDefault()}
          className="z-50 w-80 max-w-[calc(100vw-16px)] overflow-hidden rounded-lg border bg-popover p-1 text-popover-foreground shadow-md"
        >
          {matches.length > 0 ? (
            <div role="listbox" id={listId} aria-label={list?.label} className="max-h-80 overflow-y-auto">
              {matches.map((o, i) => (
                <div
                  key={o.insert}
                  id={`${listId}-${i}`}
                  role="option"
                  aria-selected={i === Math.min(active, matches.length - 1)}
                  // The focus stays in the field: the press does not take it.
                  onMouseDown={(e) => e.preventDefault()}
                  onClick={() => pick(o)}
                  onMouseMove={() => setActive(i)}
                  className="flex cursor-pointer flex-col gap-0.5 rounded-md px-2.5 py-1.5 aria-selected:bg-accent"
                >
                  {o.key ? (
                    // A key and its value on one line, as in the tree.
                    <span className="flex min-w-0 items-baseline gap-3 font-mono text-xs leading-5">
                      <span className="max-w-[60%] shrink-0 truncate font-medium">{o.label}</span>
                      <span className="min-w-0 truncate text-muted-foreground">{o.preview}</span>
                    </span>
                  ) : (
                    <>
                      <span className="flex items-baseline gap-2 text-[13px]">
                        <span className="min-w-0 truncate font-medium">{o.label}</span>
                        <span className="ml-auto shrink-0 text-xs text-muted-foreground">{o.side}</span>
                      </span>
                      {o.preview && <span className="truncate text-xs text-muted-foreground">{o.preview}</span>}
                    </>
                  )}
                </div>
              ))}
            </div>
          ) : (
            <p role="status" className="px-2.5 py-1.5 text-[13px] text-muted-foreground">
              {list?.empty}
            </p>
          )}
        </Popover.Content>
      </Popover.Portal>
    </Popover.Root>
  )
}
