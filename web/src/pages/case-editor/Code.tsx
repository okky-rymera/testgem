import { Check, ChevronRight, CircleDashed, ExternalLink, Loader2, TriangleAlert } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'react-router'

import { errorText } from '@/api/client'
import { useCaseCode, useInstallRole } from '@/api/hooks'
import type { CaseCode, CodeStep } from '@/api/types'
import { Pill } from '@/components/case-bits'
import { CodeChange, CodeFindings, ReviewActions } from '@/components/CodeReview'
import { SkeletonLines } from '@/components/Loading'
import { ago, caseId } from '@/lib/helpers'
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

/** The flag that says if the test follows the case. */
function CompareFlag({ c }: { c: CaseCode }) {
  switch (c.compare) {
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
          {c.wait === 'ai' ? <Loader2 className="size-3.5 animate-spin motion-reduce:animate-none" aria-hidden /> : <CircleDashed className="size-3.5" aria-hidden />} Not checked
        </span>
      )
    case 'gone':
      return <Pill className="bg-amber-soft text-amber">Test not found</Pill>
    case 'off':
      return <Pill className="bg-accent text-ink-soft">Check is off</Pill>
    default:
      return <Pill className="bg-accent text-ink-soft">Not read yet</Pill>
  }
}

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

/** The automated test of the case, as testgem read it at the last sync: its steps, and if it follows the steps of the case. */
export function Code(props: { projectKey: string; number: number; dirty: boolean }) {
  const code = useCaseCode(props.projectKey, props.number)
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
  const hasSteps = c.steps.length > 0 || (c.kind === 'gherkin' && c.background.length > 0)
  const showCode = codeOpen ?? !hasSteps
  const codeLines = c.code.replace(/\n+$/, '').split('\n').length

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
        <CompareFlag c={c} />
        {c.title && <span className="text-muted-foreground">Test: {c.title}</span>}
      </div>
      {c.compare === 'same' && <CheckedBy c={c} />}
      {c.compare === 'waiting' && <WaitNote c={c} />}
      {c.compare !== 'same' && c.compare !== 'differs' && c.compare !== 'waiting' && <p className="text-[13px] text-ink-soft">{compareNote(c)}</p>}
      {c.warning && (
        <p role="status" className="rounded-lg border border-amber/40 bg-amber-soft px-3 py-2 text-[13px] text-amber">
          {c.warning}
        </p>
      )}
      {c.compare === 'differs' && <Review projectKey={props.projectKey} number={props.number} c={c} dirty={props.dirty} />}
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
    </div>
  )
}
