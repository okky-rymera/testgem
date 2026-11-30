import { Repeat2, Trash2 } from 'lucide-react'
import { type FormEvent, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router'
import { toast } from 'sonner'

import { errorText } from '@/api/client'
import { canWrite, useMe, useProject, useDeleteShared, useSaveShared, useShared, useSharedList, useSharedUsage, useSharedVersions } from '@/api/hooks'
import type { SharedContent, SharedParam, SharedStep } from '@/api/types'
import { Empty, PageBar } from '@/components/AppShell'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { cn } from '@/lib/utils'
import { ago } from '@/lib/helpers'

import { GrowText, IconButton } from './case-editor/Steps'

const blank: SharedContent = { title: '', owner_id: null, steps: [{ action: '', expected: '' }], params: [] }

export function SharedSteps() {
  const { key = '', number: numberParam } = useParams()
  const isNew = numberParam === 'new'
  const number = numberParam && !isNew ? Number(numberParam) : null
  const me = useMe()
  const project = useProject(key)
  const list = useSharedList(key)
  const current = useShared(key, number)

  return (
    <>
      <PageBar crumbs={[<Link key="c1" to="/">Projects</Link>, <b key="c2" className="font-semibold text-foreground">{project.data?.name ?? key}</b>, 'Shared steps']}>
        {canWrite(me) && (
          <Button asChild>
            <Link to={`/p/${key}/shared/new`}>New shared step</Link>
          </Button>
        )}
      </PageBar>

      <div className="flex min-h-0 flex-1 flex-wrap">
        <aside aria-label="Shared steps" className="flex flex-[0_1_320px] flex-col border-r">
          {list.data?.length === 0 && !isNew && (
            <p className="p-5 text-[13px] text-muted-foreground">No shared steps yet.</p>
          )}
          {list.data?.map((x) => (
            <Link
              key={x.number}
              to={`/p/${key}/shared/${x.number}`}
              aria-current={x.number === number}
              className={cn('flex flex-col gap-0.5 border-b border-[#F0EFEA] px-5 py-3 hover:bg-[#FAFAF8]', x.number === number && 'bg-sidebar-accent hover:bg-sidebar-accent')}
            >
              <span className="text-sm font-medium">{x.title}</span>
              <span className="text-xs text-muted-foreground">
                <span className="font-mono">
                  {key}-S{x.number}
                </span>{' '}
                · {x.step_count} {x.step_count === 1 ? 'step' : 'steps'} · used in {x.used_in} {x.used_in === 1 ? 'case' : 'cases'}
              </span>
            </Link>
          ))}
        </aside>

        <section className="min-w-0 flex-[1_1_480px]">
          {isNew ? (
            <SharedForm key="new" projectKey={key} saved={null} readOnly={false} />
          ) : number === null ? (
            <Empty icon={<Repeat2 aria-hidden />} title="Shared steps">
              <p>
                A shared step is a list of steps that many test cases use, for example "Sign in". Change it in one
                place, and each case that uses it changes too.
              </p>
              {list.data && list.data.length > 0 && <p>Choose a shared step from the list.</p>}
            </Empty>
          ) : current.isError ? (
            <p className="p-6 text-sm text-red">{errorText(current.error)}</p>
          ) : current.data ? (
            <SharedForm key={`${number}-${current.data.version}`} projectKey={key} saved={current.data} readOnly={!canWrite(me)} />
          ) : null}
        </section>
      </div>
    </>
  )
}

function SharedForm(props: { projectKey: string; saved: SharedStep | null; readOnly: boolean }) {
  const { projectKey: key, saved, readOnly } = props
  const navigate = useNavigate()
  const save = useSaveShared(key)
  const usage = useSharedUsage(key, saved?.number ?? null)
  const remove = useDeleteShared(key)
  const start: SharedContent = saved
    ? { title: saved.title, owner_id: saved.owner_id, steps: saved.steps, params: saved.params }
    : blank
  const [draft, setDraft] = useState(start)
  const dirty = JSON.stringify(draft) !== JSON.stringify(start)
  const setStep = (i: number, patch: Partial<SharedContent['steps'][number]>) =>
    setDraft({ ...draft, steps: draft.steps.map((s, j) => (j === i ? { ...s, ...patch } : s)) })

  function submit(e: FormEvent) {
    e.preventDefault()
    save.mutate(
      saved ? { number: saved.number, base_version: saved.version, ...draft } : { number: null, folder_id: null, ...draft },
      {
        onSuccess: (x) => {
          toast.success(saved ? `Saved as version ${x.version}` : `Created ${key}-S${x.number}`)
          if (!saved) navigate(`/p/${key}/shared/${x.number}`, { replace: true })
        },
      },
    )
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-5 px-6 py-6 sm:px-8">
      <div className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
        <span className="rounded bg-[#F1F0EC] px-2 py-0.5 font-mono text-ink-soft">{saved ? `${key}-S${saved.number}` : 'New shared step'}</span>
        {saved && (
          <span>
            Version {saved.version} · saved {ago(saved.updated_at)} · used in {saved.used_in} {saved.used_in === 1 ? 'case' : 'cases'}
          </span>
        )}
      </div>
      <input
        aria-label="Title"
        placeholder="Title of the shared step"
        value={draft.title}
        disabled={readOnly}
        autoFocus={!saved}
        onChange={(e) => setDraft({ ...draft, title: e.target.value })}
        className="w-full rounded-md border border-transparent bg-transparent px-1 py-0.5 font-display text-2xl font-semibold tracking-tight placeholder:text-muted-foreground/60 hover:border-border focus:border-input focus:outline-2 focus:outline-ring/40 disabled:hover:border-transparent"
      />

      <div className="overflow-hidden rounded-xl border">
        <div className="hidden grid-cols-[44px_1fr_1fr_44px] border-b bg-[#FAFAF8] text-xs font-semibold text-muted-foreground sm:grid [&>span]:px-3 [&>span]:py-2.5">
          <span>#</span>
          <span>Action</span>
          <span>Expected result</span>
          <span />
        </div>
        {draft.steps.map((st, i) => (
          <div key={i} className="grid grid-cols-[44px_1fr] items-start border-b border-[#F0EFEA] last:border-b-0 sm:grid-cols-[44px_1fr_1fr_44px]">
            <span className="px-3 py-3.5 text-[13px] text-muted-foreground">{i + 1}</span>
            <div className="p-1.5">
              <GrowText aria-label={`Step ${i + 1} action`} placeholder="What to do" value={st.action} disabled={readOnly} onChange={(e) => setStep(i, { action: e.target.value })} />
            </div>
            <div className="col-start-2 p-1.5 sm:col-start-auto">
              <GrowText aria-label={`Step ${i + 1} expected result`} placeholder="What must happen" value={st.expected} disabled={readOnly} onChange={(e) => setStep(i, { expected: e.target.value })} />
            </div>
            {!readOnly && (
              <div className="col-start-2 flex justify-end p-2 text-muted-foreground sm:col-start-auto">
                <IconButton label={`Delete step ${i + 1}`} disabled={draft.steps.length === 1} onClick={() => setDraft({ ...draft, steps: draft.steps.filter((_, j) => j !== i) })}>
                  <Trash2 />
                </IconButton>
              </div>
            )}
          </div>
        ))}
      </div>

      {!readOnly && (
        <div className="flex flex-wrap items-center gap-2">
          <Button type="button" variant="outline" size="sm" onClick={() => setDraft({ ...draft, steps: [...draft.steps, { action: '', expected: '' }] })}>
            + Add step
          </Button>
          <span className="text-xs text-muted-foreground">
            Write <span className="font-mono">{'{name}'}</span> in a step. Each case fills it from its own test data.
          </span>
        </div>
      )}

      <SharedParams draft={draft} readOnly={readOnly} onChange={(params) => setDraft({ ...draft, params })} />

      {save.error && (
        <p role="alert" className="rounded-lg bg-red-soft px-3 py-2 text-[13px] text-red">
          {errorText(save.error)}
        </p>
      )}

      {!readOnly && (
        <div className="flex flex-wrap items-center gap-3 border-t pt-4">
          <Button type="submit" disabled={save.isPending || !dirty || draft.title.trim() === ''}>
            {saved ? `Save as version ${saved.version + 1}` : 'Create shared step'}
          </Button>
          {saved && (
            <Button
              type="button"
              variant="ghost"
              className="ml-auto text-red hover:text-red"
              disabled={remove.isPending}
              onClick={() => {
                if (!window.confirm(`Delete the shared step "${saved.title}"?`)) return
                // The promise is used, not the callbacks of mutate: when the list loads
                // again, this form goes away, and the callbacks of a form that is gone do not run.
                remove
                  .mutateAsync(saved.number)
                  .then(() => {
                    toast.success('The shared step is deleted')
                    navigate(`/p/${key}/shared`)
                  })
                  .catch((err) => toast.error(errorText(err)))
              }}
            >
              Delete
            </Button>
          )}
          {saved && dirty && saved.used_in > 0 && (
            <span className="text-[13px] text-amber">
              Saving updates {saved.used_in} {saved.used_in === 1 ? 'case' : 'cases'}.
            </span>
          )}
        </div>
      )}

      {saved && (
        <section className="flex flex-col gap-2">
          <h2 className="text-[11px] font-semibold tracking-wider text-muted-foreground uppercase">Used in · {saved.used_in}</h2>
          {usage.data?.length === 0 && <p className="text-[13px] text-muted-foreground">No test case uses this shared step yet. Open a case and choose "Insert shared steps".</p>}
          {usage.data?.map((c) => (
            <Link key={c.number} to={`/p/${key}/cases/${c.number}`} className="flex gap-3 text-sm hover:underline">
              <span className="font-mono text-xs leading-5 text-muted-foreground">
                {key}-{c.number}
              </span>
              {c.title}
            </Link>
          ))}
        </section>
      )}
      {saved && <SharedHistory projectKey={key} number={saved.number} />}
    </form>
  )
}

/** The {names} in the steps of a shared step, each with an optional default value. */
function SharedParams(props: { draft: SharedContent; readOnly: boolean; onChange: (params: SharedParam[]) => void }) {
  const names = [...new Set(props.draft.steps.flatMap((s) => [...(s.action + ' ' + s.expected).matchAll(/\{([a-z][a-z0-9_]*)\}/g)].map((m) => m[1])))]
  if (names.length === 0) return null
  const get = (key: string): SharedParam => props.draft.params.find((p) => p.key === key) ?? { key, type: 'text', options: [], default: '' }
  // Keep one entry for each name that the steps use, in the order of first use.
  const set = (key: string, patch: Partial<SharedParam>) => props.onChange(names.map((n) => (n === key ? { ...get(n), ...patch } : get(n))))
  return (
    <section className="flex flex-col gap-2">
      <h2 className="text-[11px] font-semibold tracking-wider text-muted-foreground uppercase">Parameters</h2>
      <p className="text-[13px] text-muted-foreground">Each case that uses this step fills these from its own test data. A value that a case leaves empty uses the default.</p>
      <div className="flex flex-col gap-2">
        {names.map((n) => {
          const p = get(n)
          return (
            <div key={n} className="flex flex-wrap items-center gap-2">
              <span className="w-40 truncate font-mono text-[13px]">{`{${n}}`}</span>
              <Input
                aria-label={`Default for ${n}`}
                placeholder="No default"
                type={p.type === 'secret' ? 'password' : 'text'}
                autoComplete="off"
                className="h-8 max-w-xs flex-1"
                value={p.default}
                disabled={props.readOnly}
                onChange={(e) => set(n, { default: e.target.value })}
              />
              <label className="flex items-center gap-1.5 text-[13px] text-ink-soft">
                <input type="checkbox" checked={p.type === 'secret'} disabled={props.readOnly} onChange={(e) => set(n, { type: e.target.checked ? 'secret' : 'text' })} />
                Secret
              </label>
            </div>
          )
        })}
      </div>
    </section>
  )
}

function SharedHistory({ projectKey, number }: { projectKey: string; number: number }) {
  const versions = useSharedVersions(projectKey, number)
  return (
    <section className="flex flex-col gap-2">
      <h2 className="text-[11px] font-semibold tracking-wider text-muted-foreground uppercase">History · {versions.data?.length ?? 0}</h2>
      <ol className="flex flex-col">
        {versions.data?.map((v) => (
          <li key={v.version} className="flex flex-wrap items-baseline gap-x-3 border-b border-[#F0EFEA] py-2 text-sm last:border-b-0">
            <span className="w-8 font-mono text-xs text-muted-foreground">v{v.version}</span>
            <span className="font-medium">{v.summary}</span>
            <span className="text-[13px] text-muted-foreground">
              {v.by_ai ? 'AI' : (v.author?.name ?? 'A removed member')} · {ago(v.created_at)} · {v.step_count} {v.step_count === 1 ? 'step' : 'steps'}
              {v.current && ' · current'}
            </span>
          </li>
        ))}
      </ol>
    </section>
  )
}
