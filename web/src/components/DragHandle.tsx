import { GripHorizontal, GripVertical, Loader2 } from 'lucide-react'
import { type CSSProperties, useState } from 'react'

import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import type { useReorder } from '@/lib/reorder'
import { cn } from '@/lib/utils'

type Reorder = ReturnType<typeof useReorder>

const words = {
  y: ['Move up', 'Move down', 'Move to top', 'Move to bottom'],
  x: ['Move left', 'Move right', 'Move to start', 'Move to end'],
}

/**
 * The handle of an item in a list that a person puts in a new order. A drag of the handle moves the item (the drop
 * line shows where it lands). A click, Enter or Space opens a menu with "Move up", "Move down", "Move to top" and
 * "Move to bottom" ("left", "right", "start", "end" for columns): a way with no drag, for the keyboard and for touch.
 * busy: a save of the order runs; the handle shows a spinner, and does nothing.
 * A handle of a column (axis "x") is a flat tab with a horizontal grip and a border, made to sit on the top edge of the
 * table, above the name: it takes no room beside the name.
 */
export function DragHandle(props: { reorder: Reorder; index: number; label: string; busy?: boolean; className?: string; style?: CSSProperties }) {
  const { reorder: r, index: i } = props
  const [open, setOpen] = useState(false)
  const { ref, ...drag } = r.handleProps(i)
  const [up, down, top, bottom] = words[r.axis]
  const off = !r.on || props.busy
  const last = r.count - 1
  const flat = r.axis === 'x'
  return (
    <span className={cn('relative flex shrink-0', props.className)} style={props.style}>
      <button
        ref={ref}
        type="button"
        aria-label={props.label}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-disabled={off || undefined}
        aria-busy={props.busy || undefined}
        title="Drag to move, or click to choose a place"
        onClick={() => !off && setOpen(true)}
        {...drag}
        className={cn(
          'flex items-center justify-center text-muted-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none [&_svg]:size-3.5',
          flat ? 'h-4 w-8 rounded border bg-card shadow-xs' : 'size-7 rounded-md',
          off ? 'cursor-default opacity-50' : 'cursor-grab hover:bg-accent hover:text-foreground active:cursor-grabbing',
        )}
      >
        {props.busy ? <Loader2 className="animate-spin motion-reduce:animate-none" aria-hidden /> : flat ? <GripHorizontal aria-hidden /> : <GripVertical aria-hidden />}
      </button>
      {/* The menu opens on a click, not on a press: a press on the handle starts a drag. This part only places the menu. */}
      <DropdownMenu open={open} onOpenChange={setOpen}>
        <DropdownMenuTrigger asChild>
          <span aria-hidden tabIndex={-1} className="pointer-events-none absolute inset-0" />
        </DropdownMenuTrigger>
        <DropdownMenuContent
          align="start"
          onCloseAutoFocus={(e) => {
            e.preventDefault()
            r.focusAfterMenu(i)
          }}
        >
          <DropdownMenuItem disabled={i === 0} onSelect={() => r.move(i, i - 1, true)}>
            {up}
          </DropdownMenuItem>
          <DropdownMenuItem disabled={i === last} onSelect={() => r.move(i, i + 1, true)}>
            {down}
          </DropdownMenuItem>
          <DropdownMenuItem disabled={i === 0} onSelect={() => r.move(i, 0, true)}>
            {top}
          </DropdownMenuItem>
          <DropdownMenuItem disabled={i === last} onSelect={() => r.move(i, last, true)}>
            {bottom}
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </span>
  )
}

/** The line that shows where a dragged item lands: before or after this item. The item needs the class "relative". */
export function DropLine(props: { at: 'before' | 'after' | null; axis?: 'x' | 'y' }) {
  if (!props.at) return null
  const x = props.axis === 'x'
  return (
    <span
      aria-hidden
      className={cn(
        'pointer-events-none absolute z-10 rounded-full bg-ring',
        x ? 'inset-y-0 w-0.5' : 'inset-x-0 h-0.5',
        x ? (props.at === 'before' ? '-left-px' : '-right-px') : props.at === 'before' ? '-top-px' : '-bottom-px',
      )}
    />
  )
}

/** The message of the last move, for a screen reader. No role "status": the "Saving…" and "Saved" of a line have it. */
export function MoveStatus(props: { text: string }) {
  return (
    <span aria-live="polite" className="sr-only">
      {props.text}
    </span>
  )
}
