import { Folder as FolderIcon, MoreHorizontal, Plus, Repeat2, Trash2 } from 'lucide-react'
import { type FormEvent, useState } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router'
import { toast } from 'sonner'

import { errorText } from '@/api/client'
import { canManage, canWrite, useFolderActions, useFolders, useMe, useProject, useDeleteShared, useSaveShared, useShared, useSharedList, useSharedMore, useSharedUsage, useSharedVersion, useSharedVersions } from '@/api/hooks'
import type { Folder, SharedContent, SharedParam, SharedStep, SharedVersion } from '@/api/types'
import { Empty, PageBar } from '@/components/AppShell'
import { NameDialog } from '@/components/NameDialog'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Input } from '@/components/ui/input'
import { cn } from '@/lib/utils'
import { ago, folderPath } from '@/lib/helpers'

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
  const folders = useFolders(key, 'shared')
  const folderActions = useFolderActions(key)
  const [search, setSearch] = useSearchParams()
  const [text, setText] = useState('')
  const [folderDialog, setFolderDialog] = useState<{ mode: 'new' } | { mode: 'rename'; folder: Folder } | null>(null)
  // "": all shared steps. "none": the ones with no folder. Else the ID of a folder.
  const folder = search.get('folder') ?? ''
  const pickFolder = (id: string) => setSearch(id ? { folder: id } : {}, { replace: true })
  const inFolder = (id: number | null) => (folder === '' ? true : folder === 'none' ? id === null : String(id) === folder)
  const shown = (list.data ?? []).filter(
    (x) => inFolder(x.folder_id) && (text === '' || `${x.title} ${key}-S${x.number}`.toLowerCase().includes(text.toLowerCase())),
  )
  const q = folder ? `?folder=${folder}` : ''

  return (
    <>
      <PageBar crumbs={[<Link key="c1" to="/">Projects</Link>, <b key="c2" className="font-semibold text-foreground">{project.data?.name ?? key}</b>, 'Shared steps']}>
        {canWrite(me) && (
          <Button asChild>
            <Link to={`/p/${key}/shared/new${q}`}>New shared step</Link>
          </Button>
        )}
      </PageBar>

      <div className="flex min-h-0 flex-1 flex-wrap">
        <aside aria-label="Folders of shared steps" className="flex flex-[0_1_200px] flex-col gap-0.5 border-r px-3 py-4 text-[13px]">
          <FolderButton active={folder === ''} onClick={() => pickFolder('')} name="All shared steps" count={list.data?.length} />
          <div className="mt-4 flex items-center justify-between px-2 pb-1 text-[11px] font-semibold tracking-wider text-muted-foreground">
            FOLDERS
            {canWrite(me) && (
              <button type="button" aria-label="New folder" className="flex size-6 items-center justify-center rounded hover:bg-accent" onClick={() => setFolderDialog({ mode: 'new' })}>
                <Plus className="size-4" aria-hidden />
              </button>
            )}
          </div>
          {folders.data?.length === 0 && <p className="px-2 py-1 text-muted-foreground">No folders yet.</p>}
          {folders.data?.map((f) => (
            <FolderButton
              key={f.id}
              active={folder === String(f.id)}
              onClick={() => pickFolder(String(f.id))}
              name={f.name}
              count={list.data?.filter((x) => x.folder_id === f.id).length}
              menu={
                canWrite(me) && (
                  <DropdownMenu>
                    <DropdownMenuTrigger asChild>
                      <button type="button" aria-label={`Actions for folder ${f.name}`} className="flex size-6 items-center justify-center rounded opacity-0 group-hover:opacity-100 hover:bg-background focus-visible:opacity-100 data-[state=open]:opacity-100">
                        <MoreHorizontal className="size-4" aria-hidden />
                      </button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align="start">
                      <DropdownMenuItem onSelect={() => setFolderDialog({ mode: 'rename', folder: f })}>Rename</DropdownMenuItem>
                      <DropdownMenuItem
                        variant="destructive"
                        onSelect={() => {
                          if (confirm(`Delete the folder "${f.name}"? Its shared steps stay in the project, with no folder.`)) {
                            folderActions.remove.mutate(f.id)
                            if (String(f.id) === folder) pickFolder('')
                          }
                        }}
                      >
                        Delete folder
                      </DropdownMenuItem>
                    </DropdownMenuContent>
                  </DropdownMenu>
                )
              }
            />
          ))}
          <FolderButton active={folder === 'none'} onClick={() => pickFolder('none')} name="No folder" count={list.data?.filter((x) => x.folder_id === null).length} />
        </aside>

        <aside aria-label="Shared steps" className="flex flex-[0_1_320px] flex-col border-r">
          <div className="border-b p-3">
            <Input type="search" aria-label="Search shared steps" placeholder="Search shared steps" className="h-[34px]" value={text} onChange={(e) => setText(e.target.value)} />
          </div>
          {list.data?.length === 0 && !isNew && (
            <p className="p-5 text-[13px] text-muted-foreground">No shared steps yet.</p>
          )}
          {list.data && list.data.length > 0 && shown.length === 0 && (
            <p className="p-5 text-[13px] text-muted-foreground">{text ? 'No shared steps match the search.' : 'No shared steps in this folder.'}</p>
          )}
          {shown.map((x) => (
            <Link
              key={x.number}
              to={`/p/${key}/shared/${x.number}${q}`}
              aria-current={x.number === number}
              className={cn('flex flex-col gap-0.5 border-b border-line-soft px-5 py-3 hover:bg-surface-soft', x.number === number && 'bg-sidebar-accent hover:bg-sidebar-accent')}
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
            <SharedForm key="new" projectKey={key} saved={null} readOnly={false} folders={folders.data ?? []} startFolder={Number(folder) || null} />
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
            <SharedForm key={`${number}-${current.data.version}`} projectKey={key} saved={current.data} readOnly={!canWrite(me)} folders={folders.data ?? []} startFolder={null} />
          ) : null}
        </section>
      </div>
      {folderDialog?.mode === 'new' && (
        <NameDialog
          title="New folder"
          label="Folder name"
          action="Create folder"
          onClose={() => setFolderDialog(null)}
          onSubmit={(name) => folderActions.create.mutateAsync({ name, parent_id: null, kind: 'shared' })}
        />
      )}
      {folderDialog?.mode === 'rename' && (
        <NameDialog
          title="Rename folder"
          label="Folder name"
          initial={folderDialog.folder.name}
          action="Rename"
          onClose={() => setFolderDialog(null)}
          onSubmit={(name) => folderActions.rename.mutateAsync({ id: folderDialog.folder.id, name, kind: 'shared' })}
        />
      )}
    </>
  )
}

function FolderButton(props: { active: boolean; onClick: () => void; name: string; count?: number; menu?: React.ReactNode }) {
  return (
    <div className={cn('group flex h-[30px] items-center rounded-[7px] pr-1 pl-2', props.active ? 'bg-sidebar-accent font-semibold text-foreground' : 'text-ink-soft hover:bg-accent/60')}>
      <button type="button" onClick={props.onClick} aria-current={props.active} className="flex h-full min-w-0 flex-1 items-center gap-2 text-left">
        <FolderIcon className="size-3.5 shrink-0" aria-hidden />
        <span className="flex-1 truncate">{props.name}</span>
      </button>
      {props.menu}
      {props.count !== undefined && <span className="px-1 text-xs font-normal text-muted-foreground">{props.count}</span>}
    </div>
  )
}

function SharedForm(props: { projectKey: string; saved: SharedStep | null; readOnly: boolean; folders: Folder[]; startFolder: number | null }) {
  const { projectKey: key, saved, readOnly } = props
  const me = useMe()
  const navigate = useNavigate()
  const save = useSaveShared(key)
  const more = useSharedMore(key)
  const [folderId, setFolderId] = useState<number | null>(saved ? saved.folder_id : props.startFolder)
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
      saved ? { number: saved.number, base_version: saved.version, ...draft } : { number: null, folder_id: folderId, ...draft },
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
        <span className="rounded bg-muted px-2 py-0.5 font-mono text-ink-soft">{saved ? `${key}-S${saved.number}` : 'New shared step'}</span>
        {saved && (
          <span>
            Version {saved.version} · saved {ago(saved.updated_at)} · used in {saved.used_in} {saved.used_in === 1 ? 'case' : 'cases'}
          </span>
        )}
        <span className="flex-1" />
        <Select
          value={folderId === null ? 'none' : String(folderId)}
          disabled={readOnly}
          onValueChange={(v) => {
            const next = v === 'none' ? null : Number(v)
            setFolderId(next)
            // A move is not a version of the shared step. It is saved at once.
            if (saved) more.move.mutate({ number: saved.number, folder: next }, { onSuccess: () => toast.success('Moved'), onError: (err) => toast.error(errorText(err)) })
          }}
        >
          <SelectTrigger size="sm" aria-label="Folder" className="w-44 text-foreground">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="none">No folder</SelectItem>
            {props.folders.map((f) => (
              <SelectItem key={f.id} value={String(f.id)}>
                {folderPath(props.folders, f.id)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        {saved && !readOnly && (
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button type="button" variant="outline" size="icon" aria-label="More actions">
                <MoreHorizontal aria-hidden />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuItem
                onSelect={() =>
                  more.duplicate.mutate(saved.number, {
                    onSuccess: (x) => {
                      toast.success(`Made the copy ${key}-S${x.number}`)
                      navigate(`/p/${key}/shared/${x.number}`)
                    },
                    onError: (err) => toast.error(errorText(err)),
                  })
                }
              >
                Duplicate
              </DropdownMenuItem>
              {canManage(me) && (
                <DropdownMenuItem
                  onSelect={() => {
                    const n = saved.used_in
                    if (
                      !window.confirm(
                        `Convert "${saved.title}" back to steps? ${n === 0 ? 'No case uses it.' : `${n} ${n === 1 ? 'case gets' : 'cases get'} the steps written out, as a new version.`} The shared step goes away.`,
                      )
                    )
                      return
                    more.inline
                      .mutateAsync(saved.number)
                      .then((res) => {
                        toast.success(`Wrote the steps out in ${res.cases} ${res.cases === 1 ? 'case' : 'cases'}`)
                        navigate(`/p/${key}/shared`)
                      })
                      .catch((err) => toast.error(errorText(err)))
                  }}
                >
                  Convert back to steps
                </DropdownMenuItem>
              )}
            </DropdownMenuContent>
          </DropdownMenu>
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
        <div className="hidden grid-cols-[44px_1fr_1fr_44px] border-b bg-surface-soft text-xs font-semibold text-muted-foreground sm:grid [&>span]:px-3 [&>span]:py-2.5">
          <span>#</span>
          <span>Action</span>
          <span>Expected result</span>
          <span />
        </div>
        {draft.steps.map((st, i) => (
          <div key={i} className="grid grid-cols-[44px_1fr] items-start border-b border-line-soft last:border-b-0 sm:grid-cols-[44px_1fr_1fr_44px]">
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
      {saved && <SharedHistory projectKey={key} shared={saved} canRestore={!readOnly} />}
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

function SharedHistory({ projectKey, shared, canRestore }: { projectKey: string; shared: SharedStep; canRestore: boolean }) {
  const number = shared.number
  const versions = useSharedVersions(projectKey, number)
  const { restore } = useSharedMore(projectKey)
  const [comparing, setComparing] = useState<SharedVersion | null>(null)
  return (
    <section className="flex flex-col gap-2">
      <h2 className="text-[11px] font-semibold tracking-wider text-muted-foreground uppercase">History · {versions.data?.length ?? 0}</h2>
      <ol aria-label="Versions" className="flex flex-col">
        {versions.data?.map((v) => (
          <li key={v.version} className="flex flex-wrap items-baseline gap-x-3 gap-y-1 border-b border-line-soft py-2 text-sm last:border-b-0">
            <span className="w-8 font-mono text-xs text-muted-foreground">v{v.version}</span>
            <span className="font-medium">{v.summary}</span>
            <span className="flex-1 text-[13px] text-muted-foreground">
              {v.by_ai ? 'AI' : (v.author?.name ?? 'A removed member')} · {ago(v.created_at)} · {v.step_count} {v.step_count === 1 ? 'step' : 'steps'}
              {v.current && ' · current'}
            </span>
            {!v.current && (
              <span className="flex gap-1.5">
                <Button type="button" variant="outline" size="sm" aria-label={`Compare version ${v.version} with the current version`} onClick={() => setComparing(v)}>
                  Compare
                </Button>
                {canRestore && (
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    aria-label={`Restore version ${v.version}`}
                    disabled={restore.isPending}
                    onClick={() => {
                      const n = shared.used_in
                      if (!window.confirm(`Restore version ${v.version}? It becomes version ${shared.version + 1}.${n > 0 ? ` ${n} ${n === 1 ? 'case changes' : 'cases change'} with it.` : ''}`)) return
                      restore.mutate({ number, version: v.version }, { onSuccess: (x) => toast.success(`Restored as version ${x.version}`), onError: (err) => toast.error(errorText(err)) })
                    }}
                  >
                    Restore
                  </Button>
                )}
              </span>
            )}
          </li>
        ))}
      </ol>
      {comparing && <Compare projectKey={projectKey} shared={shared} version={comparing.version} onClose={() => setComparing(null)} />}
    </section>
  )
}

/** An old version of a shared step next to the current one. A line that differs has a mark. */
function Compare(props: { projectKey: string; shared: SharedStep; version: number; onClose: () => void }) {
  const old = useSharedVersion(props.projectKey, props.shared.number, props.version)
  const cur = props.shared
  const lines = Math.max(old.data?.steps.length ?? 0, cur.steps.length)
  const text = (s?: { action: string; expected: string }) => (s ? [s.action, s.expected] : ['', ''])
  return (
    <Dialog open onOpenChange={(open) => !open && props.onClose()}>
      <DialogContent className="sm:max-w-3xl">
        <DialogHeader>
          <DialogTitle>
            Version {props.version} and version {cur.version}
          </DialogTitle>
          <DialogDescription>The old version is on the left. The current version is on the right. A step that is different has a yellow mark.</DialogDescription>
        </DialogHeader>
        {old.isError && <p className="text-[13px] text-red">{errorText(old.error)}</p>}
        {old.data && (
          <div className="flex max-h-[60vh] flex-col gap-3 overflow-y-auto text-sm">
            {old.data.title !== cur.title && (
              <p className="rounded-lg bg-amber-soft px-3 py-2 text-[13px] text-amber">
                Title: "{old.data.title}" became "{cur.title}".
              </p>
            )}
            <table aria-label="Steps of the two versions" className="w-full border-collapse">
              <thead>
                <tr className="border-b text-left text-xs text-muted-foreground [&>th]:px-2 [&>th]:py-1.5 [&>th]:font-semibold">
                  <th className="w-8">#</th>
                  <th>Version {props.version}</th>
                  <th>Version {cur.version} (current)</th>
                </tr>
              </thead>
              <tbody>
                {Array.from({ length: lines }, (_, i) => {
                  const [oa, oe] = text(old.data.steps[i])
                  const [ca, ce] = text(cur.steps[i])
                  const changed = oa !== ca || oe !== ce
                  return (
                    <tr key={i} aria-label={`Step ${i + 1}${changed ? ', changed' : ', the same'}`} className={cn('border-b border-line-soft align-top [&>td]:px-2 [&>td]:py-2', changed && 'bg-amber-soft/60')}>
                      <td className="text-[13px] text-muted-foreground">{i + 1}</td>
                      {[
                        [oa, oe],
                        [ca, ce],
                      ].map(([a, e], side) => (
                        <td key={side}>
                          {a || e ? (
                            <>
                              <p>{a}</p>
                              {e && <p className="text-[13px] text-muted-foreground">Expected: {e}</p>}
                            </>
                          ) : (
                            <span className="text-[13px] text-muted-foreground">No step</span>
                          )}
                        </td>
                      ))}
                    </tr>
                  )
                })}
              </tbody>
            </table>
            {JSON.stringify(old.data.params) !== JSON.stringify(cur.params) && (
              <p className="rounded-lg bg-amber-soft px-3 py-2 text-[13px] text-amber">The parameters or their defaults are different.</p>
            )}
          </div>
        )}
        <DialogFooter>
          <Button type="button" variant="outline" onClick={props.onClose}>
            Close
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
