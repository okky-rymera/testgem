import { Check, Sparkles, X } from 'lucide-react'
import { toast } from 'sonner'

import { errorText } from '@/api/client'
import { canWrite, useAIStatus, useCaseCode, useCodeUpdate, useMe } from '@/api/hooks'
import type { CaseCode, CodeRow, CodeStep } from '@/api/types'
import { Pill } from '@/components/case-bits'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'

const kindName: Record<string, string> = { playwright: 'Playwright', gherkin: 'Gherkin' }

/** The mark that says if the code of the test follows the steps of the case. */
export function CompareMark({ c }: { c: Pick<CaseCode, 'compare' | 'kind'> }) {
  switch (c.compare) {
    case 'same':
      return <Pill className="bg-green-soft text-green">Follows the steps</Pill>
    case 'differs':
      return <Pill className="bg-amber-soft text-amber">Differs from the steps</Pill>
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

function compareNote(c: CaseCode) {
  const kind = kindName[c.kind] ?? 'test'
  switch (c.compare) {
    case 'same':
      return 'Each step of the code has the words of the step of the case at the same place.'
    case 'differs':
      return 'The rows with a mark do not have the same words. Change the code, change the case, or ask the AI to update the case from the code.'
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

function StepCell({ step, showExpected }: { step: CodeStep | null; showExpected: boolean }) {
  if (!step) return <span className="text-muted-foreground italic">No step</span>
  return (
    <div className="flex flex-col gap-0.5">
      <span>{step.action || <span className="text-muted-foreground italic">No action</span>}</span>
      {showExpected && step.expected && <span className="whitespace-pre-line text-ink-soft">→ {step.expected}</span>}
    </div>
  )
}

function CompareTable({ rows, kind, compared }: { rows: CodeRow[]; kind: string; compared: boolean }) {
  // Playwright step names are the actions only. Gherkin has the result too.
  const gherkin = kind === 'gherkin'
  return (
    <div className="overflow-x-auto rounded-[10px] border">
      <table aria-label="Steps of the case and steps of the code" className="w-full text-[13px]">
        <thead className="bg-surface-soft text-left text-xs text-muted-foreground">
          <tr>
            <th className="w-10 px-3 py-2 font-medium">#</th>
            <th className="px-3 py-2 font-medium">Step of the case</th>
            <th className="px-3 py-2 font-medium">Step of the code ({kindName[kind] ?? kind})</th>
            {compared && <th className="w-24 px-3 py-2 font-medium">Same</th>}
          </tr>
        </thead>
        <tbody>
          {rows.map((r, i) => (
            <tr key={i} className={cn('border-t align-top', compared && !r.same && 'bg-amber-soft/60')}>
              <td className="px-3 py-2 text-muted-foreground">{i + 1}</td>
              <td className="px-3 py-2">
                <StepCell step={r.case} showExpected={gherkin} />
              </td>
              <td className="px-3 py-2">
                <StepCell step={r.code} showExpected={gherkin} />
              </td>
              {compared && (
              <td className="px-3 py-2">
                {r.same ? (
                  <span className="inline-flex items-center gap-1 text-green">
                    <Check className="size-4" aria-hidden /> Same
                  </span>
                ) : (
                  <span className="inline-flex items-center gap-1 text-amber">
                    <X className="size-4" aria-hidden /> Different
                  </span>
                )}
              </td>
              )}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

/** The automated test of the case, as testgem read it at the last sync, next to the steps of the case. */
export function Code(props: { projectKey: string; number: number; dirty: boolean }) {
  const code = useCaseCode(props.projectKey, props.number)
  const update = useCodeUpdate(props.projectKey, props.number)
  const me = useMe()
  const aiOn = useAIStatus().data?.state !== 'off'
  const tag = `@${props.projectKey}-${props.number}`

  if (code.isPending) return <p className="text-sm text-muted-foreground">Loading…</p>
  if (code.isError) return <p className="text-sm text-red">{errorText(code.error)}</p>
  const c = code.data

  if (c.file === '')
    return (
      <div className="flex max-w-2xl flex-col gap-3 text-sm">
        <p className="font-semibold">No automated test is linked to this case.</p>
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
  const canAsk = canWrite(me) && aiOn && c.code !== '' && c.compare !== 'same' && c.compare !== 'gone'
  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center gap-2 text-[13px]">
        {c.kind && <span className="text-[11px] font-semibold tracking-wider text-muted-foreground uppercase">{kindName[c.kind] ?? c.kind}</span>}
        {c.url ? (
          <a href={c.url} target="_blank" rel="noreferrer" className="font-mono text-blue hover:underline">
            {where}
          </a>
        ) : (
          <span className="font-mono">{where}</span>
        )}
        <CompareMark c={c} />
        {c.title && <span className="text-muted-foreground">Test: {c.title}</span>}
        {canAsk && (
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="ml-auto"
            disabled={update.isPending || props.dirty}
            title={
              props.dirty
                ? 'Save the case first: the AI reads the saved case.'
                : 'The AI changes the steps of the case to say what the test does. Its proposal comes to the AI inbox.'
            }
            onClick={() =>
              update.mutateAsync().then(
                (q) => toast.success(q.message),
                (err) => toast.error(errorText(err)),
              )
            }
          >
            <Sparkles aria-hidden /> {update.isPending ? 'Asking the AI…' : 'Update the case from the code'}
          </Button>
        )}
      </div>
      <p className="text-[13px] text-ink-soft">{compareNote(c)}</p>
      {c.warning && (
        <p role="status" className="rounded-lg border border-amber/40 bg-amber-soft px-3 py-2 text-[13px] text-amber">
          {c.warning}
        </p>
      )}
      {c.rows.length > 0 && <CompareTable rows={c.rows} kind={c.kind} compared={c.compare !== 'off'} />}
      {c.code ? (
        <>
          <pre aria-label="Code of the test" className="overflow-x-auto rounded-[10px] bg-code px-4 py-3 font-mono text-[13px] leading-relaxed text-code-fg">
            {c.code}
          </pre>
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
