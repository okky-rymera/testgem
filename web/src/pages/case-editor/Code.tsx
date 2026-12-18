import { AlertCircle, Check, ChevronRight, Repeat2, Sparkles, X } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'react-router'
import { toast } from 'sonner'

import { errorText } from '@/api/client'
import { canWrite, useAIStatus, useCaseCode, useCodeUpdate, useMe } from '@/api/hooks'
import type { CaseCode, CodeRow, CodeStep } from '@/api/types'
import { Pill } from '@/components/case-bits'
import { SkeletonLines } from '@/components/Loading'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { caseId, showError } from '@/lib/helpers'
import { cn } from '@/lib/utils'

const kindName: Record<string, string> = { playwright: 'Playwright', gherkin: 'Gherkin' }

/** The words that start a Gherkin line. They show in gray. */
const keyword = /^(Given|When|Then|And|But|\*)\s+/

function GherkinLine({ text }: { text: string }) {
  const m = keyword.exec(text)
  if (!m) return <>{text}</>
  return (
    <>
      <span className="text-muted-foreground">{m[1]}</span> {text.slice(m[0].length)}
    </>
  )
}

function compareNote(c: CaseCode) {
  const kind = kindName[c.kind] ?? 'test'
  switch (c.compare) {
    case 'gone':
      return 'testgem cannot find this test in the repository any more. A notice waits in the AI inbox.'
    case 'off':
      return `The compare of ${kind} tests is off in the project settings.`
    case 'no_steps':
      return c.kind === 'gherkin'
        ? 'This scenario has no step lines, so testgem cannot compare it.'
        : 'This test has no test.step() names, so testgem cannot compare it with the steps of the case.'
    default:
      return 'testgem compares the steps at the next sync.'
  }
}

function plural(n: number, one: string, many: string) {
  return `${n} ${n === 1 ? one : many}`
}

const pillBase = 'inline-flex h-6 items-center gap-1.5 rounded-full px-2.5 text-xs font-semibold whitespace-nowrap'

/** The flag that says if the code of the test follows the steps of the case. When the code differs, it opens the differences. */
function CompareFlag({ c, count, onOpen }: { c: CaseCode; count: number; onOpen: () => void }) {
  switch (c.compare) {
    case 'same':
      return (
        <span className={cn(pillBase, 'bg-green-soft text-green')}>
          <Check className="size-3.5" aria-hidden /> Follows the steps
        </span>
      )
    case 'differs':
      return (
        <button
          type="button"
          aria-haspopup="dialog"
          onClick={onOpen}
          className={cn(
            pillBase,
            'border border-amber/30 bg-amber-soft text-amber transition-colors hover:bg-amber-soft/70 hover:border-amber/50 focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none',
          )}
        >
          <AlertCircle className="size-3.5" aria-hidden />
          Differs from the steps{count > 0 && ` · ${plural(count, 'difference', 'differences')}`}
          <ChevronRight className="size-3.5" aria-hidden />
        </button>
      )
    case 'gone':
      return <Pill className="bg-amber-soft text-amber">Test not found</Pill>
    case 'off':
      return <Pill className="bg-accent text-ink-soft">Not compared</Pill>
    case 'no_steps':
      return <Pill className="bg-accent text-ink-soft">No step names</Pill>
    default:
      return <Pill className="bg-accent text-ink-soft">Not compared yet</Pill>
  }
}

const sectionLabel = 'text-[11px] font-semibold tracking-wider text-muted-foreground uppercase'

/** A step of the code as the code has it: the Gherkin lines with their words, or the name of a Playwright step. */
function CodeStepText({ step }: { step: CodeStep }) {
  const lines = step.lines ?? []
  if (lines.length > 0)
    return (
      <span>
        <GherkinLine text={lines[0]} />
        {lines.slice(1).map((l, i) => (
          <span key={i} className="block text-[13px] text-ink-soft">
            <GherkinLine text={l} />
          </span>
        ))}
      </span>
    )
  return (
    <span>
      {step.action || <span className="text-muted-foreground italic">No action</span>}
      {step.expected && <span className="block text-[13px] whitespace-pre-line text-ink-soft">→ {step.expected}</span>}
    </span>
  )
}

function CodeSteps({ c }: { c: CaseCode }) {
  const gherkin = c.kind === 'gherkin'
  return (
    <>
      {gherkin && c.background.length > 0 && (
        <>
          <h3 className={sectionLabel}>Background</h3>
          <ul aria-label="Background of the scenario" className="flex flex-col gap-1.5 text-sm leading-normal">
            {c.background.map((l, i) => (
              <li key={i}>
                <GherkinLine text={l} />
              </li>
            ))}
          </ul>
        </>
      )}
      {c.steps.length > 0 && (
        <>
          <h3 className={sectionLabel}>{gherkin ? 'Scenario' : 'Steps'}</h3>
          <ol aria-label="Steps of the test" className="flex flex-col gap-1.5 text-sm leading-normal">
            {c.steps.map((s, i) => (
              <li key={i} className="grid grid-cols-[24px_minmax(0,1fr)] gap-1">
                <span className="text-[13px] text-muted-foreground tabular-nums">{i + 1}</span>
                <CodeStepText step={s} />
              </li>
            ))}
          </ol>
        </>
      )}
    </>
  )
}

function StepCell({ step, showExpected, none }: { step: CodeStep | null; showExpected: boolean; none: string }) {
  if (!step) return <span className="text-muted-foreground italic">{none}</span>
  return (
    <div className="flex flex-col gap-0.5">
      <span>{step.action || <span className="text-muted-foreground italic">No action</span>}</span>
      {showExpected && step.expected && <span className="whitespace-pre-line text-ink-soft">→ {step.expected}</span>}
    </div>
  )
}

/** A shared step of the case: the compare counts it as its title. The icon and the link are the ones of the steps editor. */
function SharedCell({ projectKey, step }: { projectKey: string; step: CodeStep }) {
  const id = `${projectKey}-S${step.shared_number}`
  return (
    <span className="flex items-start gap-1.5">
      <span role="img" aria-label={`Shared step ${id}`} title={`Shared step ${id}`} className="mt-[3px] flex flex-none text-blue-dark">
        <Repeat2 className="size-3.5" aria-hidden />
      </span>
      <Link to={`/p/${projectKey}/shared/${step.shared_number}`} className="text-blue-dark hover:underline">
        {step.action || id}
      </Link>
    </span>
  )
}

/** The compare table of the app, with the rows that differ only. The number is the place of the row in the full compare. */
function DiffTable(props: { projectKey: string; label: string; caseHead: string; codeHead: string; rows: CodeRow[]; showExpected: boolean; noCase: string; noCode: string }) {
  return (
    <div className="overflow-x-auto rounded-[10px] border">
      <table aria-label={props.label} className="w-full text-[13px]">
        <thead className="bg-surface-soft text-left text-xs text-muted-foreground">
          <tr>
            <th className="w-10 px-3 py-2 font-medium">#</th>
            <th className="px-3 py-2 font-medium">{props.caseHead}</th>
            <th className="px-3 py-2 font-medium">{props.codeHead}</th>
            <th className="w-24 px-3 py-2 font-medium">Same</th>
          </tr>
        </thead>
        <tbody>
          {props.rows.map((r) => (
            <tr key={r.place} className="border-t bg-amber-soft/60 align-top">
              <td className="px-3 py-2 text-muted-foreground tabular-nums">{r.place}</td>
              <td className="px-3 py-2">
                {r.case?.shared_number ? (
                  <SharedCell projectKey={props.projectKey} step={r.case} />
                ) : (
                  <StepCell step={r.case} showExpected={props.showExpected} none={props.noCase} />
                )}
                {r.folder && <span className="mt-0.5 block text-xs text-muted-foreground">From the folder {r.folder}</span>}
              </td>
              <td className="px-3 py-2">
                <StepCell step={r.code} showExpected={props.showExpected} none={props.noCode} />
              </td>
              <td className="px-3 py-2">
                <span className="inline-flex items-center gap-1 font-medium text-amber">
                  <X className="size-4 flex-none" aria-hidden /> Different
                </span>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

function DiffDialog(props: { projectKey: string; c: CaseCode; count: number; canAsk: boolean; dirty: boolean; asking: boolean; onAsk: () => void; onClose: () => void }) {
  const { c } = props
  const gherkin = c.kind === 'gherkin'
  return (
    <Dialog open onOpenChange={(o) => !o && props.onClose()}>
      <DialogContent className="max-h-[min(720px,calc(100vh-64px))] gap-3 overflow-y-auto sm:max-w-[820px]">
        <DialogHeader>
          <DialogTitle>{plural(props.count, 'difference', 'differences')} between the case and the code</DialogTitle>
          <DialogDescription>Only the rows that differ. Upper and lower case, spaces, quotes and the punctuation at the end do not count.</DialogDescription>
        </DialogHeader>
        {c.pre_diffs.length > 0 && (
          <>
            <h3 className={sectionLabel}>Preconditions</h3>
            <DiffTable
              projectKey={props.projectKey}
              label="Preconditions that differ"
              caseHead="Precondition of the case"
              codeHead="Line of the Background"
              rows={c.pre_diffs}
              showExpected={false}
              noCase="No precondition"
              noCode="No line"
            />
          </>
        )}
        {c.step_diffs.length > 0 && (
          <>
            <h3 className={sectionLabel}>Steps</h3>
            <DiffTable
              projectKey={props.projectKey}
              label="Steps that differ"
              caseHead="Step of the case"
              codeHead={`Step of the code (${kindName[c.kind] ?? c.kind})`}
              rows={c.step_diffs}
              showExpected={gherkin}
              noCase="No step"
              noCode="No step"
            />
          </>
        )}
        {c.same_rows > 0 && (
          <p className="text-xs text-muted-foreground">{c.same_rows === 1 ? '1 other row is the same.' : `${c.same_rows} other rows are the same.`}</p>
        )}
        <DialogFooter className="items-center gap-2 sm:justify-end">
          <p className="text-xs text-muted-foreground sm:mr-auto">
            {props.canAsk && props.dirty ? 'Save the case first: the AI reads the saved case.' : 'Change the code, change the case, or ask the AI.'}
          </p>
          <Button type="button" variant="outline" onClick={props.onClose}>
            Close
          </Button>
          {props.canAsk && (
            <Button type="button" variant="outline" className="border-blue-line bg-blue-soft text-blue-dark hover:bg-blue-soft-hover hover:text-blue-dark" disabled={props.dirty} loading={props.asking} onClick={props.onAsk}>
              <Sparkles aria-hidden /> Update the case from the code
            </Button>
          )}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

/** The automated test of the case, as testgem read it at the last sync: its steps, and if it follows the steps of the case. */
export function Code(props: { projectKey: string; number: number; dirty: boolean }) {
  const code = useCaseCode(props.projectKey, props.number)
  const update = useCodeUpdate(props.projectKey, props.number)
  const me = useMe()
  const aiOn = useAIStatus().data?.state !== 'off'
  const [diffOpen, setDiffOpen] = useState(false)
  // null: the default (closed when the test has steps to show).
  const [codeOpen, setCodeOpen] = useState<boolean | null>(null)
  const tag = `@${caseId(props.projectKey, props.number)}`

  if (code.isPending) return <SkeletonLines lines={5} className="max-w-2xl" label="Loading the test code" />
  if (code.isError) return <p className="text-sm text-red">{errorText(code.error)}</p>
  const c = code.data

  if (c.file === '')
    return (
      <div className="flex max-w-2xl flex-col gap-3 text-sm">
        <p className="font-semibold">No automated test is linked to this case.</p>
        {/* A tag that links nothing: an old form, or a data row that the case does not have. */}
        {c.warning && (
          <p role="status" className="rounded-lg border border-amber/40 bg-amber-soft px-3 py-2 text-[13px] text-amber">
            {c.warning}
          </p>
        )}
        <p className="text-ink-soft">
          Give a test the tag of this case. testgem finds the tag at the next sync, in the test folders of the project settings, and shows the code here. A
          Playwright report links the test too.
        </p>
        <pre aria-label="Example of a Playwright test with the tag" className="overflow-x-auto rounded-[10px] bg-code px-4 py-3 font-mono text-[13px] leading-relaxed text-code-fg">
          {`test('…', { tag: '${tag}' }, async ({ page }) => {\n  await test.step('The first step of the case', async () => {\n    …\n  })\n})`}
        </pre>
        <pre aria-label="Example of a Gherkin scenario with the tag" className="overflow-x-auto rounded-[10px] bg-code px-4 py-3 font-mono text-[13px] leading-relaxed text-code-fg">
          {`${tag}\nScenario: …\n  When the first step of the case\n  Then its expected result`}
        </pre>
      </div>
    )

  const where = `${c.file}${c.line !== null ? `:${c.line}` : ''}`
  const count = c.pre_diffs.length + c.step_diffs.length
  const canAsk = canWrite(me) && aiOn && c.code !== ''
  const hasSteps = c.steps.length > 0 || (c.kind === 'gherkin' && c.background.length > 0)
  const showCode = codeOpen ?? !hasSteps
  const codeLines = c.code.replace(/\n+$/, '').split('\n').length
  const ask = () =>
    update.mutateAsync().then(
      (q) => {
        toast.success(q.message)
        setDiffOpen(false)
      },
      (err) => showError(err),
    )

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center gap-2.5 text-[13px]">
        {c.kind && <span className={sectionLabel}>{kindName[c.kind] ?? c.kind}</span>}
        {c.url ? (
          <a href={c.url} target="_blank" rel="noreferrer" className="font-mono text-blue hover:underline">
            {where}
          </a>
        ) : (
          <span className="font-mono">{where}</span>
        )}
        <CompareFlag c={c} count={count} onOpen={() => setDiffOpen(true)} />
        {c.title && <span className="text-muted-foreground">Test: {c.title}</span>}
      </div>
      {c.compare !== 'same' && c.compare !== 'differs' && <p className="text-[13px] text-ink-soft">{compareNote(c)}</p>}
      {c.warning && (
        <p role="status" className="rounded-lg border border-amber/40 bg-amber-soft px-3 py-2 text-[13px] text-amber">
          {c.warning}
        </p>
      )}
      <CodeSteps c={c} />
      {c.code ? (
        <>
          <button
            type="button"
            aria-expanded={showCode}
            onClick={() => setCodeOpen(!showCode)}
            className="-ml-1.5 flex h-7 w-fit items-center gap-1.5 rounded-md px-1.5 text-[13px] text-muted-foreground transition-colors hover:bg-accent hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
          >
            <ChevronRight className={cn('size-3.5 transition-transform', showCode && 'rotate-90')} aria-hidden />
            {showCode ? 'Hide the code' : 'Show the code'} · {plural(codeLines, 'line', 'lines')}
          </button>
          {showCode && (
            <pre aria-label="Code of the test" className="overflow-x-auto rounded-[10px] bg-code px-4 py-3 font-mono text-[13px] leading-relaxed text-code-fg">
              {c.code}
            </pre>
          )}
          <p className="text-xs text-muted-foreground">testgem reads the repository at each sync, and does not write to it.</p>
        </>
      ) : (
        <p className="text-[13px] text-muted-foreground">
          testgem did not read the code of this test yet. It reads the code at the next sync, when the project has a repository and an admin set the GitHub token.
        </p>
      )}
      {diffOpen && c.compare === 'differs' && (
        <DiffDialog projectKey={props.projectKey} c={c} count={count} canAsk={canAsk} dirty={props.dirty} asking={update.isPending} onAsk={ask} onClose={() => setDiffOpen(false)} />
      )}
    </div>
  )
}
