import { useId, useRef, useState } from 'react'

/** The list with the item at from put at to. */
export function moveItem<T>(list: T[], from: number, to: number): T[] {
  if (from === to || from < 0 || from >= list.length || to < 0 || to >= list.length) return list
  const next = [...list]
  const [item] = next.splice(from, 1)
  next.splice(to, 0, item)
  return next
}

/** The data type of a reorder drag. A drop counts only in the list that the drag started in. */
const dragType = 'application/x-testgem-reorder'
/** The drag that runs now: a drag carries no readable data until its drop, so the list and the place stay here. */
let active: { list: string; from: number } | null = null

/** Where an item lands: before or after the item under the pointer. */
export type DropPlace = { index: number; side: 'before' | 'after' }

/** The handlers of two props objects, one after the other (a step also takes the drop of a screenshot). */
export function withHandlers<T extends Record<string, unknown>>(a: T, b: Record<string, unknown>): T {
  const out: Record<string, unknown> = { ...a }
  for (const [k, f] of Object.entries(b)) {
    const g = out[k]
    out[k] =
      typeof f === 'function' && typeof g === 'function'
        ? (...args: unknown[]) => {
            g(...args)
            f(...args)
          }
        : f
  }
  return out as T
}

/**
 * The drag of a list in a new order, by the handle of each item. axis "y": a list from top to bottom; "x": the columns
 * of a table. A press on the handle (handleProps) lets the item start a drag, and the item takes the drop (itemProps): the half of the item
 * under the pointer says if the item lands before or after it. onMove gets the old and the new place. A move puts a
 * message in the live region (liveText), for a screen reader, and the focus on the handle at the new place.
 */
export function useReorder(opts: {
  count: number
  disabled?: boolean
  axis?: 'x' | 'y'
  /** The name of an item for the message, for example "step 3" or "the precondition “The shop is open”". */
  name: (i: number) => string
  onMove: (from: number, to: number) => void
}) {
  const list = useId()
  const [dragging, setDragging] = useState<number | null>(null)
  // The item whose handle is pressed now: it is draggable while the press lasts.
  const [grabbed, setGrabbed] = useState<number | null>(null)
  const [drop, setDrop] = useState<DropPlace | null>(null)
  const [liveText, setLiveText] = useState('')
  const handles = useRef<(HTMLButtonElement | null)[]>([])
  const on = !opts.disabled && opts.count > 1
  const axis = opts.axis ?? 'y'

  const mine = () => active !== null && active.list === list
  // A drop ends the press too: its move can turn the moves off (a save runs), and then the item has no dragend handler.
  const end = () => {
    active = null
    setGrabbed(null)
    setDragging(null)
    setDrop(null)
  }
  // The new place of the item from a drop before or after the item at index.
  const target = (from: number, p: DropPlace) => {
    const at = p.side === 'before' ? p.index : p.index + 1
    return at > from ? at - 1 : at
  }

  // The place of the item that a menu moved: the menu gives the focus back when it is gone, after its animation.
  const menuFocus = useRef<number | null>(null)
  /**
   * Moves the item, says it, and puts the focus on the handle of the item at its new place. menu: the move comes from
   * the menu of a handle, which calls focusAfterMenu when it closes.
   */
  const move = (from: number, to: number, menu = false) => {
    if (to === from || to < 0 || to >= opts.count) return
    const name = opts.name(from)
    opts.onMove(from, to)
    setLiveText(`Moved ${name} to position ${to + 1} of ${opts.count}.`)
    if (menu) menuFocus.current = to
    else requestAnimationFrame(() => handles.current[to]?.focus())
  }
  /** The menu of the handle at i closed: the focus goes to the handle of the moved item, or back to this handle. */
  const focusAfterMenu = (i: number) => {
    const at = menuFocus.current ?? i
    menuFocus.current = null
    handles.current[at]?.focus()
  }

  // The handle keeps its ref while the moves are off (a save runs), so the focus can go to it after a move. A press on
  // the handle makes its item draggable until the press ends: the item starts the drag, not the button, because
  // Firefox starts no drag from a button.
  const handleProps = (i: number) => ({
    ref: (el: HTMLButtonElement | null) => {
      handles.current[i] = el
    },
    ...(on && {
      onPointerDown: (e: React.PointerEvent) => {
        if (e.button !== 0) return
        setGrabbed(i)
        // The press can end away from the handle; a drag ends it with no pointerup, and its dragend clears it.
        window.addEventListener('pointerup', () => setGrabbed(null), { once: true })
      },
    }),
  })

  const itemProps = (i: number) =>
    on
      ? {
          draggable: grabbed === i,
          onDragStart: (e: React.DragEvent) => {
            // Only a drag of the handle of this item: not of a picture or a text in it, nor of a list inside it.
            if (grabbed !== i || e.target !== e.currentTarget) return
            active = { list, from: i }
            e.dataTransfer.effectAllowed = 'move'
            e.dataTransfer.setData(dragType, list)
            const box = e.currentTarget.getBoundingClientRect()
            e.dataTransfer.setDragImage(e.currentTarget, e.clientX - box.left, e.clientY - box.top)
            setDragging(i)
          },
          onDragEnd: (e: React.DragEvent) => {
            if (e.target !== e.currentTarget) return
            end()
          },
          onDragOver: (e: React.DragEvent) => {
            if (!mine() || !e.dataTransfer.types.includes(dragType)) return
            e.preventDefault()
            e.dataTransfer.dropEffect = 'move'
            const box = e.currentTarget.getBoundingClientRect()
            const before = axis === 'y' ? e.clientY < box.top + box.height / 2 : e.clientX < box.left + box.width / 2
            const side = before ? 'before' : 'after'
            if (drop?.index !== i || drop.side !== side) setDrop({ index: i, side })
          },
          onDrop: (e: React.DragEvent) => {
            if (!mine() || !active || !drop) return
            e.preventDefault()
            const from = active.from
            const to = target(from, drop)
            end()
            move(from, to)
          },
        }
      : {}

  /** The drop line of the item: before it, after it, or none. The place that the dragged item has now shows none. */
  const lineAt = (i: number): 'before' | 'after' | null => {
    if (dragging === null || drop?.index !== i) return null
    return target(dragging, drop) === dragging ? null : drop.side
  }

  return { on, count: opts.count, axis, dragging, lineAt, move, focusAfterMenu, handleProps, itemProps, liveText }
}
