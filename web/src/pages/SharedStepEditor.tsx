import { ChevronLeft, ChevronRight, Info, Lock, MoreHorizontal, Trash2 } from 'lucide-react'
import { type FormEvent, type ReactNode, useEffect, useState } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router'
import { toast } from 'sonner'

import { errorText } from '@/api/client'
import {
  canManage,
  canWrite,
  useDefinitions,
  useDeleteShared,
  useFolders,
  useMe,
  useProject,
  useSaveShared,
  useShared,
  useSharedList,
  useSharedMore,
  useSharedUsage,
  useSharedVersion,
  useSharedVersions,
} from '@/api/hooks'
import type { Folder, SharedContent, SharedParam, SharedStep, SharedSummary, SharedVersion } from '@/api/types'
import { PageBar } from '@/components/AppShell'
import { DragHandle, DropLine, MoveStatus } from '@/components/DragHandle'
import { CopyId } from '@/components/CopyId'
import { FolderPath } from '@/components/FolderPath'
import { TitleField } from '@/components/TitleField'
import { MentionProvider, ParamProvider, TextChips } from '@/components/Mentions'
import { Bar, SaveStatus, SkeletonCount, SkeletonLines, SkeletonList, SkeletonPage, SkeletonRows } from '@/components/Loading'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { ago, applyChange, caseId, folderPath, placeholders, resultColor, resultName, showError, useLastChangeWins, useSaveState } from '@/lib/helpers'
import { mentionOptions } from '@/lib/mentions'
import { moveItem, useReorder, withHandlers } from '@/lib/reorder'
import { cn } from '@/lib/utils'

import { GrowText, IconButton, ImageView } from './case-editor/Steps'
import { OpenImageButton, StepImageTool, StepNote } from '@/components/StepImages'
import { useStepImageEditing } from '@/lib/stepImages'

const blank: SharedContent = { title: '', owner_id: null, steps: [{ action: '', expected: '', image: null }], params: [] }

/** The page of one shared step (`/p/KEY/shared/n`), or of a new one (`/p/KEY/shared/new`). */
export function SharedStepEditor() {
  const { key = '', number: param } = useParams()
  const isNew = param === 'new'
  const number = isNew ? null : Number(param)
  const [search] = useSearchParams()
  const me = useMe()
  const project = useProject(key)
  const current = useShared(key, number)
  const folders = useFolders(key, 'shared')
  const list = useSharedList(key)
  const name = project.data?.name ?? key

  if (!isNew && !current.data) {
    return (
      <>
        <PageBar title="Shared steps" to={`/p/${key}/shared`}>
          {/* In the place of the buttons, so the bar keeps its height when the shared step comes. */}
          {!current.isError && <Bar className="h-9 w-24 rounded-md" />}
        </PageBar>
        {current.isError ? <p className="page-col p-6 text-sm text-red">{errorText(current.error)}</p> : <SkeletonPage label="Loading the shared step" tabs={3} />}
      </>
    )
  }
  const common = {
    projectKey: key,
    projectName: name,
    canEdit: canWrite(me),
    canConvert: canManage(me),
    folders: folders.data ?? [],
    foldersReady: folders.data !== undefined,
    list: list.data ?? [],
    startFolder: Number(search.get('folder')) || null,
  }
  if (isNew) return <SharedForm key="new" {...common} saved={null} />
  return <Loaded {...common} incoming={current.data!} />
}

/**
 * Holds the version that the form works from, as the case editor does. A newer
 * version from the server (another member saved) must not wipe what the person
 * typed. So the form moves to the newer version only when it has no changes.
 */
function Loaded(props: Omit<SharedFormProps, 'saved' | 'notice' | 'onDirty' | 'onSaved'> & { incoming: SharedStep }) {
  const { incoming, ...common } = props
  const [base, setBase] = useState(incoming)
  const [dirty, setDirty] = useState(false)
  const newer = incoming.number === base.number && incoming.version !== base.version
  if (incoming !== base && (!newer || !dirty)) {
    // The same version (a move to a folder), another shared step, or no changes to lose.
    const sameForm = incoming.number === base.number && incoming.version === base.version
    setBase(incoming)
    // A form that stays keeps its "has changes" state. A new form starts with no changes.
    if (!sameForm) setDirty(false)
  }
  return (
    <SharedForm
      // A new form for each shared step and each version that it works from.
      key={`${base.number}-${base.version}`}
      {...common}
      saved={base}
      onDirty={setDirty}
      onSaved={(x) => {
        setBase(x)
        setDirty(false)
      }}
      notice={
        newer &&
        dirty && (
          <div role="alert" className="border-b bg-amber-soft text-[13px] text-amber">
            <div className="page-col flex flex-wrap items-center gap-3 px-6 py-2.5">
              Another member saved version {incoming.version} of this shared step. You cannot save your changes on top of it.
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() => {
                  if (confirm(`Load version ${incoming.version}? Your changes that are not saved are lost.`)) {
                    setBase(incoming)
                    setDirty(false)
                  }
                }}
              >
                Load version {incoming.version}
              </Button>
            </div>
          </div>
        )
      }
    />
  )
}

type SharedFormProps = {
  projectKey: string
  projectName: string
  saved: SharedStep | null
  canEdit: boolean
  canConvert: boolean
  folders: Folder[]
  /** False while the folders load: the folder of the shared step is not known yet. */
  foldersReady: boolean
  list: SharedSummary[]
  startFolder: number | null
  /** The notice below the top bar: another member saved a newer version. */
  notice?: ReactNode
  /** Says if the form has changes that are not saved. */
  onDirty?: (dirty: boolean) => void
  /** After a save of this form, with the new version. */
  onSaved?: (x: SharedStep) => void
}

function SharedForm(props: SharedFormProps) {
  const { projectKey: key, saved, canEdit, folders } = props
  const navigate = useNavigate()
  const save = useSaveShared(key)
  const more = useSharedMore(key)
  const remove = useDeleteShared(key)
  const [search, setSearch] = useSearchParams()
  const [editing, setEditing] = useState(saved === null)
  const projectDefs = useDefinitions(key)
  const [folderId, setFolderId] = useState<number | null>(saved ? saved.folder_id : props.startFolder)
  const moveInOrder = useLastChangeWins(saved ? saved.folder_id : null)
  const start: SharedContent = saved ? { title: saved.title, owner_id: saved.owner_id, steps: saved.steps, params: saved.params } : blank
  const [draft, setDraft] = useState(start)
  const dirty = JSON.stringify(draft) !== JSON.stringify(start)
  const { onDirty } = props
  useEffect(() => onDirty?.(editing && dirty), [onDirty, editing, dirty])
  const img = useStepImageEditing({ projectKey: key, items: draft.steps, readOnly: !editing, onChange: (next) => setDraft((d) => ({ ...d, steps: applyChange(d.steps, next) })) })
  // A screenshot uploads to the place of its step, so the steps keep their places until it is done.
  const reorder = useReorder({
    count: draft.steps.length,
    disabled: !editing || img.anyUploading,
    name: (i) => `step ${i + 1}`,
    onMove: (from, to) => {
      img.clearProblems()
      setDraft((d) => ({ ...d, steps: moveItem(d.steps, from, to) }))
    },
  })
  const grips = editing && draft.steps.length > 1
  const setStep = (i: number, patch: Partial<SharedContent['steps'][number]>) =>
    setDraft({ ...draft, steps: draft.steps.map((s, j) => (j === i ? { ...s, ...patch } : s)) })
  const tab = saved ? (search.get('tab') ?? 'steps') : 'steps'
  const setTab = (t: string) => setSearch(t === 'steps' ? {} : { tab: t }, { replace: true })

  const id = saved ? `${key}-S${saved.number}` : 'New shared step'
  // The More menu closes at the click, so its button shows the spinner of the action that it started.
  const menuBusy = more.duplicate.isPending || more.inline.isPending || remove.isPending
  const moveStatus = useSaveState(more.move)
  // The name of the folder is not known until the folders came: a gray bar, never "No folder".
  const folderUnknown = folderId !== null && !props.foldersReady
  const folder = folders.find((f) => f.id === folderId)
  const summary = saved ? props.list.find((x) => x.number === saved.number) : undefined
  // The shared steps of the same folder, in the order of their numbers.
  const near = saved ? props.list.filter((x) => x.folder_id === saved.folder_id).sort((a, b) => a.number - b.number) : []
  const at = saved ? near.findIndex((x) => x.number === saved.number) : -1

  const cannotSave = img.anyUploading || (saved !== null && !dirty) || draft.title.trim() === ''

  function submit(e: FormEvent) {
    e.preventDefault()
    // Enter in the title saves from each tab. The save button, its spinner and the error are in the tab "Steps".
    if (!editing || cannotSave || save.isPending) return
    // The router changes the address (and so the tab) in a transition: a click on a tab just before the key press can
    // still be on its way, so `tab` can be the tab before it. Ask for "Steps" each time, so the error is in view.
    if (saved) setTab('steps')
    save.mutate(saved ? { number: saved.number, base_version: saved.version, ...draft } : { number: null, folder_id: folderId, ...draft }, {
      onSuccess: (x) => {
        toast.success(saved ? `Saved as version ${x.version}` : `Created ${key}-S${x.number}`)
        if (saved) props.onSaved?.(x)
        else navigate(`/p/${key}/shared/${x.number}`, { replace: true })
      },
    })
  }
  function cancel() {
    if (!saved) {
      navigate(`/p/${key}/shared${props.startFolder ? `?folder=${props.startFolder}` : ''}`)
      return
    }
    setDraft(start)
    save.reset()
    setEditing(false)
  }

  return (
    // A shared step is for many cases: its lines mention the definitions of the project only.
    <MentionProvider options={mentionOptions([], projectDefs.data)} ready={projectDefs.data !== undefined}>
      <form onSubmit={submit} className="flex min-h-0 flex-1 flex-col">
        <PageBar title="Shared steps" to={`/p/${key}/shared`} headingBelow={!editing}>
          {saved && canEdit && !editing && (
            <Button
              type="button"
              variant="outline"
              onClick={() => {
                setEditing(true)
                setTab('steps')
              }}
            >
              Edit
            </Button>
          )}
          {saved && canEdit && (
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button type="button" variant="outline" size="icon" aria-label="More actions" loading={menuBusy}>
                  <MoreHorizontal aria-hidden />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuItem
                  disabled={menuBusy}
                  onSelect={() =>
                    more.duplicate
                      .mutateAsync(saved.number)
                      .then((x) => {
                        toast.success(`Made the copy ${key}-S${x.number}`)
                        navigate(`/p/${key}/shared/${x.number}`)
                      })
                      .catch((err) => showError(err))
                  }
                >
                  Duplicate
                </DropdownMenuItem>
                {props.canConvert && (
                  <DropdownMenuItem
                    disabled={menuBusy}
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
                        .catch((err) => showError(err))
                    }}
                  >
                    Convert back to steps
                  </DropdownMenuItem>
                )}
                <DropdownMenuSeparator />
                <DropdownMenuItem
                  variant="destructive"
                  disabled={menuBusy}
                  onSelect={() => {
                    if (!window.confirm(`Delete the shared step "${saved.title}"?`)) return
                    // The promise is used, not the callbacks of mutate: when the list loads
                    // again, this page goes away, and the callbacks of a part that is gone do not run.
                    remove
                      .mutateAsync(saved.number)
                      .then(() => {
                        toast.success('The shared step is deleted')
                        navigate(`/p/${key}/shared`)
                      })
                      .catch((err) => showError(err))
                  }}
                >
                  Delete
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          )}
        </PageBar>
        {props.notice}

        <article className="page-col flex flex-col gap-5 px-6 py-6">
          <div className="flex flex-col gap-3">
            <div className="flex min-h-8 flex-wrap items-center gap-2">
              <FolderPath projectKey={key} folders={props.foldersReady ? folders : undefined} folderId={folderId} kind="shared">
                {saved ? <CopyId id={id} /> : <span className="px-2 py-0.5 font-mono text-xs text-ink-soft">{id}</span>}
              </FolderPath>
              {at >= 0 && (
                <nav aria-label="Shared steps of this folder" className="ml-auto flex shrink-0 items-center gap-1 text-[13px] text-muted-foreground print:hidden">
                  <span className="mr-1 whitespace-nowrap">
                    {at + 1} of {near.length}
                  </span>
                  <Neighbor projectKey={key} number={near[at - 1]?.number ?? null} label="Previous shared step">
                    <ChevronLeft aria-hidden />
                  </Neighbor>
                  <Neighbor projectKey={key} number={near[at + 1]?.number ?? null} label="Next shared step">
                    <ChevronRight aria-hidden />
                  </Neighbor>
                </nav>
              )}
            </div>
            {editing ? (
              <TitleField
                placeholder="Title of the shared step"
                value={draft.title}
                autoFocus={!saved}
                onValue={(title) => setDraft({ ...draft, title })}
                className="-mx-[9px] w-[calc(100%+18px)] rounded-lg border-input bg-card px-2 focus:border-ring focus:ring-3 focus:ring-ring/30 focus:outline-none"
              />
            ) : (
              <h1 className="-mx-[9px] border border-transparent px-2 py-0.5 font-display text-[26px] leading-tight font-semibold tracking-tight wrap-anywhere">{saved?.title}</h1>
            )}
            <div className="flex flex-wrap items-center gap-x-5 gap-y-2 text-[13px] text-muted-foreground">
              {saved && (
                <span className="flex flex-wrap items-center gap-2 text-xs">
                  <span className="rounded-full bg-blue-soft px-2 py-0.5 font-medium text-blue">
                    Used in {saved.used_in} {saved.used_in === 1 ? 'case' : 'cases'}
                  </span>
                  <span className="rounded-full bg-muted px-2 py-0.5 font-medium text-ink-soft">Version {saved.version}</span>
                </span>
              )}
              <span>
                Owner <strong className="font-semibold text-foreground">{saved?.owner?.name ?? 'No owner'}</strong>
              </span>
              {saved && (
                <span>
                  Updated {ago(saved.updated_at)}
                  {summary && ` by ${summary.by_ai ? 'the AI' : (summary.updated_by?.name ?? 'a removed member')}`}
                </span>
              )}
              {canEdit ? (
                <label className="flex flex-wrap items-center gap-2">
                  Folder
                  <Select
                    value={folderId === null ? 'none' : String(folderId)}
                    onValueChange={(v) => {
                      const next = v === 'none' ? null : Number(v)
                      setFolderId(next)
                      // A move is not a version of the shared step. It is saved at once. A failed move
                      // puts the folder back, so the menu and the path show where the step is.
                      // The message of a failed move shows next to the menu.
                      if (saved)
                        moveInOrder(next, more.move.mutateAsync({ number: saved.number, folder: next }), setFolderId)
                    }}
                  >
                    <SelectTrigger size="sm" aria-label="Folder" className="w-44 text-foreground">
                      <SelectValue>{folderUnknown ? <Bar className="w-24" /> : undefined}</SelectValue>
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value="none">No folder</SelectItem>
                      {folders.map((f) => (
                        <SelectItem key={f.id} value={String(f.id)}>
                          {folderPath(folders, f.id)}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                  {saved && <SaveStatus state={moveStatus} />}
                  {more.move.isError && <span className="text-red">{errorText(more.move.error)}</span>}
                </label>
              ) : (
                <span>
                  Folder <strong className="font-semibold text-foreground">{folderUnknown ? <SkeletonCount /> : (folder?.name ?? 'No folder')}</strong>
                </span>
              )}
            </div>
          </div>

          <Tabs value={tab} onValueChange={setTab}>
            {saved && (
              <TabsList>
                <TabsTrigger value="steps">Steps</TabsTrigger>
                <TabsTrigger value="used">Used in · {saved.used_in}</TabsTrigger>
                <TabsTrigger value="history">History · {saved.version}</TabsTrigger>
              </TabsList>
            )}

            <TabsContent value="steps" className="flex flex-col gap-5 pt-4">
              {/* In edit, each {name} of the steps is a parameter: green, with a card of its default. */}
              <ParamProvider
                value={
                  editing
                    ? {
                        kind: 'shared',
                        params: sharedParamList(draft),
                        rows: [],
                        editable: true,
                        onShow: (key) => document.querySelector<HTMLElement>(`input[aria-label="Default for ${key}"]`)?.focus(),
                        onAdd: () => {},
                      }
                    : null
                }
              >
                {editing ? (
                  <SharedParams draft={draft} onChange={(params) => setDraft({ ...draft, params })} />
                ) : (
                  saved && saved.params.length > 0 && <ParamSummary params={saved.params} canEdit={canEdit} onEdit={() => setEditing(true)} />
                )}

                <div className="overflow-hidden rounded-xl border">
                  <div className={cn('hidden border-b bg-surface-soft text-xs font-semibold text-muted-foreground sm:grid [&>span]:px-3 [&>span]:py-2.5', editing ? 'grid-cols-[60px_1fr_1fr_76px]' : 'grid-cols-[44px_1fr_1fr_44px]')}>
                    {/* The number of a step in edit is after its handle. */}
                    <span className={cn(editing && 'pl-9!')}>#</span>
                    <span>Action</span>
                    <span>Expected result</span>
                    <span />
                  </div>
                  {(editing ? draft.steps : (saved?.steps ?? [])).map((st, i) =>
                    editing ? (
                      <div
                        key={i}
                        role="group"
                        aria-label={`Step ${i + 1}`}
                        {...withHandlers(img.dropProps(i), reorder.itemProps(i))}
                        className={cn(
                          'group/step relative grid grid-cols-[60px_1fr] items-start border-b border-line-soft last:border-b-0 sm:grid-cols-[60px_1fr_1fr_76px]',
                          img.dropAt === i && 'rounded-[10px] bg-blue-faint outline-2 -outline-offset-4 outline-blue outline-dashed',
                          reorder.dragging === i && 'opacity-50',
                        )}
                      >
                        <DropLine at={reorder.lineAt(i)} />
                        <span className="flex items-center py-2.5 pl-1 text-[13px] text-muted-foreground">
                          {grips ? (
                            <DragHandle
                              reorder={reorder}
                              index={i}
                              label={`Move step ${i + 1}`}
                              className="opacity-0 group-hover/step:opacity-100 group-has-[:focus-visible]/step:opacity-100 [@media(hover:none)]:opacity-100"
                            />
                          ) : (
                            <span className="size-7 shrink-0" />
                          )}
                          <span className="pl-1">{i + 1}</span>
                        </span>
                        <div className="p-1.5">
                          <GrowText aria-label={`Step ${i + 1} action`} placeholder="What to do" value={st.action} onPaste={img.onPaste(i)} onChange={(e) => setStep(i, { action: e.target.value })} />
                        </div>
                        <div className="col-start-2 p-1.5 sm:col-start-auto">
                          <GrowText aria-label={`Step ${i + 1} expected result`} placeholder="What must happen" value={st.expected} onPaste={img.onPaste(i)} onChange={(e) => setStep(i, { expected: e.target.value })} />
                        </div>
                        <div className="col-start-2 flex justify-end gap-0.5 p-2 text-muted-foreground sm:col-start-auto">
                          <StepImageTool
                            n={i + 1}
                            image={st.image}
                            uploading={!!img.uploading[i]}
                            onAdd={() => img.pick(i)}
                            onOpen={() => st.image && img.setViewing({ title: `Step ${i + 1} · screenshot`, action: st.action, expected: st.expected, image: st.image, step: i })}
                          />
                          <IconButton
                            label={`Delete step ${i + 1}`}
                            disabled={draft.steps.length === 1 || img.anyUploading}
                            onClick={() => {
                              img.clearProblems()
                              setDraft({ ...draft, steps: draft.steps.filter((_, j) => j !== i) })
                            }}
                          >
                            <Trash2 />
                          </IconButton>
                        </div>
                        <StepNote n={i + 1} drop={img.dropAt === i} replace={!!st.image} problem={img.problems[i]} />
                      </div>
                    ) : (
                      <div key={i} className="grid grid-cols-[44px_1fr] items-start border-b border-line-soft text-sm last:border-b-0 sm:grid-cols-[44px_1fr_1fr_44px] [&>span]:px-3 [&>span]:py-3">
                        <span className="text-[13px] text-muted-foreground">{i + 1}</span>
                        <span className="whitespace-pre-wrap">
                          <TextChips text={st.action} />
                        </span>
                        <span className="col-start-2 whitespace-pre-wrap text-ink-soft sm:col-start-auto">
                          <TextChips text={st.expected} />
                        </span>
                        {st.image && (
                          <div className="col-start-2 flex justify-end p-2 sm:col-start-auto">
                            <OpenImageButton label={`Open the screenshot of step ${i + 1}`} onClick={() => st.image && img.setViewing({ title: `Step ${i + 1} · screenshot`, action: st.action, expected: st.expected, image: st.image })} />
                          </div>
                        )}
                      </div>
                    ),
                  )}
                  {editing && (
                    <div className="flex flex-wrap items-center gap-2 border-t border-line-soft p-2">
                      <Button type="button" variant="ghost" size="sm" onClick={() => setDraft({ ...draft, steps: [...draft.steps, { action: '', expected: '', image: null }] })}>
                        + Add step
                      </Button>
                      <span className="ml-auto pr-2 text-xs text-muted-foreground">
                        Write <span className="font-mono">{'{name}'}</span> in a step. Each case fills it from its own test data. Paste or drop a picture on a step to add its screenshot.
                      </span>
                    </div>
                  )}
                </div>
                <MoveStatus text={reorder.liveText} />

                <input {...img.inputProps} />
                {img.viewing && <ImageView projectKey={key} viewing={img.viewing} readOnly={!editing} img={img} />}
                {save.error && (
                  <p role="alert" className="rounded-lg bg-red-soft px-3 py-2 text-[13px] text-red">
                    {errorText(save.error)}
                  </p>
                )}

                {editing && (
                  <div className="flex flex-wrap items-center gap-3 rounded-xl border border-amber/30 bg-amber-soft px-4 py-3 text-[13px]">
                    <Info className="size-4 shrink-0 text-amber" aria-hidden />
                    <span className="min-w-0 flex-[1_1_300px]">
                      {!saved ? (
                        'A new shared step is in no case yet. Insert it into a case from the steps of the case.'
                      ) : saved.used_in === 0 ? (
                        'No case uses this shared step yet.'
                      ) : (
                        <>
                          Saving updates{' '}
                          <strong className="font-semibold">
                            {saved.used_in} {saved.used_in === 1 ? 'case' : 'cases'}
                          </strong>
                          . Runs that are already open keep version {saved.version} until they close.
                        </>
                      )}
                    </span>
                    {saved && saved.used_in > 0 && (
                      <button type="button" className="font-medium text-blue hover:underline" onClick={() => setTab('used')}>
                        See cases
                      </button>
                    )}
                    <Button type="button" variant="outline" size="sm" disabled={img.anyUploading} onClick={cancel}>
                      Cancel
                    </Button>
                    {img.anyUploading && <span className="text-muted-foreground">Wait for the screenshot to upload.</span>}
                    <Button type="submit" size="sm" loading={save.isPending} disabled={cannotSave}>
                      {saved ? `Save as version ${saved.version + 1}` : 'Create shared step'}
                    </Button>
                  </div>
                )}
              </ParamProvider>
            </TabsContent>

            {saved && (
              <TabsContent value="used" className="pt-4">
                <UsedIn projectKey={key} projectName={props.projectName} shared={saved} />
              </TabsContent>
            )}
            {saved && (
              <TabsContent value="history" className="pt-4">
                <SharedHistory projectKey={key} shared={saved} canRestore={canEdit} />
              </TabsContent>
            )}
          </Tabs>
        </article>
      </form>
    </MentionProvider>
  )
}

/** A link to the previous or the next shared step of the folder. With no such step it is a button that is off. */
function Neighbor(props: { projectKey: string; number: number | null; label: string; children: React.ReactNode }) {
  if (props.number === null)
    return (
      <Button type="button" variant="outline" size="icon" disabled aria-label={`${props.label}: none`}>
        {props.children}
      </Button>
    )
  const id = `${props.projectKey}-S${props.number}`
  return (
    <Button asChild variant="outline" size="icon">
      <Link to={`/p/${props.projectKey}/shared/${props.number}`} aria-label={`${props.label}: ${id}`} title={`${props.label}: ${id}`}>
        {props.children}
      </Link>
    </Button>
  )
}

/** The parameters of a saved shared step, with their defaults. A secret default shows as the mask. */
function ParamSummary(props: { params: SharedParam[]; canEdit: boolean; onEdit: () => void }) {
  const defaults = props.params.filter((p) => p.default !== '')
  return (
    <div className="flex flex-col gap-2 rounded-xl border px-4 py-3">
      <span className="text-[11px] font-semibold tracking-wider text-muted-foreground">PARAMETERS</span>
      <div className="flex flex-wrap items-center gap-2 text-[13px]">
        {props.params.map((p) => (
          <span key={p.key} className="inline-flex items-center gap-1 rounded bg-green-soft px-1.5 py-px font-mono text-xs text-green">
            {p.key}
            {p.type === 'secret' && <Lock className="size-3" aria-label="secret" />}
          </span>
        ))}
        <span className="text-muted-foreground">
          Each case that uses this step fills these from its own test data.
          {defaults.length > 0 && (
            <>
              {' '}
              Values a case leaves empty use the defaults:{' '}
              {defaults.map((p, i) => (
                <span key={p.key}>
                  {i > 0 && ', '}
                  <span className="font-mono text-xs text-foreground">{p.type === 'secret' ? '•••' : p.default}</span>
                </span>
              ))}
              .
            </>
          )}{' '}
          {props.canEdit && (
            <button type="button" className="font-medium text-blue hover:underline" onClick={props.onEdit}>
              Edit defaults
            </button>
          )}
        </span>
      </div>
    </div>
  )
}

/** The parameters of a shared step: one for each {name} that its steps use, in the order of first use, with no default when it has none yet. */
function sharedParamList(draft: SharedContent): SharedParam[] {
  return placeholders(draft.steps).map((key) => draft.params.find((p) => p.key === key) ?? { key, type: 'text', options: [], default: '' })
}

/** The {names} in the steps of a shared step, each with an optional default value. */
function SharedParams(props: { draft: SharedContent; onChange: (params: SharedParam[]) => void }) {
  const list = sharedParamList(props.draft)
  if (list.length === 0) return null
  // Keep one entry for each name that the steps use.
  const set = (key: string, patch: Partial<SharedParam>) => props.onChange(list.map((p) => (p.key === key ? { ...p, ...patch } : p)))
  return (
    <section className="flex flex-col gap-2 rounded-xl border px-4 py-3">
      <h2 className="text-[11px] font-semibold tracking-wider text-muted-foreground uppercase">Parameters</h2>
      <p className="text-[13px] text-muted-foreground">Each case that uses this step fills these from its own test data. A value that a case leaves empty uses the default.</p>
      <div className="flex flex-col gap-2">
        {list.map((p) => {
          const n = p.key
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
                onChange={(e) => set(n, { default: e.target.value })}
              />
              <label className="flex items-center gap-1.5 text-[13px] text-ink-soft">
                <input type="checkbox" checked={p.type === 'secret'} onChange={(e) => set(n, { type: e.target.checked ? 'secret' : 'text' })} />
                Secret
              </label>
            </div>
          )
        })}
      </div>
    </section>
  )
}

const usedPage = 50
const usedRow = 'border-b border-line-soft last:border-b-0 [&>td]:px-3 [&>td]:py-2.5'

/** The cases whose current version uses the shared step, with the result of each case in its newest run. */
function UsedIn(props: { projectKey: string; projectName: string; shared: SharedStep }) {
  const key = props.projectKey
  const usage = useSharedUsage(key, props.shared.number)
  const [text, setText] = useState('')
  const [all, setAll] = useState(false)
  const rows = (usage.data ?? []).filter((c) => text === '' || `${caseId(key, c.number)} ${key}-${c.number} ${c.title}`.toLowerCase().includes(text.toLowerCase()))
  const shown = all ? rows : rows.slice(0, usedPage)
  if (usage.isError) return <p className="text-sm text-red">{errorText(usage.error)}</p>
  const loading = usage.data === undefined
  if (usage.data?.length === 0)
    return <p className="text-[13px] text-muted-foreground">No test case uses this shared step yet. Open a case and choose "Insert shared steps".</p>
  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center gap-3">
        <span className="text-[13px] text-muted-foreground">
          {loading ? <SkeletonCount /> : `${usage.data.length} ${usage.data.length === 1 ? 'case' : 'cases'}`} in {props.projectName}
        </span>
        <Input
          type="search"
          aria-label="Filter cases"
          placeholder="Filter cases"
          className="ml-auto h-8 w-60"
          value={text}
          onChange={(e) => setText(e.target.value)}
          // The filter is inside the form of the shared step: Enter in it must not save that form.
          onKeyDown={(e) => e.key === 'Enter' && e.preventDefault()}
        />
      </div>
      <div className="overflow-hidden rounded-xl border text-sm">
        <table aria-label="Cases that use this shared step" className="w-full border-collapse">
          <thead>
            <tr className="border-b bg-surface-soft text-left text-xs text-muted-foreground [&>th]:px-3 [&>th]:py-2.5 [&>th]:font-semibold">
              <th className="w-28">Case</th>
              <th>Title</th>
              <th className="w-32">Last run</th>
            </tr>
          </thead>
          <tbody>
            {loading && <SkeletonRows columns={3} rows={4} label="Loading the cases" rowClass={usedRow} />}
            {shown.map((c) => (
              <tr key={c.number} className={usedRow}>
                <td className="font-mono text-xs whitespace-nowrap text-muted-foreground">
                  {caseId(key, c.number)}
                </td>
                <td>
                  <Link to={`/p/${key}/cases/${c.number}`} className="hover:underline">
                    {c.title}
                  </Link>
                </td>
                <td className="text-[13px]">
                  <span className="inline-flex items-center gap-1.5">
                    <span className={cn('size-2 rounded-full', c.last_run ? resultColor[c.last_run] : 'bg-track')} aria-hidden />
                    {c.last_run ? resultName[c.last_run] : 'Not run'}
                  </span>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        {!loading && rows.length === 0 && <p className="px-3 py-3 text-[13px] text-muted-foreground">No case matches the filter.</p>}
        {!all && rows.length > usedPage && (
          <div className="border-t p-2">
            <Button type="button" variant="ghost" size="sm" onClick={() => setAll(true)}>
              Show all {rows.length}
            </Button>
          </div>
        )}
      </div>
    </div>
  )
}

function SharedHistory({ projectKey, shared, canRestore }: { projectKey: string; shared: SharedStep; canRestore: boolean }) {
  const number = shared.number
  const versions = useSharedVersions(projectKey, number)
  const { restore } = useSharedMore(projectKey)
  const [comparing, setComparing] = useState<SharedVersion | null>(null)
  return (
    <section className="flex flex-col gap-2">
      {versions.isError && <p className="text-sm text-red">{errorText(versions.error)}</p>}
      {versions.isPending && <SkeletonList rows={3} label="Loading the versions" row="py-4" />}
      <ol aria-label="Versions" className="flex flex-col">
        {versions.data?.map((v) => (
          <li key={v.version} className="flex flex-wrap items-center gap-x-3 gap-y-1 border-b border-line-soft py-2.5 text-sm last:border-b-0">
            <span className="w-8 font-mono text-xs text-muted-foreground">v{v.version}</span>
            <span className="flex min-w-0 flex-1 flex-col">
              <span className="font-medium">{v.summary}</span>
              <span className="text-[13px] text-muted-foreground">
                {v.by_ai ? 'AI' : (v.author?.name ?? 'A removed member')} · {ago(v.created_at)} · {v.step_count} {v.step_count === 1 ? 'step' : 'steps'}
              </span>
            </span>
            {v.current ? (
              <span className="rounded-full bg-green-soft px-2 py-0.5 text-xs font-medium text-green">Current</span>
            ) : (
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
                    // Only the clicked row shows the spinner. Two restores at the same time would conflict, so the others are off.
                    loading={restore.isPending && restore.variables?.version === v.version}
                    disabled={restore.isPending && restore.variables?.version !== v.version}
                    onClick={() => {
                      const n = shared.used_in
                      if (!window.confirm(`Restore version ${v.version}? It becomes version ${shared.version + 1}.${n > 0 ? ` ${n} ${n === 1 ? 'case changes' : 'cases change'} with it.` : ''}`)) return
                      // The promise, not the callbacks of mutate: the new version makes a new form, and this part goes away.
                      restore
                        .mutateAsync({ number, version: v.version })
                        .then((x) => toast.success(`Restored as version ${x.version}`))
                        .catch((err) => showError(err))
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
        {old.isPending && <SkeletonLines lines={5} label="Loading the old version" className="min-h-32" />}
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
