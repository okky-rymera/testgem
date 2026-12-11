import { Check, Sparkles } from 'lucide-react'
import { Link, useNavigate, useParams } from 'react-router'

import { errorText } from '@/api/client'
import { toast } from 'sonner'

import { canManage, canWrite, useAIStatus, useInstallRole, useMe, useOverview, useProject, useSampleProject, useUpdateProject, useWriteSummary } from '@/api/hooks'
import type { RepoAccess, SetupStep } from '@/api/types'
import { PageBar } from '@/components/AppShell'
import { CaseGap, CodeCoverage } from '@/components/CodeMap'
import { GitHubBanner } from '@/components/GitHubNotice'
import { Bar, Late } from '@/components/Loading'
import { ResultBar, RunStatus } from '@/components/run-bits'
import { Button } from '@/components/ui/button'
import { ago, passRate, showError } from '@/lib/helpers'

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
      <GitHubBanner project={p} />
      {overview.isError && <p className="page-col p-6 text-sm text-red">{errorText(overview.error)}</p>}
      {overview.isPending && <OverviewSkeleton />}
      {o && !o.setup_hidden && o.setup.some((st) => !st.optional && !st.done) && (
        <Setup projectKey={key} name={p?.name ?? key} steps={o.setup} aiOff={ai.data?.state === 'off'} access={p?.repo_access ?? null} />
      )}
      {o && o.cases === 0 && o.latest_by_type.length === 0 && o.attention.length === 0 ? (
        <section aria-label="What shows here later" className="page-col px-6 pb-10 sm:px-9">
          <div className="flex max-w-3xl flex-col gap-3">
            <h2 className="text-[15px] font-semibold text-ink-soft">After your first run, this page shows</h2>
            <div className="grid grid-cols-[repeat(auto-fit,minmax(200px,1fr))] gap-3">
              {[
                ['Latest runs', 'The newest run of each run type, with its pass rule.'],
                ['Needs attention', 'Failures, flaky cases, issues with no case and AI proposals.'],
                ['Trend', 'The pass rate of the last closed runs, and how many cases are automated.'],
              ].map(([title, text]) => (
                <div key={title} className="flex flex-col gap-2 rounded-xl border border-dashed p-4">
                  <span className="text-sm font-semibold">{title}</span>
                  <span className="text-[13px] text-muted-foreground">{text}</span>
                </div>
              ))}
            </div>
            <SampleLink />
          </div>
        </section>
      ) : (
        o && (
          <div className="page-col flex flex-wrap items-start gap-6 px-6 py-6 sm:px-9">
            <div className="flex min-w-0 flex-[2_1_520px] flex-col gap-7">
              <WeekSummary projectKey={key} text={o.week_summary} at={o.week_summary_at} waiting={o.week_summary_waiting} aiOff={ai.data?.state === 'off'} inbox={p?.inbox_count ?? 0} />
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
                        <Link to={a.link.startsWith('/help/') ? a.link : `/p/${key}${a.link}`} className="flex items-center gap-4 px-4 py-3 hover:bg-surface-soft">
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
              <CaseGap projectKey={key} />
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
              <CodeCoverage projectKey={key} />
              {o.ready_to_automate > 0 && (
                <Link to={`/p/${key}/automation#ready`} className="text-[13px] font-medium text-blue hover:underline">
                  {o.ready_to_automate} manual {o.ready_to_automate === 1 ? 'case is' : 'cases are'} ready to automate
                </Link>
              )}
            </aside>
          </div>
        )
      )}
    </>
  )
}

/** A button that looks as a link in a line of text. The Button gives it the spinner of its request. */
const textButton = 'h-auto p-0 align-baseline text-[13px] font-normal has-[>svg]:px-0'

/**
 * The overview while it loads, after LOAD_DELAY: gray bars in the shape of its parts. The titles are bars too,
 * because a project with no runs shows other parts (the setup list, "After your first run").
 */
function OverviewSkeleton() {
  return (
    <Late>
      <div aria-busy="true" aria-label="Loading the overview" className="page-col flex flex-wrap items-start gap-6 px-6 py-6 sm:px-9">
        <div className="flex min-w-0 flex-[2_1_520px] flex-col gap-7">
          <div className="h-[76px] rounded-xl bg-accent" />
          <section className="flex flex-col gap-3">
            <span className="flex h-7 items-center">
              <Bar className="h-4 w-52" />
            </span>
            <div className="grid grid-cols-[repeat(auto-fill,minmax(240px,1fr))] gap-3">
              {[0, 1].map((i) => (
                <div key={i} className="flex flex-col gap-3.5 rounded-xl border p-4">
                  <Bar className="w-24" />
                  <Bar className="h-2 w-full" />
                  <Bar className="w-[60%]" />
                  <Bar className="h-2 w-[40%]" />
                </div>
              ))}
            </div>
          </section>
          <section className="flex flex-col gap-3">
            <span className="flex h-7 items-center">
              <Bar className="h-4 w-36" />
            </span>
            <div className="flex flex-col gap-5 rounded-xl border px-4 py-4">
              {[55, 70, 45].map((w) => (
                <Bar key={w} style={{ width: `${w}%` }} />
              ))}
            </div>
          </section>
        </div>
        <aside className="flex min-w-0 flex-[1_1_280px] flex-col gap-5">
          <section className="flex flex-col gap-3 rounded-xl border p-5">
            <span className="flex h-6 items-center">
              <Bar className="h-3 w-48" />
            </span>
            <div className="h-28 rounded-lg bg-accent" />
          </section>
          <section className="grid grid-cols-2 gap-3">
            {[0, 1].map((i) => (
              <div key={i} className="flex flex-col gap-1 rounded-xl border p-4">
                <span className="flex h-9 items-center">
                  <Bar className="h-5 w-12" />
                </span>
                <span className="flex h-5 items-center">
                  <Bar className="w-20" />
                </span>
              </div>
            ))}
          </section>
        </aside>
      </div>
    </Late>
  )
}

/** The summary of the last 7 days that the AI wrote, with a button to write a new one. */
function WeekSummary(props: { projectKey: string; text: string; at: string | null; waiting: boolean; aiOff: boolean; inbox: number }) {
  const me = useMe()
  const write = useWriteSummary(props.projectKey)
  const mayWrite = canManage(me) && !props.aiOff
  // With no summary, the section shows only to a member who can ask for one.
  if (props.text === '' && !props.waiting && !mayWrite) return null
  return (
    <section aria-label="AI summary" className="flex flex-wrap items-start gap-3 rounded-xl border border-blue-line bg-blue-faint px-4 py-3">
      <Sparkles className="mt-0.5 size-4 shrink-0 text-blue-dark" aria-hidden />
      <div className="flex min-w-0 flex-[1_1_320px] flex-col gap-1">
        <span className="text-xs font-semibold text-blue-dark">
          {props.text === '' ? 'The last 7 days' : `The last 7 days · written ${props.at ? ago(props.at) : ''}`}
          {props.waiting && ' · the AI writes a new summary…'}
        </span>
        {props.text !== '' ? (
          <p className="text-sm leading-relaxed">{props.text}</p>
        ) : (
          <p className="text-[13px] text-ink-soft">
            {props.waiting ? 'The summary shows here in about a minute.' : 'The AI can sum up the runs of the last 7 days in 2 or 3 sentences. It gets counts and the names of runs and cases only.'}
          </p>
        )}
      </div>
      <div className="flex flex-wrap items-center gap-2">
        {props.inbox > 0 && (
          <Button asChild variant="outline" size="sm">
            <Link to={`/p/${props.projectKey}/inbox`}>
              Review {props.inbox} AI {props.inbox === 1 ? 'proposal' : 'proposals'}
            </Link>
          </Button>
        )}
        {mayWrite && (
          <Button
            variant="outline"
            size="sm"
            loading={write.isPending}
            disabled={props.waiting}
            onClick={() => write.mutate(undefined, { onSuccess: (q) => toast.success(q.message), onError: (err) => showError(err) })}
          >
            {props.text === '' ? 'Write the summary' : 'Write again'}
          </Button>
        )}
      </div>
    </section>
  )
}

/** The setup checklist of a project. A step is done when testgem finds its result: nobody ticks it by hand. */
function Setup(props: { projectKey: string; name: string; steps: SetupStep[]; aiOff: boolean; access: RepoAccess | null }) {
  const key = props.projectKey
  const me = useMe()
  const admin = useInstallRole() === 'admin'
  const update = useUpdateProject(key)
  const needed = props.steps.filter((st) => !st.optional)
  const done = needed.filter((st) => st.done).length
  const link = 'font-medium text-blue hover:underline'

  const text: Record<string, { title: string; body: React.ReactNode }> = {
    project: { title: 'Create the project', body: null },
    ai_key: {
      title: 'Add an AI key',
      body: admin ? (
        <>
          Set an Anthropic API key in{' '}
          <Link className={link} to="/admin/ai">
            Admin › AI
          </Link>
          . Then the AI drafts cases, sorts failures by cause and proposes updates. Without a key, all other parts of testgem work.
        </>
      ) : (
        'Ask an admin to set an AI key in Admin › AI. Without a key, all other parts of testgem work.'
      ),
    },
    cases: {
      title: 'Write or draft the first test cases',
      body: (
        <>
          <Link className={link} to={`/p/${key}/cases/new`}>
            Write a case
          </Link>{' '}
          yourself, or{' '}
          <Link className={link} to={`/p/${key}/cases`}>
            Draft cases with AI
          </Link>
          : paste a story, or name a GitHub issue.{props.aiOff && ' An admin must add an AI key first.'}
        </>
      ),
    },
    playwright: {
      title: 'Connect Playwright',
      body: (
        <>
          <Link className={link} to={`/p/${key}/automation`}>
            Connect Playwright
          </Link>
          : a small reporter sends the results of your tests in CI. The AI drafts a case for each test that reports with no case. The{' '}
          <Link className={link} to="/help/playwright">
            help
          </Link>{' '}
          has the steps.
        </>
      ),
    },
    repository: {
      title: 'Set the GitHub repository',
      body: <RepoStepText projectKey={key} access={props.access} admin={admin} link={link} />,
    },
    team: {
      title: 'Add your team',
      body: admin ? (
        <>
          Add testers, developers and readers in{' '}
          <Link className={link} to="/admin/members">
            Admin › Members
          </Link>
          . testgem sends no email: you give each member the first password.
        </>
      ) : (
        'An admin adds the members of the install in Admin › Members.'
      ),
    },
  }

  return (
    <section aria-labelledby="setup-h" className="page-col my-6 px-6 sm:px-9">
      <div className="max-w-3xl overflow-hidden rounded-[14px] border">
        <div className="flex flex-col gap-3 border-b px-5 pt-5 pb-4">
          <div className="flex flex-wrap items-baseline justify-between gap-3">
            <h2 id="setup-h" className="text-lg font-semibold">
              Set up {props.name}
            </h2>
            <span className="flex items-center gap-4 text-[13px] text-muted-foreground">
              <span>
                {done} of {needed.length} steps done
              </span>
              {canManage(me) && (
                <Button
                  type="button"
                  variant="link"
                  size="xs"
                  className={textButton + ' text-muted-foreground hover:text-foreground'}
                  loading={update.isPending}
                  // The promise, not the callbacks of mutate: the setup list goes away when the overview loads again.
                  onClick={() =>
                    update
                      .mutateAsync({ setup_hidden: true })
                      .then(() => toast.success('The setup list is hidden'))
                      .catch((err) => showError(err))
                  }
                >
                  Hide setup
                </Button>
              )}
            </span>
          </div>
          <div role="progressbar" aria-label="Setup progress" aria-valuemin={0} aria-valuemax={needed.length} aria-valuenow={done} className="h-1.5 overflow-hidden rounded-full bg-muted">
            <div className="h-full rounded-full bg-green" style={{ width: `${(done / needed.length) * 100}%` }} />
          </div>
        </div>
        <ol aria-label="Setup steps">
          {props.steps.map((st, i) => (
            <li key={st.id} aria-label={`${text[st.id].title}: ${st.done ? 'done' : 'to do'}`} className="flex gap-3.5 border-b border-line-soft px-5 py-4 last:border-b-0">
              {st.done ? (
                <span className="flex size-6 shrink-0 items-center justify-center rounded-full bg-green text-background">
                  <Check className="size-3.5" strokeWidth={3} aria-hidden />
                </span>
              ) : (
                <span className="flex size-6 shrink-0 items-center justify-center rounded-full border-[1.5px] border-line-strong text-xs font-semibold text-muted-foreground">{i + 1}</span>
              )}
              <div className="flex min-w-0 flex-1 flex-col gap-1">
                <span className="flex flex-wrap items-center gap-2">
                  <span className={st.done ? 'text-[15px] font-semibold text-muted-foreground' : 'text-[15px] font-semibold'}>{text[st.id].title}</span>
                  {st.optional && <span className="rounded-full border px-2 py-px text-xs text-muted-foreground">Optional</span>}
                </span>
                {!st.done && text[st.id].body && <p className="text-[13px] leading-relaxed text-ink-soft">{text[st.id].body}</p>}
              </div>
            </li>
          ))}
        </ol>
      </div>
    </section>
  )
}

/** Opens the sample project: a project with cases and runs, to see the pages with content. */
function SampleLink() {
  const role = useInstallRole()
  const sample = useSampleProject()
  const navigate = useNavigate()
  if (role !== 'admin' && role !== 'lead') return null
  return (
    <p className="text-[13px] text-muted-foreground">
      Do you want to see this page with content?{' '}
      <Button
        type="button"
        variant="link"
        size="xs"
        className={textButton + ' font-medium text-blue'}
        loading={sample.isPending}
        onClick={() =>
          sample
            .mutateAsync()
            .then((p) => navigate(`/p/${p.key}`))
            .catch((err) => showError(err))
        }
      >
        Open the sample project
      </Button>
      . It is a project with 6 cases and 3 runs. You can delete it when you are done.
    </p>
  )
}

/** The text of the repository step: what to do, or why testgem cannot read the repository that is set. */
function RepoStepText({ projectKey, access, admin, link }: { projectKey: string; access: RepoAccess | null; admin: boolean; link: string }) {
  const settings = (
    <Link className={link} to={`/p/${projectKey}/settings`}>
      project settings
    </Link>
  )
  const integrations = (
    <Link className={link} to="/admin/integrations">
      Admin › Integrations
    </Link>
  )
  const repo = access && <span className="font-mono text-xs">{access.repo}</span>
  switch (access?.state) {
    case 'no_token':
      return admin ? (
        <>
          {repo} is set, but GitHub is not connected. Connect it in {integrations}.
        </>
      ) : (
        <>{repo} is set, but GitHub is not connected. An admin connects it in Admin › Integrations.</>
      )
    case 'refused':
      return admin ? (
        <>
          {repo} is set, but GitHub refused the token. Add a new token in {integrations}.
        </>
      ) : (
        <>{repo} is set, but GitHub refused the token. An admin adds a new token in Admin › Integrations.</>
      )
    case 'unseen':
      return (
        <>
          {repo} is set, but the GitHub token cannot see it. Check the address in the {settings}.
        </>
      )
    case 'bad_address':
      return <>The repository address is not the address of a GitHub repository. Check it in the {settings}.</>
  }
  return (
    <>
      Set the repository in the {settings}. Then testgem links issues to cases and sees when the code of a test changes.
    </>
  )
}
