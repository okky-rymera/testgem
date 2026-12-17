import { Check, Loader2, Pencil } from 'lucide-react'
import { type KeyboardEvent, type ReactNode, useEffect, useLayoutEffect, useRef, useState } from 'react'

import type { Folder } from '@/api/types'
import { LongText } from '@/components/LongText'
import { Markdown } from '@/components/Markdown'
import { AddLink } from '@/components/Preconditions'
import { charCount, cutText, maxFolderDescription, scrollerOf, showError } from '@/lib/helpers'
import { cn } from '@/lib/utils'

type Field = 'name' | 'description'
type Both<T> = Record<Field, T>
/** A field that is open: its text, if its last save failed, and if it takes the focus when it opens. */
type Open = { draft: string; failed: boolean; focus: boolean }
/** The save of a field: the text that shows while it saves, then "Saved". */
type Saving = { text: string; saved: boolean }

/**
 * The name and the description of an open folder, edited in place. A member
 * who can change the folder clicks the name or the description. Each field
 * saves on its own: Enter or a click outside saves, Esc cancels, and
 * Shift+Enter makes a new line in the description. An empty name keeps the
 * old name. At rest the hover background hugs the text and the pencil is after
 * it; an empty description is the link "Add a description". The description is
 * Markdown, shown formatted: a click on a link follows the link, and the pencil
 * button is the way in by the keyboard. The field takes the full width, and its
 * text stays at the place of the text at rest; the description field is 20 px
 * taller, for the Markdown hint.
 * A long description shows its first lines and "Show more" (LongText); the field has all of it.
 * A viewer sees the formatted text.
 */
export function FolderHeading(props: {
  folder: Folder
  canEdit: boolean
  /** A save sends only the field that changed: the server keeps the stored value of the other. */
  onSave: (change: { name?: string; description?: string }) => Promise<unknown>
  /**
   * The links that add the first item of a part of the folder ("Add a definition", "Add a precondition"). They share
   * one row with "Add a description" when the description is empty, else they are in one row below the description.
   */
  addLinks?: ReactNode
}) {
  const { folder, canEdit } = props
  const [open, setOpen] = useState<Both<Open | null>>({ name: null, description: null })
  const [saving, setSaving] = useState<Both<Saving | null>>({ name: null, description: null })
  // The fields that are open now, for the code that runs after a save.
  const openNow = useRef(open)
  useEffect(() => {
    openNow.current = open
  }, [open])
  // A field that ends by Enter or Esc must not save again when it loses the focus.
  const closing = useRef<Both<boolean>>({ name: false, description: false })
  const timers = useRef<Both<number | undefined>>({ name: undefined, description: undefined })
  const area = useRef<HTMLTextAreaElement>(null)
  const nameButton = useRef<HTMLButtonElement>(null)
  const descButton = useRef<HTMLButtonElement>(null)
  useEffect(() => {
    const t = timers.current
    return () => {
      window.clearTimeout(t.name)
      window.clearTimeout(t.description)
    }
  }, [])

  // The description field grows with its text. The measure makes the field one line high for a
  // moment. With a long text the page gets shorter then, and the browser moves it up: put it back.
  useLayoutEffect(() => {
    const el = area.current
    if (!el) return
    const page = scrollerOf(el)
    const top = page?.scrollTop ?? 0
    el.style.height = 'auto'
    el.style.height = `${el.scrollHeight + 2}px`
    if (page && page.scrollTop !== top) page.scrollTop = top
  }, [open.description])

  const stored = (field: Field) => (field === 'name' ? folder.name : folder.description)
  const shown = (field: Field) => saving[field]?.text ?? stored(field)
  const setOpenField = (field: Field, value: Open | null) => setOpen((x) => ({ ...x, [field]: value }))
  const setSavingField = (field: Field, value: Saving | null) => setSaving((x) => ({ ...x, [field]: value }))

  const start = (field: Field) => {
    window.clearTimeout(timers.current[field])
    closing.current[field] = false
    setOpenField(field, { draft: shown(field), failed: false, focus: true })
    setSavingField(field, null)
  }
  const back = (field: Field) => requestAnimationFrame(() => (field === 'name' ? nameButton : descButton).current?.focus())

  async function finish(field: Field, keyboard: boolean) {
    const cur = open[field]
    if (closing.current[field] || !cur) return
    closing.current[field] = true
    const text = cur.draft.trim()
    setOpenField(field, null)
    if (keyboard) back(field)
    if (text === stored(field) || (field === 'name' && text === '')) return
    setSavingField(field, { text, saved: false })
    try {
      // Only this field goes: a name that another member saved meanwhile stays.
      await props.onSave(field === 'name' ? { name: text } : { description: text })
      setSavingField(field, { text, saved: true })
      window.clearTimeout(timers.current[field])
      timers.current[field] = window.setTimeout(() => setSavingField(field, null), 2000)
    } catch (err) {
      showError(err)
      setSavingField(field, null)
      closing.current[field] = false
      // The field opens again with the text. A person who opened it again meanwhile keeps
      // the new text. It takes the focus only when the other field is closed.
      const again = openNow.current[field]
      const other = openNow.current[field === 'name' ? 'description' : 'name']
      setOpenField(field, { draft: again ? again.draft : cur.draft, failed: true, focus: !again && !other })
    }
  }
  const cancel = (field: Field) => {
    closing.current[field] = true
    setOpenField(field, null)
    back(field)
  }
  const keys = (e: KeyboardEvent, field: Field) => {
    // Enter and Esc also pick or drop a word in an input method (Chinese, Japanese, Korean).
    // That key is part of the typing: it does not save or cancel.
    if (e.nativeEvent.isComposing || e.keyCode === 229) return
    if (e.key === 'Escape') {
      e.preventDefault()
      cancel(field)
    } else if (e.key === 'Enter' && !(field === 'description' && e.shiftKey)) {
      e.preventDefault()
      void finish(field, true)
    }
  }

  // The field takes the full width of the column. The text at rest and in the field is at
  // the same place: the negative margin offsets the border and the padding.
  const nameBox =
    'flex h-9 w-[calc(100%+18px)] -mx-[9px] items-center gap-2 rounded-lg border border-transparent px-2 text-left font-display text-xl leading-tight font-semibold'
  const descBox =
    'block w-[calc(100%+18px)] -mx-[9px] rounded-lg border border-transparent px-2 py-1 text-left text-sm leading-normal wrap-anywhere whitespace-pre-wrap'
  const on = (failed: boolean) => cn('bg-card outline-none ring-3', failed ? 'border-red ring-red/20' : 'border-ring ring-ring/30')
  // The name and the description at rest use the same parts: a button with a box that hugs
  // the text (the hover background), the save status right after the text, and the pencil
  // inside the box at its right end. The pencil shows on hover and focus, and always on a
  // touch screen. The box is never wider than the field.
  const trigger = 'group -mx-[9px] flex w-fit max-w-[calc(100%+18px)] cursor-text text-left select-text focus-visible:outline-none'
  const hug = 'min-w-0 rounded-lg border border-transparent px-2 group-hover:bg-accent/60 group-focus-visible:border-ring group-focus-visible:bg-accent/60'
  const pen = 'shrink-0 text-muted-foreground opacity-0 group-hover:opacity-100 group-focus-visible:opacity-100 [@media(hover:none)]:opacity-100'
  // The description field keeps the room of the pencil on its right (8 px padding, 6 px gap
  // and the 14 px pencil), so its lines wrap at the same words as at rest.
  const penRoom = 'pr-[28px]'
  // A drag that selects text in the name or the description does not open the field. A
  // selection in another part of the page does not stop the click.
  const selecting = (el: HTMLElement) => {
    const sel = window.getSelection()
    return !!sel && !sel.isCollapsed && el.contains(sel.anchorNode)
  }

  if (!canEdit) {
    return (
      <div className="flex flex-col gap-1">
        <h1 className={nameBox}>
          <span className="truncate">{folder.name}</span>
        </h1>
        {folder.description && (
          <div className="flex flex-col py-[5px]">
            <LongText>
              <Markdown text={folder.description} />
            </LongText>
          </div>
        )}
      </div>
    )
  }

  // "Saving…", then "Saved" for 2 seconds, right after the name, or at the right end of the
  // first line of the description (the description is blocks of formatted text).
  const status = (field: Field) => {
    const s = saving[field]
    if (!s) return null
    const Icon = s.saved ? Check : Loader2
    const icon = cn('size-3.5', !s.saved && 'animate-spin')
    const color = s.saved ? 'text-green' : 'text-muted-foreground'
    const text = s.saved ? 'Saved' : 'Saving…'
    return field === 'name' ? (
      <span role="status" className={cn('ml-2 inline-flex shrink-0 items-center gap-1 font-sans text-xs font-medium whitespace-nowrap', color)}>
        <Icon className={icon} aria-hidden />
        {text}
      </span>
    ) : (
      <span role="status" className={cn('mt-[2.5px] inline-flex shrink-0 items-center gap-1 text-xs font-medium whitespace-nowrap', color)}>
        <Icon className={icon} aria-hidden />
        {text}
      </span>
    )
  }

  const name = open.name
  const desc = open.description
  const length = desc ? charCount(desc.draft) : 0
  const description = shown('description')
  return (
    <div className="flex flex-col gap-1">
      <div>
        {name ? (
          <input
            aria-label="Folder name"
            aria-invalid={name.failed}
            className={cn(nameBox, on(name.failed))}
            value={name.draft}
            autoFocus={name.focus}
            onChange={(e) => setOpenField('name', { ...name, draft: e.target.value })}
            onKeyDown={(e) => keys(e, 'name')}
            onBlur={() => void finish('name', false)}
          />
        ) : (
          <h1>
            <button
              ref={nameButton}
              type="button"
              title="Edit the name"
              className={cn(trigger, 'h-9 items-center')}
              onClick={(e) => !selecting(e.currentTarget) && start('name')}
            >
              <span className={cn(hug, 'flex h-9 items-center font-display text-xl leading-tight font-semibold')}>
                <span className="truncate">{shown('name')}</span>
                {status('name')}
                <Pencil className={cn(pen, 'ml-1.5 size-[15px]')} aria-hidden />
              </span>
            </button>
          </h1>
        )}
      </div>
      <div className="relative">
        {desc ? (
          <>
            <textarea
              ref={area}
              aria-label="Folder description"
              aria-invalid={desc.failed}
              rows={1}
              placeholder="Add a description"
              className={cn(
                descBox,
                on(desc.failed),
                penRoom,
                'resize-none overflow-hidden pb-6 text-foreground placeholder:text-muted-foreground',
              )}
              value={desc.draft}
              autoFocus={desc.focus}
              onFocus={(e) => e.currentTarget.setSelectionRange(e.currentTarget.value.length, e.currentTarget.value.length)}
              // The limit counts characters as the server does (an emoji is one), not as
              // maxLength does (an emoji is two). A longer paste is cut at the limit.
              onChange={(e) => setOpenField('description', { ...desc, draft: cutText(e.target.value, maxFolderDescription) })}
              onKeyDown={(e) => keys(e, 'description')}
              onBlur={() => void finish('description', false)}
            />
            <span className="pointer-events-none absolute right-24 bottom-[7px] left-0 truncate text-[11px] leading-none text-muted-foreground">
              Markdown: **bold**, _italic_, `code`, [link](url), - list, # heading
            </span>
            {length >= maxFolderDescription * 0.9 && (
              <span aria-live="polite" className="pointer-events-none absolute right-0 bottom-[7px] text-[11px] leading-none text-muted-foreground">
                {length.toLocaleString('en-US')} / {maxFolderDescription.toLocaleString('en-US')}
              </span>
            )}
          </>
        ) : description ? (
          // The formatted text holds links and headings, so it is not inside a button. A click
          // on the text opens the field; a click on a link follows the link. The pencil is a
          // real button, for the keyboard.
          <div className="flex flex-col">
            <LongText
              frame={(text) => (
                <div className="group -mx-[9px] flex w-fit max-w-[calc(100%+18px)]">
                  <div
                    className={cn(hug, 'flex cursor-text items-start gap-1.5 py-1 group-focus-within:bg-accent/60')}
                    onClick={(e) => {
                      if ((e.target as Element).closest('a, button') || selecting(e.currentTarget)) return
                      start('description')
                    }}
                  >
                    {text}
                    {status('description')}
                    <button
                      ref={descButton}
                      type="button"
                      aria-label="Edit the description"
                      title="Edit the description"
                      // In the middle of the first line, which is 21 px high.
                      className={cn(pen, 'mt-[3.5px] rounded-sm focus-visible:opacity-100 focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none')}
                      onClick={() => start('description')}
                    >
                      <Pencil className="size-3.5" aria-hidden />
                    </button>
                  </div>
                </div>
              )}
            >
              <Markdown text={description} />
            </LongText>
          </div>
        ) : (
          // An empty description is a text link with the height of one line of text, so the
          // field opens at the same place. The other add links share the row.
          <div className="flex flex-wrap items-center gap-x-5">
            <AddLink ref={descButton} onClick={() => start('description')}>
              Add a description
              {status('description')}
            </AddLink>
            {props.addLinks}
          </div>
        )}
      </div>
      {props.addLinks && (desc || description) && <div className={cn('flex flex-wrap items-center gap-x-5', !desc && 'mt-1')}>{props.addLinks}</div>}
    </div>
  )
}
