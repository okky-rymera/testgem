import { ArrowDown, ArrowUp, Repeat2, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'react-router'

import { useSharedList } from '@/api/hooks'
import type { Step } from '@/api/types'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { cn } from '@/lib/utils'
import { emptyStep } from '@/lib/helpers'

/** A text box that grows with its text. */
export function GrowText(props: React.ComponentProps<'textarea'>) {
  return (
    <textarea
      rows={1}
      {...props}
      className={cn(
        'field-sizing-content min-h-9 w-full resize-none rounded-md border border-transparent bg-transparent px-2.5 py-2 text-sm leading-snug',
        'placeholder:text-muted-foreground/70 hover:border-border focus:border-input focus:bg-card focus:outline-2 focus:outline-ring/40',
        'disabled:hover:border-transparent',
        props.className,
      )}
    />
  )
}

export function StepsEditor(props: {
  projectKey: string
  steps: Step[]
  readOnly: boolean
  onChange: (steps: Step[]) => void
}) {
  const { steps, onChange, readOnly } = props
  const [picking, setPicking] = useState(false)

  const update = (i: number, patch: Partial<Step>) => onChange(steps.map((s, j) => (j === i ? { ...s, ...patch } : s)))
  const move = (i: number, by: number) => {
    const next = [...steps]
    ;[next[i], next[i + by]] = [next[i + by], next[i]]
    onChange(next)
  }

  return (
    <div className="flex flex-col gap-2">
      <div className="overflow-hidden rounded-xl border">
        <div className="hidden grid-cols-[44px_1fr_1fr_96px] border-b bg-surface-soft text-xs font-semibold text-muted-foreground sm:grid [&>span]:px-3 [&>span]:py-2.5">
          <span>#</span>
          <span>Action</span>
          <span>Expected result</span>
          <span />
        </div>
        {steps.length === 0 && <p className="px-4 py-6 text-center text-sm text-muted-foreground">No steps yet.</p>}
        {steps.map((st, i) => (
          <div key={i} className="grid grid-cols-[44px_1fr] items-start border-b border-line-soft last:border-b-0 sm:grid-cols-[44px_1fr_1fr_96px]">
            <span className="px-3 py-3.5 text-[13px] text-muted-foreground">{i + 1}</span>
            {st.kind === 'shared' ? (
              <div className="col-span-1 m-2 flex flex-col gap-1.5 rounded-lg border border-blue-line bg-blue-faint px-3 py-2.5 sm:col-span-2">
                <div className="flex flex-wrap items-center gap-2 text-[13px]">
                  <Repeat2 className="size-3.5 text-blue-dark" aria-hidden />
                  <Link to={`/p/${props.projectKey}/shared/${st.shared_number}`} className="font-semibold text-blue-dark hover:underline">
                    {st.shared?.title ?? 'Shared step'}
                  </Link>
                  <span className="font-mono text-xs text-muted-foreground">
                    {props.projectKey}-S{st.shared_number}
                    {st.shared && ` · version ${st.shared.version}`}
                  </span>
                </div>
                {st.shared && (
                  <ol className="flex list-decimal flex-col gap-1 pl-5 text-[13px] text-ink-soft">
                    {st.shared.steps.map((line, j) => (
                      <li key={j}>
                        {line.action}
                        {line.expected && <span className="text-muted-foreground"> → {line.expected}</span>}
                      </li>
                    ))}
                  </ol>
                )}
              </div>
            ) : (
              <>
                <div className="p-1.5">
                  <GrowText
                    aria-label={`Step ${i + 1} action`}
                    placeholder="What to do"
                    value={st.action}
                    disabled={readOnly}
                    onChange={(e) => update(i, { action: e.target.value })}
                  />
                </div>
                <div className="col-start-2 p-1.5 sm:col-start-auto">
                  <GrowText
                    aria-label={`Step ${i + 1} expected result`}
                    placeholder="What must happen"
                    value={st.expected}
                    disabled={readOnly}
                    onChange={(e) => update(i, { expected: e.target.value })}
                  />
                </div>
              </>
            )}
            {!readOnly && (
              <div className="col-start-2 flex justify-end gap-0.5 p-2 text-muted-foreground sm:col-start-auto">
                <IconButton label={`Move step ${i + 1} up`} disabled={i === 0} onClick={() => move(i, -1)}>
                  <ArrowUp />
                </IconButton>
                <IconButton label={`Move step ${i + 1} down`} disabled={i === steps.length - 1} onClick={() => move(i, 1)}>
                  <ArrowDown />
                </IconButton>
                <IconButton label={`Delete step ${i + 1}`} onClick={() => onChange(steps.filter((_, j) => j !== i))}>
                  <Trash2 />
                </IconButton>
              </div>
            )}
          </div>
        ))}
      </div>

      {!readOnly && (
        <div className="flex flex-wrap items-center gap-2">
          <Button type="button" variant="outline" size="sm" onClick={() => onChange([...steps, emptyStep()])}>
            + Add step
          </Button>
          <Button type="button" variant="outline" size="sm" onClick={() => setPicking(true)}>
            + Insert shared steps
          </Button>
          <span className="text-xs text-muted-foreground">
            Write <span className="font-mono">{'{name}'}</span> in a step to use a test data column.
          </span>
        </div>
      )}

      {picking && (
        <SharedPicker
          projectKey={props.projectKey}
          onClose={() => setPicking(false)}
          onPick={(number, title) => {
            onChange([...steps, { kind: 'shared', action: '', expected: '', shared_number: number, shared: { number, title, version: 0, steps: [], params: [] } }])
            setPicking(false)
          }}
        />
      )}
    </div>
  )
}

export function IconButton(props: { label: string; disabled?: boolean; onClick: () => void; children: React.ReactNode }) {
  return (
    <button
      type="button"
      aria-label={props.label}
      title={props.label}
      disabled={props.disabled}
      onClick={props.onClick}
      className="flex size-7 items-center justify-center rounded-md hover:bg-accent hover:text-foreground disabled:opacity-30 disabled:hover:bg-transparent [&_svg]:size-3.5"
    >
      {props.children}
    </button>
  )
}

function SharedPicker(props: { projectKey: string; onPick: (number: number, title: string) => void; onClose: () => void }) {
  const list = useSharedList(props.projectKey)
  return (
    <Dialog open onOpenChange={(open) => !open && props.onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Insert shared steps</DialogTitle>
          <DialogDescription>
            The case keeps a link to the shared step. When the shared step changes, this case changes too.
          </DialogDescription>
        </DialogHeader>
        <div className="flex max-h-80 flex-col gap-1 overflow-y-auto">
          {list.data?.length === 0 && (
            <p className="text-sm text-muted-foreground">
              This project has no shared steps yet.{' '}
              <Link className="text-blue hover:underline" to={`/p/${props.projectKey}/shared`}>
                Create one
              </Link>
            </p>
          )}
          {list.data?.map((x) => (
            <button
              key={x.number}
              type="button"
              onClick={() => props.onPick(x.number, x.title)}
              className="flex items-center gap-3 rounded-lg border px-3 py-2.5 text-left text-sm hover:bg-accent/60"
            >
              <span className="font-mono text-xs text-muted-foreground">
                {props.projectKey}-S{x.number}
              </span>
              <span className="flex-1 font-medium">{x.title}</span>
              <span className="text-xs text-muted-foreground">
                {x.step_count} {x.step_count === 1 ? 'step' : 'steps'}
              </span>
            </button>
          ))}
        </div>
      </DialogContent>
    </Dialog>
  )
}
