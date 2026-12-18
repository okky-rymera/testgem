import { TriangleAlert } from 'lucide-react'
import { Link, useParams } from 'react-router'

import { errorText } from '@/api/client'
import type { Automation } from '@/api/types'
import { canManage, useAIStatus, useAutomation, useAutomationRating, useMe, useProject, useQuarantine, useRateAutomation, useSync, useUpdateProject } from '@/api/hooks'
import { PageBar } from '@/components/AppShell'
import { GitHubBanner } from '@/components/GitHubNotice'
import { Bar, Late, SaveStatus, SkeletonCount } from '@/components/Loading'
import { Pill } from '@/components/case-bits'
import { RunStatus } from '@/components/run-bits'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { ago, caseId, passRate, resultName, resultPill, showError, useSaveState } from '@/lib/helpers'
import { toast } from 'sonner'

export function AutomationPage() {
  const key = useParams().key!
  const project = useProject(key)
  const auto = useAutomation(key)
  const me = useMe()
  const sync = useSync(key)
  const update = useUpdateProject(key)
  const a = auto.data
  // The switch shows the new value at once, and "Saving…" until the page has it. A failed save shows the old value again.
  const autoOn = update.isPending && update.variables.auto_quarantine !== undefined ? update.variables.auto_quarantine : a?.auto_quarantine
  const switchStatus = useSaveState(update)
  const total = a ? a.automated + a.manual : 0

  return (
    <>
      <PageBar title="Automation">
        <span className="self-center text-[13px] text-muted-foreground">
          {!project.data ? <SkeletonCount className="w-40" /> : project.data.synced_at ? `Last sync with GitHub ${ago(project.data.synced_at)}` : 'No sync with GitHub yet'}
        </span>
        {canManage(me) && (
          <Button variant="outline" loading={sync.isPending} onClick={() => sync.mutate()}>
            Sync now
          </Button>
        )}
      </PageBar>
      <GitHubBanner project={project.data} />
      <div className="page-col">
        <div className="flex max-w-4xl flex-col gap-8 px-6 py-7">
          {auto.isError && <p className="text-sm text-red">{errorText(auto.error)}</p>}
          {sync.error && <p className="text-sm text-red">{errorText(sync.error)}</p>}
          {sync.data && (
            <div role="status" className="flex flex-col gap-1 rounded-xl border border-blue-line bg-blue-faint px-4 py-3 text-[13px] text-blue-dark">
              <b className="font-semibold">Sync done.</b>
              {sync.data.messages.map((m, i) => (
                <span key={i}>{m}</span>
              ))}
              <Link to={`/p/${key}/inbox`} className="font-medium underline-offset-2 hover:underline">
                Open the AI inbox
              </Link>
            </div>
          )}
          <p className="text-[13px] text-muted-foreground">
            A sync compares this project with GitHub ({!project.data ? <SkeletonCount className="w-28" /> : project.data.repo_url || 'no repository set'}): the code of the automated cases, the linked issues, and the issues with the story label. It also looks for steps
            that repeat. testgem runs it every 15 minutes.
          </p>

          {auto.isPending && (
            <Late>
              <div aria-busy="true" aria-label="Loading the automation" className="flex flex-col gap-8">
                <div className="grid gap-3 sm:grid-cols-3">
                  {['Automated', 'Manual only', 'In code, no case'].map((t) => (
                    <div key={t} className="flex flex-col gap-1 rounded-xl border p-4">
                      <span className="flex h-9 items-center">
                        <Bar className="h-5 w-12" />
                      </span>
                      <span className="text-sm font-semibold">{t}</span>
                      <Bar className="mt-1.5 w-[70%]" />
                    </div>
                  ))}
                </div>
                <div className="h-40 rounded-xl bg-accent" />
              </div>
            </Late>
          )}
          {a && (
            <div className="grid gap-3 sm:grid-cols-3">
              <Tile n={a.automated} title="Automated" text="Cases that a Playwright test reports for" />
              <Tile n={a.manual} title="Manual only" text="Cases with no Playwright test" />
              <Tile n={a.unlinked.length} title="In code, no case" text="Tests of the last CI run with no tag" warn={a.unlinked.length > 0} />
            </div>
          )}
          {a && total > 0 && (
            <p className="-mt-4 text-[13px] text-muted-foreground">
              {Math.round((a.automated / total) * 100)}% of the {total} test cases are automated.
            </p>
          )}

          {a?.last_run && (
            <section className="flex flex-col gap-3">
              <h2 className="font-display text-xl font-semibold">Last report from CI</h2>
              <Link to={`/p/${key}/runs/${a.last_run.number}`} className="flex flex-wrap items-center gap-3 rounded-xl border p-4 hover:border-line-strong">
                <RunStatus run={a.last_run} />
                <span className="text-sm font-medium">{a.last_run.name}</span>
                <span className="font-mono text-xs text-muted-foreground">
                  RUN-{a.last_run.number}
                  {a.last_run.build && ` · ${a.last_run.build}`}
                </span>
                <span className="flex-1 text-right text-[13px] text-muted-foreground">
                  {passRate(a.last_run.counts)}% passed · {a.last_run.counts.failed} failed · {ago(a.last_run.created_at)}
                </span>
              </Link>
            </section>
          )}

          {a && a.pipelines.length > 0 && (
            <section className="flex flex-col gap-3">
              <div className="flex flex-col gap-1">
                <h2 className="font-display text-xl font-semibold">CI pipelines</h2>
                <p className="text-[13px] text-muted-foreground">
                  The pipelines that report to this project: one for each run type and branch. testgem does not start a pipeline. To add one, set up the reporter in that pipeline (see
                  below, or the{' '}
                  <Link to="/help/playwright" className="text-blue hover:underline">
                    Playwright quickstart
                  </Link>
                  ).
                </p>
              </div>
              <ul aria-label="CI pipelines" className="flex flex-col overflow-hidden rounded-xl border">
                {a.pipelines.map((p) => {
                  const state = p.last_status === 'open' ? 'In progress' : p.rule_met ? 'Passing' : 'Failing'
                  return (
                    <li key={`${p.type_name}@${p.branch}`} className="flex flex-wrap items-center gap-3 border-b border-line-soft px-4 py-2.5 text-sm last:border-b-0">
                      <span className={cn('size-2 shrink-0 rounded-full', p.last_status === 'open' ? 'bg-blue' : p.rule_met ? 'bg-green' : 'bg-red')} aria-hidden />
                      <span className="font-medium">{p.type_name || 'No run type'}</span>
                      {p.branch && <span className="font-mono text-xs text-muted-foreground">{p.branch}</span>}
                      <span className="flex-1 text-right text-[13px] text-muted-foreground">
                        {state} · last report {ago(p.last_at)} · {p.runs_7d} {p.runs_7d === 1 ? 'run' : 'runs'} in 7 days
                      </span>
                      <Link to={`/p/${key}/runs/${p.last_run}`} className="font-mono text-xs text-blue hover:underline">
                        RUN-{p.last_run}
                      </Link>
                    </li>
                  )
                })}
              </ul>
            </section>
          )}

          {a && (
            <section aria-labelledby="flaky-policy" className="flex flex-col gap-3">
              <div className="flex flex-col gap-1">
                <h2 id="flaky-policy" className="font-display text-xl font-semibold">
                  Flaky tests and quarantine
                </h2>
                <p className="text-[13px] text-muted-foreground">
                  A case is flaky when, in its last 10 runs, a Playwright test passed only after a retry, or the result changed between passed and failed 3 times or more. A case in
                  quarantine still runs and shows its results, but it does not count for the pass rule of a run.
                </p>
              </div>
              <div className="flex flex-col divide-y rounded-xl border text-sm">
                <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3">
                  <span>Flaky cases now</span>
                  <Link to={`/p/${key}/search?status=flaky`} className="font-semibold text-blue hover:underline">
                    {a.flaky}
                  </Link>
                </div>
                <div className="flex flex-wrap items-center gap-3 px-4 py-3">
                  <span className="flex min-w-0 flex-1 flex-col">
                    <span id="auto-quarantine">Put flaky cases in quarantine automatically</span>
                    <span className="text-[13px] text-muted-foreground">
                      When a run closes, testgem puts each flaky case in quarantine. A lead or an admin takes a case out again after the fix.
                    </span>
                  </span>
                  <SaveStatus state={switchStatus} className="justify-end" />
                  <button
                    type="button"
                    role="switch"
                    aria-checked={!!autoOn}
                    aria-labelledby="auto-quarantine"
                    aria-busy={update.isPending || undefined}
                    disabled={!canManage(me)}
                    onClick={() => {
                      if (!update.isPending) update.mutate({ auto_quarantine: !autoOn })
                    }}
                    className={cn('relative h-6 w-11 shrink-0 rounded-full transition-colors disabled:opacity-60', autoOn ? 'bg-blue' : 'bg-line-strong')}
                  >
                    <span className={cn('absolute top-0.5 left-0.5 size-5 rounded-full bg-knob transition-transform', autoOn && 'translate-x-5')} />
                  </button>
                  {update.isError && <p className="basis-full text-right text-[13px] text-red">{errorText(update.error)}</p>}
                </div>
                <div className="flex flex-col gap-2 px-4 py-3">
                  <span>
                    In quarantine: <b className="font-semibold">{a.quarantined.length}</b>
                  </span>
                  {a.quarantined.length > 0 && (
                    <ul aria-label="Cases in quarantine" className="flex flex-col gap-1.5">
                      {a.quarantined.map((c) => (
                        <QuarantineRow key={c.number} projectKey={key} c={c} canManage={canManage(me)} />
                      ))}
                    </ul>
                  )}
                </div>
              </div>
            </section>
          )}

          <ReadyToAutomate projectKey={key} />

          {a && a.unlinked.length > 0 && (
            <section className="flex flex-col gap-3">
              <div className="flex flex-col gap-1">
                <h2 className="font-display text-xl font-semibold">In code, no case</h2>
                <p className="text-[13px] text-muted-foreground">
                  Playwright ran these tests, but no <span className="font-mono">@{key}-TCn</span> tag links them to a case. Add the tag of a test case, or fix the tag
                  that a line names, and the next run links them.
                </p>
              </div>
              <ul className="flex flex-col overflow-hidden rounded-xl border">
                {a.unlinked.map((t, i) => (
                  <li key={i} className="flex flex-wrap items-center gap-3 border-b border-line-soft px-4 py-2.5 last:border-b-0">
                    <Pill className={resultPill[t.status] ?? resultPill.skipped}>{resultName[t.status] ?? t.status}</Pill>
                    <span className="text-sm font-medium">{t.title}</span>
                    <span className="font-mono text-xs text-muted-foreground">
                      {t.file}
                      {t.line !== null && `:${t.line}`}
                    </span>
                    {t.reason && (
                      // Why the tag links nothing: an old form, or a data row that the case does not have.
                      <p className="flex basis-full items-start gap-1.5 text-[13px] text-ink-soft">
                        <TriangleAlert className="mt-0.5 size-3.5 shrink-0 text-amber" aria-hidden />
                        {t.reason}
                      </p>
                    )}
                  </li>
                ))}
              </ul>
            </section>
          )}

          <section className="flex flex-col gap-4">
            <div className="flex flex-col gap-1">
              <h2 className="font-display text-xl font-semibold">
                {/* Not known until the page loads: a gray bar, never "Connect Playwright" for a project that is connected. */}
                {!a ? <Bar className="my-2 h-5 w-56" /> : a.last_run ? 'Playwright is connected' : 'Connect Playwright'}
              </h2>
              <p className="text-[13px] text-muted-foreground">
                A small reporter sends the results of each Playwright run in CI to testgem. Your CI decides when the tests run.
              </p>
            </div>
            <ol className="flex flex-col gap-4 text-sm">
              <Step n={1} title="Install the reporter in the repository of your tests">
                <Code>npm i -D /path/to/testgem/reporter</Code>
                <p className="text-[13px] text-muted-foreground">
                  The reporter is the folder <span className="font-mono">reporter</span> in the code of testgem. It is not on npm yet, so install it from that folder (or from a copy of it in your repository).
                </p>
              </Step>
              <Step n={2} title="Add it to playwright.config.ts">
                <Code>{`reporter: [['list'], ['@testgem/playwright', { project: '${key}' }]],`}</Code>
              </Step>
              <Step n={3} title="Set two variables in your CI secrets">
                <Code>{`TESTGEM_URL=${window.location.origin}\nTESTGEM_TOKEN=…`}</Code>
                <p className="text-[13px] text-muted-foreground">
                  Make the token in{' '}
                  <Link to="/settings" className="text-blue hover:underline">
                    Your settings
                  </Link>
                  . To use the pass rule of a run type, also set TESTGEM_RUN_TYPE to its name, for example <span className="font-mono">smoke</span>.
                </p>
              </Step>
              <Step n={4} title="Link each test to its test case with a tag">
                <Code>{`test('pays with a saved card', { tag: '@${caseId(key, 1)}' }, async ({ page }) => {\n  // …\n})`}</Code>
                <p className="text-[13px] text-muted-foreground">Shards of one CI job go in one run. The run closes when the last shard reports.</p>
              </Step>
            </ol>
          </section>
        </div>
      </div>
    </>
  )
}

/** The manual cases that the AI rated as ready to automate. The AI rates when a lead or an admin asks. */
function ReadyToAutomate({ projectKey }: { projectKey: string }) {
  const me = useMe()
  const rating = useAutomationRating(projectKey)
  const rate = useRateAutomation(projectKey)
  const aiOn = useAIStatus().data?.state !== 'off'
  const r = rating.data
  if (!r || (r.ready_count + r.not_ready_count + r.unrated === 0 && !r.waiting)) return null // the project has no manual cases
  return (
    <section id="ready" aria-labelledby="ready-h" className="flex flex-col gap-3">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div className="flex flex-col gap-1">
          <h2 id="ready-h" className="font-display text-xl font-semibold">
            Manual cases ready to automate
          </h2>
          <p className="max-w-2xl text-[13px] text-muted-foreground">
            The AI reads the steps of each manual case, and says if they are exact enough for a Playwright test. It rates only: testgem writes no test code. A case that changes needs a
            new rating.
          </p>
        </div>
        {canManage(me) && aiOn && (
          <Button
            variant="outline"
            loading={rate.isPending}
            disabled={r.waiting || r.unrated === 0}
            onClick={() => rate.mutate(undefined, { onSuccess: (q) => toast.success(q.message), onError: (err) => showError(err) })}
          >
            {r.waiting ? 'The AI rates the cases…' : r.unrated === 0 ? 'All manual cases have a rating' : `Rate ${r.unrated} manual ${r.unrated === 1 ? 'case' : 'cases'}`}
          </Button>
        )}
      </div>
      <p className="text-sm">
        <b className="font-semibold">{r.ready_count}</b> ready · <b className="font-semibold">{r.not_ready_count}</b> not ready · <b className="font-semibold">{r.unrated}</b> with no rating
      </p>
      {r.ready.length > 0 && (
        <ul aria-label="Cases that are ready to automate" className="flex flex-col overflow-hidden rounded-xl border">
          {r.ready.map((c) => (
            <li key={c.number} className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5 border-b border-line-soft px-4 py-2.5 text-sm last:border-b-0">
              <Link to={`/p/${projectKey}/cases/${c.number}`} className="font-medium hover:underline">
                <span className="font-mono text-xs whitespace-nowrap text-muted-foreground">
                  {caseId(projectKey, c.number)}
                </span>{' '}
                {c.title}
              </Link>
              <span className="flex-1 text-[13px] text-muted-foreground">{c.reason}</span>
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}

/**
 * A case in quarantine. Each row has its own request, so only the clicked row shows the spinner. The
 * message uses the promise, not the callbacks of mutate: the row leaves the list when the page loads again.
 */
function QuarantineRow({ projectKey: key, c, canManage }: { projectKey: string; c: Automation['quarantined'][number]; canManage: boolean }) {
  const quarantine = useQuarantine(key)
  return (
    <li className="flex flex-wrap items-center gap-2 text-[13px]">
      <Link to={`/p/${key}/cases/${c.number}`} className="font-medium hover:underline">
        <span className="font-mono text-xs whitespace-nowrap text-muted-foreground">
          {caseId(key, c.number)}
        </span>{' '}
        {c.title}
      </Link>
      <span className="flex-1 text-muted-foreground">
        {c.reason} · {ago(c.since)}
      </span>
      {canManage && (
        <Button
          variant="outline"
          size="sm"
          aria-label={`Take ${caseId(key, c.number)} out of quarantine`}
          loading={quarantine.isPending}
          onClick={() =>
            quarantine
              .mutateAsync({ number: c.number, on: false })
              .then(() => toast.success(`${caseId(key, c.number)} counts again`))
              .catch((err) => showError(err))
          }
        >
          Take out
        </Button>
      )}
    </li>
  )
}

function Tile({ n, title, text, warn }: { n: number; title: string; text: string; warn?: boolean }) {
  return (
    <div className="flex flex-col gap-1 rounded-xl border p-4">
      <span className={`font-display text-3xl font-semibold ${warn ? 'text-amber' : ''}`}>{n}</span>
      <span className="text-sm font-semibold">{title}</span>
      <span className="text-[13px] text-muted-foreground">{text}</span>
    </div>
  )
}

function Step({ n, title, children }: { n: number; title: string; children: React.ReactNode }) {
  return (
    <li className="grid grid-cols-[28px_1fr] gap-x-2">
      <span className="flex size-6 items-center justify-center rounded-full bg-accent text-xs font-semibold">{n}</span>
      <div className="flex min-w-0 flex-col gap-2">
        <span className="font-medium">{title}</span>
        {children}
      </div>
    </li>
  )
}

function Code({ children }: { children: React.ReactNode }) {
  return <pre className="overflow-x-auto rounded-lg bg-code px-3 py-2.5 font-mono text-[13px] leading-relaxed text-code-fg">{children}</pre>
}
