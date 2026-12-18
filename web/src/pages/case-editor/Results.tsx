import { Link } from 'react-router'

import { errorText } from '@/api/client'
import { useCaseResults } from '@/api/hooks'
import type { CaseRunResult } from '@/api/types'
import { Pill } from '@/components/case-bits'
import { Bar, Late, SkeletonRows } from '@/components/Loading'
import { cn } from '@/lib/utils'
import { ago, duration, resultColor, resultName, resultPill, rowId } from '@/lib/helpers'

const labelName: Record<string, string> = { product_bug: 'Product bug', test_issue: 'Test issue', environment: 'Environment' }

/** The results of the case in its runs, newest first. */
export function Results(props: { projectKey: string; number: number }) {
  const results = useCaseResults(props.projectKey, props.number)

  if (results.isError) return <p className="text-sm text-red">{errorText(results.error)}</p>
  if (results.isPending)
    return (
      <div className="flex flex-col gap-3">
        <p className="flex h-[19.5px] items-center">
          <Late>
            <Bar className="w-48" />
          </Late>
        </p>
        <Table>
          <SkeletonRows columns={7} rows={3} label="Loading the results" rowClass={rowClass} />
        </Table>
      </div>
    )
  if (results.data.length === 0)
    return <p className="text-sm text-muted-foreground">No run has this case yet. A run copies the case when it starts, and its result shows here.</p>

  const done = results.data.filter((r) => r.status === 'passed' || r.status === 'failed')
  const passed = done.filter((r) => r.status === 'passed').length
  return (
    <div className="flex flex-col gap-3">
      <p className="text-[13px] text-muted-foreground">
        {results.data.length === 50 ? 'The last 50 runs' : `${results.data.length} ${results.data.length === 1 ? 'run' : 'runs'}`}
        {done.length > 0 && ` · passed in ${passed} of ${done.length} with a result`}
      </p>
      <Table>
        {results.data.map((r) => (
          <tr key={r.run} className={rowClass}>
            <td>
              <Link to={`/p/${props.projectKey}/runs/${r.run}`} className="font-medium hover:underline">
                <span className="font-mono text-xs text-muted-foreground">RUN-{r.run}</span> {r.run_name}
              </Link>
            </td>
            <td>
              <Pill className={resultPill[r.status]}>{resultName[r.status]}</Pill>
              <Label result={r} />
            </td>
            <td>
              <Rows result={r} projectKey={props.projectKey} number={props.number} />
            </td>
            <td className="text-ink-soft">
              {r.type_name || '—'}
              {r.source === 'ci' && <span className="ml-1.5 text-xs text-muted-foreground">CI</span>}
            </td>
            <td className="text-ink-soft">{r.environment || '—'}</td>
            <td className="text-ink-soft">v{r.version}</td>
            <td className="whitespace-nowrap text-muted-foreground">{ago(r.created_at)}</td>
          </tr>
        ))}
      </Table>
    </div>
  )
}

const rowClass = 'border-b border-line-soft last:border-b-0 [&>td]:px-3 [&>td]:py-2.5'

/** The table of the results, with its header. The rows are its children. */
function Table({ children }: { children: React.ReactNode }) {
  return (
    <div className="overflow-x-auto rounded-xl border">
      <table className="w-full min-w-[720px] border-collapse text-[13px]">
        <thead>
          <tr className="border-b bg-surface-soft text-left text-xs text-muted-foreground [&>th]:px-3 [&>th]:py-2.5 [&>th]:font-semibold">
            <th>Run</th>
            <th>Result</th>
            <th>Data rows</th>
            <th>Type</th>
            <th>Environment</th>
            <th>Case version</th>
            <th>Started</th>
          </tr>
        </thead>
        <tbody>{children}</tbody>
      </table>
    </div>
  )
}

function Label({ result }: { result: CaseRunResult }) {
  const labels = [...new Set(result.rows.map((x) => x.failure_label).filter(Boolean))]
  if (labels.length === 0) return null
  return <span className="ml-2 text-xs text-muted-foreground">{labels.map((l) => labelName[l] ?? l).join(', ')}</span>
}

function Rows({ result, projectKey, number }: { result: CaseRunResult; projectKey: string; number: number }) {
  const rows = result.rows
  // "Row 2 (CHK-TC12-1)": the place of the row in that run, and its ID.
  const name = (x: CaseRunResult['rows'][number]) => `Row ${x.position + 1}${x.row_number > 0 ? ` (${rowId(projectKey, number, x.row_number)})` : ''}`
  if (rows.length === 1 && rows[0].row_key === '') {
    const ms = rows[0].duration_ms
    return <span className="text-muted-foreground">{ms != null ? duration(ms) : '—'}</span>
  }
  return (
    <span
      role="img"
      aria-label={rows.map((x) => `${name(x)}: ${resultName[x.status].toLowerCase()}`).join(', ')}
      className="flex items-center gap-[3px]"
    >
      {rows.map((x) => (
        <span key={x.position} title={`${name(x)}: ${resultName[x.status]}`} className={cn('h-3.5 w-2 rounded-sm', resultColor[x.status])} />
      ))}
    </span>
  )
}
