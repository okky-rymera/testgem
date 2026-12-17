import { Check, ChevronDown, Plus, Search } from 'lucide-react'
import { Popover } from 'radix-ui'
import { type KeyboardEvent, useEffect, useId, useRef, useState } from 'react'

import { SkeletonLines } from '@/components/Loading'
import { categoriesOf, categoryProblem, defKey, oneSpace } from '@/lib/helpers'
import { cn } from '@/lib/utils'

type Option = { kind: 'pick' | 'add'; value: string; label: string }

/**
 * The select box of the category of a definition. A click opens the categories with a filter field at the top, at the
 * width of the box. "Add a new category" is always the last line: with a text in the filter it adds that text. A letter
 * typed on the closed box opens it with that letter. The value changes only with a pick: Esc keeps it.
 */
export function CategorySelect(props: { id: string; value: string; categories: string[]; loading: boolean; failed: boolean; invalid?: boolean; onChange: (category: string) => void }) {
  const ids = useId()
  const [open, setOpen] = useState(false)
  const [text, setText] = useState('')
  // "Add a new category" was chosen with no text: the field asks for the name.
  const [adding, setAdding] = useState(false)
  // The line that Enter picks, by its key: the list can change while it is open (the categories load). null: the first
  // line of a filter, else the category that is set.
  const [active, setActive] = useState<string | null>(null)
  const input = useRef<HTMLInputElement>(null)

  // A category that was just added is not in the project yet.
  const all = categoriesOf([...props.categories, props.value].map((category) => ({ category })))
  const typed = oneSpace(text)
  // The categories that start with the text come first.
  const starts = (c: string) => Number(defKey(c).startsWith(defKey(typed)))
  // A new category lists only the one that is the same word, so Enter never picks another one ("Homepage" for "Page").
  const matches = all
    .filter((c) => (adding ? defKey(c) === defKey(typed) : defKey(c).includes(defKey(typed))))
    .sort((a, b) => starts(b) - starts(a))
  const exact = all.some((c) => defKey(c) === defKey(typed))
  const problem = typed ? categoryProblem(typed) : ''
  const options: Option[] = [
    ...(typed || adding ? [] : [{ kind: 'pick' as const, value: '', label: 'No category' }]),
    ...(adding && !typed ? [] : matches.map((c) => ({ kind: 'pick' as const, value: c, label: c }))),
    ...(exact || problem || (adding && !typed) ? [] : [{ kind: 'add' as const, value: typed, label: typed ? `Add “${typed}”` : 'Add a new category' }]),
  ]
  const keyOf = (o: Option) => `${o.kind}-${defKey(o.value)}`
  const start = typed ? 0 : options.findIndex((o) => o.kind === 'pick' && defKey(o.value) === defKey(props.value))
  const found = options.findIndex((o) => keyOf(o) === active)
  const current = found >= 0 ? found : Math.max(0, start)
  const optionId = (i: number) => `${ids}-${i}`

  useEffect(() => {
    if (open) document.getElementById(`${ids}-${current}`)?.scrollIntoView({ block: 'nearest' })
  }, [open, current, ids])

  function show(first = '') {
    setText(first)
    setAdding(false)
    setActive(null)
    setOpen(true)
  }

  function pick(o: Option | undefined) {
    if (!o) return
    if (o.kind === 'add' && !o.value) {
      setAdding(true)
      setActive(null)
      input.current?.focus()
      return
    }
    props.onChange(o.value)
    setOpen(false)
  }

  function onKey(e: KeyboardEvent) {
    if (e.nativeEvent.isComposing) return
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      if (options.length > 0) setActive(keyOf(options[(current + (e.key === 'ArrowDown' ? 1 : -1) + options.length) % options.length]))
    } else if (e.key === 'Enter') {
      e.preventDefault()
      pick(options[current])
    }
  }

  const line = (o: Option, i: number) => (
    <div
      key={keyOf(o)}
      id={optionId(i)}
      role="option"
      aria-selected={o.kind === 'pick' && defKey(o.value) === defKey(props.value)}
      // The focus stays in the filter field.
      onMouseDown={(e) => e.preventDefault()}
      onMouseMove={() => setActive(keyOf(o))}
      onClick={() => pick(o)}
      className={cn('flex min-h-8 cursor-pointer items-center gap-2 rounded-sm px-2 py-1.5 text-sm', i === current && 'bg-accent text-accent-foreground')}
    >
      {o.kind === 'add' && <Plus className="size-4 shrink-0 text-muted-foreground" aria-hidden />}
      <span className={cn('min-w-0 flex-1 wrap-anywhere', o.kind === 'pick' && !o.value && 'text-muted-foreground')}>{o.label}</span>
      {o.kind === 'pick' && defKey(o.value) === defKey(props.value) && <Check className="size-4 shrink-0 text-muted-foreground" aria-hidden />}
    </div>
  )
  const picks = options.filter((o) => o.kind === 'pick')
  const add = options.find((o) => o.kind === 'add')

  return (
    // modal: the list scrolls with the wheel inside a dialog, and a click outside closes the list only.
    <Popover.Root open={open} onOpenChange={(o) => (o ? show() : setOpen(false))} modal>
      <Popover.Trigger asChild>
        <button
          type="button"
          id={props.id}
          role="combobox"
          aria-haspopup="listbox"
          aria-expanded={open}
          aria-controls={open ? `${ids}-list` : undefined}
          aria-invalid={props.invalid || undefined}
          onKeyDown={(e) => {
            if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
              e.preventDefault()
              show()
            } else if (e.key.length === 1 && e.key !== ' ' && !e.ctrlKey && !e.metaKey && !e.altKey) {
              e.preventDefault()
              show(e.key)
            }
          }}
          className="flex h-9 w-full max-w-xs items-center justify-between gap-2 rounded-md border border-input bg-transparent px-3 py-2 text-sm shadow-xs transition-[color,box-shadow] outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 aria-invalid:border-destructive aria-invalid:ring-destructive/20 dark:bg-input/30 dark:hover:bg-input/50 dark:aria-invalid:ring-destructive/40"
        >
          <span className={cn('min-w-0 truncate', !props.value && 'text-muted-foreground')}>{props.value || 'No category'}</span>
          <ChevronDown className="size-4 shrink-0 text-muted-foreground opacity-50" aria-hidden />
        </button>
      </Popover.Trigger>
      <Popover.Portal>
        <Popover.Content
          align="start"
          sideOffset={4}
          collisionPadding={8}
          aria-label="Category"
          className="z-50 flex w-(--radix-popover-trigger-width) flex-col overflow-hidden rounded-md border bg-popover text-popover-foreground shadow-md outline-none"
        >
          <div className="flex items-center gap-2 border-b px-3">
            {adding ? (
              <Plus className="size-4 shrink-0 text-muted-foreground" aria-hidden />
            ) : (
              <Search className="size-4 shrink-0 text-muted-foreground" aria-hidden />
            )}
            <input
              ref={input}
              autoFocus
              role="combobox"
              aria-label={adding ? 'Name of the new category' : 'Filter categories'}
              aria-expanded
              aria-controls={`${ids}-list`}
              aria-autocomplete="list"
              aria-activedescendant={options[current] ? optionId(current) : undefined}
              aria-invalid={!!problem}
              aria-describedby={problem ? `${ids}-problem` : undefined}
              autoComplete="off"
              data-1p-ignore
              data-lpignore="true"
              placeholder={adding ? 'Name of the new category' : 'Filter or add'}
              value={text}
              onChange={(e) => {
                setText(e.target.value)
                setActive(null)
              }}
              onKeyDown={onKey}
              className="h-9 min-w-0 flex-1 bg-transparent text-sm outline-none placeholder:text-muted-foreground"
            />
          </div>
          <div role="listbox" id={`${ids}-list`} aria-label="Categories" className="flex flex-col">
            {picks.length > 0 && <div className="max-h-56 overflow-y-auto p-1">{picks.map((o, i) => line(o, i))}</div>}
            {add && <div className={cn('p-1', picks.length > 0 && 'border-t')}>{line(add, options.length - 1)}</div>}
          </div>
          {props.loading && <SkeletonLines lines={2} label="Loading the categories" className="px-3 py-2.5" />}
          {props.failed && <p className="border-t px-3 py-2.5 text-[13px] text-red">The categories of the project did not load. You can still add one.</p>}
          {adding && !typed && <p className="px-3 py-2.5 text-[13px] text-muted-foreground">Type a name, then press Enter.</p>}
          {problem && (
            <p id={`${ids}-problem`} role="alert" className={cn('px-3 py-2.5 text-[13px] text-red', picks.length > 0 && 'border-t')}>
              {problem}
            </p>
          )}
        </Popover.Content>
      </Popover.Portal>
    </Popover.Root>
  )
}
