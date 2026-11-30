import { errorText } from '@/api/client'
import { useCaseCode } from '@/api/hooks'
import { Pill } from '@/components/case-bits'

/** The Playwright test of the case, as testgem read it at the last sync. */
export function Code(props: { projectKey: string; number: number }) {
  const code = useCaseCode(props.projectKey, props.number)
  const tag = `@${props.projectKey}-${props.number}`

  if (code.isPending) return <p className="text-sm text-muted-foreground">Loading…</p>
  if (code.isError) return <p className="text-sm text-red">{errorText(code.error)}</p>
  const c = code.data

  if (c.file === '')
    return (
      <div className="flex max-w-2xl flex-col gap-3 text-sm">
        <p className="font-semibold">No Playwright test reports for this case.</p>
        <p className="text-ink-soft">
          Give a test the tag of this case. The next report of the test makes the case automated, and testgem shows the code of the test here.
        </p>
        <pre aria-label="Example of a test with the tag" className="overflow-x-auto rounded-[10px] bg-foreground px-4 py-3 font-mono text-[13px] leading-relaxed text-[#E6E6E2]">
          {`test('…', { tag: '${tag}' }, async ({ page }) => {\n  …\n})`}
        </pre>
      </div>
    )

  const where = `${c.file}${c.line !== null ? `:${c.line}` : ''}`
  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center gap-2 text-[13px]">
        {c.url ? (
          <a href={c.url} target="_blank" rel="noreferrer" className="font-mono text-blue hover:underline">
            {where}
          </a>
        ) : (
          <span className="font-mono">{where}</span>
        )}
        {c.sync_state === 'drifted' && <Pill className="bg-amber-soft text-amber">Drifted</Pill>}
        {c.sync_state === 'in_sync' && <Pill className="bg-green-soft text-green">In sync</Pill>}
        {c.title && <span className="text-muted-foreground">Test: {c.title}</span>}
      </div>
      {c.code ? (
        <>
          <pre aria-label="Code of the test" className="overflow-x-auto rounded-[10px] bg-foreground px-4 py-3 font-mono text-[13px] leading-relaxed text-[#E6E6E2]">
            {c.code}
          </pre>
          <p className="text-xs text-muted-foreground">
            This is the code that the case matches. testgem reads the repository at each sync, and does not write to it.
            {c.sync_state === 'drifted' && ' The code in the repository is different now.'}
          </p>
        </>
      ) : (
        <p className="text-[13px] text-muted-foreground">
          testgem did not read the code of this test yet. It reads the code at the next sync, when the project has a repository and an admin set the GitHub token.
        </p>
      )}
    </div>
  )
}
