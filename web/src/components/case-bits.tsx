import { Folder } from 'lucide-react'

import { cn } from '@/lib/utils'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { useUsers } from '@/api/hooks'
import { caseStatus, initials } from '@/lib/helpers'
import type { CaseState } from '@/lib/helpers'


export function Pill({ className, title, children }: { className?: string; title?: string; children: React.ReactNode }) {
  return (
    <span title={title} className={cn('rounded-full px-2 py-0.5 text-[11px] font-semibold whitespace-nowrap', className)}>
      {children}
    </span>
  )
}

export function StatusPill({ c }: { c: CaseState }) {
  const s = caseStatus(c)
  return <Pill className={s.className}>{s.text}</Pill>
}

export function Tag({ children }: { children: React.ReactNode }) {
  return (
    <span className="rounded bg-track px-2 py-0.5 text-xs font-medium whitespace-nowrap text-foreground">
      {children}
    </span>
  )
}

/** A tag that a case gets from one of its folders: muted, with a folder icon, and no remove button. */
export function FolderTagChip({ tag, folder }: { tag: string; folder: string }) {
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <span
          tabIndex={0}
          aria-label={`${tag}, from the folder ${folder}`}
          className="inline-flex items-center gap-1 rounded border border-dashed border-input px-2 py-[1px] text-xs font-medium whitespace-nowrap text-ink-soft focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
        >
          <Folder className="size-3" aria-hidden />
          {tag}
        </span>
      </TooltipTrigger>
      <TooltipContent side="top">From the folder {folder}</TooltipContent>
    </Tooltip>
  )
}

/** The photo of a member, or the initials. With an ID, the photo comes from the list of members. */
export function Avatar({ name, id }: { name: string; id?: number }) {
  const users = useUsers()
  const photo = id === undefined ? '' : (users.data?.find((u) => u.id === id)?.photo ?? '')
  if (photo) return <img src={photo} alt="" className="size-6 shrink-0 rounded-full object-cover" />
  return (
    <span className="flex size-6 shrink-0 items-center justify-center rounded-full bg-accent text-[10px] font-bold">
      {initials(name)}
    </span>
  )
}


/** The outline of a gear (lucide "settings"), on a 24 px grid. */
const gearPath =
  'M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2z'

/** The tests of a data row for its gear: the first one and how many there are, null for none, or not known yet. */
export type RowTest = { id: number; count: number } | null | 'unknown'

/**
 * The sign of a data row: a blue gear with a check when a test covers the row, a gray gear with an X when no
 * test covers it, an amber gear with "!" when more than one test covers it. The shape differs too, not only the colour. It is decoration: the control or the text next to
 * it says the state in words.
 */
export function RowGear({ automated, unknown, clash, className }: { automated?: boolean; unknown?: boolean; clash?: boolean; className?: string }) {
  if (clash)
    return (
      <svg viewBox="0 0 24 24" aria-hidden className={cn('size-[18px] shrink-0 text-amber', className)}>
        <path d={gearPath} fill="none" stroke="currentColor" strokeWidth="2" strokeLinejoin="round" />
        <circle cx="12" cy="12" r="5" fill="currentColor" />
        <path d="M12 9.4v3M12 14.6v.01" fill="none" className="stroke-background" strokeWidth="1.8" strokeLinecap="round" />
      </svg>
    )
  // Not known yet: a test computes its row, and no CI report named its rows. A gray gear with an empty centre.
  if (unknown)
    return (
      <svg viewBox="0 0 24 24" aria-hidden className={cn('size-[18px] shrink-0 text-not-automated', className)}>
        <path d={gearPath} fill="none" stroke="currentColor" strokeWidth="2" strokeLinejoin="round" />
        <circle cx="12" cy="12" r="3.6" fill="none" stroke="currentColor" strokeWidth="1.8" />
      </svg>
    )
  return (
    <svg viewBox="0 0 24 24" aria-hidden className={cn('size-[18px] shrink-0', automated ? 'text-blue' : 'text-not-automated', className)}>
      <path d={gearPath} fill="none" stroke="currentColor" strokeWidth="2" strokeLinejoin="round" />
      <circle cx="12" cy="12" r="5" fill="currentColor" />
      {automated ? (
        <path d="M9.6 12.1l1.6 1.6 3.2-3.4" fill="none" className="stroke-background" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" />
      ) : (
        <path d="M10.2 10.2l3.6 3.6M13.8 10.2l-3.6 3.6" fill="none" className="stroke-background" strokeWidth="1.8" strokeLinecap="round" />
      )}
    </svg>
  )
}
