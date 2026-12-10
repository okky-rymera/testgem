import { Sparkles, TriangleAlert } from 'lucide-react'
import { type FormEvent, useId, useState } from 'react'
import { Link, Navigate, NavLink, useParams } from 'react-router'
import { toast } from 'sonner'

import { ApiError, errorText } from '@/api/client'
import { useActivity, useAIActions, useAISettings, useEmbedActions, useEmbedSettings, useGitHubSettings, useMe, useTestGitHub, useUpdateGitHub } from '@/api/hooks'
import type { AIRule, AISettings, AISettingsUpdate, EmbedSettings, GitHubSettings } from '@/api/types'
import { PageBar } from '@/components/AppShell'
import { Pill } from '@/components/case-bits'
import { Field } from '@/components/Field'
import { SaveStatus, SkeletonLines } from '@/components/Loading'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { cn } from '@/lib/utils'
import { ago, formatDateTime, showError, useSaveState } from '@/lib/helpers'

import { GeneralPanel, SecurityPanel } from './AdminInstall'
import { AuditLog } from './AuditLog'
import { MembersPanel } from './Members'

const tabs = [
  ['general', 'General'],
  ['ai', 'AI'],
  ['integrations', 'Integrations'],
  ['members', 'Members & roles'],
  ['security', 'Security'],
  ['audit', 'Audit log'],
]

export function Admin() {
  const me = useMe()
  const { tab = 'ai' } = useParams()
  if (me.role !== 'admin') return <Navigate to="/" replace />
  return (
    <>
      <PageBar crumbs={['Workspace', <b key="c1" className="font-semibold">Admin</b>]} />
      <div className="border-b">
        <div role="tablist" aria-label="Admin sections" className="page-col flex gap-5 px-6 sm:px-9">
          {tabs.map(([id, name]) => (
            <NavLink
              key={id}
              to={`/admin/${id}`}
              role="tab"
              aria-selected={tab === id}
              className={cn('-mb-px border-b-2 py-3 text-sm', tab === id ? 'border-foreground font-semibold' : 'border-transparent text-muted-foreground hover:text-foreground')}
            >
              {name}
            </NavLink>
          ))}
        </div>
      </div>
      <div className="page-col">
        {tab === 'ai' && <AIPanel />}
        {tab === 'integrations' && <IntegrationsPanel />}
        {tab === 'members' && <MembersPanel />}
        {tab === 'audit' && <AuditLog />}
        {tab === 'general' && <GeneralPanel />}
        {tab === 'security' && <SecurityPanel />}
      </div>
    </>
  )
}

function Card({ title, text, aside, children }: { title: string; text?: string; aside?: React.ReactNode; children: React.ReactNode }) {
  const id = useId()
  return (
    <section aria-labelledby={id} className="flex flex-col gap-4 rounded-xl border p-5">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex flex-col gap-1">
          <h2 id={id} className="text-base font-semibold">
            {title}
          </h2>
          {text && <p className="text-[13px] text-muted-foreground">{text}</p>}
        </div>
        {aside}
      </div>
      {children}
    </section>
  )
}

/**
 * A select that saves at once: its label with "Saving…" and "Saved" at the right end, the select, and
 * the hint, or the message of a failed save in its place.
 */
function SelectField(props: { id: string; label: string; hint?: string; status: 'saving' | 'saved' | null; error?: string; children: React.ReactNode }) {
  return (
    <div className="flex flex-col gap-1.5">
      <div className="flex h-4 items-center justify-between gap-2">
        <Label htmlFor={props.id} className="text-[13px]">
          {props.label}
        </Label>
        <SaveStatus state={props.status} className="justify-end" />
      </div>
      {props.children}
      {props.error ? (
        <p role="alert" className="text-[13px] text-red">
          {props.error}
        </p>
      ) : (
        props.hint && <p className="text-[13px] text-muted-foreground">{props.hint}</p>
      )}
    </div>
  )
}

// ---- AI --------------------------------------------------------------------

/** One change of Admin › AI. Each control has its own, so only the control that saves shows a wait. */
const useAIUpdate = () => useAIActions().update
type AIUpdate = ReturnType<typeof useAIUpdate>

const ruleInfo: [string, string, string][] = [
  ['label', 'Failure labels', 'Labels run results as product bug, test issue or environment. Does not change cases or code.'],
  ['drift', 'Updates from the code', 'Rewrites a case to match its test code, when a person asks for “Update the case from the code”. The old version stays in the case history.'],
  ['draft', 'Case drafts and coverage gaps', 'Adds new cases to the project.'],
  ['stale', 'Story changes', 'Edits a case after its linked GitHub issue changed.'],
  ['dup', 'Shared steps and duplicates', 'Can change many cases at once, so a person always reviews these.'],
]

function AIPanel() {
  const settings = useAISettings()
  if (settings.isError) return <p className="p-6 text-sm text-red">{errorText(settings.error)}</p>
  if (!settings.data) return <AISkeleton />
  return <AIForm s={settings.data} />
}

/** The cards of Admin › AI while the settings load: their titles, with gray bars for the content. */
function AISkeleton() {
  return (
    <div aria-busy="true" className="flex flex-wrap items-start gap-6 px-6 py-6 sm:px-9">
      <div className="flex min-w-0 flex-[2_1_520px] flex-col gap-5">
        <Card title="Workspace AI provider">
          <SkeletonLines lines={3} label="Loading the AI settings" />
        </Card>
        <Card title="Model">
          <SkeletonLines lines={2} />
        </Card>
        <Card title="Auto-accept rules">
          <SkeletonLines lines={4} />
        </Card>
      </div>
      <aside className="flex min-w-0 flex-[1_1_280px] flex-col gap-5">
        <Card title="Spend this month">
          <SkeletonLines lines={3} />
        </Card>
        <Card title="Recent activity">
          <SkeletonLines lines={4} />
        </Card>
      </aside>
    </div>
  )
}

function AIForm({ s }: { s: AISettings }) {
  const { update, test } = useAIActions()
  const removeKey = useAIUpdate()
  const defaultModel = useAIUpdate()
  const triageModel = useAIUpdate()
  const draftModel = useAIUpdate()
  const shots = useAIUpdate()
  const limitSave = useAIUpdate()
  const activity = useActivity()
  const embed = useEmbedSettings().data
  const [key, setKey] = useState('')
  const [limit, setLimit] = useState(String(s.monthly_limit_usd || ''))
  const st = s.status
  const paused = st.state === 'paused'
  /** Sends one change with its own request. The promise: the message shows also when the person left the page. */
  const save = (m: AIUpdate, patch: Partial<AISettingsUpdate>, done?: string) =>
    m
      .mutateAsync(patch)
      .then(() => done && toast.success(done))
      .catch((err) => showError(err))

  function saveKey(e: FormEvent) {
    e.preventDefault()
    update.mutate({ api_key: key.trim() }, { onSuccess: () => { setKey(''); test.mutate(undefined, { onError: (err) => showError(err) }) }, onError: (err) => showError(err) })
  }
  // The switch shows its new state at once, while the server saves it.
  const sendShots = shots.isPending && shots.variables?.send_screenshots != null ? shots.variables.send_screenshots : s.send_screenshots
  const limitPct = s.monthly_limit_usd > 0 ? Math.min(100, (s.spent_usd / s.monthly_limit_usd) * 100) : 0

  return (
    <div className="flex flex-wrap items-start gap-6 px-6 py-6 sm:px-9">
      <div className="flex min-w-0 flex-[2_1_520px] flex-col gap-5">
        {paused && (
          <div role="alert" className="flex flex-col gap-2 rounded-xl border border-amber/40 bg-amber-soft p-4">
            <p className="text-sm font-semibold text-amber">AI is paused{st.since && ` since ${formatDateTime(st.since)}`}</p>
            <p className="font-mono text-xs text-amber">{st.reason}</p>
            <p className="text-[13px] text-ink-soft">
              A retry does not help until the key works again. Fix the limit at your provider, or paste a different key below, then test it. Runs, results and the Playwright reporter still work.
            </p>
            {st.waiting.length > 0 && (
              <div className="text-[13px] text-ink-soft">
                <b className="font-semibold">Waiting for the key.</b> Nothing is lost. These run as soon as the key works, oldest first:
                <ul className="mt-1 list-disc pl-5">
                  {st.waiting.map((w, i) => (
                    <li key={i}>{w}</li>
                  ))}
                </ul>
              </div>
            )}
          </div>
        )}
        {st.state === 'delayed' && (
          <div role="status" className="rounded-xl border border-blue-line bg-blue-faint p-4 text-[13px] text-blue-dark">
            <b className="font-semibold">AI is slower than usual.</b> The provider is busy, so testgem tries again automatically. {st.waiting.length} tasks wait. There is nothing for you to do.
            <span className="mt-1 block font-mono text-xs">{st.reason}</span>
          </div>
        )}

        <Card
          title="Workspace AI provider"
          text="Used for every AI feature in the workspace. The key is stored encrypted. Usage is billed by your provider."
          aside={
            <Pill className={!s.has_key ? 'bg-accent text-ink-soft' : paused ? 'bg-amber-soft text-amber' : 'bg-green-soft text-green'}>
              {!s.has_key ? 'Not connected' : paused ? 'Paused' : 'Connected'}
            </Pill>
          }
        >
          <Field id="provider" label="Provider" hint="testgem works with Anthropic in this version.">
            <Input id="provider" value="Anthropic" readOnly className="max-w-xs" />
          </Field>
          <form onSubmit={saveKey} className="flex flex-col gap-2">
            <Field id="apikey" label="API key" hint={s.has_key ? `A key is saved (it ends with ${s.key_hint}). Paste a new key to replace it.` : 'Paste the key from the Anthropic Console.'}>
              <div className="flex flex-wrap gap-2">
                <Input id="apikey" type="password" autoComplete="off" placeholder="sk-ant-…" className="max-w-md flex-1" value={key} onChange={(e) => setKey(e.target.value)} />
                <Button type="submit" loading={update.isPending} disabled={key.trim() === ''}>
                  Save key
                </Button>
              </div>
            </Field>
          </form>
          {s.has_key && (
            <div className="flex flex-wrap items-center gap-3">
              <Button variant="outline" loading={test.isPending} onClick={() => test.mutate(undefined, { onError: (err) => showError(err) })}>
                Test key
              </Button>
              {test.data && <span className={cn('text-[13px]', test.data.ok ? 'text-green' : 'text-red')}>{test.data.message}</span>}
              <span className="flex-1" />
              <Button
                variant="ghost"
                className="text-red hover:text-red"
                loading={removeKey.isPending}
                onClick={() => confirm('Remove the AI key? All AI features stop until you add a key again.') && save(removeKey, { api_key: '' }, 'The key is removed')}
              >
                Remove key
              </Button>
            </div>
          )}
        </Card>

        <Card title="Model" text="The model for every AI task. You can use a different model for a task that runs very often.">
          <div className="grid gap-4 sm:grid-cols-3">
            <ModelSelect id="model" label="Default model" value={s.model} models={s.models} m={defaultModel} patch={(model) => ({ model })} sent={(v) => v.model} />
            {/* The two task models go to the server as one list, so one waits while the other saves. */}
            <ModelSelect
              id="m-triage"
              label="Failure triage"
              hint="Runs on every failed result"
              value={s.task_models.triage ?? ''}
              models={s.models}
              inherit
              disabled={draftModel.isPending}
              m={triageModel}
              patch={(m) => ({ task_models: { ...s.task_models, triage: m } })}
              sent={(v) => v.task_models?.triage}
            />
            <ModelSelect
              id="m-draft"
              label="Drafting and updating cases"
              hint="Needs careful reasoning"
              value={s.task_models.draft ?? ''}
              models={s.models}
              inherit
              disabled={triageModel.isPending}
              m={draftModel}
              patch={(m) => ({ task_models: { ...s.task_models, draft: m } })}
              sent={(v) => v.task_models?.draft}
            />
          </div>
        </Card>

        <EmbeddingsCard />

        <Card
          title="Auto-accept rules"
          text={'Small, easy-to-undo changes can skip the review. "Accept and notify" does the change at once and keeps a notice in the AI inbox until someone marks it as seen. Everything accepted automatically is logged and can be undone for 7 days.'}
        >
          <ul className="flex flex-col divide-y">
            {ruleInfo.map(([kind, name, text]) => (
              <RuleRow key={kind} kind={kind} name={name} text={text} rule={s.rules[kind]} />
            ))}
          </ul>
        </Card>

        <Card title="Guardrails" text="What testgem sends to the model, and what it never sends.">
          <ul aria-label="Guardrails" className="flex flex-col divide-y">
            <li className="flex items-start gap-4 py-3 first:pt-0">
              <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                <span className="text-sm font-medium">Mask secrets before sending</span>
                <span className="text-[13px] text-muted-foreground">
                  Before a text goes to the model, testgem replaces each value of a secret test data parameter of the project with "[secret]", also inside error text and notes. A secret that is
                  not a secret parameter in testgem (for example a password that only the test code holds) is not known to testgem and is not removed.
                </span>
              </span>
              <Pill className="bg-green-soft text-green">Always on</Pill>
            </li>
            <li className="flex items-start gap-4 py-3 last:pb-0">
              <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                <span id="send-shots" className="text-sm font-medium">
                  Send screenshots to the model
                </span>
                <span id="send-shots-text" className="text-[13px] text-muted-foreground">
                  When the AI looks for the cause of a failure, it also gets the pictures of the failed result (2 for each failure and 8 for each run at most). This helps with failures that
                  show on the screen, and it sends more data and costs more. Videos and other files are never sent.{' '}
                  <b className="font-semibold text-foreground">testgem cannot find a secret inside a picture.</b> A password or a card number that shows on a screenshot goes to the model.
                </span>
              </span>
              <SaveStatus state={shots.isPending ? 'saving' : null} className="mt-1 justify-end" />
              <button
                type="button"
                role="switch"
                aria-checked={sendShots}
                aria-labelledby="send-shots"
                aria-describedby="send-shots-text"
                aria-busy={shots.isPending || undefined}
                onClick={() =>
                  !shots.isPending &&
                  save(shots, { send_screenshots: !sendShots }, sendShots ? 'Screenshots stay in testgem' : 'Screenshots of failures go to the model now')
                }
                className={cn('relative mt-0.5 h-6 w-11 shrink-0 rounded-full transition-colors', sendShots ? 'bg-blue' : 'bg-line-strong')}
              >
                <span className={cn('absolute top-0.5 left-0.5 size-5 rounded-full bg-knob transition-transform', sendShots && 'translate-x-5')} />
              </button>
            </li>
          </ul>
        </Card>

        <Card title="What goes to the model">
          <ul className="list-disc pl-5 text-[13px] leading-relaxed text-ink-soft">
            <li>The text that the task is about: the steps of a case, the text of a GitHub issue, the code of a Playwright test, the error text of a failed test, and the note of the tester ("Actual result").</li>
            <li>{s.send_screenshots ? 'The screenshots of a failed result, for the failure triage. An admin turned this on above.' : 'Screenshots are not sent. An admin can turn this on above.'} Videos and other files are never sent.</li>
            {embed?.provider && <li>Embeddings: the title, tags, preconditions and steps of each case, with secrets masked.</li>}
            <li>Test data rows go to the model in two places only, and never with a secret value: "Fill with AI" gets the rows of its one case, and a bug report draft gets the values of one row.</li>
          </ul>
        </Card>
      </div>

      <aside className="flex min-w-0 flex-[1_1_280px] flex-col gap-5">
        <Card title="Spend this month" text="Counted by testgem from the tokens of each call and the list prices.">
          <p className="font-display text-3xl font-semibold">
            ${s.spent_usd.toFixed(2)}
            {s.monthly_limit_usd > 0 && <span className="text-base font-normal text-muted-foreground"> of ${s.monthly_limit_usd} limit</span>}
          </p>
          {s.monthly_limit_usd > 0 && (
            <span role="img" aria-label={`${Math.round(limitPct)}% of the limit`} className="flex h-1.5 overflow-hidden rounded-full bg-track">
              <span className={limitPct >= 100 ? 'bg-red' : 'bg-blue'} style={{ width: `${limitPct}%` }} />
            </span>
          )}
          <dl className="flex flex-col gap-1 text-[13px]">
            {[
              ['triage', 'Failure triage'],
              ['draft', 'Drafting and updating cases'],
            ].map(([k, name]) => (
              <div key={k} className="flex justify-between">
                <dt className="text-muted-foreground">{name}</dt>
                <dd>${(s.spent_by_task[k] ?? 0).toFixed(2)}</dd>
              </div>
            ))}
            {embed && (embed.provider || embed.spent_usd > 0) && (
              <div className="flex justify-between">
                <dt className="text-muted-foreground">Embeddings</dt>
                <dd>${embed.spent_usd.toFixed(2)}</dd>
              </div>
            )}
          </dl>
          <form
            className="flex items-end gap-2"
            onSubmit={(e) => {
              e.preventDefault()
              save(limitSave, { monthly_limit_usd: Number(limit) || 0 }, 'Saved')
            }}
          >
            <Field id="limit" label="Monthly limit (USD)" hint="0 or empty: no limit. At the limit, AI pauses and all other work goes on.">
              <Input id="limit" type="number" min={0} step={1} value={limit} onChange={(e) => setLimit(e.target.value)} className="w-32" />
            </Field>
            <Button type="submit" variant="outline" className="mb-[26px]" loading={limitSave.isPending} disabled={(Number(limit) || 0) === s.monthly_limit_usd}>
              Save
            </Button>
          </form>
        </Card>

        {s.failed.length > 0 && (
          <Card title="AI tasks that failed" text="From the last 7 days. The provider refused these tasks for a reason that is not the key. Try again after you fix the cause.">
            <ul className="flex flex-col gap-3">
              {s.failed.map((f) => (
                <FailedTask key={f.id} task={f} />
              ))}
            </ul>
          </Card>
        )}

        <Card
          title="Recent activity"
          aside={
            <Link to="/admin/audit" className="text-[13px] font-medium text-blue hover:underline">
              Open audit log
            </Link>
          }
        >
          {activity.isPending && <SkeletonLines lines={4} label="Loading the recent activity" />}
          {activity.isError && <p className="text-[13px] text-red">{errorText(activity.error)}</p>}
          {activity.data?.length === 0 && <p className="text-[13px] text-muted-foreground">Nothing yet.</p>}
          <ul className="flex flex-col gap-2.5">
            {activity.data?.slice(0, 12).map((a, i) => (
              <li key={i} className="flex gap-2 text-[13px]">
                {a.actor_kind === 'ai' && <Sparkles className="mt-0.5 size-3.5 shrink-0 text-blue-dark" aria-hidden />}
                <span>
                  {a.actor ? `${a.actor.name}: ` : ''}
                  {a.text}
                  <span className="text-muted-foreground">
                    {' '}
                    · {a.project && `${a.project} · `}
                    {ago(a.created_at)}
                  </span>
                </span>
              </li>
            ))}
          </ul>
        </Card>
      </aside>
    </div>
  )
}

/**
 * One auto-accept rule. Its selects save at once: the new value shows with "Saving…", then "Saved".
 * A failed save shows the old value again, with the message below the row.
 */
function RuleRow({ kind, name, text, rule }: { kind: string; name: string; text: string; rule: AIRule }) {
  const update = useAIUpdate()
  const sent = update.isPending ? update.variables?.rules?.[kind] : undefined
  const shown = sent ?? rule
  const status = useSaveState(update)
  // The change starts from the values on the screen, so a second change keeps the first one.
  const setRule = (change: Partial<AIRule>) => update.mutate({ rules: { [kind]: { ...shown, ...change } } })
  return (
    <li className="flex flex-wrap items-center gap-3 py-3 first:pt-0 last:pb-0">
      <div className="flex min-w-0 flex-[1_1_260px] flex-col gap-0.5">
        <span className="text-sm font-medium">{name}</span>
        <span className="text-[13px] text-muted-foreground">{text}</span>
      </div>
      {rule.locked ? (
        <Pill className="bg-accent text-ink-soft">Always ask first</Pill>
      ) : (
        <>
          <Select value={shown.mode} onValueChange={(mode) => setRule({ mode })}>
            <SelectTrigger size="sm" aria-label={`Rule for ${name}`} className="w-48">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="ask">Ask me first</SelectItem>
              <SelectItem value="notify">Accept and notify in the inbox</SelectItem>
              <SelectItem value="auto">Accept automatically</SelectItem>
            </SelectContent>
          </Select>
          {kind === 'label' && shown.mode !== 'ask' && (
            <Select value={String(shown.min_confidence)} onValueChange={(v) => setRule({ min_confidence: Number(v) })}>
              <SelectTrigger size="sm" aria-label="Confidence limit" className="w-52">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {[80, 90, 95].map((n) => (
                  <SelectItem key={n} value={String(n)}>
                    when AI is at least {n}% sure
                  </SelectItem>
                ))}
                <SelectItem value="0">at any confidence</SelectItem>
              </SelectContent>
            </Select>
          )}
          <SaveStatus state={status} />
        </>
      )}
      {update.isError && <p className="basis-full text-[13px] text-red">{errorText(update.error)}</p>}
    </li>
  )
}

/** One AI task that failed, with its own "Try again", so only the clicked row shows the spinner. */
function FailedTask({ task: f }: { task: AISettings['failed'][number] }) {
  const { retry } = useAIActions()
  return (
    <li className="flex flex-col gap-1 text-[13px]">
      <span className="font-medium">
        {f.what}
        {f.project && ` for ${f.project}`} · <span className="font-normal text-muted-foreground">{ago(f.created_at)}</span>
      </span>
      <span className="font-mono text-xs break-words text-red">{f.error}</span>
      <Button
        variant="outline"
        size="sm"
        className="self-start"
        loading={retry.isPending}
        // The promise, not the callbacks of mutate: the row is gone when the task is in the queue again.
        onClick={() => retry.mutateAsync(f.id).then(() => toast.success('The task is in the queue again'), (err) => showError(err))}
      >
        Try again
      </Button>
    </li>
  )
}

// ---- Embeddings ------------------------------------------------------------

/** The word and the colours of the state of the embeddings. */
function embedPill(e: EmbedSettings): [string, string] {
  if (!e.provider || !e.has_key || !e.database_ready) return ['Off', 'bg-accent text-ink-soft']
  if (e.state === 'paused') return ['Paused', 'bg-amber-soft text-amber']
  if (e.state === 'delayed') return ['Delayed', 'bg-amber-soft text-amber']
  if (e.embedded + e.refused < e.total) return ['In progress', 'bg-blue-faint text-blue-dark']
  return ['On', 'bg-green-soft text-green']
}

const refusedEach = 'The provider refused each text: '
const refusedOne = 'The provider refused a text: '

function EmbeddingsCard() {
  const q = useEmbedSettings()
  if (q.isError) return <Card title="Embeddings"><p className="text-[13px] text-red">{errorText(q.error)}</p></Card>
  if (!q.data)
    return (
      <Card title="Embeddings" text="Lets the AI find similar cases.">
        <SkeletonLines lines={3} label="Loading the embeddings" />
      </Card>
    )
  return <EmbeddingsForm e={q.data} />
}

function EmbeddingsForm({ e }: { e: EmbedSettings }) {
  const { update, test } = useEmbedActions()
  // The provider, the model and "Remove key" each have their own request, so only that control shows a wait.
  const providerM = useEmbedActions().update
  const modelM = useEmbedActions().update
  const removeKey = useEmbedActions().update
  const [key, setKey] = useState('')
  const [pill, pillColor] = embedPill(e)
  const provider = e.providers.find((p) => p.id === e.provider)
  const paused = e.has_key && e.state === 'paused'
  // The new choice shows at once, while the server saves it.
  const shownProvider = providerM.isPending && providerM.variables?.provider != null ? providerM.variables.provider : e.provider
  const shownModel = modelM.isPending && modelM.variables?.model != null ? modelM.variables.model : e.model
  const providerStatus = useSaveState(providerM)
  const modelStatus = useSaveState(modelM)
  /** The selects show their message below them; "Remove key" has no room for one. */
  const save = (m: typeof update, patch: Parameters<typeof update.mutate>[0], done?: string, inline = false) =>
    m
      .mutateAsync(patch)
      .then(() => {
        test.reset()
        if (done) toast.success(done)
      })
      .catch((err) => !inline && showError(err))

  function pickProvider(id: string) {
    const next = id === 'off' ? '' : id
    if (next === e.provider) return
    const lose = e.has_key || e.embedded > 0
    const ask = next === '' ? 'Turn off the embeddings? The saved key and the embeddings of all cases are removed.' : 'Change the provider? The saved key and the embeddings of all cases are removed.'
    if (lose && !confirm(ask)) return
    setKey('')
    save(providerM, { provider: next }, undefined, true)
  }
  function pickModel(id: string) {
    if (id === e.model) return
    if (e.embedded > 0 && !confirm(`Change the model? testgem makes the embeddings of all ${e.total} cases again.`)) return
    save(modelM, { model: id }, undefined, true)
  }
  function saveKey(ev: FormEvent) {
    ev.preventDefault()
    update.mutate({ api_key: key.trim() }, { onSuccess: () => { setKey(''); test.mutate(undefined, { onError: (err) => showError(err) }) }, onError: (err) => showError(err) })
  }

  const done = e.embedded === e.total
  const progress = e.total === 0 ? 'No cases yet' : done ? `All ${e.total} cases ready` : `${e.embedded} of ${e.total} cases ready`
  const pct = e.total === 0 ? 0 : Math.round((e.embedded / e.total) * 100)

  return (
    <Card title="Embeddings" text="Lets the AI find similar cases." aside={<Pill className={pillColor}>{pill}</Pill>}>
      {e.provider && !e.database_ready && (
        <p role="status" className="rounded-lg border border-blue-line bg-blue-faint px-3.5 py-3 text-[13px]">
          The database has no pgvector extension. Add it, then restart testgem.
        </p>
      )}
      <div className="grid gap-4 sm:grid-cols-2">
        <SelectField id="embed-provider" label="Provider" status={providerStatus} error={providerM.isError ? errorText(providerM.error) : undefined}>
          <Select value={shownProvider || 'off'} onValueChange={pickProvider} disabled={modelM.isPending || removeKey.isPending}>
            <SelectTrigger id="embed-provider" className="w-full">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="off">Off</SelectItem>
              {e.providers.map((p) => (
                <SelectItem key={p.id} value={p.id}>
                  {p.name}
                  {p.id === 'voyage' && ' (recommended)'}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </SelectField>
        {provider && (
          <SelectField id="embed-model" label="Model" status={modelStatus} error={modelM.isError ? errorText(modelM.error) : undefined}>
            <Select value={shownModel} onValueChange={pickModel} disabled={providerM.isPending}>
              <SelectTrigger id="embed-model" className="w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {provider.models.map((m) => (
                  <SelectItem key={m.id} value={m.id}>
                    {m.name} · ${m.per_million_usd.toFixed(2)} / 1M tokens
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </SelectField>
        )}
      </div>
      {provider && (
        <>
          <form onSubmit={saveKey}>
            <Field id="embed-key" label="API key" hint={e.has_key ? `Saved key ends with ${e.key_hint}.` : undefined}>
              <div className="flex flex-wrap gap-2">
                <Input
                  id="embed-key"
                  type="password"
                  autoComplete="off"
                  placeholder={e.provider === 'google' ? 'AIza…' : 'pa-…'}
                  aria-invalid={paused || undefined}
                  className="max-w-md flex-1 font-mono"
                  value={key}
                  onChange={(ev) => setKey(ev.target.value)}
                />
                <Button type="submit" loading={update.isPending} disabled={key.trim() === ''}>
                  Save key
                </Button>
              </div>
            </Field>
          </form>
          {paused && (
            <div role="alert" className="flex flex-wrap items-center gap-3 rounded-lg border border-amber/40 bg-amber-soft px-3.5 py-3 text-amber">
              <span className="flex min-w-0 flex-[1_1_260px] flex-col gap-0.5">
                <b className="text-sm font-semibold">{e.reason.startsWith(refusedEach) ? 'The provider refused the texts' : 'The key does not work'}</b>
                <code className="font-mono text-xs break-words">{e.reason.replace(refusedEach, '')}</code>
              </span>
              <Button variant="outline" size="sm" loading={test.isPending} onClick={() => test.mutate(undefined, { onError: (err) => showError(err) })}>
                Test key
              </Button>
            </div>
          )}
          {e.has_key && !paused && (
            <>
              {e.database_ready && (
                <div className="flex max-w-lg flex-col gap-1.5">
                  <span className="text-[13px]">{progress}</span>
                  <span role="img" aria-label={progress} className="flex h-1.5 overflow-hidden rounded-full bg-track">
                    <span className="bg-blue transition-[width]" style={{ width: `${pct}%` }} />
                  </span>
                  {e.state === 'delayed' && <span className="text-xs text-amber">Provider busy. testgem tries again soon.</span>}
                  {e.refused > 0 && (
                    <span className="text-xs text-amber">
                      {e.refused} {e.refused === 1 ? 'case' : 'cases'} refused
                      {e.reason.startsWith(refusedOne) && (
                        <>
                          : <code className="font-mono">{e.reason.slice(refusedOne.length)}</code>
                        </>
                      )}
                    </span>
                  )}
                </div>
              )}
              <div className="flex flex-wrap items-center gap-3">
                <Button variant="outline" loading={test.isPending} onClick={() => test.mutate(undefined, { onError: (err) => showError(err) })}>
                  Test key
                </Button>
                {test.data && <span className={cn('text-[13px]', test.data.ok ? 'text-green' : 'text-red')}>{test.data.message}</span>}
                <span className="flex-1" />
                <Button
                  variant="ghost"
                  className="text-red hover:text-red"
                  loading={removeKey.isPending}
                  onClick={() => confirm('Remove the embedding key? The search for similar cases stops until you add a key again.') && save(removeKey, { api_key: '' }, 'The key is removed')}
                >
                  Remove key
                </Button>
              </div>
            </>
          )}
        </>
      )}
    </Card>
  )
}

/** A model select that saves at once, with its own request. */
function ModelSelect(props: {
  id: string
  label: string
  hint?: string
  value: string
  models: AISettings['models']
  inherit?: boolean
  disabled?: boolean
  m: AIUpdate
  patch: (model: string) => Partial<AISettingsUpdate>
  /** The model of this select in a change that the server saves now. */
  sent: (v: Partial<AISettingsUpdate>) => string | null | undefined
}) {
  const { m } = props
  const status = useSaveState(m)
  const sent = m.isPending && m.variables ? props.sent(m.variables) : undefined
  const value = sent ?? props.value
  return (
    <SelectField id={props.id} label={props.label} hint={props.hint} status={status} error={m.isError ? errorText(m.error) : undefined}>
      <Select value={value || 'default'} disabled={props.disabled} onValueChange={(v) => m.mutate(props.patch(v === 'default' ? '' : v))}>
        <SelectTrigger id={props.id} className="w-full">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {props.inherit && <SelectItem value="default">Same as the default</SelectItem>}
          {props.models.map((x) => (
            <SelectItem key={x.id} value={x.id}>
              {x.name}
              {x.recommended && ' (recommended)'}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </SelectField>
  )
}

// ---- Integrations ----------------------------------------------------------

const githubText = 'testgem reads issues to draft cases, reads the test code to see when a case no longer matches it, and files bugs from failed runs.'

function IntegrationsPanel() {
  const gh = useGitHubSettings()
  return (
    <div className="flex max-w-3xl flex-col gap-5 px-6 py-6 sm:px-9">
      {gh.data ? (
        <GitHubCard s={gh.data} />
      ) : (
        // While the settings load, the card keeps its title and shows gray bars, never "not connected".
        <Card title="GitHub" text={githubText}>
          {gh.isError ? <p className="text-[13px] text-red">{errorText(gh.error)}</p> : <SkeletonLines lines={3} label="Loading the GitHub settings" />}
        </Card>
      )}
    </div>
  )
}

function GitHubCard({ s }: { s: GitHubSettings }) {
  const update = useUpdateGitHub()
  // "Disconnect" has its own request, so "Save token" does not show a wait for it.
  const disconnect = useUpdateGitHub()
  const test = useTestGitHub()
  const [token, setToken] = useState('')
  const error = update.error instanceof ApiError ? update.error.message : undefined
  // A project whose address is not a repository waits for a new address, not for GitHub: its own page says so.
  const projects = s.projects.filter((p) => p.state !== 'bad_address')
  const unseen = projects.filter((p) => p.state === 'unseen')
  const [pillText, pillClass] = !s.has_token
    ? ['Not connected', 'bg-accent text-ink-soft']
    : s.refused
      ? ['Token refused', 'bg-amber-soft text-amber']
      : [`Connected as ${s.login}`, 'bg-green-soft text-green']

  function testToken() {
    test.mutateAsync().then(
      (r) => (r.refused ? showError('GitHub still refuses the token.') : toast.success('The token works.')),
      (err) => showError(err),
    )
  }

  function submit(e: FormEvent) {
    e.preventDefault()
    update.mutate({ token: token.trim() }, { onSuccess: (r) => { setToken(''); toast.success(`Connected as ${r.login}`) } })
  }

  return (
    <Card title="GitHub" text={githubText} aside={<Pill className={pillClass}>{pillText}</Pill>}>
      {s.has_token && s.refused && (
        <div role="alert" className="flex flex-wrap items-center gap-3 rounded-lg border border-amber/40 bg-amber-soft px-3.5 py-3 text-amber">
          <span className="flex min-w-0 flex-[1_1_260px] flex-col gap-1">
            <b className="text-sm font-semibold">{s.refused_at ? `GitHub refused the token on ${formatDateTime(s.refused_at)}` : 'GitHub refused the token'}</b>
            <span className="text-[13px] leading-normal">
              The sync of issues and test code stopped
              {projects.length > 0 && ` in ${projects.length} ${projects.length === 1 ? 'project' : 'projects'}`}. Paste a new token, or test this one again.
            </span>
            {s.reason && <code className="font-mono text-xs break-words">{s.reason}</code>}
          </span>
          <Button variant="outline" size="sm" loading={test.isPending} onClick={testToken}>
            Test token
          </Button>
        </div>
      )}
      <form onSubmit={submit} className="flex flex-col gap-2">
        <Field
          id="ghtoken"
          label="Personal access token"
          error={error}
          hint={s.has_token ? `A token is saved (it ends with ${s.token_hint}). Paste a new token to replace it.` : 'testgem tests the token before it saves it. The token is stored encrypted.'}
        >
          <div className="flex flex-wrap gap-2">
            <Input id="ghtoken" type="password" autoComplete="off" placeholder="github_pat_…" className="max-w-md flex-1" value={token} onChange={(e) => setToken(e.target.value)} />
            <Button type="submit" loading={update.isPending} disabled={token.trim() === '' || disconnect.isPending}>
              Save token
            </Button>
          </div>
        </Field>
      </form>
      <div className="rounded-lg bg-muted px-3 py-2.5 text-[13px] leading-relaxed text-ink-soft">
        <b className="font-semibold">How to make the token:</b> on GitHub, open Settings › Developer settings › Fine-grained tokens. Give it access to the repositories of your testgem projects, with these
        repository permissions: <b className="font-semibold">Contents: Read</b> and <b className="font-semibold">Issues: Read and write</b> (write is only for "file a bug"; use Read if you do not want that).
      </div>
      <p className="text-[13px] text-muted-foreground">
        Each project names its repository in its own settings. The token is the access of one person: when that person leaves, replace the token.
      </p>
      {!s.has_token && projects.length > 0 && (
        <p className="flex items-start gap-2 text-[13px] leading-normal text-amber">
          <TriangleAlert className="mt-0.5 size-4 shrink-0" aria-hidden />
          <span>
            {projects.length === 1 ? '1 project names a repository and waits for GitHub: ' : `${projects.length} projects name a repository and wait for GitHub: `}
            {projects.map((p) => p.name).join(', ')}.
          </span>
        </p>
      )}
      {s.has_token && !s.refused && unseen.length > 0 && (
        <div role="status" className="flex flex-col gap-2.5 rounded-lg border border-amber/40 bg-amber-soft px-3.5 py-3 text-amber">
          <span className="flex flex-col gap-0.5">
            <b className="text-sm font-semibold">
              The token cannot see {unseen.length} {unseen.length === 1 ? 'repository' : 'repositories'}
            </b>
            <span className="text-[13px] leading-normal">Give the token access on GitHub, or check the address in the project settings.</span>
          </span>
          <ul aria-label="Repositories that the token cannot see" className="flex flex-col border-t border-amber/30">
            {unseen.map((p) => (
              <li key={p.key} className="flex flex-wrap items-center gap-x-3 gap-y-1 border-b border-amber/20 py-2 text-[13px] last:border-b-0 last:pb-0">
                <span className="font-semibold text-foreground">{p.name}</span>
                <span className="min-w-0 flex-[1_1_200px] font-mono text-xs break-all text-ink-soft">{p.repo}</span>
                <Link to={`/p/${p.key}/settings`} className="font-medium whitespace-nowrap text-blue hover:underline">
                  Project settings
                </Link>
              </li>
            ))}
          </ul>
        </div>
      )}
      {s.has_token && (
        <div>
          <Button
            variant="ghost"
            className="text-red hover:text-red"
            loading={disconnect.isPending}
            disabled={update.isPending}
            onClick={() =>
              confirm('Disconnect GitHub? The sync of issues and code stops.') &&
              disconnect
                .mutateAsync({ token: '' })
                .then(() => toast.success('Disconnected'))
                .catch((err) => showError(err))
            }
          >
            Disconnect
          </Button>
        </div>
      )}
    </Card>
  )
}
