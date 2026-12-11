import { AlertCircle } from 'lucide-react'
import { Link } from 'react-router'

import { errorText } from '@/api/client'
import { useCaseCodeMap } from '@/api/hooks'
import type { CodeUnitView } from '@/api/types'
import { SkeletonLines } from '@/components/Loading'
import { ago, fileURL, rangeText } from '@/lib/helpers'

// The tab "Code" of a case: the parts of the product code that the code map
// gives the case, by file. A map tool outside testgem sends the map. testgem
// stores no code: each range of lines opens GitHub at the commit of the map.

const pill = 'inline-flex h-[22px] items-center rounded-full px-2 text-xs font-semibold whitespace-nowrap'
const textLink = 'text-sm font-medium text-blue underline underline-offset-2 hover:text-blue-dark'

/** What a person must know about a part: it changed, or its case changed after the map. Nothing for a part that is up to date. */
function unitState(u: CodeUnitView, number: number) {
  if (u.state === 'changed') return 'Changed · check again'
  if (u.cases.some((c) => c.number === number && c.case_changed)) return 'Case changed'
  return ''
}

export function CodeMapTab({ projectKey, number }: { projectKey: string; number: number }) {
  const map = useCaseCodeMap(projectKey, number)
  if (map.isPending) return <SkeletonLines lines={5} className="max-w-2xl" label="Loading the code of the case" />
  if (map.isError) return <p className="text-sm text-red">{errorText(map.error)}</p>
  const m = map.data

  if (!m.has_map)
    return (
      <Empty title="This project has no code map yet">
        A code map shows which parts of the product code each case covers. A map tool makes it and sends it to testgem with an API token.
        <Link to="/help/code-map" className={textLink}>
          How to make a code map
        </Link>
      </Empty>
    )
  if (m.units.length === 0)
    return (
      <Empty title="No code is mapped to this case">
        The steps can be too vague to point to code, or the code of this case is not in the map yet.
        <Link to={`/p/${projectKey}#case-gap`} className={textLink}>
          Case gap of the project
        </Link>
      </Empty>
    )

  // The files in the order of the server (by path), each with its parts.
  const files: { path: string; state: string; url: string; units: CodeUnitView[] }[] = []
  for (const u of m.units) {
    const last = files[files.length - 1]
    if (last && last.path === u.path) last.units.push(u)
    else files.push({ path: u.path, state: u.file_state, url: u.url ? fileURL(u.url) : '', units: [u] })
  }
  const counted = m.units.filter((u) => u.file_state !== 'gone')
  const lines = counted.reduce((n, u) => n + u.line_count, 0)
  const caseChanged = m.units.filter((u) => u.cases.some((c) => c.number === number && c.case_changed)).length
  const hasState = m.units.some((u) => unitState(u, number) !== '')

  return (
    <div className="flex max-w-3xl flex-col gap-3">
      <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1 text-[13px] text-muted-foreground">
        <b className="text-sm font-semibold text-foreground">
          {counted.length} {counted.length === 1 ? 'part' : 'parts'} · {lines} {lines === 1 ? 'line' : 'lines'}
        </b>
        {m.last_save && (
          <span>
            Map of commit <span className="font-mono text-xs">{m.last_save.commit.slice(0, 7)}</span>, {ago(m.last_save.at)}
          </span>
        )}
        <Link to={`/p/${projectKey}#case-gap`} className="font-medium text-blue underline underline-offset-2 hover:text-blue-dark">
          Case gap of the project
        </Link>
      </div>
      {caseChanged > 0 && (
        <p role="status" className="flex items-start gap-2.5 rounded-[10px] border border-amber/40 bg-amber-soft px-3 py-2.5 text-[13px] leading-relaxed">
          <AlertCircle className="mt-0.5 size-4 shrink-0 text-amber" aria-hidden />
          The case changed after the map tool linked {caseChanged} {caseChanged === 1 ? 'part' : 'parts'}. Run the map tool again to check{' '}
          {caseChanged === 1 ? 'it' : 'them'}.
        </p>
      )}
      {files.map((f) => (
        <div key={f.path} className="mt-1.5 flex flex-col gap-2">
          <div className="flex flex-wrap items-center gap-2">
            {f.url ? (
              <a href={f.url} target="_blank" rel="noopener noreferrer" className="font-mono text-[13px] break-all hover:text-blue-dark hover:underline">
                {f.path}
              </a>
            ) : (
              <span className="font-mono text-[13px] break-all">{f.path}</span>
            )}
            {f.state === 'changed' && <span className={`${pill} bg-amber-soft text-amber`}>File changed on GitHub</span>}
            {f.state === 'gone' && <span className={`${pill} bg-muted text-ink-soft`}>Not on the branch</span>}
          </div>
          <div className="overflow-x-auto">
            <table className="w-full min-w-[440px] border-separate border-spacing-0 overflow-hidden rounded-[10px] border text-[13px]">
              <thead>
                <tr className="bg-surface-soft text-left text-xs font-semibold text-muted-foreground">
                  <th scope="col" className={`${hasState ? 'w-[40%]' : 'w-[56%]'} border-b px-3 py-2`}>
                    Code
                  </th>
                  <th scope="col" className={`${hasState ? 'w-[18%]' : 'w-[26%]'} border-b px-3 py-2`}>
                    Lines
                  </th>
                  <th scope="col" className="w-[10%] border-b px-3 py-2 text-right">
                    Size
                  </th>
                  {hasState && (
                    <th scope="col" className="border-b px-3 py-2">
                      State
                    </th>
                  )}
                </tr>
              </thead>
              <tbody>
                {f.units.map((u) => {
                  const state = unitState(u, number)
                  return (
                    <tr key={u.hash} className="[&:last-child>td]:border-b-0">
                      <td className="border-b border-line-soft px-3 py-2 font-mono text-[12.5px] break-all">{u.symbol || <span className="text-muted-foreground">No name</span>}</td>
                      <td className="border-b border-line-soft px-3 py-2">
                        {u.url ? (
                          <a
                            href={u.url}
                            target="_blank"
                            rel="noopener noreferrer"
                            className="font-mono text-xs whitespace-nowrap text-blue hover:underline"
                            aria-label={`Lines ${rangeText(u.range)} of ${u.path} on GitHub`}
                          >
                            {rangeText(u.range)}
                          </a>
                        ) : (
                          <span className="font-mono text-xs whitespace-nowrap">{rangeText(u.range)}</span>
                        )}
                      </td>
                      <td className="border-b border-line-soft px-3 py-2 text-right tabular-nums">{u.line_count}</td>
                      {hasState && <td className="border-b border-line-soft px-3 py-2">{state && <span className={`${pill} bg-amber-soft text-amber`}>{state}</span>}</td>}
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        </div>
      ))}
    </div>
  )
}

function Empty({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <div className="flex max-w-[460px] flex-col items-start gap-2 py-6">
      <h3 className="text-[15px] font-semibold">{title}</h3>
      <p className="flex flex-col items-start gap-2 text-sm leading-relaxed text-ink-soft">{children}</p>
    </div>
  )
}
