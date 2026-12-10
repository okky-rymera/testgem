import { Play } from 'lucide-react'
import { type FormEvent, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router'
import { toast } from 'sonner'

import { errorText } from '@/api/client'
import { canWrite, useAskCasePick, useCasePick, useCases, useCreateRun, useDataSets, useMe, useProject, useRuns, useRunTypes, useUsers } from '@/api/hooks'
import type { RunType } from '@/api/types'
import { Empty, PageBar } from '@/components/AppShell'
import { Field } from '@/components/Field'
import { Bar, Late, Reloading, SkeletonCount, SkeletonLines, SkeletonList } from '@/components/Loading'
import { ResultBar, RunStatus } from '@/components/run-bits'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { cn } from '@/lib/utils'
import { ago, caseId, formatDateTime, formatDay, passRate, ruleText } from '@/lib/helpers'

const cols = 'grid grid-cols-[minmax(240px,1fr)_120px_120px_220px_130px_170px]'

export function Runs() {
  const key = useParams().key!
  const me = useMe()
  const project = useProject(key)
  const [tab, setTab] = useState('open')
  const runs = useRuns(key, tab)
  const [creating, setCreating] = useState(false)
  const [text, setText] = useState('')
  const [type, setType] = useState('all')
  const [env, setEnv] = useState('all')
  const envNames = [...new Set((runs.data ?? []).map((r) => r.environment).filter(Boolean))].sort()
  const typeNames = [...new Set((runs.data ?? []).map((r) => r.type_name || 'Custom'))]
  const shown = (runs.data ?? []).filter(
    (r) =>
      (type === 'all' || (r.type_name || 'Custom') === type) &&
      (env === 'all' || (env === 'none' ? r.environment === '' : r.environment === env)) &&
      (text === '' || `${r.name} RUN-${r.number} ${r.build} ${r.environment}`.toLowerCase().includes(text.toLowerCase())),
  )

  return (
    <>
      <PageBar crumbs={[<Link key="c1" to="/">Projects</Link>, <b key="c2" className="font-semibold text-foreground">{project.data?.name ?? key}</b>, 'Runs']}>
        {canWrite(me) && <Button onClick={() => setCreating(true)}>New run</Button>}
      </PageBar>

      <div className="border-b">
        <div className="page-col flex flex-wrap items-center gap-2 px-5 py-3">
          <Tabs value={tab} onValueChange={setTab} className="flex-1">
            <TabsList>
              <TabsTrigger value="open">Active</TabsTrigger>
              <TabsTrigger value="closed">Completed</TabsTrigger>
              <TabsTrigger value="all">All</TabsTrigger>
            </TabsList>
          </Tabs>
          <Input type="search" aria-label="Search runs" placeholder="Search by name, ID, build or environment" className="h-[34px] w-full sm:w-72" value={text} onChange={(e) => setText(e.target.value)} />
          <Select value={type} onValueChange={setType}>
            <SelectTrigger size="sm" aria-label="Run type" className="h-[34px] text-[13px]">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">Type: all</SelectItem>
              {typeNames.map((t) => (
                <SelectItem key={t} value={t}>
                  {t}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <Select value={env} onValueChange={setEnv}>
            <SelectTrigger size="sm" aria-label="Environment" className="h-[34px] text-[13px]">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">Environment: all</SelectItem>
              {envNames.map((e) => (
                <SelectItem key={e} value={e}>
                  {e}
                </SelectItem>
              ))}
              <SelectItem value="none">No environment</SelectItem>
            </SelectContent>
          </Select>
        </div>
      </div>

      <div className="page-col">
        {runs.isError && <p className="p-5 text-sm text-red">{errorText(runs.error)}</p>}
        {runs.data && !runs.isPlaceholderData && runs.data.length > 0 && shown.length === 0 && <p className="p-5 text-sm text-muted-foreground">No runs match the search and the filters.</p>}
        {runs.data?.length === 0 && !runs.isPlaceholderData ? (
          <Empty icon={<Play aria-hidden />} title={tab === 'open' ? 'No active runs' : 'No runs here yet'}>
            <p>A run takes a set of test cases and records a result for each one.</p>
            {canWrite(me) && <Button onClick={() => setCreating(true)}>Start a run</Button>}
          </Empty>
        ) : (
          // A new tab keeps the old rows, lighter, until the new ones come.
          <Reloading busy={runs.isPlaceholderData && (runs.data?.length ?? 0) > 0} className="overflow-x-auto">
            <div className="min-w-[1000px]">
              <div className={cn(cols, 'items-center border-b bg-surface-soft text-xs font-semibold text-muted-foreground [&>span]:px-3 [&>span]:py-2.5 [&>span:first-child]:pl-5')}>
                <span>Run</span>
                <span>Type</span>
                <span>Status</span>
                <span>Results</span>
                <span>Environment</span>
                <span>Started</span>
              </div>
              {/* The first load, or a new tab after an empty tab: gray rows in the shape of the list. */}
              {(runs.isPending || (runs.isPlaceholderData && runs.data?.length === 0)) && <SkeletonRunRows />}
              {shown.map((r) => (
                <Link
                  key={r.number}
                  to={`/p/${key}/runs/${r.number}`}
                  className={cn(cols, 'min-h-[60px] items-center border-b border-line-soft text-[13px] hover:bg-surface-soft [&>span]:px-3 [&>span:first-child]:pl-5')}
                >
                  <span className="flex min-w-0 flex-col">
                    <span className="truncate text-sm font-medium">{r.name}</span>
                    <span className="truncate font-mono text-xs text-muted-foreground">
                      RUN-{r.number}
                      {r.build && ` · ${r.build}`}
                    </span>
                  </span>
                  <span className="text-ink-soft">{r.type_name || 'Custom'}</span>
                  <span>
                    <RunStatus run={r} />
                  </span>
                  <span className="flex flex-col gap-1.5">
                    <ResultBar counts={r.counts} />
                    <span className="text-xs text-muted-foreground">
                      {r.status === 'open'
                        ? `${r.counts.total - r.counts.untested} of ${r.counts.total} done`
                        : `${passRate(r.counts)}% passed · ${r.counts.failed} failed`}
                    </span>
                  </span>
                  <span className="truncate text-ink-soft">{r.environment}</span>
                  <span className="flex flex-col text-ink-soft">
                    {ago(r.created_at)}
                    <span className="truncate text-xs text-muted-foreground">{r.started_by?.name}</span>
                  </span>
                </Link>
              ))}
            </div>
          </Reloading>
        )}
      </div>

      {creating && <NewRunDialog projectKey={key} onClose={() => setCreating(false)} />}
    </>
  )
}

/** The rows of the runs list while it loads. The list is a grid, not a table, so it has its own gray rows. */
function SkeletonRunRows() {
  return (
    <Late>
      <div aria-busy="true" aria-label="Loading the runs">
        {[62, 48, 74, 55, 68, 42].map((w, i) => (
          <div key={i} className={cn(cols, 'min-h-[60px] items-center border-b border-line-soft [&>span]:px-3 [&>span:first-child]:pl-5')}>
            <span className="flex flex-col gap-2">
              <Bar style={{ width: `${w}%` }} />
              <Bar className="h-2 w-16" />
            </span>
            <span>
              <Bar className="w-14" />
            </span>
            <span>
              <Bar className="h-5 w-20 rounded-full" />
            </span>
            <span className="flex flex-col gap-2">
              <Bar className="h-1.5 w-full" />
              <Bar className="h-2 w-24" />
            </span>
            <span>
              <Bar className="w-20" />
            </span>
            <span className="flex flex-col gap-2">
              <Bar className="w-16" />
              <Bar className="h-2 w-20" />
            </span>
          </div>
        ))}
      </div>
    </Late>
  )
}

export function NewRunDialog(props: { projectKey: string; onClose: () => void }) {
  const key = props.projectKey
  const navigate = useNavigate()
  const types = useRunTypes(key)
  const past = useRuns(key, 'closed')
  const users = useUsers()
  const create = useCreateRun(key)
  const project = useProject(key)
  const dataSets = useDataSets(key)
  const presets = project.data?.environments ?? []
  // With presets, the environment is a list. "Other" opens a text box.
  const [otherEnv, setOtherEnv] = useState(false)
  const [dataSet, setDataSet] = useState('none')

  // "t7" is the run type with ID 7. "repeat" copies an earlier run.
  const [choice, setChoice] = useState<string | null>(null)
  const [name, setName] = useState<string | null>(null)
  const [environment, setEnvironment] = useState('')
  const [build, setBuild] = useState('')
  const [testers, setTesters] = useState<number[]>([])
  const [repeat, setRepeat] = useState<string>('')
  const [onlyFailed, setOnlyFailed] = useState(true)
  const [picked_, setPicked] = useState<number[]>([])
  const [find, setFind] = useState('')
  const allCases = useCases(key, { limit: '200', review_state: 'accepted' })

  // Until the run types and the past runs come, no choice shows: the first run type is the first choice.
  const choicesLoading = (types.isPending && !types.isError) || (past.isPending && !past.isError)
  const picked = choice ?? (choicesLoading ? null : types.data?.[0] ? `t${types.data[0].id}` : 'pick')
  const byHand = picked === 'pick'
  const type: RunType | undefined = types.data?.find((t) => `t${t.id}` === picked)
  const repeatRun = picked === 'repeat' ? past.data?.find((r) => String(r.number) === (repeat || String(past.data?.[0]?.number))) : undefined
  // A run type where the AI picks the cases. The person can take a case out, or add one.
  const byAI = type?.scope_kind === 'ai'
  const pickState = useCasePick(key, byAI ? type.id : undefined)
  const askPick = useAskCasePick(key)
  const pick = byAI ? (pickState.data?.pick ?? null) : null
  const [aiChoice, setAIChoice] = useState<{ pick: number; numbers: number[] } | null>(null)
  const [addFind, setAddFind] = useState('')
  const aiNumbers = !pick ? [] : aiChoice?.pick === pick.id ? aiChoice.numbers : pick.cases.map((c) => c.number)
  const setAINumbers = (numbers: number[]) => pick && setAIChoice({ pick: pick.id, numbers })
  const pickedNumbers = new Set(pick?.cases.map((c) => c.number))
  const added = (allCases.data?.cases ?? []).filter((c) => !pickedNumbers.has(c.number) && aiNumbers.includes(c.number))
  const toAdd =
    addFind.trim() === ''
      ? []
      : (allCases.data?.cases ?? [])
          .filter((c) => !pickedNumbers.has(c.number) && !aiNumbers.includes(c.number))
          .filter((c) => `${caseId(key, c.number)} ${key}-${c.number} ${c.title} ${c.tags.join(' ')}`.toLowerCase().includes(addFind.trim().toLowerCase()))
          .slice(0, 6)
  const [today] = useState(() => formatDay(new Date()))
  const defaultName = type ? `${type.name} · ${today}` : byHand ? `Custom · ${today}` : repeatRun ? `${repeatRun.name} (again)` : ''
  const runName = name ?? defaultName
  const count = byAI ? aiNumbers.length : type ? type.case_count : byHand ? picked_.length : repeatRun ? (onlyFailed ? repeatRun.counts.failed + repeatRun.counts.blocked : repeatRun.counts.total) : 0
  // The number of cases is not known yet: the choices load, or the AI pick loads.
  const countLoading = choicesLoading || (byAI && pickState.isPending)

  function submit(e: FormEvent) {
    e.preventDefault()
    if (create.isPending) return
    create
      .mutateAsync(
      {
        name: runName,
        run_type_id: type?.id ?? null,
        environment,
        build,
        case_numbers: byHand ? picked_ : byAI ? aiNumbers : [],
        pick_id: byAI && pick ? pick.id : null,
        repeat_run: type || byHand ? null : (repeatRun?.number ?? null),
        repeat_only_failed: !type && !byHand && onlyFailed,
        data_set_id: dataSet === 'none' ? null : Number(dataSet),
        assignee_id: null,
        split_between: testers,
      })
      .then((run) => {
        toast.success(`Started RUN-${run.number}`)
        navigate(`/p/${key}/runs/${run.number}`)
      })
      // The message shows in the dialog.
      .catch(() => {})
  }

  return (
    <Dialog open onOpenChange={(open) => !open && props.onClose()}>
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-xl">
        <form onSubmit={submit} className="flex flex-col gap-5">
          <DialogHeader>
            <DialogTitle>New run</DialogTitle>
            <DialogDescription>The run type decides which cases run and when the run counts as passed.</DialogDescription>
          </DialogHeader>

          <div role="radiogroup" aria-label="Run type" aria-busy={choicesLoading || undefined} className="grid gap-2 sm:grid-cols-2">
            {/* While the run types load: gray boxes in the shape of the choices. */}
            {choicesLoading && (
              <Late>
                {[0, 1].map((i) => (
                  <div key={i} className="flex h-[68px] flex-col justify-center gap-2.5 rounded-xl border px-3.5">
                    <Bar className="w-24" />
                    <Bar className="h-2 w-40" />
                  </div>
                ))}
              </Late>
            )}
            {!choicesLoading && types.data?.map((t) => (
              <Choice key={t.id} checked={picked === `t${t.id}`} onPick={() => setChoice(`t${t.id}`)} title={t.name}>
                {t.scope_kind === 'ai' ? 'The AI picks the cases for what changed' : `${t.case_count} ${t.case_count === 1 ? 'case' : 'cases'} today`}
              </Choice>
            ))}
            {!choicesLoading && (
              <Choice checked={byHand} onPick={() => setChoice('pick')} title="Choose the cases">
                Pick single cases by hand
              </Choice>
            )}
            {!choicesLoading && past.data && past.data.length > 0 && (
              <Choice checked={picked === 'repeat'} onPick={() => setChoice('repeat')} title="Repeat a previous run">
                The same cases, or only the failed ones
              </Choice>
            )}
          </div>

          {type && (
            <p className="rounded-lg bg-muted px-3 py-2 text-[13px] text-ink-soft">
              {type.scope_kind === 'tags' && <>Every case tagged {type.scope_tags.join(' or ')}. </>}
              {type.scope_kind === 'folders' && <>Every case in the folders of this run type. </>}
              {type.scope_kind === 'all' && <>Every test case of the project. </>}
              {type.scope_kind === 'ai' && <>The AI proposes the cases for the files that changed in the repository since the last run of this type. You decide the list. </>}
              Pass rule: {ruleText(type)}.
            </p>
          )}

          {/* While the last pick of the AI loads: gray lines, not "Ask the AI first". */}
          {byAI && type && pickState.isPending && <SkeletonLines lines={3} label="Loading the cases that the AI picked" />}
          {byAI && type && !pickState.isPending && (
            <div className="flex flex-col gap-2">
              <div className="flex flex-wrap items-center gap-3">
                <Button type="button" variant="outline" size="sm" loading={askPick.isPending} disabled={pickState.data?.waiting} onClick={() => askPick.mutate(type.id)}>
                  {pick ? 'Ask the AI again' : 'Ask the AI to pick the cases'}
                </Button>
                {pickState.data?.waiting && (
                  <span role="status" className="text-[13px] text-muted-foreground">
                    {askPick.data?.message ?? 'The AI reads what changed in the repository…'}
                  </span>
                )}
                {pick && !pickState.data?.waiting && <span className="text-[13px] text-muted-foreground">Picked {formatDateTime(pick.created_at)}</span>}
              </div>
              {askPick.error && (
                <p role="alert" className="rounded-lg bg-red-soft px-3 py-2 text-[13px] text-red">
                  {errorText(askPick.error)}
                </p>
              )}
              {pickState.data?.error && !askPick.error && (
                <p role="alert" className="rounded-lg bg-red-soft px-3 py-2 text-[13px] text-red">
                  The last request gave no cases: {pickState.data.error}
                </p>
              )}
              {pick && (
                <>
                  <p className="text-[13px] text-ink-soft">{pick.note}</p>
                  <ul aria-label="Cases that the AI picked" className="flex max-h-64 flex-col overflow-y-auto rounded-lg border">
                    {pick.cases.map((c) => (
                      <li key={c.number} className="border-b border-line-soft last:border-b-0">
                        <label className="flex items-start gap-2.5 px-3 py-2 text-sm">
                          <Checkbox
                            className="mt-0.5"
                            checked={aiNumbers.includes(c.number)}
                            onCheckedChange={(on) => setAINumbers(on ? [...aiNumbers, c.number] : aiNumbers.filter((n) => n !== c.number))}
                          />
                          <span className="min-w-0 flex-1">
                            <span className="font-mono text-xs whitespace-nowrap text-muted-foreground">
                              {caseId(key, c.number)}
                            </span>{' '}
                            {c.title}
                            <span className="block text-[13px] text-muted-foreground">{c.why}</span>
                          </span>
                        </label>
                      </li>
                    ))}
                    {added.map((c) => (
                      <li key={c.number} className="border-b border-line-soft last:border-b-0">
                        <label className="flex items-start gap-2.5 px-3 py-2 text-sm">
                          <Checkbox className="mt-0.5" checked onCheckedChange={() => setAINumbers(aiNumbers.filter((n) => n !== c.number))} />
                          <span className="min-w-0 flex-1">
                            <span className="font-mono text-xs whitespace-nowrap text-muted-foreground">
                              {caseId(key, c.number)}
                            </span>{' '}
                            {c.title}
                            <span className="block text-[13px] text-muted-foreground">You added this case.</span>
                          </span>
                        </label>
                      </li>
                    ))}
                    {pick.cases.length === 0 && added.length === 0 && <li className="px-3 py-4 text-[13px] text-muted-foreground">The AI picked no case. You can add cases below.</li>}
                  </ul>
                  <Input type="search" aria-label="Add another case" placeholder="Add another case: search by title or ID" className="h-9" value={addFind} onChange={(e) => setAddFind(e.target.value)} />
                  {toAdd.length > 0 && (
                    <div className="flex flex-col rounded-lg border">
                      {toAdd.map((c) => (
                        <button
                          key={c.number}
                          type="button"
                          className="flex items-center gap-2.5 border-b border-line-soft px-3 py-2 text-left text-sm last:border-b-0 hover:bg-muted"
                          onClick={() => {
                            setAINumbers([...aiNumbers, c.number])
                            setAddFind('')
                          }}
                        >
                          <span className="font-mono text-xs whitespace-nowrap text-muted-foreground">
                            {caseId(key, c.number)}
                          </span>
                          <span className="min-w-0 flex-1 truncate">Add {c.title}</span>
                        </button>
                      ))}
                    </div>
                  )}
                </>
              )}
              {!pick && !pickState.data?.waiting && <p className="text-[13px] text-muted-foreground">Ask the AI first. The run starts with the cases that you leave in its list.</p>}
            </div>
          )}

          {byHand && (
            <div className="flex flex-col gap-2">
              <Input type="search" aria-label="Search cases" placeholder="Search cases by title or ID" className="h-9" value={find} onChange={(e) => setFind(e.target.value)} />
              <div className="flex max-h-56 flex-col overflow-y-auto rounded-lg border">
                {allCases.isPending && <SkeletonList rows={4} label="Loading the cases" row="py-3" />}
                {allCases.data?.cases
                  .filter((c) => find === '' || `${caseId(key, c.number)} ${key}-${c.number} ${c.title} ${c.tags.join(' ')}`.toLowerCase().includes(find.toLowerCase()))
                  .map((c) => (
                    <label key={c.number} className="flex items-center gap-2.5 border-b border-line-soft px-3 py-2 text-sm last:border-b-0">
                      <Checkbox checked={picked_.includes(c.number)} onCheckedChange={(on) => setPicked(on ? [...picked_, c.number] : picked_.filter((n) => n !== c.number))} />
                      <span className="font-mono text-xs whitespace-nowrap text-muted-foreground">
                        {caseId(key, c.number)}
                      </span>
                      <span className="min-w-0 flex-1 truncate">{c.title}</span>
                    </label>
                  ))}
                {allCases.data?.cases.length === 0 && <p className="px-3 py-4 text-[13px] text-muted-foreground">This project has no test cases yet.</p>}
              </div>
              <p className="text-[13px] text-muted-foreground">
                A run with cases that you pick has no run type. Its pass rule is: every case passes.
                {allCases.data && allCases.data.total > 200 && ' The list shows the first 200 cases. Use a run type with tags or folders for more.'}
              </p>
            </div>
          )}

          {!type && !byHand && repeatRun && (
            <div className="flex flex-col gap-3">
              <Field id="repeat" label="Run to repeat">
                <Select value={String(repeatRun.number)} onValueChange={setRepeat}>
                  <SelectTrigger id="repeat" className="w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {past.data!.map((r) => (
                      <SelectItem key={r.number} value={String(r.number)}>
                        RUN-{r.number} · {r.name} · {r.counts.total} cases
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </Field>
              <div role="radiogroup" aria-label="Which cases" className="grid gap-2 sm:grid-cols-2">
                <Choice checked={onlyFailed} onPick={() => setOnlyFailed(true)} title="Only failed and blocked cases">
                  {repeatRun.counts.failed + repeatRun.counts.blocked} cases
                </Choice>
                <Choice checked={!onlyFailed} onPick={() => setOnlyFailed(false)} title="All cases">
                  {repeatRun.counts.total} cases
                </Choice>
              </div>
              <p className="text-[13px] text-muted-foreground">The new run keeps the type of the previous run.</p>
            </div>
          )}

          <Field id="rname" label="Run name">
            <Input id="rname" value={runName} onChange={(e) => setName(e.target.value)} />
          </Field>
          <div className="grid gap-4 sm:grid-cols-2">
            <Field id="renv" label="Environment (optional)" hint={project.data && presets.length === 0 ? 'A lead or an admin can give the project a list of environments in the project settings.' : undefined}>
              {presets.length > 0 && (
                <Select
                  value={otherEnv ? 'other' : environment === '' ? 'none' : environment}
                  onValueChange={(v) => {
                    setOtherEnv(v === 'other')
                    setEnvironment(v === 'none' || v === 'other' ? '' : v)
                  }}
                >
                  <SelectTrigger id={otherEnv ? undefined : 'renv'} aria-label="Environment" className="w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="none">No environment</SelectItem>
                    {presets.map((e) => (
                      <SelectItem key={e} value={e}>
                        {e}
                      </SelectItem>
                    ))}
                    <SelectItem value="other">Other…</SelectItem>
                  </SelectContent>
                </Select>
              )}
              {(presets.length === 0 || otherEnv) && (
                <Input id="renv" aria-label={otherEnv ? 'Other environment' : undefined} value={environment} onChange={(e) => setEnvironment(e.target.value)} placeholder="staging.acme.dev" />
              )}
            </Field>
            <Field id="rbuild" label="Build (optional)">
              <Input id="rbuild" value={build} onChange={(e) => setBuild(e.target.value)} placeholder="release/4.12 @ 9c41e07" />
            </Field>
          </div>
          {dataSets.data && dataSets.data.length > 0 && (
            <Field id="rdata" label="Test data for this run" hint="With a data set, each case whose parameters are all in the data set runs with the rows of the data set. The cases do not change.">
              <Select value={dataSet} onValueChange={setDataSet}>
                <SelectTrigger id="rdata" className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="none">The test data of each case</SelectItem>
                  {dataSets.data.map((d) => (
                    <SelectItem key={d.id} value={String(d.id)}>
                      Data set: {d.name} ({d.rows.length} {d.rows.length === 1 ? 'row' : 'rows'})
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </Field>
          )}
          <fieldset className="flex flex-col gap-2">
            <legend className="mb-1.5 text-[13px] font-medium">Assign the cases to</legend>
            <div className="flex flex-wrap gap-x-5 gap-y-2">
              {/* While the members load: short gray bars in the place of the names. */}
              {users.isPending && (
                <Late>
                  <span aria-busy="true" aria-label="Loading the members" className="flex gap-5 py-1">
                    <Bar className="w-24" />
                    <Bar className="w-20" />
                    <Bar className="w-28" />
                  </span>
                </Late>
              )}
              {users.data
                ?.filter((u) => !u.disabled && u.role !== 'viewer')
                .map((u) => (
                  <label key={u.id} className="flex items-center gap-2 text-sm">
                    <Checkbox checked={testers.includes(u.id)} onCheckedChange={(on) => setTesters(on ? [...testers, u.id] : testers.filter((x) => x !== u.id))} />
                    {u.name}
                  </label>
                ))}
            </div>
            {users.data && (
              <p className="text-[13px] text-muted-foreground">
                {testers.length === 0
                  ? 'No one: the cases are unassigned. You can set the tester of each case in the run.'
                  : testers.length === 1
                    ? 'All cases go to this tester.'
                    : `The cases are split between these ${testers.length} testers, in turn.`}
              </p>
            )}
          </fieldset>

          {create.error && (
            <p role="alert" className="rounded-lg bg-red-soft px-3 py-2 text-[13px] text-red">
              {errorText(create.error)}
            </p>
          )}

          <DialogFooter className="items-center">
            <span className="flex-1 text-[13px] text-muted-foreground">
              {countLoading ? (
                <SkeletonCount />
              ) : (
                <>
                  {count} {count === 1 ? 'case' : 'cases'}
                </>
              )}
            </span>
            <Button type="button" variant="outline" onClick={props.onClose}>
              Cancel
            </Button>
            <Button type="submit" loading={create.isPending} disabled={runName.trim() === '' || count === 0}>
              Start run
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function Choice(props: { checked: boolean; onPick: () => void; title: string; children: React.ReactNode }) {
  return (
    <button
      type="button"
      role="radio"
      aria-checked={props.checked}
      onClick={props.onPick}
      className="flex flex-col gap-0.5 rounded-xl border px-3.5 py-3 text-left aria-checked:border-foreground aria-checked:ring-1 aria-checked:ring-foreground"
    >
      <span className="text-sm font-semibold">{props.title}</span>
      <span className="text-[13px] text-muted-foreground">{props.children}</span>
    </button>
  )
}
