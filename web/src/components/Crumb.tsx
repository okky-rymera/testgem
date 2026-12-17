import { ChevronRight } from 'lucide-react'
import type { ComponentProps } from 'react'
import { Link } from 'react-router'

import { cn } from '@/lib/utils'

/** One link of the path above a title, or in the popover with the whole path: a gray background on hover. */
export function CrumbLink({ className, ...props }: ComponentProps<typeof Link>) {
  return <Link className={cn('rounded-sm px-1 py-0.5 text-muted-foreground hover:bg-accent hover:text-foreground', className)} {...props} />
}

/** The sign between two links of the path. */
export function CrumbChevron() {
  return <ChevronRight aria-hidden className="size-3.5 shrink-0 text-muted-foreground" />
}
