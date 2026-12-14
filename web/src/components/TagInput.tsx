import { Loader2, X } from 'lucide-react'
import { type ChangeEvent, type KeyboardEvent, type ReactNode, useId, useRef, useState } from 'react'

import { Tag } from '@/components/case-bits'
import { cleanTag } from '@/lib/helpers'
import { cn } from '@/lib/utils'

/**
 * Tags as chips, with a field that adds one. Enter or a comma adds the text, a
 * pick from the suggestions adds it at once, Backspace in an empty field
 * removes the last tag, and a click outside adds the text. Esc calls onClose.
 * The suggestions leave out the tags of the list. A tag in busy shows a
 * spinner in place of its remove button while its remove saves.
 */
export function TagInput(props: {
  id?: string
  label?: string
  tags: string[]
  suggestions?: string[]
  readOnly?: boolean
  /** The chips with their remove buttons, and no field. */
  noField?: boolean
  busy?: string[]
  /** A promise of false (a failed save) puts the tag back in the field. */
  onAdd: (tag: string) => void | Promise<boolean>
  onRemove: (tag: string) => void
  /** Chips after the own tags, for example the tags of the folders. */
  extra?: ReactNode
  autoFocus?: boolean
  /** Esc, or a click outside: the field closes. */
  onClose?: () => void
  placeholder?: string
  className?: string
}) {
  const [text, setText] = useState('')
  const listId = useId()
  // Esc drops the text: the blur that follows must not add it.
  const cancelled = useRef(false)
  const options = (props.suggestions ?? []).filter((t) => !props.tags.includes(t))

  function add(value: string) {
    const t = cleanTag(value)
    setText('')
    if (!t || props.tags.includes(t)) return
    void Promise.resolve(props.onAdd(t)).then((ok) => {
      if (ok === false) setText((cur) => cur || t)
    })
  }
  function keys(e: KeyboardEvent<HTMLInputElement>) {
    if (e.nativeEvent.isComposing || e.keyCode === 229) return
    if (e.key === 'Enter' || e.key === ',') {
      e.preventDefault()
      add(text)
    } else if (e.key === 'Escape' && props.onClose) {
      e.preventDefault()
      cancelled.current = true
      setText('')
      props.onClose()
    } else if (e.key === 'Backspace' && text === '' && props.tags.length > 0) {
      props.onRemove(props.tags[props.tags.length - 1])
    }
  }
  function change(e: ChangeEvent<HTMLInputElement>) {
    // A pick from the list of suggestions adds the tag at once.
    const picked = (e.nativeEvent as InputEvent).inputType === 'insertReplacementText' || !(e.nativeEvent instanceof InputEvent)
    if (picked && options.includes(e.target.value)) add(e.target.value)
    else setText(e.target.value)
  }

  return (
    <div
      className={cn(
        'flex min-h-8 flex-wrap items-center gap-1 rounded-md border border-input px-1.5 py-1 focus-within:outline-2 focus-within:outline-ring/40',
        props.className,
      )}
    >
      {props.tags.map((t) => (
        <Tag key={t}>
          {t}
          {!props.readOnly &&
            (props.busy?.includes(t) ? (
              <Loader2 role="status" aria-label={`Removing tag ${t}`} className="ml-1 inline-block size-3 animate-spin align-middle motion-reduce:animate-none" />
            ) : (
              <button
                type="button"
                aria-label={`Remove tag ${t}`}
                className="ml-1 align-middle"
                // The field keeps the focus, so a remove does not close it.
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => props.onRemove(t)}
              >
                <X className="size-3" aria-hidden />
              </button>
            ))}
        </Tag>
      ))}
      {props.extra}
      {!props.readOnly && !props.noField && (
        <>
          <input
            id={props.id}
            aria-label={props.label}
            value={text}
            list={options.length > 0 ? listId : undefined}
            autoFocus={props.autoFocus}
            onChange={change}
            onKeyDown={keys}
            onBlur={() => {
              if (!cancelled.current) add(text)
              cancelled.current = false
              props.onClose?.()
            }}
            placeholder={props.placeholder ?? (props.tags.length ? '' : 'Add a tag, then Enter')}
            className="h-6 w-36 bg-transparent px-1 text-[13px] outline-none placeholder:text-muted-foreground/70"
          />
          {options.length > 0 && (
            <datalist id={listId}>
              {options.map((t) => (
                <option key={t} value={t} />
              ))}
            </datalist>
          )}
        </>
      )}
    </div>
  )
}
