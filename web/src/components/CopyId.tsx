import { useEffect, useRef, useState } from 'react'
import type { MouseEvent } from 'react'
import { Check, Copy } from 'lucide-react'
import { toast } from 'sonner'
import { cn } from '@/lib/utils'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { copyText } from '@/lib/helpers'

/** Copies the ID on a click: a check for 1.5 s and a message, or a message that the browser blocked it. */
function useCopy(id: string) {
  const [copied, setCopied] = useState(false)
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined)
  useEffect(() => () => clearTimeout(timer.current), [])
  return {
    copied,
    copy: (e: MouseEvent) => {
      e.stopPropagation()
      copyText(id).then(
        () => {
          setCopied(true)
          clearTimeout(timer.current)
          timer.current = setTimeout(() => setCopied(false), 1500)
          toast.success(`Copied ${id}`)
        },
        () => toast.error(`Cannot copy ${id}. The browser blocked the clipboard. Select the ID in this message and copy it.`),
      )
    },
  }
}

function CopyIcon({ copied, className }: { copied: boolean; className?: string }) {
  return copied ? <Check className={cn('size-3 text-green print:hidden', className)} aria-hidden /> : <Copy className={cn('size-3 print:hidden', className)} aria-hidden />
}

/** The ID of a case, folder, shared step or run, as a button that copies the ID: gray text with no fill at rest, a fill
 * and the copy icon on hover and focus. The padding holds the fill, so the text does not move; the place that puts it
 * at the start of a line lines its text up with a negative margin (FolderPath, run page). */
export function CopyId({ id, className, hint = true }: { id: string; className?: string; hint?: boolean }) {
  const { copied, copy } = useCopy(id)
  const button = (
    <button
      type="button"
      onClick={copy}
      aria-label={`Copy ID ${id}`}
      className={cn(
        'group inline-flex w-fit items-center gap-1 rounded px-2 py-0.5 font-mono text-xs text-ink-soft outline-none hover:bg-accent focus-visible:bg-accent focus-visible:ring-2 focus-visible:ring-ring',
        className,
      )}
    >
      {id}
      <CopyIcon copied={copied} className={copied ? undefined : 'opacity-0 group-hover:opacity-100 group-focus-visible:opacity-100'} />
    </button>
  )
  // hint false: no "Copy ID" tooltip, for a dense table where it would cover the control of the row above. The copy
  // icon on hover still says what a click does.
  if (!hint) return button
  return (
    <Tooltip>
      <TooltipTrigger asChild>{button}</TooltipTrigger>
      <TooltipContent side="top">Copy ID</TooltipContent>
    </Tooltip>
  )
}

/** A small copy icon button for an ID that is a link or sits in a list row. */
export function CopyIdButton({ id, className }: { id: string; className?: string }) {
  const { copied, copy } = useCopy(id)
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <button
          type="button"
          onClick={copy}
          aria-label={`Copy ID ${id}`}
          className={cn(
            'inline-flex size-6 shrink-0 items-center justify-center rounded-md text-muted-foreground outline-none hover:bg-accent hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring print:hidden',
            className,
          )}
        >
          <CopyIcon copied={copied} />
        </button>
      </TooltipTrigger>
      <TooltipContent side="top">Copy ID</TooltipContent>
    </Tooltip>
  )
}

/** The ID of a data row as a chip that copies its tag (the ID with an "@"), to paste into a test. */
export function CopyTag({ id }: { id: string }) {
  const { copied, copy } = useCopy(`@${id}`)
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <button
          type="button"
          onClick={copy}
          aria-label={`Copy tag @${id}`}
          className="group inline-flex h-6 items-center gap-1 rounded-md bg-muted px-1.5 font-mono text-xs whitespace-nowrap text-ink-soft outline-none hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring"
        >
          {id}
          <CopyIcon copied={copied} className={copied ? undefined : 'opacity-0 group-hover:opacity-100 group-focus-visible:opacity-100'} />
        </button>
      </TooltipTrigger>
      <TooltipContent side="top">Copy tag @{id}</TooltipContent>
    </Tooltip>
  )
}
