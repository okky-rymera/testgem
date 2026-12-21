import { Check, ChevronRight, CircleDashed, ExternalLink, Loader2, TriangleAlert } from 'lucide-react'
import { useState } from 'react'
import { Link, useSearchParams } from 'react-router'

import { errorText } from '@/api/client'
import { useCaseCode, useInstallRole } from '@/api/hooks'
import type { CaseCode, CaseTest, CodeStep } from '@/api/types'
import { RowGear } from '@/components/case-bits'
import { CopyTag } from '@/components/CopyId'
import { CodeChange, CodeFindings, ReviewActions } from '@/components/CodeReview'
import { SkeletonLines } from '@/components/Loading'
import { ago, caseId, rowId } from '@/lib/helpers'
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

function plural(n: number, one: string, many: string) {
  return `${n} ${n === 1 ? one : many}`
}

const pillBase = 'inline-flex h-6 items-center gap-1.5 rounded-full px-2.5 text-xs font-semibold whitespace-nowrap'

/** Who said that the test follows the case, and why. */
function CheckedBy({ c }: { c: CaseCode }) {
  const when = c.checked_at ? ` · ${ago(c.checked_at)}` : ''
  switch (c.checked_how) {
    case 'ai':
      return (
        <p className="text-[13px] text-ink-soft">
          The AI checked the test{when}.{c.note && ` ${c.note}`}
        </p>
      )
    case 'words':
      return <p className="text-[13px] text-ink-soft">The steps of the test have the words of the steps of the case{when}.</p>
    case 'member':
      return (
        <p className="text-[13px] text-ink-soft">
          {c.checked_by?.name ?? 'A person'} said that the test is fine as it is{when}.
        </p>
      )
    case 'update':
      return (
        <p className="text-[13px] text-ink-soft">
          {c.checked_by?.name ?? 'A person'} updated the case from this code{when}.
        </p>
      )
    default:
      return null
  }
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

/** A test that does not follow its case: why, what changed, and what a person can do. */
function Review({ projectKey, number, c, dirty }: { projectKey: string; number: number; c: CaseCode; dirty: boolean }) {
  return (
    <section aria-label="The test does not follow the case" className="flex flex-col gap-3 rounded-xl border border-amber/40 bg-amber-soft/40 px-4 py-3.5">
      <div className="flex flex-col gap-1">
        <h3 className="text-sm font-semibold">The test does not follow the case. A person must decide.</h3>
        <p className="text-xs text-muted-foreground">
          {c.checked_how === 'rule' ? 'testgem found this with its own rules' : c.checked_how === 'member' ? `${c.checked_by?.name ?? 'A lead'} said so` : 'The AI found this'}
          {c.checked_at && ` · ${ago(c.checked_at)}`}
          {c.checked_how === 'ai' && c.note && ` · ${c.note}`}
        </p>
      </div>
      <CodeFindings findings={c.findings} />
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
    </section>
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

/** The steps of the test as the code has them, and for a Gherkin scenario the lines of its Background. */
export function CodeSteps({ c }: { c: CaseCode }) {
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

/** The pill of a test in the list: does it follow the case. The selected test says more below the list. */
function TestFlag({ compare }: { compare: string }) {
  switch (compare) {
    case 'same':
      return (
        <span className={cn(pillBase, 'bg-green-soft text-green')}>
          <Check className="size-3.5" aria-hidden /> Follows the case
        </span>
      )
    case 'differs':
      return (
        <span className={cn(pillBase, 'bg-amber-soft text-amber')}>
          <TriangleAlert className="size-3.5" aria-hidden /> Drifted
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
  const list = (ns: number[]) => (ns.length === 1 ? `Row ${ns[0]}` : `Rows ${ns.slice(0, -1).join(', ')} and ${ns[ns.length - 1]}`)
  const tested = numbers.filter((n) => !untested.includes(n))
  const rest = unknown ? 'not known yet' : 'not automated'
  const barLabel =
    untested.length === 0
      ? 'Each row is automated.'
      : tested.length === 0
        ? unknown
          ? 'Not known yet which rows are automated.'
          : 'No row is automated.'
        : `${list(tested)} ${tested.length === 1 ? 'is' : 'are'} automated. ${list(untested)}: ${rest}.`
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

/** The rows of one test in the list: all rows, the IDs of its rows, or "known after the next CI run". */
function TestRows({ projectKey, number, t, hasRows }: { projectKey: string; number: number; t: CaseTest; hasRows: boolean }) {
  if (!hasRows) return null
  return (
    <span className="flex flex-wrap items-center gap-1.5 text-xs text-muted-foreground">
      Rows
      {t.all_rows ? (
        <span className="text-ink-soft">All rows</span>
      ) : t.rows.length > 0 ? (
        t.rows.map((n) => (
          <span key={n} className="rounded-md bg-green-soft px-1.5 py-px font-mono text-green">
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

/** The tests of the case. A click shows the steps and the check of that test below the list. */
function TestList(props: { projectKey: string; number: number; c: CaseCode; selected: number | null; busy: boolean; onPick: (test: number) => void }) {
  const { c } = props
  return (
    <section aria-labelledby="tests-h" className="flex flex-col gap-2">
      <h2 id="tests-h" className={sectionLabel}>
        Tests · {c.tests.length}
      </h2>
      <ul className="flex flex-col gap-2">
        {c.tests.map((t) => {
          const selected = t.id === props.selected
          return (
            <li key={t.id}>
              <button
                type="button"
                aria-pressed={selected}
                onClick={() => props.onPick(t.id)}
                className={cn(
                  'grid w-full grid-cols-[minmax(0,1fr)_auto] gap-x-4 gap-y-1.5 rounded-[10px] border px-3.5 py-3 text-left transition-colors outline-none focus-visible:ring-2 focus-visible:ring-ring',
                  selected ? 'border-blue-line bg-blue-faint' : 'bg-card hover:bg-surface-soft',
                )}
              >
                <span className="flex min-w-0 flex-col gap-1.5">
                  <span className="flex flex-wrap items-center gap-2.5 text-[13px]">
                    {t.kind && <span className={sectionLabel}>{kindName[t.kind] ?? t.kind}</span>}
                    <span className="font-mono break-all">
                      {t.file}
                      {t.line !== null && `:${t.line}`}
                    </span>
                  </span>
                  {t.title && <span className="text-sm break-words">{t.title}</span>}
                  <TestRows projectKey={props.projectKey} number={props.number} t={t} hasRows={c.rows.total > 0} />
                </span>
                <span className="flex items-start gap-2 self-start">
                  {/* The test that loads after a click. The space stays, so the pill does not move. */}
                  <Loader2 aria-hidden className={cn('mt-1 size-3.5 animate-spin text-muted-foreground motion-reduce:animate-none', !(selected && props.busy) && 'invisible')} />
                  <TestFlag compare={t.compare} />
                </span>
              </button>
            </li>
          )
        })}
      </ul>
    </section>
  )
}

/** The tests of the case, as testgem read them at the last sync: which data rows they cover, and for one test its steps and if it follows the steps of the case. */
export function Code(props: { projectKey: string; number: number; dirty: boolean }) {
  const [search, setSearch] = useSearchParams()
  const want = Number(search.get('test')) || null
  const code = useCaseCode(props.projectKey, props.number, true, want)
  // null: the default (closed when the test has steps to show).
  const [codeOpen, setCodeOpen] = useState<boolean | null>(null)
  const tag = `@${caseId(props.projectKey, props.number)}`
  const pick = (test: number | null) => {
    const next = new URLSearchParams(search)
    if (test) next.set('test', String(test))
    else next.delete('test')
    setSearch(next, { replace: true })
    setCodeOpen(null)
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

  const where = `${c.file}${c.line !== null ? `:${c.line}` : ''}`
  const hasSteps = c.steps.length > 0 || (c.kind === 'gherkin' && c.background.length > 0)
  const showCode = codeOpen ?? !hasSteps
  const codeLines = c.code.replace(/\n+$/, '').split('\n').length

  return (
    <div className="flex max-w-[900px] flex-col gap-7">
      {c.warning && (
        <p role="status" className="rounded-lg border border-amber/40 bg-amber-soft px-3 py-2 text-[13px] text-amber">
          {c.warning}
        </p>
      )}
      {hasRows && <RowCover projectKey={props.projectKey} number={props.number} c={c} />}
      {/* While a clicked test loads, the list marks it, with its spinner; the rest shows the test before it. */}
      <TestList
        projectKey={props.projectKey}
        number={props.number}
        c={c}
        selected={code.isPlaceholderData && want ? want : c.test_id}
        busy={code.isPlaceholderData}
        onPick={pick}
      />
      <section aria-labelledby="sel-h" className="flex flex-col gap-3">
        <h2 id="sel-h" className={cn(sectionLabel, 'flex flex-wrap items-center gap-x-1.5')}>
          Steps of the test
          {c.tests.length > 1 && (
            <>
              <span aria-hidden>·</span>
              <span className="font-mono tracking-normal normal-case">{where}</span>
            </>
          )}
        </h2>
        {c.compare === 'same' && <CheckedBy c={c} />}
        {c.compare === 'waiting' && <WaitNote c={c} />}
        {c.compare !== 'same' && c.compare !== 'differs' && c.compare !== 'waiting' && <p className="text-[13px] text-ink-soft">{compareNote(c)}</p>}
        {c.compare === 'differs' && <Review projectKey={props.projectKey} number={props.number} c={c} dirty={props.dirty} />}
        <CodeSteps c={c} />
        {c.code ? (
          <>
            <div className="flex flex-wrap items-center gap-x-4 gap-y-1">
              <button
                type="button"
                aria-expanded={showCode}
                onClick={() => setCodeOpen(!showCode)}
                className="-ml-1.5 flex h-7 w-fit items-center gap-1.5 rounded-md px-1.5 text-[13px] text-muted-foreground transition-colors hover:bg-accent hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
              >
                <ChevronRight className={cn('size-3.5 transition-transform', showCode && 'rotate-90')} aria-hidden />
                {showCode ? 'Hide the code' : 'Show the code'} · {plural(codeLines, 'line', 'lines')}
              </button>
              {c.url && (
                <a href={c.url} target="_blank" rel="noreferrer" className="inline-flex items-center gap-1 text-[13px] font-medium text-blue hover:underline">
                  Open on GitHub <ExternalLink className="size-3" aria-hidden />
                </a>
              )}
            </div>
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
            {c.url && (
              <>
                {' '}
                <a href={c.url} target="_blank" rel="noreferrer" className="inline-flex items-center gap-1 font-medium text-blue hover:underline">
                  Open on GitHub <ExternalLink className="size-3" aria-hidden />
                </a>
              </>
            )}
          </p>
        )}
      </section>
    </div>
  )
}
