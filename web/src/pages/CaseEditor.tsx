import { ChevronLeft, ChevronRight, MoreHorizontal, X } from 'lucide-react'
import { type FormEvent, type KeyboardEvent, type ReactNode, useEffect, useMemo, useState } from 'react'
import { Link, useBlocker, useNavigate, useParams, useSearchParams } from 'react-router'
import { toast } from 'sonner'

import { ApiError, errorText } from '@/api/client'
import {
  canManage,
  canWrite,
  useCase,
  useCaseNeighbors,
  useCaseResults,
  useCreateCase,
  useDuplicateCase,
  useFolders,
  useMe,
  useMoveCase,
  useProject,
  useQuarantine,
  useSaveCase,
  useUsers,
  useStepImageUploading,
} from '@/api/hooks'
import type { Case, CaseContent, Folder, FolderPrecondition, Step } from '@/api/types'
import { PageBar } from '@/components/AppShell'
import { Bar, SaveStatus, SkeletonPage } from '@/components/Loading'
import { Pill, StatusPill, Tag } from '@/components/case-bits'
import { FolderPreconditionList, PreconditionList, SetupStepsDialog } from '@/components/Preconditions'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { ago, applyChange, caseId, emptyStep, folderPath, placeholders, priorityName, renamePlaceholder, sharedPrecondOf, showError, suggestedValues, useLastChangeWins, useSaveState } from '@/lib/helpers'

import { AIJump, AIPanel } from './case-editor/AIPanel'
import { Code } from './case-editor/Code'
import { CodeMapTab } from './case-editor/CodeMap'
import { DataEditor } from './case-editor/Data'
import { History } from './case-editor/History'
import { Issues } from './case-editor/Issues'
import { Results } from './case-editor/Results'
import { StepsEditor } from './case-editor/Steps'

const blank: CaseContent = {
  title: '',
  preconditions: [],
  priority: 'medium',
  owner_id: null,
  tags: [],
  steps: [emptyStep()],
  params: [],
  rows: [],
  data_set_id: null,
  data_set_name: '',
}

/** The steps as the server keeps them: no empty lines, no shared content. A screenshot counts by its ID. */
const stepPrint = (steps: Step[]) =>
  steps
    .filter((s) => s.kind === 'shared' || s.action.trim() || s.expected.trim() || s.image)
    .map((s) => (s.kind === 'shared' ? { n: s.shared_number } : { a: s.action.trim(), e: s.expected.trim(), i: s.image?.id ?? '' }))

/** The content with no server-only parts, to see if the person changed something. */
function fingerprint(c: CaseContent) {
  return JSON.stringify({
    ...c,
    // With a data set, the rows are not a part of the case. A change to the set is not a change to the case.
    ...(c.data_set_id !== null ? { params: [], rows: [] } : {}),
    data_set_name: '',
    preconditions: c.preconditions.map((p) => ({ t: p.text, s: stepPrint(p.steps) })),
    steps: stepPrint(c.steps),
  })
}

/** The versions of the shared steps that the case shows (also in setup steps), as one text. */
function sharedVersions(c: Case | null) {
  const all = [...(c?.steps ?? []), ...(c?.preconditions ?? []).flatMap((p) => p.steps), ...(c?.folder_preconditions ?? []).flatMap((p) => p.steps)]
  return all.map((s) => (s.shared ? `${s.shared.number}.${s.shared.version}` : '')).join(',')
}

/**
 * The preconditions that a case in the folder gets from it and from the
 * folders above it, the top folder first. The list of folders has them, so a
 * new case and a move to another folder show them at once.
 */
function inherited(folders: Folder[] | undefined, id: number | null): FolderPrecondition[] {
  const path: Folder[] = []
  for (let f = folders?.find((x) => x.id === id); f && path.length < 50; f = folders?.find((x) => x.id === f?.parent_id)) path.unshift(f)
  return path.flatMap((f) => f.preconditions.map((p) => ({ ...p, folder_id: f.id, folder_name: f.name })))
}

function content(c: Case): CaseContent {
  const { title, preconditions, priority, owner_id, tags, steps, params, rows, data_set_id, data_set_name } = c
  return { title, preconditions, priority, owner_id, tags, steps, params, rows, data_set_id, data_set_name }
}

export function CaseEditor() {
  const { key = '', number: numberParam } = useParams()
  const number = numberParam ? Number(numberParam) : null
  const me = useMe()
  const project = useProject(key)
  const existing = useCase(key, number)

  // An old project key in the address still works. Show the current key.
  const navigate = useNavigate()
  useEffect(() => {
    if (project.data && project.data.key !== key.toUpperCase())
      navigate(`/p/${project.data.key}/cases${number ? `/${number}` : '/new'}`, { replace: true })
  }, [project.data, key, number, navigate])

  if (number !== null && existing.isPending)
    return (
      <div className="flex min-h-0 flex-1 flex-col">
        <PageBar
          crumbs={[
            <Link key="c1" to="/">Projects</Link>,
            <Link key="c2" to={`/p/${key}/cases`}>{project.data?.name ?? key}</Link>,
            <Link key="c3" to={`/p/${key}/cases`}>Test cases</Link>,
            <b key="c4" className="font-semibold">{caseId(key, number)}</b>,
          ]}
        >
          {/* In the place of the buttons, so the bar keeps its height when the case comes. */}
          <Bar className="h-9 w-40 rounded-md" />
        </PageBar>
        <SkeletonPage label="Loading the case" tabs={4} />
      </div>
    )
  if (number !== null && existing.isError)
    return (
      <div className="page-col flex flex-col items-start gap-3 p-6 text-sm">
        <p className="text-red">{errorText(existing.error)}</p>
        <Button asChild variant="outline">
          <Link to={`/p/${key}/cases`}>Back to the test cases</Link>
        </Button>
      </div>
    )

  return <Loaded projectKey={key} projectName={project.data?.name ?? key} incoming={existing.data ?? null} readOnly={!canWrite(me)} />
}

/**
 * Holds the version that the editor works from. A newer version from the
 * server (another member saved) must not wipe what the person typed. So the
 * editor moves to the newer version only when it has no changes.
 */
function Loaded(props: { projectKey: string; projectName: string; incoming: Case | null; readOnly: boolean }) {
  const { incoming } = props
  const [base, setBase] = useState(incoming)
  const [dirty, setDirty] = useState(false)
  // Goes up when a shared step of the case got a new version, to show the editor again.
  const [sharedRev, setSharedRev] = useState(0)

  const newer = incoming !== null && base !== null && incoming.number === base.number && incoming.version !== base.version
  if (incoming !== base && (!newer || !dirty)) {
    // Same version (a move to a folder, the archive), another case, or no changes to lose.
    // A change to a shared step makes no version of the case, but the steps on
    // the screen are old then. With no changes to lose, show the editor again.
    const sharedChanged = !dirty && sharedVersions(incoming) !== sharedVersions(base)
    // The same editor stays on the screen, with the text that the person typed.
    const sameEditor = incoming !== null && base !== null && incoming.number === base.number && incoming.version === base.version && !sharedChanged
    if (sharedChanged) setSharedRev((n) => n + 1)
    setBase(incoming)
    // An editor that stays keeps its "has changes" state. A new editor starts with no changes.
    if (!sameEditor) setDirty(false)
  }

  return (
    <Editor
      // A new editor for each case and each version that it works from.
      key={base === null ? 'new' : `${base.number}-${base.version}-${sharedRev}`}
      projectKey={props.projectKey}
      projectName={props.projectName}
      saved={base}
      readOnly={props.readOnly || Boolean(base?.archived)}
      onDirty={setDirty}
      onSaved={(c) => {
        setBase(c)
        setDirty(false)
      }}
      // Below the top bar, as on the page of a shared step.
      notice={
        newer &&
        dirty && (
          <div role="alert" className="border-b bg-amber-soft text-[13px] text-amber">
            <div className="page-col flex flex-wrap items-center gap-3 px-6 py-2.5">
              Another member saved version {incoming.version} of this case. You cannot save your changes on top of it.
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

function Editor(props: {
  projectKey: string
  projectName: string
  saved: Case | null
  readOnly: boolean
  onDirty: (dirty: boolean) => void
  onSaved: (c: Case) => void
  /** The notice below the top bar: another member saved a newer version. */
  notice?: ReactNode
}) {
  const { projectKey: key, saved, readOnly } = props
  const me = useMe()
  const navigate = useNavigate()
  const [search] = useSearchParams()
  const users = useUsers()
  const folders = useFolders(key, 'case')
  const create = useCreateCase(key)
  const save = useSaveCase(key, saved?.number ?? 0)
  // A move to a folder and the archive are two requests, each with its own state.
  const move = useMoveCase(key, saved?.number ?? 0)
  const archive = useMoveCase(key, saved?.number ?? 0)
  const moveState = useSaveState(move)
  const duplicate = useDuplicateCase(key, saved?.number ?? 0)
  const quarantine = useQuarantine(key)
  const neighbors = useCaseNeighbors(key, saved?.number ?? null)
  const results = useCaseResults(key, saved?.number ?? null)
  // The newest result of each data row. The results come newest first.
  const lastRun = useMemo(() => {
    const out: Record<string, { status: string; run: number }> = {}
    for (const r of results.data ?? [])
      for (const row of r.rows) if (row.row_key && row.status !== 'untested' && !out[row.row_key]) out[row.row_key] = { status: row.status, run: r.run }
    return out
  }, [results.data])

  const start = useMemo(() => (saved ? content(saved) : blank), [saved])
  const [draft, setDraft] = useState<CaseContent>(start)
  const [folderId, setFolderId] = useState<number | null>(saved ? saved.folder_id : Number(search.get('folder')) || null)
  const moveInOrder = useLastChangeWins(saved ? saved.folder_id : null)
  const [tagText, setTagText] = useState('')
  const [addParam, setAddParam] = useState<string | null>(null)
  // The setup steps that show in the popup: an own precondition, or one of a folder.
  const [setupOf, setSetupOf] = useState<{ own: boolean; index: number } | null>(null)
  const set = (patch: Partial<CaseContent>) => setDraft((d) => ({ ...d, ...patch }))
  const fromFolders = useMemo(() => inherited(folders.data, folderId), [folders.data, folderId])

  const dirty = fingerprint(draft) !== fingerprint(start)
  const busy = create.isPending || save.isPending
  // A change from the menu "More actions" runs: the menu button shows the spinner.
  const menuBusy = duplicate.isPending || archive.isPending || quarantine.isPending
  const uploading = useStepImageUploading()
  const { onDirty } = props
  useEffect(() => onDirty(dirty), [dirty, onDirty])
  const error = (create.error ?? save.error) as ApiError | Error | null

  // Ask before the person leaves with changes that are not saved.
  const blocker = useBlocker(({ currentLocation, nextLocation }) => dirty && !busy && currentLocation.pathname !== nextLocation.pathname)
  useEffect(() => {
    if (blocker.state !== 'blocked') return
    if (confirm('You have changes that are not saved. Leave this page and lose them?')) blocker.proceed()
    else blocker.reset()
    // Only the state matters. The blocker object is new on each render, and
    // that must not ask the question a second time.
    // oxlint-disable-next-line react-hooks/exhaustive-deps
  }, [blocker.state])
  useEffect(() => {
    if (!dirty) return
    const warn = (e: BeforeUnloadEvent) => e.preventDefault()
    window.addEventListener('beforeunload', warn)
    return () => window.removeEventListener('beforeunload', warn)
  }, [dirty])

  // The {names} of the steps, of the preconditions and of their setup steps.
  const ownSteps = useMemo(
    () => [...draft.preconditions.map((p) => ({ ...emptyStep(), action: p.text })), ...draft.preconditions.flatMap((p) => p.steps), ...draft.steps],
    [draft.preconditions, draft.steps],
  )
  const used = useMemo(() => {
    const own = placeholders(ownSteps)
    const shared = ownSteps.flatMap((s) => placeholders((s.shared?.steps ?? []).map((l) => ({ ...emptyStep(), ...l }))))
    return [...new Set([...own, ...shared])]
  }, [ownSteps])
  const unknown = placeholders(ownSteps).filter((p) => !draft.params.some((x) => x.key === p))

  function submit(e: FormEvent) {
    e.preventDefault()
    if (saved) {
      save.mutate(
        { base_version: saved.version, ...draft },
        {
          onSuccess: (c) => {
            toast.success(c.version === saved.version ? 'Nothing changed' : `Saved as version ${c.version}`)
            props.onSaved(c)
          },
        },
      )
    } else {
      create.mutate(
        { folder_id: folderId, ...draft },
        {
          onSuccess: (c) => {
            toast.success(`Created ${caseId(key, c.number)}`)
            navigate(`/p/${key}/cases/${c.number}`, { replace: true })
          },
        },
      )
    }
  }

  function addTag() {
    const t = tagText.trim().toLowerCase().replace(/[^a-z0-9._-]+/g, '-').replace(/^-+|-+$/g, '')
    if (t && !draft.tags.includes(t)) set({ tags: [...draft.tags, t] })
    setTagText('')
  }
  function tagKey(e: KeyboardEvent<HTMLInputElement>) {
    if (e.key === 'Enter' || e.key === ',') {
      e.preventDefault()
      addTag()
    } else if (e.key === 'Backspace' && tagText === '' && draft.tags.length > 0) {
      set({ tags: draft.tags.slice(0, -1) })
    }
  }

  const id = saved ? caseId(key, saved.number) : 'New case'

  return (
    <form onSubmit={submit} className="flex min-h-0 flex-1 flex-col">
      <PageBar
        crumbs={[
          <Link key="c1" to="/">Projects</Link>,
          <Link key="c2" to={`/p/${key}/cases`}>{props.projectName}</Link>,
          <Link key="c3" to={`/p/${key}/cases`}>Test cases</Link>,
          <b key="c4" className="font-semibold">{id}</b>,
        ]}
      >
        {saved && neighbors.data && neighbors.data.position > 0 && (
          <nav aria-label="Cases of this folder" className="flex items-center gap-1 text-[13px] text-muted-foreground">
            <span className="mr-1 whitespace-nowrap">
              {neighbors.data.position} of {neighbors.data.total}
            </span>
            <Neighbor projectKey={key} number={neighbors.data.prev} label="Previous case">
              <ChevronLeft aria-hidden />
            </Neighbor>
            <Neighbor projectKey={key} number={neighbors.data.next} label="Next case">
              <ChevronRight aria-hidden />
            </Neighbor>
          </nav>
        )}
        {!readOnly && (
          <>
            {dirty && saved && (
              <Button type="button" variant="outline" disabled={uploading} onClick={() => setDraft(start)}>
                Discard changes
              </Button>
            )}
            {uploading && <span className="text-xs text-muted-foreground">Wait for the screenshot to upload.</span>}
            <Button type="submit" loading={busy} disabled={uploading || (saved !== null && !dirty) || draft.title.trim() === ''}>
              {saved ? `Save as version ${saved.version + 1}` : 'Create case'}
            </Button>
          </>
        )}
        {saved && canWrite(me) && (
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
                  duplicate.mutateAsync().then((c) => {
                    toast.success(`Made the copy ${caseId(key, c.number)}`)
                    navigate(`/p/${key}/cases/${c.number}`)
                  }, showError)
                }
              >
                Duplicate
              </DropdownMenuItem>
              <DropdownMenuItem
                disabled={menuBusy}
                onSelect={() =>
                  archive.mutateAsync({ archived: !saved.archived }).then(() => toast.success(saved.archived ? 'Taken out of the archive' : 'Archived'), showError)
                }
              >
                {saved.archived ? 'Take out of the archive' : 'Archive'}
              </DropdownMenuItem>
              {canManage(me) && (
                <DropdownMenuItem
                  disabled={menuBusy}
                  onSelect={() =>
                    quarantine
                      .mutateAsync({ number: saved.number, on: !saved.quarantined })
                      .then(
                        () => toast.success(saved.quarantined ? 'The case counts for the pass rule again' : 'In quarantine: the case does not count for the pass rule'),
                        showError,
                      )
                  }
                >
                  {saved.quarantined ? 'Take out of quarantine' : 'Put in quarantine'}
                </DropdownMenuItem>
              )}
            </DropdownMenuContent>
          </DropdownMenu>
        )}
      </PageBar>
      {props.notice}

      <div className="page-col flex flex-col gap-6 px-6 py-6 sm:px-8">
        {error && (
          <p role="alert" className="rounded-lg bg-red-soft px-3 py-2 text-[13px] text-red">
            {error.message}
          </p>
        )}

        {saved?.review_state === 'draft' && !saved.archived && (
          <div role="status" className="flex flex-wrap items-center gap-3 rounded-xl border border-blue-line bg-blue-faint px-4 py-3 text-[13px] text-blue-dark">
            <span className="flex-1">
              <b className="font-semibold">The AI wrote this case.</b> It is a draft: it is not in runs until someone accepts it. You can change it here first.
            </span>
            <Button asChild size="sm" variant="outline">
              <Link to={`/p/${key}/inbox`}>Review in the AI inbox</Link>
            </Button>
          </div>
        )}
        {saved?.sync_state === 'drifted' && (
          <div role="status" className="flex flex-wrap items-center gap-3 rounded-xl border border-amber/40 bg-amber-soft px-4 py-3 text-[13px] text-amber">
            <span className="flex-1">
              <b className="font-semibold">The automated test of this case does not follow its steps, or testgem cannot find the test.</b> The Automation tab shows the
              steps of the code and what differs.
            </span>
          </div>
        )}

        <div className="flex flex-col gap-3">
          <div className="flex flex-wrap items-center gap-2">
            <span className="rounded bg-muted px-2 py-0.5 font-mono text-xs text-ink-soft">{id}</span>
            {saved && <StatusPill c={saved} />}
            {saved?.archived && <Pill className="bg-accent text-ink-soft">Archived</Pill>}
            {saved?.quarantined && (
              <span title="This case still runs, but it does not count for the pass rule of a run.">
                <Pill className="bg-purple-soft text-purple">Quarantined</Pill>
              </span>
            )}
            {draft.rows.length > 0 && (
              <Pill className="bg-blue-soft text-blue-dark">
                Data-driven · {draft.rows.length} {draft.rows.length === 1 ? 'row' : 'rows'}
              </Pill>
            )}
            {saved && !saved.archived && <AIJump projectKey={key} number={saved.number} />}
            {saved && (
              <span className="text-xs text-muted-foreground">
                Version {saved.version} · saved {ago(saved.updated_at)}
              </span>
            )}
            {saved?.code_file && (
              <span className="font-mono text-xs text-muted-foreground" title="The Playwright test that reports for this case">
                {saved.code_file}
                {saved.code_line !== null && `:${saved.code_line}`}
              </span>
            )}
          </div>
          <input
            aria-label="Title"
            placeholder="Title of the test case"
            value={draft.title}
            disabled={readOnly}
            autoFocus={!saved}
            onChange={(e) => set({ title: e.target.value })}
            className="w-full rounded-md border border-transparent bg-transparent px-1 py-0.5 font-display text-[26px] font-semibold tracking-tight placeholder:text-muted-foreground/60 hover:border-border focus:border-input focus:outline-2 focus:outline-ring/40 disabled:hover:border-transparent"
          />

          <div className="flex flex-wrap items-end gap-x-5 gap-y-3">
            <Meta label="Priority" id="priority">
              <Select value={draft.priority} disabled={readOnly} onValueChange={(v) => set({ priority: v })}>
                <SelectTrigger id="priority" size="sm" className="w-32">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {Object.entries(priorityName).map(([v, n]) => (
                    <SelectItem key={v} value={v}>
                      {n}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </Meta>
            <Meta label="Owner" id="owner">
              <Select
                value={draft.owner_id === null ? 'none' : String(draft.owner_id)}
                disabled={readOnly}
                onValueChange={(v) => set({ owner_id: v === 'none' ? null : Number(v) })}
              >
                <SelectTrigger id="owner" size="sm" className="w-44">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="none">No owner</SelectItem>
                  {users.data
                    ?.filter((u) => !u.disabled || u.id === draft.owner_id)
                    .map((u) => (
                      <SelectItem key={u.id} value={String(u.id)}>
                        {u.name}
                      </SelectItem>
                    ))}
                </SelectContent>
              </Select>
            </Meta>
            <Meta label="Folder" id="folder" error={move.isError ? errorText(move.error) : undefined}>
              <div className="flex items-center gap-2">
              <Select
                value={folderId === null ? 'none' : String(folderId)}
                disabled={readOnly}
                onValueChange={(v) => {
                  const next = v === 'none' ? null : Number(v)
                  // The new folder shows at once. A move is not a version of the case: it is saved at once.
                  setFolderId(next)
                  if (saved)
                    // "Saved" shows next to the field. On a failure the folder that the server has comes back, with the message below the field.
                    moveInOrder(next, move.mutateAsync(next === null ? { no_folder: true } : { folder_id: next }), setFolderId)
                }}
              >
                <SelectTrigger id="folder" size="sm" className="w-52">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="none">No folder</SelectItem>
                  {folders.data?.map((f) => (
                    <SelectItem key={f.id} value={String(f.id)}>
                      {folderPath(folders.data, f.id)}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              {saved && !readOnly && <SaveStatus state={moveState} />}
              </div>
            </Meta>
            <Meta label="Tags" id="tags">
              <div className="flex min-h-8 flex-wrap items-center gap-1 rounded-md border border-input px-1.5 py-1 focus-within:outline-2 focus-within:outline-ring/40">
                {draft.tags.map((t) => (
                  <Tag key={t}>
                    {t}
                    {!readOnly && (
                      <button type="button" aria-label={`Remove tag ${t}`} className="ml-1 align-middle" onClick={() => set({ tags: draft.tags.filter((x) => x !== t) })}>
                        <X className="size-3" aria-hidden />
                      </button>
                    )}
                  </Tag>
                ))}
                {!readOnly && (
                  <input
                    id="tags"
                    value={tagText}
                    onChange={(e) => setTagText(e.target.value)}
                    onKeyDown={tagKey}
                    onBlur={addTag}
                    placeholder={draft.tags.length ? '' : 'Add a tag, then Enter'}
                    className="h-6 w-36 bg-transparent px-1 text-[13px] outline-none placeholder:text-muted-foreground/70"
                  />
                )}
              </div>
            </Meta>
          </div>
        </div>

        <Tabs defaultValue="steps">
          <TabsList>
            <TabsTrigger value="steps">Steps &amp; data</TabsTrigger>
            {saved && <TabsTrigger value="code">Automation</TabsTrigger>}
            {saved && <TabsTrigger value="map">Code</TabsTrigger>}
            {saved && <TabsTrigger value="results">Results{results.data && results.data.length > 0 ? ` · ${results.data.length}` : ''}</TabsTrigger>}
            {saved && <TabsTrigger value="history">History · {saved.versions}</TabsTrigger>}
          </TabsList>

          <TabsContent value="steps" className="flex flex-col gap-7 pt-4">
            <Block title="Preconditions" hint="What must be true before step 1.">
              <div className="flex flex-col">
                <PreconditionList
                  projectKey={key}
                  items={draft.preconditions}
                  canEdit={!readOnly}
                  label="Preconditions of this case"
                  addSharedTo="this case"
                  onAddShared={(x) => setDraft((d) => ({ ...d, preconditions: [...d.preconditions, sharedPrecondOf(x)] }))}
                  onCommit={(i, text) =>
                    setDraft((d) => ({
                      ...d,
                      preconditions:
                        i < d.preconditions.length
                          ? d.preconditions.map((p, j) => (j === i ? { ...p, text } : p))
                          : [...d.preconditions, { text, steps: [], shared_step: false }],
                    }))
                  }
                  onDelete={(i) => setDraft((d) => ({ ...d, preconditions: d.preconditions.filter((_, j) => j !== i) }))}
                  onSteps={(index) => setSetupOf({ own: true, index })}
                />
                <FolderPreconditionList projectKey={key} items={fromFolders} hasOwn={draft.preconditions.length > 0} onSteps={(index) => setSetupOf({ own: false, index })} />
              </div>
              {setupOf?.own && draft.preconditions[setupOf.index] && (
                <SetupStepsDialog
                  projectKey={key}
                  text={draft.preconditions[setupOf.index].text}
                  steps={draft.preconditions[setupOf.index].steps}
                  mode={readOnly ? 'read' : 'case'}
                  onDone={(steps) => setDraft((d) => ({ ...d, preconditions: d.preconditions.map((p, j) => (j === setupOf.index ? { ...p, steps } : p)) }))}
                  onClose={() => setSetupOf(null)}
                />
              )}
              {setupOf && !setupOf.own && fromFolders[setupOf.index] && (
                <SetupStepsDialog
                  projectKey={key}
                  text={fromFolders[setupOf.index].text}
                  steps={fromFolders[setupOf.index].steps}
                  mode="read"
                  folder={{ id: fromFolders[setupOf.index].folder_id, name: fromFolders[setupOf.index].folder_name }}
                  onClose={() => setSetupOf(null)}
                />
              )}
            </Block>

            {saved && (
              <Block title="Linked issues">
                <Issues projectKey={key} number={saved.number} readOnly={readOnly} />
              </Block>
            )}

            <Block title="Steps">
              <StepsEditor
                projectKey={key}
                steps={draft.steps}
                readOnly={readOnly}
                onChange={(next) => setDraft((d) => ({ ...d, steps: applyChange(d.steps, next) }))}
                ask={saved && !readOnly ? { number: saved.number, unsaved: dirty } : undefined}
              />
              {unknown.length > 0 && !readOnly && (
                <div className="flex flex-wrap items-center gap-2 rounded-lg bg-amber-soft px-3 py-2 text-[13px] text-amber">
                  The steps use {unknown.length === 1 ? 'a name' : 'names'} with no test data column:
                  {unknown.map((p) => (
                    <button key={p} type="button" onClick={() => setAddParam(p)} className="rounded border border-amber/40 bg-card px-2 py-0.5 font-mono text-xs hover:bg-amber-soft">
                      {`{${p}}`} · Create parameter
                    </button>
                  ))}
                </div>
              )}
            </Block>

            <Block title="Test data">
              <DataEditor
                params={draft.params}
                rows={draft.rows}
                usedInSteps={used}
                readOnly={readOnly}
                onChange={(params, rows) => set({ params, rows })}
                onAddRow={(values) =>
                  // The row goes in when the server answers, on the newest test data. A case that uses a data set now gets no row of its own.
                  setDraft((d) =>
                    d.data_set_id !== null ? d : { ...d, rows: [...d.rows, { row_key: '', values: suggestedValues(d.params, values) }] },
                  )
                }
                addRequest={addParam}
                onAddRequestDone={() => setAddParam(null)}
                onRename={(from, to) => {
                  const rename = (steps: Step[]) =>
                    steps.map((st) =>
                      st.kind === 'shared' ? st : { ...st, action: renamePlaceholder(st.action, from, to), expected: renamePlaceholder(st.expected, from, to) },
                    )
                  // A new name also changes the {name} in the preconditions and their setup steps.
                  setDraft((d) => ({
                    ...d,
                    preconditions: d.preconditions.map((p) => ({ ...p, text: renamePlaceholder(p.text, from, to), steps: rename(p.steps) })),
                    steps: rename(d.steps),
                  }))
                }}
                lastRun={saved ? lastRun : undefined}
                lastRunLoading={!!saved && results.isLoading}
                projectKey={key}
                fill={saved && !readOnly ? { number: saved.number, unsaved: dirty } : undefined}
                dataSet={draft.data_set_id !== null ? { id: draft.data_set_id, name: draft.data_set_name } : null}
                onDataSet={(d) =>
                  d
                    ? set({ data_set_id: d.id, data_set_name: d.name, params: d.params, rows: d.rows })
                    : // The case gets its own copy of the rows. They are new rows, with new keys.
                      set({ data_set_id: null, data_set_name: '', rows: draft.rows.map((row) => ({ ...row, row_key: '' })) })
                }
              />
            </Block>
          </TabsContent>

          {saved && (
            <TabsContent value="code" className="pt-4">
              <Code projectKey={key} number={saved.number} dirty={dirty} />
            </TabsContent>
          )}
          {saved && (
            <TabsContent value="map" className="pt-4">
              <CodeMapTab projectKey={key} number={saved.number} />
            </TabsContent>
          )}
          {saved && (
            <TabsContent value="results" className="pt-4">
              <Results projectKey={key} number={saved.number} />
            </TabsContent>
          )}
          {saved && (
            <TabsContent value="history" className="pt-4">
              <History projectKey={key} number={saved.number} canRestore={canWrite(me) && !saved.archived} />
            </TabsContent>
          )}
        </Tabs>

        {saved && !saved.archived && <AIPanel projectKey={key} number={saved.number} dirty={dirty} />}
      </div>
    </form>
  )
}

/** A link to the previous or the next case of the folder. With no such case it is a button that is off. */
function Neighbor(props: { projectKey: string; number: number | null; label: string; children: React.ReactNode }) {
  if (props.number === null)
    return (
      <Button type="button" variant="outline" size="icon" disabled aria-label={`${props.label}: none`}>
        {props.children}
      </Button>
    )
  const id = caseId(props.projectKey, props.number)
  return (
    <Button asChild variant="outline" size="icon">
      <Link to={`/p/${props.projectKey}/cases/${props.number}`} aria-label={`${props.label}: ${id}`} title={`${props.label}: ${id}`}>
        {props.children}
      </Link>
    </Button>
  )
}

function Meta({ label, id, error, children }: { label: string; id: string; error?: string; children: React.ReactNode }) {
  return (
    <div className="flex flex-col gap-1">
      <Label htmlFor={id} className="text-xs text-muted-foreground">
        {label}
      </Label>
      {children}
      {error && (
        <p role="alert" className="max-w-64 text-[13px] text-red">
          {error}
        </p>
      )}
    </div>
  )
}

function Block({ title, hint, children }: { title: string; hint?: string; children: React.ReactNode }) {
  return (
    <section className="flex flex-col gap-2.5">
      <div className="flex flex-wrap items-baseline gap-x-2.5">
        <h2 className="text-[11px] font-semibold tracking-wider text-muted-foreground uppercase">{title}</h2>
        {hint && <span className="text-xs text-muted-foreground">{hint}</span>}
      </div>
      {children}
    </section>
  )
}

