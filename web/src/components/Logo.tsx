import { FlaskConical } from 'lucide-react'

import { cn } from '@/lib/utils'

export function LogoMark({ className }: { className?: string }) {
  return (
    <span
      className={cn('flex size-7 items-center justify-center rounded-lg bg-primary text-primary-foreground', className)}
    >
      <FlaskConical className="size-4" strokeWidth={2.2} aria-hidden />
    </span>
  )
}

export function Logo() {
  return (
    <span className="flex items-center gap-2.5">
      <LogoMark />
      <span className="font-display text-xl font-bold tracking-tight">testgem</span>
    </span>
  )
}
