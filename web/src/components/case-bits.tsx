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

