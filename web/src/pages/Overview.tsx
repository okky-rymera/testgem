import { Link, useParams } from 'react-router'

import { errorText } from '@/api/client'
import { canWrite, useAIStatus, useMe, useOverview, useProject } from '@/api/hooks'
import { Empty, PageBar } from '@/components/AppShell'
import { ResultBar, RunStatus } from '@/components/run-bits'
import { Button } from '@/components/ui/button'
import { ago, passRate } from '@/lib/helpers'

/** The home page of a project. */
export function OverviewPage() {
  const key = useParams().key!
  const me = useMe()
  const project = useProject(key)
  const overview = useOverview(key)
  const ai = useAIStatus()
  const o = overview.data
  const p = project.data

  return (
    <>
      <PageBar crumbs={[<Link key="c1" to="/">Projects</Link>, <b key="c2" className="font-semibold text-foreground">{p?.name ?? key}</b>, 'Overview']}>
        {canWrite(me) && (
          <Button asChild>
            <Link to={`/p/${key}/runs`}>New run</Link>
          </Button>
        )}
      </PageBar>
      {overview.isError && <p className="p-6 text-sm text-red">{errorText(overview.error)}</p>}
      {o && o.cases === 0 && o.latest_by_type.length === 0 && o.attention.length === 0 ? (
        <Empty title={`Set up ${p?.name ?? key}`}>
          <p>This project has no test cases yet. There are three ways to start.</p>
          <ul className="flex flex-col gap-2 text-left">
            <li>
              <Link className="font-medium text-blue hover:underline" to={`/p/${key}/automation`}>
                Connect Playwright
              </Link>
              : the AI drafts a case for each test that reports.
            </li>
            <li>
              <Link className="font-medium text-blue hover:underline" to={`/p/${key}/cases`}>
                Draft cases with AI
              </Link>
              : paste a story, or name a GitHub issue.{ai.data?.state === 'off' && ' An admin must add an AI key first.'}
            </li>
            <li>
              <Link className="font-medium text-blue hover:underline" to={`/p/${key}/cases/new`}>
                Write a case
              </Link>{' '}
              yourself.
            </li>
          </ul>
        </Empty>
      ) : (
        o && (
          <div className="flex flex-wrap items-start gap-6 px-6 py-6 sm:px-9">
            <div className="flex min-w-0 flex-[2_1_520px] flex-col gap-7">
              <section className="flex flex-col gap-3">
                <h2 className="font-display text-xl font-semibold">Latest run of each type</h2>
                {o.latest_by_type.length === 0 && <p className="text-[13px] text-muted-foreground">No runs yet.</p>}
                <div className="grid grid-cols-[repeat(auto-fill,minmax(240px,1fr))] gap-3">
                  {o.latest_by_type.map((r) => (
                    <Link key={r.number} to={`/p/${key}/runs/${r.number}`} className="flex flex-col gap-2.5 rounded-xl border p-4 hover:border-line-strong">
                      <span className="flex items-center justify-between gap-2">
                        <span className="text-sm font-semibold">{r.type_name || 'Custom'}</span>
                        <RunStatus run={r} />
                      </span>
                      <ResultBar counts={r.counts} />
                      <span className="text-[13px] text-ink-soft">
                        {r.status === 'open' ? `${r.counts.total - r.counts.untested} of ${r.counts.total} done` : `${passRate(r.counts)}% passed · ${r.counts.failed} failed`}
                      </span>
                      <span className="font-mono text-xs text-muted-foreground">
                        RUN-{r.number} · {ago(r.created_at)}
                      </span>
                    </Link>
                  ))}
                </div>
              </section>

              <section className="flex flex-col gap-3">
                <h2 className="font-display text-xl font-semibold">Needs attention</h2>
                {o.attention.length === 0 ? (
                  <p className="text-[13px] text-muted-foreground">Nothing needs attention now.</p>
                ) : (
                  <ul className="flex flex-col overflow-hidden rounded-xl border">
                    {o.attention.map((a, i) => (
                      <li key={i} className="border-b border-line-soft last:border-b-0">
                        <Link to={`/p/${key}${a.link}`} className="flex items-center gap-4 px-4 py-3 hover:bg-surface-soft">
                          <span className="w-10 text-right font-display text-2xl font-semibold">{a.count}</span>
                          <span className="flex min-w-0 flex-col">
                            <span className="text-sm font-medium">{a.title}</span>
                            <span className="truncate text-[13px] text-muted-foreground">{a.text}</span>
                          </span>
                        </Link>
                      </li>
                    ))}
                  </ul>
                )}
              </section>
            </div>

            <aside className="flex min-w-0 flex-[1_1_280px] flex-col gap-5">
              <section className="flex flex-col gap-3 rounded-xl border p-5">
                <h2 className="text-base font-semibold">Pass rate, last {o.trend.length} closed runs</h2>
                {o.trend.length === 0 ? (
                  <p className="text-[13px] text-muted-foreground">No closed runs yet.</p>
                ) : (
                  <>
                    <div className="flex h-28 items-end gap-1.5" role="img" aria-label={`Pass rate of the last ${o.trend.length} closed runs: ${o.trend.map((t) => `${t.pass_rate}%`).join(', ')}`}>
                      {o.trend.map((t) => (
                        <Link
                          key={t.run}
                          to={`/p/${key}/runs/${t.run}`}
                          title={`RUN-${t.run} · ${t.name} · ${t.pass_rate}% passed`}
                          className={`min-w-2 flex-1 rounded-t ${t.rule_met ? 'bg-green' : 'bg-red'} hover:opacity-80`}
                          style={{ height: `${Math.max(4, t.pass_rate)}%` }}
                        />
                      ))}
                    </div>
                    <p className="text-xs text-muted-foreground">Green: the pass rule was met. Red: it was not met. The axis starts at 0%.</p>
                  </>
                )}
              </section>
              <section className="grid grid-cols-2 gap-3">
                <Link to={`/p/${key}/cases`} className="flex flex-col gap-1 rounded-xl border p-4 hover:border-line-strong">
                  <span className="font-display text-3xl font-semibold">{o.cases}</span>
                  <span className="text-[13px] text-muted-foreground">Test cases{o.new_this_week > 0 && `, +${o.new_this_week} this week`}</span>
                </Link>
                <Link to={`/p/${key}/automation`} className="flex flex-col gap-1 rounded-xl border p-4 hover:border-line-strong">
                  <span className="font-display text-3xl font-semibold">{o.automated_pct}%</span>
                  <span className="text-[13px] text-muted-foreground">Automated</span>
                </Link>
              </section>
            </aside>
          </div>
        )
      )}
    </>
  )
}
