import { Check, ChevronRight, CircleCheck, CircleDashed, CircleX, ExternalLink, Loader2, TriangleAlert } from 'lucide-react'
import { type ReactNode, useId, useState } from 'react'
import { Link, useSearchParams } from 'react-router'

import { errorText } from '@/api/client'
import { useCaseCode, useInstallRole } from '@/api/hooks'
import type { CaseCode, CaseTest, CodeStep } from '@/api/types'
import { RowGear } from '@/components/case-bits'
import { CopyTag } from '@/components/CopyId'
import { CodeChange, CodeFindings, ReviewActions } from '@/components/CodeReview'
import { SkeletonLines } from '@/components/Loading'
import { TextChips } from '@/components/Mentions'
import { ago, caseId, clashText, rowId, rowList } from '@/lib/helpers'
import { cn } from '@/lib/utils'

const kindName: Record<string, string> = { playwright: 'Playwright', gherkin: 'Gherkin' }

/** The look of a line that opens a part of the tab. */
const toggle =
  '-ml-1.5 flex h-7 w-fit items-center gap-1.5 rounded-md px-1.5 text-[13px] text-ink-soft transition-colors hover:bg-accent hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none'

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

function plural(n: number, one: string, many: string) {
  return `${n} ${n === 1 ? one : many}`
}

const pillBase = 'inline-flex h-6 items-center gap-1.5 rounded-full px-2.5 text-xs font-semibold whitespace-nowrap'

/** Who made the last check, and when, in a few words. */
function checkedBy(c: CaseCode) {
  const who = c.checked_by?.name ?? 'a person'
  const how: Record<string, string> = {
    ai: 'Checked by AI',
    words: 'The steps have the same words',
    rule: 'Found by the rules of testgem',
    member: c.compare === 'same' ? `Approved by ${who}` : `Not OK, by ${who}`,
    update: `Guide updated by ${who}`,
  }
  return [how[c.checked_how], c.checked_at && ago(c.checked_at)].filter(Boolean).join(' · ')
}

/** The result of the check in one line: a mark, a short sentence, and who checked it. */
function Verdict({ good, children, by }: { good: boolean; children: ReactNode; by: string }) {
  const Icon = good ? CircleCheck : TriangleAlert
  return (
    <div className="flex flex-wrap items-center gap-x-3 gap-y-0.5">
      <h2 className="flex items-start gap-2 text-[15px] leading-6 font-semibold">
        <Icon className={cn('mt-1 size-4 shrink-0', good ? 'text-green' : 'text-amber')} aria-hidden />
        {children}
      </h2>
      {by && <span className="text-xs text-muted-foreground">{by}</span>}
    </div>
  )
}

/** Why the check of a test waits, and who can change that. */
function WaitNote({ c }: { c: CaseCode }) {
  const admin = useInstallRole() === 'admin'
  const fix = admin ? (
    <Link to="/admin/ai" className="font-medium text-blue hover:underline">
      Open Admin › AI
    </Link>
  ) : (
    'An admin fixes this in Admin › AI.'
  )
  if (c.wait === 'off')
    return (
      <p role="status" className="text-[13px] text-ink-soft">
        The test or the case changed, and the AI is off, so no one checked if the test still follows the case. {fix}
      </p>
    )
  if (c.wait === 'paused')
    return (
      <p role="status" className="text-[13px] text-ink-soft">
        The test or the case changed, and the AI is paused{c.wait_reason && ` (${c.wait_reason})`}, so no one checked if the test still follows the case. {fix}
      </p>
    )
  if (c.wait === 'failed')
    return (
      <p role="status" className="text-[13px] text-ink-soft">
        The test or the case changed, and the check of the AI failed{c.wait_reason && ` (${c.wait_reason})`}. testgem tries again at a sync, 1 hour after the failure.
      </p>
    )
  return (
    <p role="status" className="text-[13px] text-ink-soft">
      The test or the case changed. The AI checks if the test still follows the case.
    </p>
  )
}

/**
 * The steps of the guide with a mark on each: the test does it, or what is wrong with it. Only the AI answers for
 * each step, so only its check has marks. A step with a problem shows its expected result too.
 */
function GuideSteps({ c }: { c: CaseCode }) {
  return (
    <ol aria-label="Steps of the guide" className="flex flex-col divide-y divide-line-soft rounded-xl border bg-card text-sm">
      {c.guide.map((st, i) => {
        const problems = c.findings.filter((f) => f.step === i + 1)
        const bad = problems.length > 0
        return (
          <li key={i} className={cn('grid grid-cols-[16px_20px_minmax(0,1fr)] gap-x-2 gap-y-1 px-3.5 py-2.5', bad ? 'bg-amber-soft/40 sm:grid-cols-[16px_20px_minmax(0,1fr)_minmax(0,15rem)]' : 'text-ink-soft')}>
            {bad ? <CircleX className="mt-0.5 size-4 text-amber" aria-hidden /> : <CircleCheck className="mt-0.5 size-4 text-green" aria-hidden />}
            <span className="text-right text-[13px] leading-5 text-muted-foreground tabular-nums">{i + 1}</span>
            <span className="min-w-0 break-words">
              <span className="sr-only">{bad ? 'Problem: ' : 'Done: '}</span>
              <TextChips text={st.action} />
              {bad && st.expected && (
                <span className="mt-0.5 block text-[13px] whitespace-pre-line text-ink-soft">
                  → <TextChips text={st.expected} />
                </span>
              )}
            </span>
            {bad && <span className="col-start-3 text-[13px] leading-5 font-medium break-words text-amber sm:col-start-4">{problems.map((f) => f.text).join(' ')}</span>}
          </li>
        )
      })}
    </ol>
  )
}

/** A test that does not follow its case: which steps, what changed, and what a person can do. */
function Review({ projectKey, number, c, dirty }: { projectKey: string; number: number; c: CaseCode; dirty: boolean }) {
  const marks = c.checked_how === 'ai' && c.guide.length > 0
  const missed = new Set(c.findings.map((f) => f.step).filter((n) => n > 0)).size
  return (
    <>
      <Verdict good={false} by={checkedBy(c)}>
        {marks && missed > 0 ? `This test misses ${missed} of ${plural(c.guide.length, 'guide step', 'guide steps')}` : 'This test does not follow the guide'}
      </Verdict>
      {/* A finding about the whole test has no step to stand next to. */}
      <CodeFindings findings={marks ? c.findings.filter((f) => f.step === 0) : c.findings} />
      {marks && <GuideSteps c={c} />}
      <CodeChange oldCode={c.approved_code} newCode={c.code} />
      {c.issue_url && (
        <p className="text-[13px] text-ink-soft">
          An issue asks to change the test:{' '}
          <a href={c.issue_url} target="_blank" rel="noreferrer" className="inline-flex items-center gap-1 font-medium text-blue hover:underline">
            {c.issue_url.replace(/^https?:\/\/[^/]+\//, '')} <ExternalLink className="size-3" aria-hidden />
          </a>
        </p>
      )}
      <ReviewActions projectKey={projectKey} number={number} c={c} dirty={dirty} />
    </>
  )
}

function compareNote(c: CaseCode) {
  const kind = kindName[c.kind] ?? 'test'
  switch (c.compare) {
    case 'gone':
      return 'testgem cannot find this test in the repository any more. A notice waits in the AI inbox.'
    case 'off':
      return `The check of ${kind} tests is off in the project settings.`
    default:
      return 'testgem checks the test at the next sync.'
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

/**
 * The steps of the test as the code has them, and for a Gherkin scenario the lines of its Background. The line that
 * opens them names them: only the two parts of a Gherkin test get a heading of their own.
 */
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
          {gherkin && <h3 className={sectionLabel}>Scenario</h3>}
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

/** The pill of a test in the list: does it follow the guide. The selected test says more below the list. */
function TestFlag({ t }: { t: CaseTest }) {
  switch (t.compare) {
    case 'same':
      return (
        <span className={cn(pillBase, 'bg-green-soft text-green')}>
          <Check className="size-3.5" aria-hidden /> Follows the guide
        </span>
      )
    case 'differs':
      return (
        <span className={cn(pillBase, 'bg-amber-soft text-amber')}>
          <TriangleAlert className="size-3.5" aria-hidden /> {plural(t.problems, 'problem', 'problems')}
        </span>
      )
    case 'waiting':
      return (
        <span className={cn(pillBase, 'bg-accent text-ink-soft')}>
          <CircleDashed className="size-3.5" aria-hidden /> Not checked
        </span>
      )
    case 'gone':
      return <span className={cn(pillBase, 'bg-amber-soft text-amber')}>Test not found</span>
    case 'off':
      return <span className={cn(pillBase, 'bg-accent text-ink-soft')}>Check is off</span>
    default:
      return <span className={cn(pillBase, 'bg-accent text-ink-soft')}>Not read yet</span>
  }
}

/** "How to automate a row": a closed line that opens the example of row tags in a loop. */
function HowToAutomateRow({ id }: { id: string }) {
  return (
    <details className="group text-[13px]">
      <summary className="-ml-1.5 flex h-7 w-fit cursor-pointer list-none items-center gap-1.5 rounded-md px-1.5 text-ink-soft transition-colors hover:bg-accent hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none [&::-webkit-details-marker]:hidden">
        <ChevronRight className="size-3.5 transition-transform group-open:rotate-90" aria-hidden />
        How to automate a row
      </summary>
      <div className="flex max-w-2xl flex-col gap-2 pt-1.5">
        <p className="text-ink-soft">
          Put the tag of the row in its test. In a loop over the rows, write the ID of the case and compute only the number of the row. testgem learns
          the rows of such a test from the next CI report. A table of whole tags in the same file (<code className="font-mono">caseTag: '@{id}-1'</code>) gives
          the rows at the next sync.
        </p>
        <pre aria-label="Example of row tags in a loop" className="overflow-x-auto rounded-[10px] bg-code px-4 py-3 font-mono text-[13px] leading-relaxed text-code-fg">
          {`for (const { row, name } of rows) {\n  test(\`\${name} …\`, { tag: \`@${id}-\${row}\` }, async ({ page }) => {\n    …\n  })\n}`}
        </pre>
      </div>
    </details>
  )
}

/**
 * How many data rows have a test: the count, a bar with one part for each row, and the rows with no test.
 * While a test computes its row and no CI report named its rows, the rows with no known test are "not known yet".
 */
function RowCover({ projectKey, number, c }: { projectKey: string; number: number; c: CaseCode }) {
  const { numbers, untested, unknown } = c.rows
  const done = numbers.length - untested.length
  const id = caseId(projectKey, number)
  const tested = numbers.filter((n) => !untested.includes(n))
  const rest = unknown ? 'not known yet' : 'not automated'
  const barLabel =
    untested.length === 0
      ? 'Each row is automated.'
      : tested.length === 0
        ? unknown
          ? 'Not known yet which rows are automated.'
          : 'No row is automated.'
        : `${rowList(tested)} ${tested.length === 1 ? 'is' : 'are'} automated. ${rowList(untested)}: ${rest}.`
  return (
    <section aria-labelledby="cover-h" className="flex flex-col gap-2.5">
      <h2 id="cover-h" className="text-[15px] leading-6 font-semibold">
        {done} of {plural(numbers.length, 'row is', 'rows are')} automated
        {unknown && untested.length > 0 && <span className="font-normal text-ink-soft"> · {untested.length} not known yet</span>}
      </h2>
      <div role="img" aria-label={barLabel} className="flex w-80 max-w-full gap-[3px]">
        {numbers.map((n) => (
          <span key={n} className={cn('h-1.5 flex-1 rounded-full', untested.includes(n) ? 'bg-track' : 'bg-green')} />
        ))}
      </div>
      {untested.length > 0 && (
        <div className="flex flex-wrap items-center gap-2 text-[13px]">
          <span className="inline-flex items-center gap-1.5 text-ink-soft">
            {unknown ? <RowGear unknown /> : <RowGear automated={false} />}
            {unknown ? 'Not known yet:' : 'Not automated:'}
          </span>
          {untested.map((n) => (
            <CopyTag key={n} id={rowId(projectKey, number, n)} />
          ))}
          {!unknown && (
            <span className="text-muted-foreground">
              {untested.length === 1 ? 'This row is not in CI runs. A person tests it in a manual run.' : 'These rows are not in CI runs. A person tests them in a manual run.'}
            </span>
          )}
        </div>
      )}
      {unknown && (
        <p className="text-[13px] text-ink-soft">
          A test computes the tag of its row in the code, so testgem learns its rows from the next CI run. That run holds the rows that its report names.
        </p>
      )}
      <HowToAutomateRow id={id} />
    </section>
  )
}

/**
 * The data rows with more than one test, in one line. "How to fix" opens the three ways. One row has one test, so
 * that a result of the row has one cause. testgem does not write to the repository: a person changes the test code.
 */
function Clashes({ c }: { c: CaseCode }) {
  const [open, setOpen] = useState(false)
  const id = useId()
  const hasRows = c.rows.total > 0
  return (
    <section aria-labelledby="clash-h" className="flex flex-col gap-2 rounded-xl border border-amber/40 bg-amber-soft px-3.5 py-2 text-[13px]">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
        <h2 id="clash-h" className="flex flex-1 items-start gap-2 text-amber">
          <TriangleAlert className="mt-0.5 size-3.5 shrink-0" aria-hidden />
          <span>
            <b className="font-semibold">{clashText(c.clashes)}</b> {hasRows ? 'Each row needs one.' : 'It needs one.'}
          </span>
        </h2>
        <button type="button" aria-expanded={open} aria-controls={id} onClick={() => setOpen(!open)} className={toggle}>
          <ChevronRight className={cn('size-3.5 transition-transform', open && 'rotate-90')} aria-hidden />
          How to fix
        </button>
      </div>
      {open && (
        <div id={id} className="flex max-w-2xl flex-col gap-1.5 pb-1.5 pl-[22px]">
          <p>Change the test code in one of these ways:</p>
          <ul className="flex list-disc flex-col gap-1 pl-4 text-ink-soft">
            <li>
              <b className="font-semibold text-foreground">Merge the tests</b> when they use the same data in the same situation.
            </li>
            <li>
              <b className="font-semibold text-foreground">{hasRows ? 'Split the row' : 'Add data rows'}</b> when only the data is different. Give each test the tag of its own row.
            </li>
            <li>
              <b className="font-semibold text-foreground">Make a separate case</b> when a test has other steps or starts in another state.
            </li>
          </ul>
          <p className="text-ink-soft">Until then, a failure of one test fails the {hasRows ? 'row' : 'case'}.</p>
        </div>
      )}
    </section>
  )
}

/** The rows of one test in the list: all rows, the IDs of its rows, or "known after the next CI run". */
function TestRows({ projectKey, number, t, hasRows, clash }: { projectKey: string; number: number; t: CaseTest; hasRows: boolean; clash: number[] }) {
  if (!hasRows) return null
  return (
    <span className="flex flex-wrap items-center gap-1.5 text-xs text-muted-foreground">
      <span className="sr-only">Rows</span>
      {t.all_rows ? (
        <span className="text-ink-soft">All rows</span>
      ) : t.rows.length > 0 ? (
        t.rows.map((n) => (
          <span key={n} className={cn('rounded-md px-1.5 py-px font-mono', clash.includes(n) ? 'bg-amber-soft text-amber' : 'bg-green-soft text-green')}>
            {rowId(projectKey, number, n)}
          </span>
        ))
      ) : t.rows_unknown ? (
        <span className="text-ink-soft">Known after the next CI run</span>
      ) : (
        <span className="text-ink-soft">None</span>
      )}
    </span>
  )
}

/** What names a test on the screen: its title, or its file when testgem did not read the title. */
const testName = (t: { title: string; file: string }) => t.title || t.file

const testPlace = (t: { file: string; line: number | null }) => `${t.file}${t.line !== null ? `:${t.line}` : ''}`

/** The tests of the case. A click shows the check of that test below the list. The name of one test alone is no button. */
function TestList(props: { projectKey: string; number: number; c: CaseCode; selected: number | null; busy: boolean; onPick: (test: number) => void }) {
  const { c } = props
  const clash = c.clashes.flatMap((x) => x.rows)
  const rows = (t: CaseTest) => <TestRows projectKey={props.projectKey} number={props.number} t={t} hasRows={c.rows.total > 0} clash={clash} />
  if (c.tests.length === 1) {
    const t = c.tests[0]
    return (
      <div role="group" aria-label="The test of this case" className="flex flex-col gap-1.5">
        <p className="text-sm break-words" title={testPlace(t)}>
          <span className="text-muted-foreground">Test:</span> {testName(t)}
        </p>
        {rows(t)}
      </div>
    )
  }
  return (
    <ul aria-label="Tests of this case" className="divide-y divide-line-soft overflow-hidden rounded-xl border bg-card">
      {c.tests.map((t) => {
        const selected = t.id === props.selected
        return (
          <li key={t.id}>
            <button
              type="button"
              aria-pressed={selected}
              title={testPlace(t)}
              onClick={() => props.onPick(t.id)}
              className={cn(
                'grid w-full grid-cols-[minmax(0,1fr)_auto] items-center gap-x-4 border-l-2 px-3.5 py-2.5 text-left transition-colors outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset',
                selected ? 'border-l-blue bg-blue-faint' : 'border-l-transparent hover:bg-surface-soft',
              )}
            >
              <span className="flex min-w-0 flex-col gap-1">
                <span className="text-sm break-words">{testName(t)}</span>
                {rows(t)}
              </span>
              <span className="flex items-center gap-2">
                {/* The test that loads after a click. The space stays, so the pill does not move. */}
                <Loader2 aria-hidden className={cn('size-3.5 animate-spin text-muted-foreground motion-reduce:animate-none', !(selected && props.busy) && 'invisible')} />
                <TestFlag t={t} />
              </span>
            </button>
          </li>
        )
      })}
    </ul>
  )
}

/** The parts that stay closed until a click: what the test does, and its code with its place in the repository. */
function TestDetails({ c, startOpen }: { c: CaseCode; startOpen: boolean }) {
  const hasSteps = c.steps.length > 0 || (c.kind === 'gherkin' && c.background.length > 0)
  const [stepsOpen, setStepsOpen] = useState(startOpen)
  const [codeOpen, setCodeOpen] = useState(startOpen && !hasSteps)
  const id = useId()
  const github = c.url && (
    <a href={c.url} target="_blank" rel="noreferrer" className="inline-flex items-center gap-1 text-[13px] font-medium text-blue hover:underline">
      Open on GitHub <ExternalLink className="size-3" aria-hidden />
    </a>
  )
  if (!c.code)
    return (
      <div className="flex flex-col gap-1.5">
        <p className="font-mono text-xs break-all text-muted-foreground">{testPlace(c)}</p>
        <p className="text-[13px] text-muted-foreground">
          testgem did not read the code of this test yet. It reads the code at the next sync, when the project has a repository and an admin set the GitHub token. {github}
        </p>
      </div>
    )
  const part = (open: boolean, setOpen: (v: boolean) => void, controls: string, text: string) => (
    <button type="button" aria-expanded={open} aria-controls={controls} onClick={() => setOpen(!open)} className={toggle}>
      <ChevronRight className={cn('size-3.5 transition-transform', open && 'rotate-90')} aria-hidden />
      {text}
    </button>
  )
  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center gap-x-5 gap-y-1">
        {hasSteps && part(stepsOpen, setStepsOpen, `${id}-steps`, `What the test does · ${plural(c.steps.length, 'step', 'steps')}`)}
        {part(codeOpen, setCodeOpen, `${id}-code`, `Code · ${plural(c.code.replace(/\n+$/, '').split('\n').length, 'line', 'lines')}`)}
        {github}
      </div>
      {hasSteps && stepsOpen && (
        <div id={`${id}-steps`} className="flex flex-col gap-3">
          <CodeSteps c={c} />
        </div>
      )}
      {codeOpen && (
        <div id={`${id}-code`} className="flex flex-col gap-1.5">
          <p className="font-mono text-xs break-all text-muted-foreground">{testPlace(c)}</p>
          <pre aria-label="Code of the test" className="overflow-x-auto rounded-[10px] bg-code px-4 py-3 font-mono text-[13px] leading-relaxed text-code-fg">
            {c.code}
          </pre>
        </div>
      )}
    </div>
  )
}

/** The tests of the case, as testgem read them at the last sync: which data rows they cover, and for one test its steps and if it follows the steps of the case. */
export function Code(props: { projectKey: string; number: number; dirty: boolean }) {
  const [search, setSearch] = useSearchParams()
  const want = Number(search.get('test')) || null
  const code = useCaseCode(props.projectKey, props.number, true, want)
  const tag = `@${caseId(props.projectKey, props.number)}`
  const pick = (test: number | null) => {
    const next = new URLSearchParams(search)
    if (test) next.set('test', String(test))
    else next.delete('test')
    setSearch(next, { replace: true })
  }

  if (code.isPending) return <SkeletonLines lines={5} className="max-w-2xl" label="Loading the test code" />
  if (code.isError)
    return (
      <div className="flex flex-col gap-2 text-sm">
        <p className="text-red">{errorText(code.error)}</p>
        {want !== null && (
          <button type="button" onClick={() => pick(null)} className="w-fit text-[13px] font-medium text-blue hover:underline">
            Show the tests of this case
          </button>
        )}
      </div>
    )
  const c = code.data
  const hasRows = c.rows.total > 0

  if (c.tests.length === 0)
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
        {hasRows && <HowToAutomateRow id={caseId(props.projectKey, props.number)} />}
      </div>
    )

  return (
    <div className="flex max-w-[900px] flex-col gap-6">
      {c.warning && (
        <p role="status" className="rounded-lg border border-amber/40 bg-amber-soft px-3 py-2 text-[13px] text-amber">
          {c.warning}
        </p>
      )}
      {c.clashes.length > 0 && <Clashes c={c} />}
      {c.rows.untested.length > 0 && <RowCover projectKey={props.projectKey} number={props.number} c={c} />}
      {/* While a clicked test loads, the list marks it, with its spinner; the rest shows the test before it. */}
      <TestList
        projectKey={props.projectKey}
        number={props.number}
        c={c}
        selected={code.isPlaceholderData && want ? want : c.test_id}
        busy={code.isPlaceholderData}
        onPick={pick}
      />
      <section aria-label="Check of the test" className="flex flex-col gap-3.5">
        {c.compare === 'same' && (
          <Verdict good by={checkedBy(c)}>
            This test follows the guide
          </Verdict>
        )}
        {c.compare === 'waiting' && <WaitNote c={c} />}
        {c.compare !== 'same' && c.compare !== 'differs' && c.compare !== 'waiting' && <p className="text-[13px] text-ink-soft">{compareNote(c)}</p>}
        {c.compare === 'differs' && <Review projectKey={props.projectKey} number={props.number} c={c} dirty={props.dirty} />}
        {/* A new test, or a new result: the parts start again as that result wants them. */}
        <TestDetails key={`${c.test_id}-${c.compare}`} c={c} startOpen={c.compare !== 'same' && c.compare !== 'differs'} />
      </section>
    </div>
  )
}
