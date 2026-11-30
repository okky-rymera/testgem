import { cn } from '@/lib/utils'
import { caseStatus, initials } from '@/lib/helpers'
import type { CaseState } from '@/lib/helpers'


export function Pill({ className, children }: { className?: string; children: React.ReactNode }) {
  return (
    <span className={cn('rounded-full px-2 py-0.5 text-[11px] font-semibold whitespace-nowrap', className)}>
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
    <span className="rounded bg-[#E2E1DA] px-2 py-0.5 text-xs font-medium whitespace-nowrap text-[#26282D]">
      {children}
    </span>
  )
}

export function Avatar({ name }: { name: string }) {
  return (
    <span className="flex size-6 shrink-0 items-center justify-center rounded-full bg-[#EEEDE8] text-[10px] font-bold">
      {initials(name)}
    </span>
  )
}

