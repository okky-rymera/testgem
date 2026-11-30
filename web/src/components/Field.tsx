import type { ReactNode } from 'react'

import { Label } from '@/components/ui/label'

/** A form field: label, control, and the hint or the error below it. */
export function Field(props: { id: string; label: string; hint?: ReactNode; error?: string; children: ReactNode }) {
  return (
    <div className="flex flex-col gap-1.5">
      <Label htmlFor={props.id} className="text-[13px]">
        {props.label}
      </Label>
      {props.children}
      {props.error ? (
        <p role="alert" className="text-[13px] text-red">
          {props.error}
        </p>
      ) : (
        props.hint && <p className="text-[13px] text-muted-foreground">{props.hint}</p>
      )}
    </div>
  )
}
