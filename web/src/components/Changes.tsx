import { useState } from 'react'

import type { FieldChange } from '@/api/types'
import { Pill } from '@/components/case-bits'
import { CompareImagesDialog, OpenImageButton } from '@/components/StepImages'
import { stepImageURL } from '@/lib/helpers'
import { cn } from '@/lib/utils'

/** The changes of one entry of a history: the old and the new value of each field. */
export function Changes({ projectKey, changes }: { projectKey: string; changes: FieldChange[] }) {
  const [shown, setShown] = useState<FieldChange | null>(null)
  return (
    <dl className="flex flex-col gap-2 rounded-lg border bg-surface-soft p-3 text-[13px]">
      {changes.map((ch, i) => (
        <div key={i} className="grid gap-x-3 gap-y-0.5 sm:grid-cols-[130px_1fr]">
          <dt className="font-medium text-muted-foreground">{ch.field}</dt>
          {ch.old_image || ch.new_image ? (
            <dd className="flex min-w-0 flex-wrap items-center gap-2">
              {/* A screenshot shows by its name; the picture opens on a click. The buttons are inside the form of the case: type="button". */}
              {!ch.old_image ? (
                <>
                  <Pill className="bg-green-soft text-green">Added</Pill>
                  <span className="break-words">{ch.new}</span>
                  <OpenImageButton small label={`Open the screenshot of ${ch.field}`} onClick={() => setShown(ch)} />
                </>
              ) : !ch.new_image ? (
                <>
                  <Pill className="bg-red-soft text-red">Removed</Pill>
                  <span className="break-words">{ch.old}</span>
                  <button type="button" className="font-medium text-blue hover:underline" onClick={() => setShown(ch)}>
                    See the old one
                  </button>
                </>
              ) : (
                <>
                  <Pill className="bg-blue-soft text-blue-dark">Changed</Pill>
                  <span className="break-words">
                    {ch.old === ch.new ? ch.new : `${ch.old} → ${ch.new}`}
                  </span>
                  <button type="button" className="font-medium text-blue hover:underline" onClick={() => setShown(ch)}>
                    Compare
                  </button>
                </>
              )}
            </dd>
          ) : ch.old && ch.old === ch.new ? (
            // A line that moved: the field names its old and new place, and the text shows once.
            <dd className="flex min-w-0 flex-wrap items-start gap-2">
              <Pill className="bg-blue-soft text-blue-dark">Moved</Pill>
              <span className="min-w-0 break-words whitespace-pre-wrap">{ch.new}</span>
            </dd>
          ) : (
            <dd className="flex min-w-0 flex-col gap-0.5">
              {ch.old && <span className={cn('break-words whitespace-pre-wrap text-red', 'line-through decoration-red/50')}>{ch.old}</span>}
              {ch.new && <span className="break-words whitespace-pre-wrap text-green">{ch.new}</span>}
            </dd>
          )}
        </div>
      ))}
      {shown && (
        <CompareImagesDialog
          title={shown.field}
          old={shown.old_image ?? null}
          cur={shown.new_image ?? null}
          srcOf={(img) => stepImageURL(projectKey, img.id)}
          onClose={() => setShown(null)}
        />
      )}
    </dl>
  )
}
