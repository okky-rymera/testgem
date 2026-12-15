import { Check, ChevronRight, Loader2, Repeat2, Sparkles, X } from 'lucide-react'
import { type ReactNode, useEffect, useRef, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router'

import { errorText } from '@/api/client'
import { canWrite, type ResultSave, useAttachmentActions, useCreateRun, useFailureActions, useResultIssue, useRowHistory, useMe, useProject, useRun, useRunActions, useUsers, useRunTrend } from '@/api/hooks'
import type { Attachment, Run, RunItem, RunResult, RunStep, StepImage } from '@/api/types'
import { PageBar, SplitPage } from '@/components/AppShell'
import { BugDialog } from '@/components/BugDialog'
import { Pill } from '@/components/case-bits'
import { ResultBar, RunStatus } from '@/components/run-bits'
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'
import { Bar, SaveStatus, SkeletonBlock, SkeletonLines, SkeletonList } from '@/components/Loading'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { cn } from '@/lib/utils'
import { afterColon, ago, caseId, formatSize, passRate, pictureFiles, pictureProblem, pictureTypes, priorityName, resultColor, resultName, resultPill, ruleText, showError, stepImageURL, toggleMark, useSaveState, withoutBrackets } from '@/lib/helpers'
import { AddShotsButton, OpenImageButton, RunShotDialog, RunStepShots, StepImageDialog } from '@/components/StepImages'
import { ClampedTitle } from '@/components/ClampedTitle'
import { RowDefinitions, WithMentions } from '@/components/RunMentions'
import { RunDefsContext } from '@/lib/mentions'

/** The step text with the values of one data row in place of the {names}. A [[name]] opens its definition. */
function fill(text: string, values: Record<string, string>): ReactNode[] {
  return text.split(/(\{[a-z][a-z0-9_]*\})/g).map((part, i) => {
    const key = /^\{([a-z][a-z0-9_]*)\}$/.exec(part)?.[1]
    if (!key) return <WithMentions key={i} text={part} />
    const v = values[key]
    return v ? (
      <b key={i} className="rounded bg-blue-soft px-1 font-semibold whitespace-pre-wrap text-blue-dark">
        <WithMentions text={v} />
      </b>
    ) : (
      <span key={i} className="rounded bg-amber-soft px-1 font-mono text-[13px] text-amber" title="This row has no value for this name.">
        {part}
      </span>
    )
  })
}

/** The text with the values of one data row in place of the {names}. */
const withValues = (text: string, values: Record<string, string>) => text.replace(/\{([a-z][a-z0-9_]*)\}/g, (all, key: string) => values[key] || all)

/** The text with the values of one data row in place of the {names}, as plain text: a mention is its name. */
const plain = (text: string, values: Record<string, string>) => withoutBrackets(withValues(text, values))

function rowSummary(item: RunItem, r: RunResult) {
  return item.params
    .filter((p) => p.type !== 'secret' && r.values[p.key])
    .map((p) => withoutBrackets(r.values[p.key]))
    .join(' · ')
}

export function RunPage() {
  const { key = '', number: n } = useParams()
  const number = Number(n)
  const project = useProject(key)
  const run = useRun(key, number)

  if (run.isError) return <p className="page-col p-6 text-sm text-red">{errorText(run.error)}</p>
  if (!run.data) return <RunSkeleton projectKey={key} projectName={project.data?.name ?? key} number={number} />
  return <RunView projectKey={key} projectName={project.data?.name ?? key} run={run.data} />
}

/** The run page while the run loads: the page bar at once, then gray bars in the shape of the header, the list of cases and the case. */
function RunSkeleton({ projectKey: key, projectName, number }: { projectKey: string; projectName: string; number: number }) {
  return (
    <SplitPage
      bar={
        <>
          <PageBar
            crumbs={[
              <Link key="c1" to="/">Projects</Link>,
              <Link key="c2" to={`/p/${key}/runs`}>{projectName}</Link>,
              <Link key="c3" to={`/p/${key}/runs`}>Runs</Link>,
              <b key="c4" className="font-semibold">RUN-{number}</b>,
            ]}
          >
            {/* In the place of the buttons, so the bar keeps its height when the run comes. */}
            <Bar className="h-9 w-36 rounded-md" />
          </PageBar>
          <div className="border-b">
            <div className="page-col px-6 py-4">
              <SkeletonLines lines={3} label="Loading the run" className="gap-4 py-2" />
            </div>
          </div>
        </>
      }
      pane={
        <aside aria-label="Cases in this run" className="flex flex-col lg:w-[340px]">
          <SkeletonList rows={6} label="Loading the cases of the run" row="py-4" className="pt-2" />
        </aside>
      }
    >
      <div className="page-col flex flex-col gap-5 px-6 py-5">
        <SkeletonLines lines={2} label="Loading the case" />
        <SkeletonBlock className="h-40" />
      </div>
    </SplitPage>
  )
}

/** A save of one result that waits for the server: which control started it, and the value that the screen shows until the answer. */
type Intent = {
  /** The result (one data row of a case). */
  id: number
  /** status: a result button, "Clear this result" or a key. block: "Mark … blocked". step and pre: the mark of step or precondition `index`. actual: the note. */
  kind: 'status' | 'block' | 'step' | 'pre' | 'actual'
  index?: number
  /** The new status, or the new mark (null: no mark). */
  value?: string | null
  /** The mark button that the person clicked. */
  on?: string
}
type Flight = Intent & { seq: number }
/** A save that failed, with the message for the place of its control. */
type Failed = Intent & { text: string }

/** The last save of `kind` (and `index`) that waits, for one result. */
const waiting = (flight: Flight[], id: number, kinds: Intent['kind'][], index?: number) =>
  flight.findLast((f) => f.id === id && kinds.includes(f.kind) && (index === undefined || f.index === index))

/** The small turning circle of a control that waits for the server. */
function Spin({ className }: { className?: string }) {
  return <Loader2 aria-hidden className={cn('size-3.5 shrink-0 animate-spin motion-reduce:animate-none', className)} />
}

function RunView({ projectKey: key, projectName, run }: { projectKey: string; projectName: string; run: Run }) {
  const me = useMe()
  const navigate = useNavigate()
  const actions = useRunActions(key, run.number)
  const again = useCreateRun(key)
  const open = run.status === 'open'
  const mayWrite = canWrite(me)

  const mine = run.items.filter((i) => i.assignee?.id === me.id)
  const [tab, setTab] = useState<'mine' | 'failed' | 'all'>(mine.length > 0 && open ? 'mine' : open ? 'all' : 'failed')
  const [itemId, setItemId] = useState<number | null>(null)
  // null: no row chosen yet. Then the screen opens the row that needs a look.
  const [rowPos, setRowPos] = useState<number | null>(null)
  const [confirmClose, setConfirmClose] = useState(false)
  // True while the "Close run" dialog is open. After a Cancel, an error of the close shows as a message.
  const closeOpen = useRef(false)
  useEffect(() => {
    closeOpen.current = confirmClose
  }, [confirmClose])
  // True while "Pass all remaining rows" saves its rows: the result keys send nothing until it ends.
  const [passingAll, setPassingAll] = useState(false)
  // The case that a person opens. The list of cases starts at the top of the page, and the report of a
  // closed run can push the case below the window. A person who scrolled down a long list or a long case
  // has the top of the next case above the window. In both cases the page scrolls to the top of the case.
  const detail = useRef<HTMLDivElement>(null)
  const showDetail = () =>
    requestAnimationFrame(() => {
      const el = detail.current
      if (!el) return
      const top = el.getBoundingClientRect().top
      if (top < 0 || top > window.innerHeight - 160) el.scrollIntoView({ block: 'start' })
    })

  const lists = { mine, failed: run.items.filter((i) => i.status === 'failed' || i.status === 'blocked'), all: run.items }
  const list = lists[tab]
  // The open case must be in the list of the open tab.
  const item = list.find((i) => i.id === itemId) ?? list[0] ?? run.items[0]
  const result =
    item?.results.find((r) => r.row_position === rowPos) ??
    item?.results.find((r) => r.status === (open ? 'untested' : 'failed')) ??
    item?.results[0]
  const c = run.counts
  const failedCount = c.failed + c.blocked

  function pick(next: RunItem | undefined) {
    if (!next) return
    setItemId(next.id)
    // Go to the first row that still needs a result.
    setRowPos((next.results.find((r) => r.status === 'untested') ?? next.results[0]).row_position)
    showDetail()
  }
  function step(by: number) {
    const at = list.findIndex((i) => i.id === item?.id)
    pick(list[Math.min(list.length - 1, Math.max(0, at + by))])
  }

  // The text in the "Actual result" box that is not saved yet. A result
  // button must save it together with the result.
  const [typed, setTyped] = useState<{ id: number; text: string } | null>(null)

  // The saves of results that wait for the server. The screen shows their new value at once, with a
  // turning circle in the control. A save that fails shows its message next to its control, and the old
  // value comes back. All saves of a run go one after the other (the scope of the request).
  const [flight, setFlight] = useState<Flight[]>([])
  const [failed, setFailed] = useState<Failed | null>(null)
  const seq = useRef(0)
  /** Saves a result. `after` runs when the save is done, before the screen drops the waiting value. */
  function save(it: Intent, patch: Omit<ResultSave, 'id'>, after?: () => void) {
    const mine = { ...it, seq: ++seq.current }
    setFlight((f) => [...f, mine])
    // A new save of the same control takes its old message away. Other messages stay, so the page does not move under the mouse.
    setFailed((f) => (f?.id === it.id && (f.kind === it.kind || (f.kind === 'block' && it.kind === 'status')) && f.index === it.index ? null : f))
    return actions.setResult
      .mutateAsync({ id: it.id, ...patch })
      .then(() => {
        // A save that took the note with it also saved the note that failed before.
        if (patch.actual !== undefined) setFailed((f) => (f?.id === it.id && f.kind === 'actual' ? null : f))
        after?.()
      })
      .catch((err) => {
        setFailed({ ...it, text: errorText(err) })
        throw err
      })
      .finally(() => setFlight((f) => f.filter((x) => x.seq !== mine.seq)))
  }
  // A result button waits for its save: the four buttons take no click until then.
  const recording = flight.some((f) => f.kind === 'status' || f.kind === 'block')

  function record(status: string) {
    if (!item || !result || !open || !mayWrite || passingAll) return
    // A second press of the same result for the same row sends nothing more.
    if (flight.some((f) => f.id === result.id && f.kind === 'status' && f.value === status)) return
    // The other fields come from the newest result when the save starts.
    save({ id: result.id, kind: 'status', value: status }, { status, ...(typed?.id === result.id && { actual: typed.text }) }, () => {
      // Saves this row and moves to the next row, then to the next case.
      const nextRow = item.results.find((r) => r.row_position > result.row_position)
      if (nextRow) setRowPos(nextRow.row_position)
      else if (status !== 'untested') {
        const at = list.findIndex((i) => i.id === item.id)
        if (at >= 0 && at < list.length - 1) pick(list[at + 1])
      }
    }).catch(() => {})
  }

  /** Sets the mark of step i to `on`, or takes it away when the step has that mark (on the screen). */
  function markStep(r: RunResult, i: number, on: string, actual?: string) {
    const shown = waiting(flight, r.id, ['step'], i)
    const now = shown ? shown.value : r.step_marks[i]
    save({ id: r.id, kind: 'step', index: i, value: now === on ? null : on, on }, { change: (x) => ({ step_marks: toggleMark(x.step_marks, i, on) }), ...(actual !== undefined && { actual }) }).catch(() => {})
  }

  // Keyboard: P F B S for the result, J K for the case, [ ] for the data row, 1 to 9 for a step.
  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      const t = e.target as HTMLElement
      if (e.metaKey || e.ctrlKey || e.altKey || t.closest('input, textarea, select, [role=dialog], [role=listbox], [contenteditable]')) return
      const k = e.key.toLowerCase()
      const status = { p: 'passed', f: 'failed', b: 'blocked', s: 'skipped' }[k]
      if (status) record(status)
      else if (k === 'j') step(1)
      else if (k === 'k') step(-1)
      else if (k === ']' && item) setRowPos(Math.min(item.results.length - 1, (result?.row_position ?? 0) + 1))
      else if (k === '[') setRowPos(Math.max(0, (result?.row_position ?? 0) - 1))
      else if (/^[1-9]$/.test(k)) {
        // 1 to 9: the step with that number passes, or has no mark again.
        const i = Number(k) - 1
        if (!item || !result || !open || !mayWrite || i >= item.steps.length) return
        markStep(result, i, 'passed', typed?.id === result.id ? typed.text : undefined)
      } else return
      e.preventDefault()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  })

  return (
    <>
      <SplitPage
        bar={
          <>
            <PageBar
              crumbs={[
                <Link key="c1" to="/">Projects</Link>,
                <Link key="c2" to={`/p/${key}/runs`}>{projectName}</Link>,
                <Link key="c3" to={`/p/${key}/runs`}>Runs</Link>,
                <b key="c4" className="font-semibold">RUN-{run.number}</b>,
              ]}
            >
              {mayWrite && !open && failedCount > 0 && (
                <Button
                  variant="outline"
                  loading={again.isPending}
                  onClick={() =>
                    again
                      .mutateAsync({
                        name: `${run.name} (failed again)`,
                        run_type_id: null,
                        environment: run.environment,
                        build: run.build,
                        case_numbers: [],
                        repeat_run: run.number,
                        repeat_only_failed: true,
                        data_set_id: null,
                        pick_id: null,
                        assignee_id: null,
                        split_between: [],
                      })
                      .then((r) => navigate(`/p/${key}/runs/${r.number}`))
                      .catch(showError)
                  }
                >
                  Rerun {failedCount} failed
                </Button>
              )}
              {!open && (
                <Button variant="outline" title="Opens the print window of the browser. Choose “Save as PDF” there." onClick={() => window.print()}>
                  Export PDF
                </Button>
              )}
              {mayWrite && !open && (
                <Button variant="outline" loading={actions.reopen.isPending} onClick={() => actions.reopen.mutateAsync().catch(showError)}>
                  Reopen run
                </Button>
              )}
              {mayWrite && open && (
                <Button
                  onClick={() => {
                    actions.close.reset()
                    setConfirmClose(true)
                  }}
                >
                  Close run &amp; report
                </Button>
              )}
            </PageBar>

            <div className="border-b">
              <div className="page-col flex flex-col gap-3 px-6 py-4">
                <div className="flex flex-wrap items-center gap-2">
                  {run.type_name && <Pill className="bg-accent text-ink-soft">{run.type_name}</Pill>}
                  {run.source === 'ci' && <Pill className="bg-accent text-ink-soft">Playwright CI</Pill>}
                  <RunStatus run={run} />
                  <h1 className="font-display text-xl font-semibold">{run.name}</h1>
                </div>
                <p className="text-[13px] text-muted-foreground">
                  {[run.environment, run.build, run.data_set_name && `Data: ${run.data_set_name} (for this run)`, `started ${ago(run.created_at)}${run.started_by ? ` by ${run.started_by.name}` : ''}`].filter(Boolean).join(' · ')}
                </p>
                <div className="flex flex-wrap items-center gap-x-5 gap-y-1 text-[13px]">
                  {(['passed', 'failed', 'blocked', 'skipped', 'untested'] as const).map((k) => (
                    <span key={k} className="flex items-center gap-1.5">
                      <span className={cn('size-2.5 rounded-sm', resultColor[k])} />
                      <b className="font-semibold">{c[k]}</b> {k === 'untested' ? 'to do' : k}
                    </span>
                  ))}
                </div>
                <ResultBar counts={c} className="h-2" />

                {!open && (
                  <div className={cn('flex flex-col gap-1 rounded-xl border px-4 py-3', run.rule_met ? 'border-green/30 bg-green-soft' : 'border-red/30 bg-red-soft')}>
                    <p className={cn('text-sm font-semibold', run.rule_met ? 'text-green' : 'text-red')}>
                      {run.rule_met ? 'The pass rule is met.' : 'The pass rule is not met.'} {passRate(c)}% passed.
                    </p>
                    <p className="text-[13px] text-ink-soft">
                      {run.type_name || 'This'} run passes when {ruleText(run)}. A skipped case does not count, and a failure with the label "Environment" does not count.
                      {run.items.some((i) => i.quarantined) &&
                        ` ${run.items.filter((i) => i.quarantined).length} ${run.items.filter((i) => i.quarantined).length === 1 ? 'case is' : 'cases are'} in quarantine and ${run.items.filter((i) => i.quarantined).length === 1 ? 'does' : 'do'} not count.`}
                      {run.closed_at && ` Closed ${ago(run.closed_at)}.`}
                    </p>
                  </div>
                )}
                {!open && (
                  <Report
                    run={run}
                    projectKey={key}
                    onPick={(id) => {
                      setTab('all')
                      setItemId(id)
                      setRowPos(null)
                      showDetail()
                    }}
                  />
                )}
              </div>
            </div>
          </>
        }
        pane={
          <aside aria-label="Cases in this run" className="flex flex-col lg:w-[340px]">
            <div role="tablist" className="flex gap-4 border-b px-4 text-[13px]">
              {(['mine', 'failed', 'all'] as const).map((t) => (
                <button
                  key={t}
                  type="button"
                  role="tab"
                  aria-selected={tab === t}
                  onClick={() => setTab(t)}
                  className="-mb-px border-b-2 border-transparent py-2.5 text-muted-foreground aria-selected:border-foreground aria-selected:font-semibold aria-selected:text-foreground"
                >
                  {{ mine: 'Mine', failed: 'Failed', all: 'All' }[t]} · {lists[t].length}
                </button>
              ))}
            </div>
            {list.length === 0 && (
              <p className="p-4 text-[13px] text-muted-foreground">
                {tab === 'mine' ? 'No case in this run is assigned to you.' : tab === 'failed' ? 'No failed or blocked cases.' : 'No cases.'}
              </p>
            )}
            <ul className="flex flex-col">
              {list.map((i) => (
                <li key={i.id}>
                  <button
                    type="button"
                    aria-current={i.id === item?.id}
                    onClick={() => pick(i)}
                    className={cn('flex w-full items-start gap-2.5 border-b border-line-soft px-4 py-2.5 text-left hover:bg-surface-soft', i.id === item?.id && 'bg-sidebar-accent hover:bg-sidebar-accent')}
                  >
                    <span className={cn('mt-1.5 size-2.5 shrink-0 rounded-sm', resultColor[i.status])} title={resultName[i.status]} />
                    <span className="flex min-w-0 flex-col">
                      <ClampedTitle text={i.title} className="text-sm font-medium" />
                      <span className="truncate text-xs text-muted-foreground">
                        <span className="font-mono">
                          {caseId(key, i.case_number)}
                        </span>
                        {i.results.length > 1 && ` · ${i.results.length} rows`}
                        {i.results.some((r) => r.source === 'playwright') && ' · Playwright'}
                        {i.results.some((r) => r.flaky) && ' · flaky'}
                        {i.quarantined && ' · quarantined'}
                        {i.assignee && ` · ${i.assignee.name}`}
                      </span>
                    </span>
                  </button>
                </li>
              ))}
            </ul>
          </aside>
        }
      >
        {!open && <PrintedCases run={run} projectKey={key} />}
        <div ref={detail} className="page-col flex scroll-mt-2 flex-wrap print:hidden">
          {item && result && (
            <ItemPane
              key={`${item.id}-${result.id}`}
              projectKey={key}
              runNumber={run.number}
              mayWrite={mayWrite}
              item={item}
              result={result}
              canEdit={open && mayWrite}
              position={`${list.findIndex((i) => i.id === item.id) + 1} of ${list.length}`}
              onRow={setRowPos}
              onRecord={record}
              onMark={(i, on) => markStep(result, i, on, typed?.id === result.id ? typed.text : undefined)}
              onType={(text) => setTyped({ id: result.id, text })}
              passing={passingAll}
              onPassRest={async () => {
                // Each row that has no result yet gets "passed". A failure shows under the result buttons of this row.
                setPassingAll(true)
                try {
                  for (const r of item.results.filter((x) => x.status === 'untested')) {
                    const ok = await actions.setResult.mutateAsync({ id: r.id, status: 'passed' }).then(
                      () => true,
                      (err) => {
                        setFailed({ id: result.id, kind: 'status', text: errorText(err) })
                        return false
                      },
                    )
                    if (!ok) break
                  }
                } finally {
                  setPassingAll(false)
                }
              }}
              onSave={(it, patch) => save({ ...it, id: result.id }, patch)}
              flight={flight.filter((f) => f.id === result.id)}
              failed={failed?.id === result.id ? failed : null}
              recording={recording}
            />
          )}
        </div>
      </SplitPage>

      <AlertDialog open={confirmClose} onOpenChange={setConfirmClose}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Close RUN-{run.number}?</AlertDialogTitle>
            <AlertDialogDescription>
              {c.untested > 0 && `${c.untested} ${c.untested === 1 ? 'case has' : 'cases have'} no result yet and will not count as passed. `}
              testgem judges the run by its pass rule: {ruleText(run)}. You can reopen the run later.
            </AlertDialogDescription>
          </AlertDialogHeader>
          {actions.close.isError && (
            <p role="alert" className="rounded-lg bg-red-soft px-3 py-2 text-[13px] text-red">
              {errorText(actions.close.error)}
            </p>
          )}
          <AlertDialogFooter>
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            {/* The dialog stays open while the run closes. It closes when the report is ready. */}
            <Button
              loading={actions.close.isPending}
              onClick={() =>
                actions.close
                  .mutateAsync()
                  .then(() => {
                    setConfirmClose(false)
                    setTab('failed')
                  })
                  .catch((err) => {
                    // The open dialog shows the error itself. After a Cancel, the error shows as a message.
                    if (!closeOpen.current) showError(err)
                  })
              }
            >
              Close run
            </Button>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  )
}

const causeName: Record<string, string> = { product_bug: 'Product bug', test_issue: 'Test issue', environment: 'Environment', none: 'No cause yet' }
const causePill: Record<string, string> = {
  product_bug: 'bg-red-soft text-red',
  test_issue: 'bg-amber-soft text-amber',
  environment: 'bg-accent text-ink-soft',
  none: 'bg-blue-soft text-blue-dark',
}

/** The report of a closed run: what the AI says, the failures by cause, the pass rate by browser, the slowest tests. */
/** The list of all cases with their results. It shows only on paper and in the PDF. */
function PrintedCases({ run, projectKey }: { run: Run; projectKey: string }) {
  return (
    <section aria-label="All cases of the run" className="page-col hidden px-6 py-4 print:block">
      <h2 className="mb-2 text-sm font-semibold">All cases · {run.items.length}</h2>
      <table className="w-full border-collapse text-[12px]">
        <thead>
          <tr className="border-b text-left [&>th]:py-1.5 [&>th]:pr-3 [&>th]:font-semibold">
            <th>ID</th>
            <th>Case</th>
            <th>Result</th>
            <th>Cause or note</th>
          </tr>
        </thead>
        <tbody>
          {run.items.map((item) => (
            <tr key={item.id} className="border-b border-border align-top [&>td]:py-1.5 [&>td]:pr-3">
              <td className="font-mono whitespace-nowrap">
                {caseId(projectKey, item.case_number)}
              </td>
              <td>{item.title}</td>
              <td className="whitespace-nowrap">
                {resultName[item.status]}
                {item.results.length > 1 && ` (${item.results.filter((r) => r.status === 'passed').length} of ${item.results.length} rows passed)`}
              </td>
              <td>
                {item.results
                  .filter((r) => r.failure_label || r.actual)
                  .map((r) => [item.results.length > 1 ? `Row ${r.row_position + 1}` : '', r.failure_label ? causeName[r.failure_label] : '', r.actual].filter(Boolean).join(': '))
                  .join(' · ')}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  )
}

/** The pass rate of the last closed runs of the same type, next to the report. */
function Trend({ run, projectKey }: { run: Run; projectKey: string }) {
  const trend = useRunTrend(projectKey, run.number, run.status === 'closed')
  // While the points load: one gray block of the height of the chart.
  if (trend.isLoading) return <SkeletonBlock className="h-[188px]" label="Loading the pass rate of the last runs" />
  const points = trend.data ?? []
  if (points.length < 2) return null
  const kind = run.type_name ? `${run.type_name} runs` : 'runs with no type'
  return (
    <section className="flex flex-col gap-2 rounded-xl border p-3">
      <h2 className="text-sm font-semibold">
        Pass rate, last {points.length} {kind}
      </h2>
      <div className="flex h-24 items-end gap-1" role="img" aria-label={`Pass rate of the last ${points.length} ${kind}, oldest first: ${points.map((t) => `${t.pass_rate}%`).join(', ')}`}>
        {points.map((t) => (
          <Link
            key={t.run}
            to={`/p/${projectKey}/runs/${t.run}`}
            title={`RUN-${t.run} · ${t.name} · ${t.pass_rate}% passed`}
            className={cn('min-w-1.5 flex-1 rounded-t hover:opacity-80', t.rule_met ? 'bg-green' : 'bg-red', t.run === run.number && 'outline-2 outline-offset-1 outline-foreground')}
            style={{ height: `${Math.max(4, t.pass_rate)}%` }}
          />
        ))}
      </div>
      <p className="text-xs text-muted-foreground">Green: the pass rule was met. Red: it was not met. The bar with the line around it is this run. The axis starts at 0%.</p>
    </section>
  )
}

function Report({ run, projectKey, onPick }: { run: Run; projectKey: string; onPick: (itemId: number) => void }) {
  // One line for each failed result (a case, or one data row of a case).
  const failures = run.items.flatMap((item) =>
    item.results.filter((r) => r.status === 'failed').map((r) => ({ item, r, cause: r.failure_label ?? 'none' })),
  )
  const causes = (['product_bug', 'test_issue', 'environment', 'none'] as const).map((c) => ({ c, list: failures.filter((f) => f.cause === c) })).filter((g) => g.list.length > 0)

  const tests = run.items.flatMap((item) => item.results.flatMap((r) => r.tests.map((t) => ({ ...t, item }))))
  const browsers = [...new Set(tests.map((t) => t.browser).filter(Boolean))].map((b) => {
    const mine = tests.filter((t) => t.browser === b && t.status !== 'skipped')
    return { b, total: mine.length, passed: mine.filter((t) => t.status !== 'failed').length }
  })
  const slowest = [...tests].sort((a, b) => b.duration_ms - a.duration_ms).slice(0, 5).filter((t) => t.duration_ms > 0)
  const flaky = tests.filter((t) => t.status === 'flaky').length

  if (!run.ai_summary && failures.length === 0 && tests.length === 0)
    return (
      <div className="max-w-sm">
        <Trend run={run} projectKey={projectKey} />
      </div>
    )
  return (
    <div className="flex flex-wrap items-start gap-4">
      <div className="flex min-w-0 flex-[2_1_420px] flex-col gap-4">
        {run.ai_summary && (
          <div className="flex gap-2.5 rounded-xl border border-blue-line bg-blue-faint px-4 py-3 text-sm text-blue-dark">
            <Sparkles className="mt-0.5 size-4 shrink-0" aria-hidden />
            <p>
              <b className="font-semibold">AI summary.</b> {run.ai_summary}
            </p>
          </div>
        )}
        {causes.length > 0 && (
          <section className="flex flex-col gap-2">
            <h2 className="text-sm font-semibold">Failures, grouped by cause</h2>
            <p className="text-[13px] text-muted-foreground">You can change the cause of each failure in the panel on the right of its case.</p>
            <ul className="flex flex-col gap-2">
              {causes.map(({ c, list }) => (
                <li key={c} className="flex flex-col gap-1.5 rounded-xl border p-3">
                  <span className="flex items-center gap-2 text-[13px]">
                    <Pill className={causePill[c]}>{causeName[c]}</Pill>
                    {list.length} {list.length === 1 ? 'failure' : 'failures'}
                    {c === 'environment' && <span className="text-muted-foreground">· does not count against the pass rule</span>}
                  </span>
                  <ul className="flex flex-col">
                    {list.map(({ item, r }) => (
                      <li key={r.id} className="flex flex-wrap items-baseline gap-x-2 text-[13px]">
                        <button type="button" className="text-left font-medium hover:underline" onClick={() => onPick(item.id)}>
                          <span className="font-mono text-xs whitespace-nowrap text-muted-foreground">
                            {caseId(projectKey, item.case_number)}
                          </span>{' '}
                          {item.title}
                          {item.results.length > 1 && ` · row ${r.row_position + 1}`}
                        </button>
                        {r.issue_url && (
                          <a href={r.issue_url} target="_blank" rel="noreferrer" className="text-blue hover:underline">
                            #{r.issue_url.split('/').pop()}
                          </a>
                        )}
                      </li>
                    ))}
                  </ul>
                </li>
              ))}
            </ul>
          </section>
        )}
      </div>
      <aside className="flex min-w-0 flex-[1_1_260px] flex-col gap-4">
        <Trend run={run} projectKey={projectKey} />
      </aside>
      {tests.length > 0 && (
        <aside className="flex min-w-0 flex-[1_1_260px] flex-col gap-4">
          {browsers.length > 0 && (
            <section className="flex flex-col gap-2 rounded-xl border p-3">
              <h2 className="text-sm font-semibold">By browser</h2>
              <dl className="flex flex-col gap-1 text-[13px]">
                {browsers.map((x) => (
                  <div key={x.b} className="flex justify-between">
                    <dt>{x.b}</dt>
                    <dd className={x.passed < x.total ? 'text-red' : 'text-green'}>
                      {x.total === 0 ? 'no tests' : `${Math.round((x.passed / x.total) * 100)}% · ${x.passed} of ${x.total} passed`}
                    </dd>
                  </div>
                ))}
              </dl>
              {flaky > 0 && <p className="text-xs text-muted-foreground">{flaky} {flaky === 1 ? 'test' : 'tests'} passed only after a retry (flaky).</p>}
            </section>
          )}
          {slowest.length > 0 && (
            <section className="flex flex-col gap-2 rounded-xl border p-3">
              <h2 className="text-sm font-semibold">Slowest tests</h2>
              <ol className="flex flex-col gap-1 text-[13px]">
                {slowest.map((t, i) => (
                  <li key={i} className="flex justify-between gap-3">
                    <span className="min-w-0 truncate" title={t.title}>
                      {t.title.split(' › ').pop()}
                    </span>
                    <span className="shrink-0 text-muted-foreground">
                      {(t.duration_ms / 1000).toFixed(1)}s{t.browser && ` · ${t.browser}`}
                    </span>
                  </li>
                ))}
              </ol>
            </section>
          )}
        </aside>
      )}
    </div>
  )
}

/**
 * The preconditions of a run item: the ones of its folders first (the top
 * folder first), each with the folder name in gray text, then the own ones of
 * the case. A run made before 2026-12-15 has the own ones first. The tester
 * marks each one "met" or "not met" for the data row. Setup steps open below
 * a line, with no marks. A precondition that is not met offers "Mark … blocked":
 * testgem does not set the result by itself.
 */
function RunPreconditions(props: {
  projectKey: string
  item: RunItem
  result: RunResult
  values: Record<string, string>
  canEdit: boolean
  /** "row 2", or "this case" for a case with one row. */
  rowName: string
  /** The marks on the screen: the saved marks, with the new marks that wait for the server. */
  marks: Record<string, string>
  /** The saves of this row that wait for the server, and the last one that failed. */
  flight: Flight[]
  failed: Failed | null
  /** Sets the mark of precondition i, or takes it away. */
  onToggle: (i: number, v: 'met' | 'not_met') => void
  onBlock: () => void
}) {
  const { item, result, marks } = props
  const [shown, setShown] = useState<Record<number, boolean>>({})
  const [viewing, setViewing] = useState<{ title: string; step: RunStep; image: StepImage } | null>(null)
  const blocking = waiting(props.flight, result.id, ['block'])
  const pres = item.preconditions
  const met = pres.filter((_, i) => marks[i] === 'met').length
  const notMet = pres.filter((_, i) => marks[i] === 'not_met')
  const toggle = props.onToggle
  const Row = props.rowName.charAt(0).toUpperCase() + props.rowName.slice(1)
  return (
    <section aria-labelledby="pre-head" className="flex flex-col gap-2">
      <div className="flex flex-wrap items-baseline gap-x-2.5">
        <h3 id="pre-head" className="text-[11px] font-semibold tracking-wider text-muted-foreground uppercase">
          Preconditions
        </h3>
        <span className="text-xs text-muted-foreground">
          {met} of {pres.length} met
        </span>
      </div>
      <ul className="flex flex-col gap-1.5">
        {pres.map((p, i) => {
          const v = marks[i]
          const busy = waiting(props.flight, result.id, ['pre'], i)
          return (
            <li
              key={i}
              className={cn(
                'flex flex-col gap-1 rounded-lg border py-2 pr-2.5 pl-3',
                v === 'not_met' ? 'border-red/30 bg-red-soft/40' : v === 'met' ? 'border-green/30 bg-green-soft/40' : 'border-line-soft bg-card',
              )}
            >
              <div className="flex items-start gap-2.5">
                <span className={cn('min-w-0 flex-1 pt-[3px] text-sm leading-normal wrap-anywhere', p.folder && 'text-ink-soft')}>
                  {/* A precondition that is a shared step: the icon of a shared step, then its title. */}
                  {p.shared_step && <Repeat2 className="mr-1.5 inline-block size-3.5 align-[-2px] text-blue-dark" role="img" aria-label="Shared step" />}
                  {fill(p.text, props.values)}
                </span>
                {p.folder && (
                  <span title={`From the folder ${p.folder}`} className="mt-[3px] shrink-0 text-xs leading-[21px] whitespace-nowrap text-muted-foreground">
                    {p.folder}
                  </span>
                )}
                {(props.canEdit || v) && (
                  <span className="flex shrink-0 gap-1.5">
                    {(['met', 'not_met'] as const).map((m) => (
                      <button
                        key={m}
                        type="button"
                        disabled={!props.canEdit}
                        aria-pressed={v === m}
                        aria-label={`${m === 'met' ? 'Met' : 'Not met'}: ${p.text}`}
                        title={m === 'met' ? 'Met' : 'Not met'}
                        onClick={() => toggle(i, m)}
                        className={cn(
                          'flex size-7 items-center justify-center rounded-md border bg-card text-ink-soft [&_svg]:size-3.5',
                          // text-card: white on the dark mark, dark on the light mark of the dark appearance.
                          v === m && (m === 'met' ? 'border-green bg-green text-card' : 'border-red bg-red text-card'),
                        )}
                      >
                        {/* The clicked mark shows at once, with a turning circle until the server saved it. */}
                        {busy?.on === m ? <Spin /> : m === 'met' ? <Check strokeWidth={2.2} aria-hidden /> : <X strokeWidth={2.2} aria-hidden />}
                      </button>
                    ))}
                  </span>
                )}
              </div>
              {p.steps.length > 0 && (
                <>
                  <button
                    type="button"
                    aria-expanded={!!shown[i]}
                    onClick={() => setShown({ ...shown, [i]: !shown[i] })}
                    className="-ml-1 flex h-6 w-fit items-center gap-1 rounded-[5px] px-1 text-xs font-medium text-muted-foreground hover:bg-accent/60 hover:text-foreground"
                  >
                    <ChevronRight className={cn('size-3.5 transition-transform duration-150', shown[i] && 'rotate-90')} aria-hidden />
                    {shown[i] ? 'Hide' : 'Show'} {p.steps.length} {p.shared_step ? '' : 'setup '}
                    {p.steps.length === 1 ? 'step' : 'steps'}
                  </button>
                  {shown[i] && (
                    <ol className="mb-0.5 flex list-decimal flex-col gap-0.5 pl-5 text-[13px] leading-normal text-ink-soft">
                      {p.steps.map((st, j) => (
                        <li key={j}>
                          {st.shared_title && !p.shared_step && (j === 0 || p.steps[j - 1].shared_title !== st.shared_title) && (
                            <span className="block text-xs font-medium text-blue-dark">Shared step: {st.shared_title}</span>
                          )}
                          {fill(st.action, props.values)}
                          {st.expected && <span className="text-muted-foreground"> → {fill(st.expected, props.values)}</span>}
                          {st.image && (
                            <OpenImageButton
                              small
                              label={`Open the screenshot of setup step ${j + 1}`}
                              onClick={() => st.image && setViewing({ title: `Setup step ${j + 1} · screenshot`, step: st, image: st.image })}
                            />
                          )}
                        </li>
                      ))}
                    </ol>
                  )}
                </>
              )}
            </li>
          )
        })}
      </ul>
      {props.failed?.kind === 'pre' && (
        <p role="alert" className="text-[13px] leading-normal text-red">
          The mark is not saved. {props.failed.text}
        </p>
      )}
      {viewing && (
        <StepImageDialog
          title={viewing.title}
          action={fill(viewing.step.action, props.values)}
          expected={viewing.step.expected ? fill(viewing.step.expected, props.values) : undefined}
          image={viewing.image}
          src={stepImageURL(props.projectKey, viewing.image.id)}
          onClose={() => setViewing(null)}
        />
      )}
      {notMet.length > 0 && (
        <div role="status" className="flex flex-wrap items-center gap-3 rounded-lg border border-amber/30 bg-amber-soft px-3 py-2.5 text-[13px] leading-normal text-amber">
          <span className="flex-[1_1_260px]">
            {notMet.length === 1 ? `“${plain(notMet[0].text, props.values)}” is not met` : `${notMet.length} preconditions are not met`}, so {props.rowName} cannot run
            as written.
            {result.status === 'blocked' && ` ${Row} is blocked.`}
          </span>
          {props.canEdit && result.status !== 'blocked' && (
            <Button type="button" variant="outline" size="sm" className="bg-card" loading={!!blocking} onClick={props.onBlock}>
              Mark {props.rowName} blocked
            </Button>
          )}
          {props.failed?.kind === 'block' && (
            <span role="alert" className="basis-full text-red">
              {props.failed.text}
            </span>
          )}
        </div>
      )}
    </section>
  )
}

/** The expected screenshot of a step of a run, for the full size view. */
const expectedOf = (projectKey: string, image: StepImage | null | undefined) => (image ? { image, src: stepImageURL(projectKey, image.id) } : null)

function ItemPane(props: {
  projectKey: string
  runNumber: number
  /** True for a member who can write, also when the run is closed. */
  mayWrite: boolean
  item: RunItem
  result: RunResult
  canEdit: boolean
  position: string
  /** A result button of the run waits for the server. */
  recording: boolean
  /** The saves of this row that wait for the server, and the last one that failed. */
  flight: Flight[]
  failed: Failed | null
  onRow: (pos: number) => void
  onRecord: (status: string) => void
  /** Sets the mark of step i to `on`, or takes it away. */
  onMark: (i: number, on: string) => void
  onType: (text: string) => void
  /** "Pass all remaining rows" saves its rows. */
  passing: boolean
  onPassRest: () => Promise<void>
  onSave: (it: Omit<Intent, 'id'>, patch: Omit<ResultSave, 'id'>) => Promise<unknown>
}) {
  const { item, result, canEdit, flight, failed } = props
  const users = useUsers()
  const [actual, setActual] = useState(result.actual)
  const [filing, setFiling] = useState(false)
  const failure = useFailureActions(props.projectKey, props.runNumber)
  const files = useAttachmentActions(props.projectKey, props.runNumber)
  const linkIssue = useResultIssue(props.projectKey, props.runNumber)
  const { assign } = useRunActions(props.projectKey, props.runNumber)
  const history = useRowHistory(props.projectKey, props.runNumber, result.id)
  const [issueText, setIssueText] = useState('')
  // A value of the data row wins over the default of a shared step parameter.
  const values = { ...item.defaults, ...result.values }
  const many = item.results.length > 1

  // What the screen shows: the saved result, with the new values that wait for the server.
  const statusSave = waiting(flight, result.id, ['status', 'block'])
  const shownStatus = statusSave ? statusSave.value : result.status
  const clearing = statusSave?.kind === 'status' && statusSave.value === 'untested'
  const stepMark = (i: number) => {
    const w = waiting(flight, result.id, ['step'], i)
    return w ? (w.value ?? undefined) : result.step_marks[i]
  }
  const preMarks: Record<string, string> = { ...result.pre_marks }
  for (const w of flight) {
    if (w.kind !== 'pre' || w.index === undefined) continue
    if (w.value) preMarks[w.index] = w.value
    else delete preMarks[w.index]
  }
  const passing = props.passing

  // The note saves when it loses the focus: "Saving…", then "Saved" for 2 seconds. A failed save keeps the text.
  const noteSaving = !!waiting(flight, result.id, ['actual'])
  const [noteSaved, setNoteSaved] = useState(0)
  useEffect(() => {
    if (!noteSaved) return
    const t = setTimeout(() => setNoteSaved(0), 2000)
    return () => clearTimeout(t)
  }, [noteSaved])
  function saveNote() {
    if (actual === result.actual) return
    props.onSave({ kind: 'actual' }, { actual }).then(
      () => setNoteSaved(Date.now()),
      () => {},
    )
  }

  // The cause of a failure and the tester save at once: the new value shows at once, then "Saved".
  const labelMine = failure.label.variables?.id === result.id
  const cause = failure.label.isPending && labelMine ? failure.label.variables!.label || 'none' : (result.failure_label ?? 'none')
  const causeState = useSaveState(failure.label, labelMine)
  const assignMine = assign.variables?.item === item.id
  const tester = assign.isPending && assignMine ? assign.variables!.assignee_id : (item.assignee?.id ?? null)
  const testerState = useSaveState(assign, assignMine)
  // The members for the tester list. Until they come, the list has the current tester only.
  const testers = users.data?.filter((u) => (!u.disabled && u.role !== 'viewer') || u.id === item.assignee?.id) ?? (item.assignee ? [item.assignee] : [])

  // "Link" and "Remove the link to the bug" use one request: the issue text says which one waits.
  const linking = linkIssue.isPending && linkIssue.variables?.issue !== ''
  const unlinking = linkIssue.isPending && linkIssue.variables?.issue === ''
  function link() {
    if (linkIssue.isPending || issueText.trim() === '') return
    linkIssue.mutate({ id: result.id, issue: issueText })
  }

  // A file of the whole result (not a screenshot of a step) that uploads, and its problem.
  const [fileUp, setFileUp] = useState(0)
  const [fileProblem, setFileProblem] = useState('')
  const removingFile = (id: string) => files.remove.isPending && files.remove.variables === id

  // Screenshots of what the tester saw at a step, for this data row. A result of Playwright has none: its files stay with the result.
  const canShoot = canEdit && result.source !== 'playwright'
  const stepFiles = (n: number) => result.attachments.filter((f) => f.step === n)
  const resultFiles = result.attachments.filter((f) => !f.step)
  const [upCount, setUpCount] = useState<Record<number, number>>({})
  const [shotProblem, setShotProblem] = useState<Record<number, string>>({})
  const [dropStep, setDropStep] = useState<number | null>(null)
  const [viewing, setViewing] = useState<{ n: number; start: number } | null>(null)
  const shotInput = useRef<HTMLInputElement>(null)
  const shotFor = useRef(0)
  const count = (n: number, by: number) => setUpCount((c) => ({ ...c, [n]: Math.max(0, (c[n] ?? 0) + by) }))
  /** Uploads pictures as screenshots of step n. A refused file gets a message; the other files still upload. */
  function addShots(n: number, list: File[]) {
    const refused: string[] = []
    for (const file of list) {
      const problem = pictureProblem(file)
      if (problem) {
        refused.push(`“${file.name}”: ${problem}`)
        continue
      }
      count(n, 1)
      files.upload
        .mutateAsync({ result: result.id, file, step: n })
        .catch((err) => setShotProblem((p) => ({ ...p, [n]: `Step ${n}: “${file.name}”: ${afterColon(errorText(err))}` })))
        .finally(() => count(n, -1))
    }
    setShotProblem((p) => {
      const next = { ...p }
      if (refused.length > 0) next[n] = `Step ${n}: ${refused.join(' ')}`
      else delete next[n]
      return next
    })
  }
  /** Removes a screenshot of the tester after a question, from a thumbnail or from the full-size view. Gives false when the person said no. */
  function removeShot(f: Attachment) {
    if (!window.confirm(`Remove the screenshot ${f.name}?`)) return false
    files.remove.mutateAsync(f.id).catch(showError)
    return true
  }
  const pickShots = (n: number) => {
    shotFor.current = n
    shotInput.current?.click()
  }

  return (
    <RunDefsContext value={item.definitions ?? []}>
      <section aria-label={item.title} className="flex min-w-0 flex-[1_1_520px] flex-wrap content-start">
        <div className="flex min-w-0 flex-[1_1_420px] flex-col gap-5 px-6 py-5">
          <div className="flex flex-col gap-1.5">
            <p className="text-xs text-muted-foreground">
              <Link to={`/p/${props.projectKey}/cases/${item.case_number}`} className="font-mono hover:underline">
                {caseId(props.projectKey, item.case_number)}
              </Link>{' '}
              · version {item.case_version} · {priorityName[item.priority]} priority · {props.position}
            </p>
            <h2 className="font-display text-xl font-semibold">{item.title}</h2>
          </div>

          {item.pick_reason && (
            <p className="text-[13px] text-ink-soft">
              <b className="font-semibold">Why in this run:</b> {item.pick_reason}
            </p>
          )}
          {item.preconditions.length > 0 && (
            <RunPreconditions
              projectKey={props.projectKey}
              item={item}
              result={result}
              values={values}
              canEdit={canEdit}
              rowName={many ? `row ${result.row_position + 1}` : 'this case'}
              marks={preMarks}
              flight={flight}
              failed={failed}
              onToggle={(i, v) =>
                props
                  .onSave({ kind: 'pre', index: i, value: preMarks[i] === v ? null : v, on: v }, { change: (r) => ({ pre_marks: toggleMark(r.pre_marks, i, v) }), actual })
                  .catch(() => {})
              }
              onBlock={() => props.onSave({ kind: 'block', value: 'blocked' }, { status: 'blocked', actual }).catch(() => {})}
            />
          )}

          {many && (
            <div role="tablist" aria-label="Data rows" className="flex flex-wrap gap-2">
              {item.results.map((r) => (
                <button
                  key={r.id}
                  type="button"
                  role="tab"
                  aria-selected={r.id === result.id}
                  onClick={() => props.onRow(r.row_position)}
                  className="flex flex-col gap-0.5 rounded-lg border px-3 py-2 text-left aria-selected:border-foreground aria-selected:ring-1 aria-selected:ring-foreground"
                >
                  <span className="flex items-center gap-2 text-[13px] font-semibold">
                    Row {r.row_position + 1}
                    <Pill className={resultPill[r.status]}>{resultName[r.status]}</Pill>
                  </span>
                  <span className="line-clamp-3 max-w-72 text-xs whitespace-pre-line text-muted-foreground" title={rowSummary(item, r) || undefined}>
                    {rowSummary(item, r) || 'No values'}
                  </span>
                </button>
              ))}
            </div>
          )}

          <RowDefinitions
            rowName={many ? `row ${result.row_position + 1}` : 'this case'}
            texts={[...item.preconditions.map((p) => p.text), ...item.steps.flatMap((st) => [st.action, st.expected])].map((t) => withValues(t, values))}
          />

          <ol className="flex flex-col overflow-hidden rounded-xl border">
            {item.steps.length === 0 && <li className="px-4 py-5 text-sm text-muted-foreground">This case has no steps.</li>}
            {item.steps.map((st: RunStep, i) => {
              const n = i + 1
              const shots = stepFiles(n)
              const expectedIcon = st.image && (
                <OpenImageButton small label={`Open the expected screenshot of step ${n}`} onClick={() => setViewing({ n, start: 0 })} />
              )
              return (
                <li
                  key={i}
                  role="group"
                  aria-label={`Step ${n}`}
                  onDragOver={(e) => {
                    if (!canShoot || !e.dataTransfer.types.includes('Files')) return
                    e.preventDefault()
                    e.dataTransfer.dropEffect = 'copy'
                    if (dropStep !== n) setDropStep(n)
                  }}
                  onDragLeave={(e) => {
                    if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setDropStep((d) => (d === n ? null : d))
                  }}
                  onDrop={(e) => {
                    setDropStep(null)
                    if (!canShoot || e.dataTransfer.files.length === 0) return
                    e.preventDefault()
                    const pics = pictureFiles(e.dataTransfer)
                    const others = [...e.dataTransfer.files].filter((f) => !pics.includes(f))
                    addShots(n, [...pics, ...others])
                  }}
                  className={cn(
                    'grid grid-cols-[36px_1fr_auto] items-start gap-x-2 border-b border-line-soft px-3 py-3 last:border-b-0',
                    dropStep === n && 'rounded-[10px] bg-blue-faint outline-2 -outline-offset-4 outline-blue outline-dashed',
                  )}
                >
                  <span className="pt-0.5 text-[13px] text-muted-foreground">{n}</span>
                  <div className="flex min-w-0 flex-col gap-1 text-sm">
                    {st.shared_title && (i === 0 || item.steps[i - 1].shared_title !== st.shared_title) && (
                      <span className="text-xs font-medium text-blue-dark">Shared step: {st.shared_title}</span>
                    )}
                    <span>
                      {fill(st.action, values)}
                      {!st.expected && expectedIcon}
                    </span>
                    {st.expected && (
                      <span className="text-[13px] text-muted-foreground">
                        Expected: {fill(st.expected, values)}
                        {expectedIcon}
                      </span>
                    )}
                  </div>
                  {(canEdit || stepMark(i)) && (
                    <span className="flex items-center gap-1">
                      {canShoot && (shots.length === 0 && !upCount[n] ? <AddShotsButton n={n} onClick={() => pickShots(n)} /> : <span className="size-8 shrink-0" />)}
                      {(['passed', 'failed'] as const).map((v) => (
                        <button
                          key={v}
                          type="button"
                          disabled={!canEdit}
                          aria-pressed={stepMark(i) === v}
                          aria-label={`Mark step ${n} ${v}`}
                          onClick={() => props.onMark(i, v)}
                          className={cn(
                            'relative h-7 rounded-md border px-2 text-xs font-medium text-ink-soft',
                            stepMark(i) === v && (v === 'passed' ? 'border-green bg-green-soft text-green' : 'border-red bg-red-soft text-red'),
                          )}
                        >
                          {/* The new mark shows at once. Until the server saved it, a turning circle covers the word (same width). */}
                          {waiting(flight, result.id, ['step'], i)?.on === v ? (
                            <>
                              <span className="text-transparent">{v === 'passed' ? 'Pass' : 'Fail'}</span>
                              <Spin className="absolute inset-0 m-auto" />
                            </>
                          ) : v === 'passed' ? (
                            'Pass'
                          ) : (
                            'Fail'
                          )}
                        </button>
                      ))}
                    </span>
                  )}
                  {failed?.kind === 'step' && failed.index === i && (
                    <p role="alert" className="col-span-2 col-start-2 text-[13px] leading-normal text-red">
                      The mark of step {n} is not saved. {failed.text}
                    </p>
                  )}
                  {/* The screenshots of the tester also use the width under Pass and Fail, so the add box stays next to them. */}
                  {(shots.length > 0 || (upCount[n] ?? 0) > 0 || dropStep === n || shotProblem[n]) && (
                    <div className="col-span-2 col-start-2 flex min-w-0 flex-col gap-1">
                      <RunStepShots
                        n={n}
                        row={many ? result.row_position + 1 : null}
                        files={shots}
                        uploading={upCount[n] ?? 0}
                        onOpen={(start) => setViewing({ n, start })}
                        onAdd={canShoot ? () => pickShots(n) : undefined}
                        onRemove={canShoot ? removeShot : undefined}
                      />
                      {dropStep === n && <span className="text-[13px] font-medium text-blue-dark">Drop to add screenshots to step {n}</span>}
                      {shotProblem[n] && (
                        <span role="alert" className="text-[13px] leading-normal text-red">
                          {shotProblem[n]}
                        </span>
                      )}
                    </div>
                  )}
                </li>
              )
            })}
          </ol>
          <input
            ref={shotInput}
            type="file"
            multiple
            accept={pictureTypes.join(',')}
            className="sr-only"
            tabIndex={-1}
            aria-label="Choose screenshots"
            onChange={(e) => {
              const list = [...(e.target.files ?? [])]
              e.target.value = ''
              if (list.length > 0) addShots(shotFor.current, list)
            }}
          />
          {viewing && item.steps[viewing.n - 1] && (
            <RunShotDialog
              key={`${viewing.n}-${result.id}`}
              title={many ? `Step ${viewing.n} · row ${result.row_position + 1}` : `Step ${viewing.n}`}
              action={fill(item.steps[viewing.n - 1].action, values)}
              expected={item.steps[viewing.n - 1].expected ? fill(item.steps[viewing.n - 1].expected, values) : undefined}
              expectedImage={expectedOf(props.projectKey, item.steps[viewing.n - 1].image)}
              files={stepFiles(viewing.n)}
              start={viewing.start}
              onClose={() => setViewing(null)}
              onRemove={canShoot ? removeShot : undefined}
            />
          )}

          <div className="flex flex-col gap-2">
            <h3 className="text-[11px] font-semibold tracking-wider text-muted-foreground uppercase">Screenshots and files{resultFiles.length > 0 && ` · ${resultFiles.length}`}</h3>
            {resultFiles.length > 0 && (
              <ul className="grid grid-cols-[repeat(auto-fill,minmax(180px,1fr))] gap-3">
                {resultFiles.map((f) => (
                  <li key={f.id} className="flex flex-col overflow-hidden rounded-lg border">
                    <a href={`/api/attachments/${f.id}`} target="_blank" rel="noreferrer" className="flex h-28 items-center justify-center bg-surface-soft text-xs text-muted-foreground">
                      {f.content_type.startsWith('image/') ? (
                        <img src={`/api/attachments/${f.id}`} alt={f.name} loading="lazy" className="size-full object-cover" />
                      ) : f.content_type.startsWith('video/') ? (
                        'Video · open'
                      ) : (
                        'File · download'
                      )}
                    </a>
                    <span className="flex items-center gap-2 px-2 py-1.5 text-xs">
                      <span className="min-w-0 flex-1 truncate" title={f.name}>
                        {f.name}
                      </span>
                      <span className="text-muted-foreground">{formatSize(f.size)}</span>
                      {canEdit && (
                        <button
                          type="button"
                          aria-label={`Delete the file ${f.name}`}
                          aria-busy={removingFile(f.id) || undefined}
                          className="flex w-3.5 justify-center text-muted-foreground hover:text-red"
                          onClick={() => !removingFile(f.id) && window.confirm(`Delete ${f.name}?`) && files.remove.mutateAsync(f.id).catch(showError)}
                        >
                          {removingFile(f.id) ? <Spin /> : '×'}
                        </button>
                      )}
                    </span>
                  </li>
                ))}
              </ul>
            )}
            {props.mayWrite && (
              <label
                aria-busy={fileUp > 0 || undefined}
                className={cn('relative flex w-fit items-center gap-2 rounded-md border px-3 py-1.5 text-[13px] font-medium', fileUp > 0 ? 'cursor-default' : 'cursor-pointer hover:bg-accent/60')}
              >
                {/* While the file uploads, a turning circle covers the words. The width and the name stay. */}
                <span className={cn(fileUp > 0 && 'text-transparent')}>Attach screenshot or video</span>
                {fileUp > 0 && <Spin className="absolute inset-0 m-auto size-4" />}
                <input
                  type="file"
                  className="sr-only"
                  accept="image/png,image/jpeg,image/gif,image/webp,video/mp4,video/webm,video/quicktime,text/plain,application/zip"
                  disabled={fileUp > 0}
                  onChange={(e) => {
                    const file = e.target.files?.[0]
                    e.target.value = ''
                    if (!file) return
                    setFileUp((c) => c + 1)
                    setFileProblem('')
                    files.upload
                      .mutateAsync({ result: result.id, file })
                      .catch((err) => setFileProblem(`“${file.name}”: ${afterColon(errorText(err))}`))
                      .finally(() => setFileUp((c) => c - 1))
                  }}
                />
              </label>
            )}
            {fileProblem && (
              <p role="alert" className="text-[13px] leading-normal text-red">
                The file is not saved. {fileProblem}
              </p>
            )}
          </div>

          {result.tests.length > 0 && (
            <div className="flex flex-col gap-2">
              <h3 className="text-[11px] font-semibold tracking-wider text-muted-foreground uppercase">Playwright tests</h3>
              <ul className="flex flex-col overflow-hidden rounded-xl border">
                {result.tests.map((t, i) => (
                  <li key={i} className="flex flex-col gap-1.5 border-b border-line-soft px-3 py-2.5 last:border-b-0">
                    <span className="flex flex-wrap items-center gap-2 text-[13px]">
                      <Pill className={t.status === 'flaky' ? 'bg-amber-soft text-amber' : resultPill[t.status]}>
                        {t.status === 'flaky' ? 'Flaky' : resultName[t.status]}
                      </Pill>
                      <span className="font-medium">{t.title}</span>
                      <span className="text-xs text-muted-foreground">
                        {[t.browser, `${(t.duration_ms / 1000).toFixed(1)}s`, t.retries > 0 && `${t.retries} ${t.retries === 1 ? 'retry' : 'retries'}`].filter(Boolean).join(' · ')}
                      </span>
                    </span>
                    <span className="font-mono text-xs text-muted-foreground">
                      {t.file}:{t.line}
                    </span>
                    {t.error && <pre className="max-h-48 overflow-auto rounded-md bg-surface-soft p-2 font-mono text-xs whitespace-pre-wrap text-red">{t.error}</pre>}
                  </li>
                ))}
              </ul>
            </div>
          )}

          <div className="flex flex-col gap-1.5">
            <div className="flex items-center justify-between gap-3">
              <label htmlFor="actual" className="text-[13px] font-medium">
                Actual result{many && ` · row ${result.row_position + 1}`}
              </label>
              {canEdit && <SaveStatus state={noteSaving ? 'saving' : noteSaved ? 'saved' : null} className="justify-end" />}
            </div>
            <textarea
              id="actual"
              rows={3}
              disabled={!canEdit}
              value={actual}
              onChange={(e) => {
                setActual(e.target.value)
                props.onType(e.target.value)
              }}
              onBlur={saveNote}
              placeholder="What happened? Leave empty if it matched."
              className="rounded-lg border border-input px-3 py-2 text-sm placeholder:text-muted-foreground/70 focus:outline-2 focus:outline-ring/40 disabled:bg-muted"
            />
            {failed?.kind === 'actual' && (
              <p role="alert" className="text-[13px] leading-normal text-red">
                The note is not saved. {failed.text}
              </p>
            )}
          </div>
        </div>

        <aside className="flex flex-[0_1_260px] flex-col gap-5 px-6 py-5 lg:border-l">
          <div className="flex flex-col gap-2">
            <h3 className="text-[11px] font-semibold tracking-wider text-muted-foreground uppercase">
              Result{many && ` · row ${result.row_position + 1} of ${item.results.length}`}
            </h3>
            {canEdit ? (
              <>
                <div className="grid grid-cols-2 gap-2">
                  {(
                    [
                      ['passed', 'Pass', 'P'],
                      ['failed', 'Fail', 'F'],
                      ['blocked', 'Blocked', 'B'],
                      ['skipped', 'Skip', 'S'],
                    ] as const
                  ).map(([status, label, keyHint]) => (
                    // The chosen result shows pressed at once, with a turning circle over its key until the server
                    // saved it. The four buttons take no click until then (they keep their colour).
                    <button
                      key={status}
                      type="button"
                      disabled={props.recording || passing}
                      aria-pressed={status === shownStatus}
                      aria-busy={(statusSave?.kind === 'status' && statusSave.value === status) || undefined}
                      onClick={() => props.onRecord(status)}
                      className={cn(
                        'flex h-11 items-center justify-between rounded-lg border px-3 text-sm font-semibold hover:bg-accent/60',
                        status === shownStatus && cn(resultPill[status], 'border-current'),
                      )}
                    >
                      {label}
                      <span className="relative flex">
                        <kbd className={cn('rounded border px-1.5 font-mono text-[11px] font-normal text-muted-foreground', statusSave?.kind === 'status' && statusSave.value === status && 'opacity-0')}>
                          {keyHint}
                        </kbd>
                        {statusSave?.kind === 'status' && statusSave.value === status && <Spin className="absolute inset-0 m-auto" />}
                      </span>
                    </button>
                  ))}
                </div>
                {failed?.kind === 'status' && (
                  <p role="alert" className="text-[13px] leading-normal text-red">
                    The result is not saved. {failed.text}
                  </p>
                )}
                <p className="text-xs text-muted-foreground">
                  {many ? "Saves this row and moves to the next row. The test's result is its worst row." : 'Saves the result and moves to the next case.'}
                </p>
                {many && item.results.some((r) => r.status === 'untested' && r.id !== result.id) && (
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    className="self-start"
                    loading={passing}
                    disabled={props.recording}
                    onClick={() => void props.onPassRest()}
                  >
                    Pass all remaining rows
                  </Button>
                )}
                {result.status !== 'untested' && (
                  <button
                    type="button"
                    aria-busy={clearing || undefined}
                    className="flex items-center gap-1.5 self-start text-xs text-blue hover:underline"
                    onClick={() => !clearing && props.onRecord('untested')}
                  >
                    Clear this result
                    {clearing && <Spin className="size-3" />}
                  </button>
                )}
              </>
            ) : (
              <Pill className={cn(resultPill[result.status], 'self-start text-xs')}>{resultName[result.status]}</Pill>
            )}
            {result.executed_by && result.executed_at && (
              <p className="text-xs text-muted-foreground">
                By {result.executed_by.name}, {ago(result.executed_at)}
              </p>
            )}
          </div>

          {result.status === 'failed' && (
            <div className="flex flex-col gap-2">
              <label htmlFor="cause" className="text-[11px] font-semibold tracking-wider text-muted-foreground uppercase">
                Cause of the failure
              </label>
              <div className="flex items-center gap-2">
                <Select value={cause} disabled={!props.mayWrite} onValueChange={(v) => failure.label.mutate({ id: result.id, label: v === 'none' ? '' : v })}>
                  <SelectTrigger id="cause" size="sm" className="min-w-0 flex-1">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="none">No label</SelectItem>
                    <SelectItem value="product_bug">Product bug</SelectItem>
                    <SelectItem value="test_issue">Test issue</SelectItem>
                    <SelectItem value="environment">Environment</SelectItem>
                  </SelectContent>
                </Select>
                {props.mayWrite && <SaveStatus state={causeState} />}
              </div>
              {failure.label.isError && labelMine && (
                <p role="alert" className="text-[13px] leading-normal text-red">
                  The cause is not saved. {errorText(failure.label.error)}
                </p>
              )}
              {cause === 'environment' && <p className="text-xs text-muted-foreground">This failure does not count against the pass rule.</p>}
              {result.issue_url ? (
                <a href={result.issue_url} target="_blank" rel="noreferrer" className="text-[13px] text-blue hover:underline">
                  Bug on GitHub: #{result.issue_url.split('/').pop()}
                </a>
              ) : (
                props.mayWrite && (
                  <>
                    <Button type="button" variant="outline" size="sm" onClick={() => setFiling(true)}>
                      File a bug
                    </Button>
                    <div className="flex gap-1.5">
                      <input
                        aria-label="Existing issue"
                        placeholder="or link an issue: #12"
                        value={issueText}
                        onChange={(e) => setIssueText(e.target.value)}
                        onKeyDown={(e) => e.key === 'Enter' && link()}
                        className="h-8 min-w-0 flex-1 rounded-md border border-input px-2 text-[13px] placeholder:text-muted-foreground/70 focus:outline-2 focus:outline-ring/40"
                      />
                      <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        loading={linking}
                        disabled={issueText.trim() === ''}
                        onClick={link}
                      >
                        Link
                      </Button>
                    </div>
                  </>
                )
              )}
              {result.issue_url && props.mayWrite && (
                <button
                  type="button"
                  aria-busy={unlinking || undefined}
                  className="flex items-center gap-1.5 self-start text-xs text-muted-foreground hover:underline"
                  onClick={() => !linkIssue.isPending && linkIssue.mutate({ id: result.id, issue: '' })}
                >
                  Remove the link to the bug
                  {unlinking && <Spin className="size-3" />}
                </button>
              )}
              {linkIssue.isError && linkIssue.variables?.id === result.id && (
                <p role="alert" className="text-[13px] leading-normal text-red">
                  {errorText(linkIssue.error)}
                </p>
              )}
            </div>
          )}

          <div className="flex flex-col gap-1.5">
            <label htmlFor="tester" className="text-[11px] font-semibold tracking-wider text-muted-foreground uppercase">
              Tester
            </label>
            <div className="flex items-center gap-2">
              <Select
                value={tester === null ? 'none' : String(tester)}
                disabled={!canEdit}
                onValueChange={(v) => assign.mutate({ item: item.id, assignee_id: v === 'none' ? null : Number(v) })}
              >
                <SelectTrigger id="tester" size="sm" className="min-w-0 flex-1">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="none">Unassigned</SelectItem>
                  {testers.map((u) => (
                    <SelectItem key={u.id} value={String(u.id)}>
                      {u.name}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              {canEdit && <SaveStatus state={testerState} />}
            </div>
            {assign.isError && assignMine && (
              <p role="alert" className="text-[13px] leading-normal text-red">
                The tester is not saved. {errorText(assign.error)}
              </p>
            )}
          </div>

          {/* The results of this row in earlier runs: one gray block while they load. */}
          {history.isLoading && <SkeletonBlock className="h-16" label="Loading the results in previous runs" />}
          {history.data && history.data.length > 0 && (
            <div className="flex flex-col gap-1.5">
              <h3 className="text-[11px] font-semibold tracking-wider text-muted-foreground uppercase">{many ? 'This row in previous runs' : 'In previous runs'}</h3>
              <ul className="flex flex-col gap-1 text-[13px]">
                {history.data.map((h) => (
                  <li key={h.run} className="flex items-center gap-2">
                    <Link to={`/p/${props.projectKey}/runs/${h.run}`} className="font-mono text-xs text-blue hover:underline" title={h.run_name}>
                      RUN-{h.run}
                    </Link>
                    <Pill className={resultPill[h.status]}>{resultName[h.status]}</Pill>
                    <span className="text-xs text-muted-foreground">{ago(h.created_at)}</span>
                  </li>
                ))}
              </ul>
            </div>
          )}

          {canEdit && (
            <dl className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1 text-xs text-muted-foreground">
              <dt className="font-mono">J / K</dt>
              <dd>next and previous case</dd>
              <dt className="font-mono">[ / ]</dt>
              <dd>previous and next data row</dd>
              <dt className="font-mono">1–9</dt>
              <dd>the step with that number passes, or has no mark again</dd>
            </dl>
          )}
        </aside>
        {filing && <BugDialog projectKey={props.projectKey} run={props.runNumber} resultId={result.id} onClose={() => setFiling(false)} />}
      </section>
    </RunDefsContext>
  )
}
