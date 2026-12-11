import { Check, ChevronRight } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { Link, useLocation } from 'react-router'

import { errorText } from '@/api/client'
import { useCodeMap } from '@/api/hooks'
import type { CodeMap, CodeUnitView } from '@/api/types'
import { Bar, Late } from '@/components/Loading'
import { Button } from '@/components/ui/button'
import { ago, caseId, rangeText } from '@/lib/helpers'
import { cn } from '@/lib/utils'

// The code map on the Overview: the share of the code with a case, and the
// case gap. A map tool outside testgem sends the map (help page "Code map").

/** The parts of the gap that show before "Show all". */
const GAP_SHOWN = 10

const linkText = 'text-[13px] font-medium text-blue hover:underline'

/** The bar "Code with a case", for the side column of the Overview. */
export function CodeCoverage({ projectKey }: { projectKey: string }) {
  const map = useCodeMap(projectKey)
  if (map.isPending)
    return (
      <Late>
        <div aria-busy="true" aria-label="Loading the code map" className="flex flex-col gap-3 rounded-xl border p-4">
          <Bar className="w-32" />
          <Bar className="h-1.5 w-full" />
          <Bar className="w-40" />
        </div>
      </Late>
    )
  // A failed load shows its message in the case gap.
  if (map.isError) return null
  const m = map.data
  if (!m.has_map)
    return (
      <p className="text-[13px] text-muted-foreground">
        No code map yet.{' '}
        <Link to="/help/code-map" className="font-medium text-blue hover:underline">
          How to make one
        </Link>
      </p>
    )
  const t = m.totals
  if (t.lines === 0)
    return (
      <p className="text-[13px] text-muted-foreground">
        The code map has no parts yet. The map tool sends them.{' '}
        <Link to="/help/code-map" className="font-medium text-blue hover:underline">
          Code map
        </Link>
      </p>
    )
  const pct = Math.round((t.covered_lines * 100) / t.lines)
  return (
    <section aria-label="Code with a case" className="flex flex-col gap-1.5 rounded-xl border p-4">
      <div className="flex justify-between text-[13px]">
        <span>Code with a case</span>
        <span className="font-semibold tabular-nums">{pct}%</span>
      </div>
      <div role="img" aria-label={`${pct}% of the code of the code map has a case`} className="h-1.5 overflow-hidden rounded-full bg-track">
        <div className="h-1.5 bg-green" style={{ width: `${pct}%` }} />
      </div>
      <span className="text-xs text-muted-foreground">
        {t.covered_lines.toLocaleString()} of {t.lines.toLocaleString()} lines of the code map
      </span>
      {m.gap_count > 0 && (
        <a href="#case-gap" className={cn(linkText, 'mt-1')}>
          {m.gap_count} {m.gap_count === 1 ? 'part of the code has' : 'parts of the code have'} no case
        </a>
      )}
    </section>
  )
}

/** The case gap: the parts of the code with no case, the largest first, and the cases with no code. */
export function CaseGap({ projectKey }: { projectKey: string }) {
  const map = useCodeMap(projectKey)
  if (map.isPending)
    return (
      <Late>
        <section aria-busy="true" aria-label="Loading the case gap" className="flex flex-col gap-3">
          <span className="flex h-7 items-center">
            <Bar className="h-4 w-28" />
          </span>
          <div className="flex flex-col gap-5 rounded-xl border px-4 py-4">
            {[60, 45, 70].map((w) => (
              <Bar key={w} style={{ width: `${w}%` }} />
            ))}
          </div>
        </section>
      </Late>
    )
  if (map.isError)
    return (
      <section id="case-gap" aria-labelledby="gap-h" className="flex flex-col gap-3">
        <h2 id="gap-h" className="font-display text-xl font-semibold">
          Case gap
        </h2>
        <div className="flex flex-wrap items-center gap-3 text-sm text-red">
          {errorText(map.error)}
          <Button variant="outline" size="sm" loading={map.isFetching} onClick={() => void map.refetch()}>
            Try again
          </Button>
        </div>
      </section>
    )
  if (!map.data.has_map) return null
  return <GapBody projectKey={projectKey} m={map.data} />
}

function GapBody({ projectKey, m }: { projectKey: string; m: CodeMap }) {
  const [all, setAll] = useState(false)
  const [casesOpen, setCasesOpen] = useState(false)
  // A link to /p/KEY#case-gap (the Code tab of a case) opens the Overview at the case gap.
  // The section shows only after the code map loads, so the browser cannot scroll to it by itself.
  const { hash } = useLocation()
  const ref = useRef<HTMLElement>(null)
  useEffect(() => {
    if (hash === '#case-gap') ref.current?.scrollIntoView({ block: 'start' })
  }, [hash])
  const rows = all ? m.gap : m.gap.slice(0, GAP_SHOWN)
  const last = m.last_save
  return (
    <section ref={ref} id="case-gap" aria-labelledby="gap-h" className="flex scroll-mt-16 flex-col gap-3">
      <div className="flex flex-col gap-1">
        <h2 id="gap-h" className="font-display text-xl font-semibold">
          Case gap
        </h2>
        <p className="text-[13px] text-muted-foreground">Parts of the product code that no case covers, the largest first. The note comes from the map tool.</p>
      </div>
      {m.gap_count === 0 ? (
        <p className="flex items-center gap-2 rounded-xl border px-4 py-3.5 text-sm">
          <Check className="size-4.5 shrink-0 text-green" aria-hidden />
          {m.totals.units === 0 ? 'The code map has no parts yet. The map tool sends them.' : 'Each part of the code map has a case.'}
        </p>
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full min-w-[520px] border-separate border-spacing-0 overflow-hidden rounded-xl border text-[13px]">
            <thead>
              <tr className="bg-surface-soft text-left text-xs font-semibold text-muted-foreground">
                <th scope="col" className="w-[40%] border-b px-3 py-2">
                  Code
                </th>
                <th scope="col" className="w-[14%] border-b px-3 py-2">
                  Lines
                </th>
                <th scope="col" className="w-[9%] border-b px-3 py-2 text-right">
                  Size
                </th>
                <th scope="col" className="border-b px-3 py-2">
                  Note
                </th>
              </tr>
            </thead>
            <tbody>
              {rows.map((u) => (
                <GapRow key={u.path + '\n' + u.hash} u={u} />
              ))}
            </tbody>
          </table>
        </div>
      )}
      {(m.gap.length > GAP_SHOWN || m.gap_count > m.gap.length || m.cases_with_no_code_count > 0) && (
        <div className="flex flex-col gap-1">
          {all && m.gap_count > m.gap.length && (
            <span className="text-xs text-muted-foreground">
              The list shows the {m.gap.length} largest of {m.gap_count} parts.
            </span>
          )}
          {m.gap.length > GAP_SHOWN && (
            <Disclosure open={all} onToggle={() => setAll(!all)}>
              {all ? 'Show fewer' : `Show all ${m.gap_count} parts`}
            </Disclosure>
          )}
          {m.cases_with_no_code_count > 0 && (
            <Disclosure open={casesOpen} onToggle={() => setCasesOpen(!casesOpen)}>
              {m.cases_with_no_code_count} {m.cases_with_no_code_count === 1 ? 'case' : 'cases'} with no code
            </Disclosure>
          )}
          {casesOpen && (
            <div className="mt-1 flex flex-col gap-2">
              <p className="text-[13px] text-muted-foreground">No part of the map points to these cases. The steps can be too vague, or their code is not in the map yet.</p>
              <ul className="flex flex-col overflow-hidden rounded-xl border">
                {m.cases_with_no_code.map((c) => (
                  <li key={c.number} className="border-b border-line-soft last:border-b-0">
                    <Link to={`/p/${projectKey}/cases/${c.number}`} className="flex flex-wrap items-baseline gap-x-2.5 gap-y-0.5 px-3.5 py-2.5 text-sm hover:bg-surface-soft">
                      <span className="font-mono text-xs text-muted-foreground">{caseId(projectKey, c.number)}</span>
                      <span className="font-medium">{c.title}</span>
                    </Link>
                  </li>
                ))}
              </ul>
              {m.cases_with_no_code_count > m.cases_with_no_code.length && (
                <span className="text-xs text-muted-foreground">The list shows the first {m.cases_with_no_code.length}.</span>
              )}
            </div>
          )}
        </div>
      )}
      <span className="text-xs text-muted-foreground">
        {last && (
          <>
            Map of commit <span className="font-mono">{last.commit.slice(0, 7)}</span> · {ago(last.at)}
            {last.by && ` · ${last.by.name}`}
            {last.tool && ` · ${last.tool}`} ·{' '}
          </>
        )}
        <Link to="/help/code-map" className="underline hover:text-foreground">
          How the code map works
        </Link>
      </span>
    </section>
  )
}

function GapRow({ u }: { u: CodeUnitView }) {
  return (
    <tr className="align-top [&:last-child>td]:border-b-0">
      <td className="border-b border-line-soft px-3 py-2">
        <span className="font-mono text-[12.5px] break-all">{u.symbol || rangeText(u.range)}</span>
        <span className="mt-0.5 block font-mono text-xs break-all text-muted-foreground">{u.path}</span>
      </td>
      <td className="border-b border-line-soft px-3 py-2">
        {u.url ? (
          <a href={u.url} target="_blank" rel="noopener noreferrer" className="font-mono text-xs whitespace-nowrap text-blue hover:underline" aria-label={`Lines ${rangeText(u.range)} of ${u.path} on GitHub`}>
            {rangeText(u.range)}
          </a>
        ) : (
          <span className="font-mono text-xs whitespace-nowrap">{rangeText(u.range)}</span>
        )}
      </td>
      <td className="border-b border-line-soft px-3 py-2 text-right tabular-nums">{u.line_count}</td>
      <td className="border-b border-line-soft px-3 py-2 leading-snug">{u.note || <span className="text-muted-foreground">No note</span>}</td>
    </tr>
  )
}

/** A button that opens or closes a part below it, with a turning arrow. */
function Disclosure({ open, onToggle, children }: { open: boolean; onToggle: () => void; children: React.ReactNode }) {
  return (
    <button
      type="button"
      aria-expanded={open}
      onClick={onToggle}
      className="-ml-2 inline-flex h-8 w-fit items-center gap-1.5 rounded-lg px-2 text-[13px] font-medium hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
    >
      <ChevronRight className={cn('size-3.5 text-muted-foreground transition-transform duration-100 motion-reduce:transition-none', open && 'rotate-90')} aria-hidden />
      {children}
    </button>
  )
}
