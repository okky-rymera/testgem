import { Link, useParams } from 'react-router'

import { errorText } from '@/api/client'
import { canManage, useAutomation, useMe, useProject, useSync } from '@/api/hooks'
import { PageBar } from '@/components/AppShell'
import { Pill } from '@/components/case-bits'
import { RunStatus } from '@/components/run-bits'
import { Button } from '@/components/ui/button'
import { ago, passRate, resultName, resultPill } from '@/lib/helpers'

export function AutomationPage() {
  const key = useParams().key!
  const project = useProject(key)
  const auto = useAutomation(key)
  const me = useMe()
  const sync = useSync(key)
  const a = auto.data
  const total = a ? a.automated + a.manual : 0

  return (
    <>
      <PageBar crumbs={[<Link key="c1" to="/">Projects</Link>, <b key="c2" className="font-semibold text-foreground">{project.data?.name ?? key}</b>, 'Automation']}>
        <span className="self-center text-[13px] text-muted-foreground">{project.data?.synced_at ? `Last sync with GitHub ${ago(project.data.synced_at)}` : 'No sync with GitHub yet'}</span>
        {canManage(me) && (
          <Button variant="outline" disabled={sync.isPending} onClick={() => sync.mutate()}>
            {sync.isPending ? 'Syncing…' : 'Sync now'}
          </Button>
        )}
      </PageBar>
      <div className="flex max-w-4xl flex-col gap-8 px-6 py-7 sm:px-9">
        {auto.isError && <p className="text-sm text-red">{errorText(auto.error)}</p>}
        {sync.error && <p className="text-sm text-red">{errorText(sync.error)}</p>}
        {sync.data && (
          <div role="status" className="flex flex-col gap-1 rounded-xl border border-[#C7D3FB] bg-[#F7F9FF] px-4 py-3 text-[13px] text-blue-dark">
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
          A sync compares this project with GitHub ({project.data?.repo_url || 'no repository set'}): the code of the automated cases, the linked issues, and the issues with the story label. It also looks for steps
          that repeat. testgem runs it every 15 minutes.
        </p>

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
            <Link to={`/p/${key}/runs/${a.last_run.number}`} className="flex flex-wrap items-center gap-3 rounded-xl border p-4 hover:border-[#C9C8C1]">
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

        {a && a.unlinked.length > 0 && (
          <section className="flex flex-col gap-3">
            <div className="flex flex-col gap-1">
              <h2 className="font-display text-xl font-semibold">In code, no case</h2>
              <p className="text-[13px] text-muted-foreground">
                Playwright ran these tests, but they have no <span className="font-mono">@{key}-n</span> tag. Add the tag of a test case, and the next run links them.
              </p>
            </div>
            <ul className="flex flex-col overflow-hidden rounded-xl border">
              {a.unlinked.map((t, i) => (
                <li key={i} className="flex flex-wrap items-center gap-3 border-b border-[#F0EFEA] px-4 py-2.5 last:border-b-0">
                  <Pill className={resultPill[t.status] ?? resultPill.skipped}>{resultName[t.status] ?? t.status}</Pill>
                  <span className="text-sm font-medium">{t.title}</span>
                  <span className="font-mono text-xs text-muted-foreground">
                    {t.file}
                    {t.line !== null && `:${t.line}`}
                  </span>
                </li>
              ))}
            </ul>
          </section>
        )}

        <section className="flex flex-col gap-4">
          <div className="flex flex-col gap-1">
            <h2 className="font-display text-xl font-semibold">{a?.last_run ? 'Playwright is connected' : 'Connect Playwright'}</h2>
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
              <Code>{`test('pays with a saved card', { tag: '@${key}-1' }, async ({ page }) => {\n  // …\n})`}</Code>
              <p className="text-[13px] text-muted-foreground">Shards of one CI job go in one run. The run closes when the last shard reports.</p>
            </Step>
          </ol>
        </section>
      </div>
    </>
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
      <span className="flex size-6 items-center justify-center rounded-full bg-[#EEEDE8] text-xs font-semibold">{n}</span>
      <div className="flex min-w-0 flex-col gap-2">
        <span className="font-medium">{title}</span>
        {children}
      </div>
    </li>
  )
}

function Code({ children }: { children: React.ReactNode }) {
  return <pre className="overflow-x-auto rounded-lg bg-primary px-3 py-2.5 font-mono text-[13px] leading-relaxed text-[#F4F4F1]">{children}</pre>
}
