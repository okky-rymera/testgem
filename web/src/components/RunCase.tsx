import { Check, ChevronRight, Loader2, Repeat2, X } from 'lucide-react'
import { type ComponentProps, type ReactNode, useState } from 'react'

import type { RunPrecondition, RunStep, StepImage } from '@/api/types'
import { Button } from '@/components/ui/button'
import { WithMentions } from '@/components/RunMentions'
import { OpenImageButton, StepImageDialog } from '@/components/StepImages'
import { plain, stepImageURL } from '@/lib/helpers'
import { cn } from '@/lib/utils'

// The parts of a case as a run shows it. The run page and the "Preview run" of the case editor both use them. The
// parts that a tester works with (marks, screenshots) come in through optional props: with none, a part is read-only.

/**
 * The step text with the values of one data row in place of the {names}. A value is plain text, like the rest of the
 * step, so that it is not taken for a definition. A [[name]] in the text or in a value opens its definition.
 */
function fill(text: string, values: Record<string, string>): ReactNode[] {
  return text.split(/(\{[a-z][a-z0-9_]*\})/g).map((part, i) => {
    const key = /^\{([a-z][a-z0-9_]*)\}$/.exec(part)?.[1]
    if (!key) return <WithMentions key={i} text={part} />
    const v = values[key]
    return v ? (
      <span key={i} className="whitespace-pre-wrap">
        <WithMentions text={v} />
      </span>
    ) : (
      <span key={i} className="rounded bg-amber-soft px-1 font-mono text-[13px] text-amber" title="This row has no value for this name.">
        {part}
      </span>
    )
  })
}

/** A text of a run with the values of one data row: a value as plain text, a {name} with no value in amber, a [[name]] as a link. */
export function Filled({ text, values }: { text: string; values: Record<string, string> }) {
  return <>{fill(text, values)}</>
}

/** The small heading of a part of a run case: "Preconditions", "Test steps". */
const sectionLabel = 'text-[11px] font-semibold tracking-wider text-muted-foreground uppercase'

function Spin({ className }: { className?: string }) {
  return <Loader2 className={cn('size-3.5 animate-spin', className)} aria-hidden />
}

/** The head of a case in a run: a gray line (the case ID, then meta, and the pager of a run at its right end), then the title. */
export function RunCaseHead({ id, meta, title, pager }: { id: ReactNode; meta: string; title: ReactNode; pager?: ReactNode }) {
  const line = (
    <p className="text-xs text-muted-foreground">
      {id}
      {meta && ` · ${meta}`}
    </p>
  )
  return (
    <div className="flex flex-col gap-1.5">
      {pager ? (
        <div className="flex min-h-8 flex-wrap items-center gap-x-3 gap-y-1">
          {line}
          {pager}
        </div>
      ) : (
        line
      )}
      <h2 className="font-display text-xl font-semibold wrap-anywhere">{title}</h2>
    </div>
  )
}

/**
 * The preconditions of a run item: the ones of its folders first (the top
 * folder first), each with the folder name in gray text, then the own ones of
 * the case. A run made before 2026-12-15 has the own ones first. The tester
 * marks each one "met" or "not met" for the data row. Setup steps open below
 * a line, with no marks. A precondition that is not met offers "Mark … blocked":
 * testgem does not set the result by itself.
 * With no marks and no onToggle (the preview), the list is read-only.
 */
export function RunPreconditions(props: {
  projectKey: string
  preconditions: RunPrecondition[]
  values: Record<string, string>
  /** "row 2", or "this case" for a case with one row. */
  rowName: string
  /**
   * The marks on the screen (a run): the saved marks, with the new marks that wait for the server. No value (the
   * preview): no marks, no count and no "not met" box.
   */
  marks?: Record<string, string>
  canEdit?: boolean
  /** The mark that waits for the server for precondition i. */
  busyOn?: (i: number) => string | undefined
  /** "Mark … blocked" waits for the server. The row is blocked. */
  blocking?: boolean
  blocked?: boolean
  /** The last save that failed. */
  failed?: { kind: string; text: string } | null
  /** Sets the mark of precondition i, or takes it away. */
  onToggle?: (i: number, v: 'met' | 'not_met') => void
  onBlock?: () => void
}) {
  const pres = props.preconditions
  const marks = props.marks
  const [shown, setShown] = useState<Record<number, boolean>>({})
  const [viewing, setViewing] = useState<{ title: string; step: RunStep; image: StepImage } | null>(null)
  const met = pres.filter((_, i) => marks?.[i] === 'met').length
  const notMet = pres.filter((_, i) => marks?.[i] === 'not_met')
  const Row = props.rowName.charAt(0).toUpperCase() + props.rowName.slice(1)
  return (
    <section aria-labelledby="pre-head" className="flex flex-col gap-2">
      <div className="flex flex-wrap items-baseline gap-x-2.5">
        <h3 id="pre-head" className={sectionLabel}>
          Preconditions
        </h3>
        {marks && (
          <span className="text-xs text-muted-foreground">
            {met} of {pres.length} met
          </span>
        )}
      </div>
      <ul className="flex flex-col gap-1.5">
        {pres.map((p, i) => {
          const v = marks?.[i]
          const busy = props.busyOn?.(i)
          return (
            <li
              key={i}
              className={cn(
                'flex flex-col gap-1 rounded-lg border py-2 pr-2.5 pl-3',
                v === 'not_met' ? 'border-red/30 bg-red-soft/40' : v === 'met' ? 'border-green/30 bg-green-soft/40' : 'border-line-soft',
              )}
            >
              <div className="flex items-start gap-2.5">
                <span className={cn('min-w-0 flex-1 pt-[3px] text-sm leading-normal wrap-anywhere', p.folder && 'text-ink-soft')}>
                  {/* A precondition that is a shared step: the icon of a shared step, then its title. */}
                  {p.shared_step && <Repeat2 className="mr-1.5 inline-block size-3.5 align-[-2px] text-blue-dark" role="img" aria-label="Shared step" />}
                  {fill(p.text, props.values)}
                </span>
                {p.folder && (
                  <span title={`From the folder ${p.folder}`} className="mt-[3px] shrink-0 text-xs leading-[21px] whitespace-nowrap text-muted-foreground">
                    {p.folder}
                  </span>
                )}
                {props.onToggle && (props.canEdit || v) && (
                  <span className="flex shrink-0 gap-1.5">
                    {(['met', 'not_met'] as const).map((m) => (
                      <button
                        key={m}
                        type="button"
                        disabled={!props.canEdit}
                        aria-pressed={v === m}
                        aria-label={`${m === 'met' ? 'Met' : 'Not met'}: ${p.text}`}
                        title={m === 'met' ? 'Met' : 'Not met'}
                        onClick={() => props.onToggle?.(i, m)}
                        className={cn(
                          'flex size-7 items-center justify-center rounded-md border bg-card text-ink-soft [&_svg]:size-3.5',
                          // text-card: white on the dark mark, dark on the light mark of the dark appearance.
                          v === m && (m === 'met' ? 'border-green bg-green text-card' : 'border-red bg-red text-card'),
                        )}
                      >
                        {/* The clicked mark shows at once, with a turning circle until the server saved it. */}
                        {busy === m ? <Spin /> : m === 'met' ? <Check strokeWidth={2.2} aria-hidden /> : <X strokeWidth={2.2} aria-hidden />}
                      </button>
                    ))}
                  </span>
                )}
              </div>
              {p.steps.length > 0 && (
                <>
                  <button
                    type="button"
                    aria-expanded={!!shown[i]}
                    onClick={() => setShown({ ...shown, [i]: !shown[i] })}
                    className="-ml-1 flex h-6 w-fit items-center gap-1 rounded-[5px] px-1 text-xs font-medium text-muted-foreground hover:bg-accent/60 hover:text-foreground"
                  >
                    <ChevronRight className={cn('size-3.5 transition-transform duration-150', shown[i] && 'rotate-90')} aria-hidden />
                    {shown[i] ? 'Hide' : 'Show'} {p.steps.length} {p.shared_step ? '' : 'setup '}
                    {p.steps.length === 1 ? 'step' : 'steps'}
                  </button>
                  {shown[i] && (
                    <ol className="mb-0.5 flex list-decimal flex-col gap-0.5 pl-5 text-[13px] leading-normal text-ink-soft">
                      {p.steps.map((st, j) => (
                        <li key={j}>
                          {st.shared_title && !p.shared_step && (j === 0 || p.steps[j - 1].shared_title !== st.shared_title) && (
                            <span className="block text-xs font-medium text-blue-dark">Shared step: {st.shared_title}</span>
                          )}
                          {fill(st.action, props.values)}
                          {st.expected && <span className="text-muted-foreground"> → {fill(st.expected, props.values)}</span>}
                          {st.image && (
                            <OpenImageButton
                              small
                              label={`Open the screenshot of setup step ${j + 1}`}
                              onClick={() => st.image && setViewing({ title: `Setup step ${j + 1} · screenshot`, step: st, image: st.image })}
                            />
                          )}
                        </li>
                      ))}
                    </ol>
                  )}
                </>
              )}
            </li>
          )
        })}
      </ul>
      {props.failed?.kind === 'pre' && (
        <p role="alert" className="text-[13px] leading-normal text-red">
          The mark is not saved. {props.failed.text}
        </p>
      )}
      {viewing && (
        <StepImageDialog
          title={viewing.title}
          action={fill(viewing.step.action, props.values)}
          expected={viewing.step.expected ? fill(viewing.step.expected, props.values) : undefined}
          image={viewing.image}
          src={stepImageURL(props.projectKey, viewing.image.id)}
          onClose={() => setViewing(null)}
        />
      )}
      {notMet.length > 0 && (
        <div role="status" className="flex flex-wrap items-center gap-3 rounded-lg border border-amber/30 bg-amber-soft px-3 py-2.5 text-[13px] leading-normal text-amber">
          <span className="flex-[1_1_260px]">
            {notMet.length === 1 ? `“${plain(notMet[0].text, props.values)}” is not met` : `${notMet.length} preconditions are not met`}, so {props.rowName} cannot run
            as written.
            {props.blocked && ` ${Row} is blocked.`}
          </span>
          {props.canEdit && props.onBlock && !props.blocked && (
            <Button type="button" variant="outline" size="sm" className="bg-card" loading={!!props.blocking} onClick={props.onBlock}>
              Mark {props.rowName} blocked
            </Button>
          )}
          {props.failed?.kind === 'block' && (
            <span role="alert" className="basis-full text-red">
              {props.failed.text}
            </span>
          )}
        </div>
      )}
    </section>
  )
}

/**
 * The steps of a case in a run, below the heading "Test steps": the number, "Shared step: title" above the first
 * line of a shared step, the action, "Expected: …" and the button of the expected screenshot. The run adds its marks
 * and screenshots through the slots.
 */
export function RunStepList(props: {
  steps: RunStep[]
  values: Record<string, string>
  /** Opens the expected screenshot of step n (from 1). */
  onOpenExpected: (n: number) => void
  /** The controls at the right of step i (from 0). */
  renderControls?: (i: number) => ReactNode
  /** The part under step i, in the width of the text. */
  renderBelow?: (i: number) => ReactNode
  /** More props of the row of step i (drop handlers, a class). */
  itemProps?: (i: number) => ComponentProps<'li'>
}) {
  const { steps, values } = props
  return (
    <section aria-labelledby="steps-head" className="flex flex-col gap-2">
      <h3 id="steps-head" className={sectionLabel}>
        Test steps
      </h3>
      <ol className="flex flex-col overflow-hidden rounded-xl border bg-card shadow-xs">
        {steps.length === 0 && <li className="px-4 py-5 text-sm text-muted-foreground">This case has no steps.</li>}
        {steps.map((st, i) => {
          const n = i + 1
          const more = props.itemProps?.(i)
          const expectedIcon = st.image && <OpenImageButton small label={`Open the expected screenshot of step ${n}`} onClick={() => props.onOpenExpected(n)} />
          return (
            <li
              key={i}
              role="group"
              aria-label={`Step ${n}`}
              {...more}
              className={cn('grid grid-cols-[36px_1fr_auto] items-start gap-x-2 border-b border-line-soft px-3 py-3 last:border-b-0', more?.className)}
            >
              <span className="pt-0.5 text-[13px] text-muted-foreground">{n}</span>
              <div className="flex min-w-0 flex-col gap-1 text-sm wrap-anywhere">
                {st.shared_title && (i === 0 || steps[i - 1].shared_title !== st.shared_title) && (
                  <span className="text-xs font-medium text-blue-dark">Shared step: {st.shared_title}</span>
                )}
                <span>
                  {fill(st.action, values)}
                  {!st.expected && expectedIcon}
                </span>
                {st.expected && (
                  <span className="text-[13px] text-muted-foreground">
                    Expected: {fill(st.expected, values)}
                    {expectedIcon}
                  </span>
                )}
              </div>
              {props.renderControls?.(i)}
              {props.renderBelow?.(i)}
            </li>
          )
        })}
      </ol>
    </section>
  )
}
