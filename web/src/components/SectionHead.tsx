import type { ReactNode } from 'react'

/**
 * The header of a section of a case or of a folder: the title, a muted hint next to it, and the add links on the
 * right of the title. On a narrow column the links wrap below the title.
 */
export function SectionHead(props: { id?: string; title: string; hint?: string; note?: ReactNode; actions?: ReactNode }) {
  return (
    <div className="flex flex-wrap items-center gap-x-2.5 gap-y-1">
      <h2 id={props.id} className="text-[15px] leading-6 font-semibold text-foreground">
        {props.title}
      </h2>
      {props.hint && <span className="text-xs text-muted-foreground">{props.hint}</span>}
      {props.note}
      {props.actions && <div className="ml-auto flex flex-wrap gap-x-5">{props.actions}</div>}
    </div>
  )
}
