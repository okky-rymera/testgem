import { useEffect, useRef, useState } from 'react'
import { cn } from '@/lib/utils'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'

// A title on up to 2 lines. When the text is cut, the full title shows in a tooltip: on hover of the title, or when
// the row around it (the closest link or button) gets the keyboard focus. A title that fits has no tooltip.
export function ClampedTitle({ text, className }: { text: string; className?: string }) {
  const ref = useRef<HTMLSpanElement>(null)
  const [clamped, setClamped] = useState(false)
  const [hover, setHover] = useState(false)
  const [focus, setFocus] = useState(false)

  useEffect(() => {
    const el = ref.current
    if (!el) return
    let live = true
    const measure = () => {
      const cut = el.scrollHeight > el.clientHeight + 1
      setClamped(cut)
      if (!cut) setHover(false)
    }
    measure()
    // A web font that loads later can change the wrap but not the size of the box.
    document.fonts?.ready.then(() => live && measure())
    const observer = new ResizeObserver(measure)
    observer.observe(el)
    return () => {
      live = false
      observer.disconnect()
    }
  }, [text])

  useEffect(() => {
    const row = ref.current?.closest<HTMLElement>('a, button')
    if (!row) return
    const on = () => setFocus(row.matches(':focus-visible'))
    const off = () => setFocus(false)
    row.addEventListener('focus', on)
    row.addEventListener('blur', off)
    return () => {
      row.removeEventListener('focus', on)
      row.removeEventListener('blur', off)
    }
  }, [])

  return (
    <Tooltip
      open={clamped && (hover || focus)}
      onOpenChange={(open) => {
        setHover(open)
        if (!open) setFocus(false)
      }}
      delayDuration={500}
    >
      {/* A title that fits does not start the open of Radix at all, so it never puts the tooltips in the mode with no delay. */}
      <TooltipTrigger
        asChild
        onPointerMove={(e) => {
          if (!clamped) e.preventDefault()
        }}
      >
        <span ref={ref} className={cn('line-clamp-2 break-words', className)}>
          {text}
        </span>
      </TooltipTrigger>
      <TooltipContent side="top" align="start" className="max-w-[420px] text-left text-pretty">
        {text}
      </TooltipContent>
    </Tooltip>
  )
}
