import { ChevronLeft, ChevronRight, Eye, MoreHorizontal, PanelLeftOpen } from 'lucide-react'
import { type FormEvent, type ReactNode, useEffect, useId, useMemo, useRef, useState } from 'react'
import { Link, useBlocker, useNavigate, useParams, useSearchParams } from 'react-router'
import { toast } from 'sonner'

import { ApiError, errorText } from '@/api/client'
import {
  canManage,
  canWrite,
  useCase,
  useCaseCode,
  useCaseNeighbors,
  useCaseResults,
  useCreateCase,
  useDefinitions,
  useDuplicateCase,
  useFolders,
  useMe,
  useMoveCase,
  useProject,
  useQuarantine,
  useSaveCase,
  useTags,
  useUsers,
  useStepImageUploading,
} from '@/api/hooks'
import type { Case, CaseContent, CaseTestRows, Definition, DefinitionEntry, Folder, FolderPrecondition, FolderTag, Step } from '@/api/types'
import { PageBar, SplitPage } from '@/components/AppShell'
import { CaseFolderPane } from '@/components/CaseFolderPane'
import { Bar, SkeletonLines, SkeletonPage } from '@/components/Loading'
import { CopyId } from '@/components/CopyId'
import { MoveToFolderDialog } from '@/components/MoveToFolderDialog'
import { FolderTagChip, Pill, RowGear, StatusPill } from '@/components/case-bits'
import { FolderPath } from '@/components/FolderPath'
import { TitleField } from '@/components/TitleField'
import { DefinitionDialog, DefinitionLines, DefinitionViewDialog } from '@/components/Definitions'
import { MentionProvider, ParamProvider } from '@/components/Mentions'
import { AddLink, FolderPreconditionList, PreconditionList, SetupStepsDialog } from '@/components/Preconditions'
import { SectionHead } from '@/components/SectionHead'
import { TagInput } from '@/components/TagInput'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import {
  ago,
  applyChange,
  caseId,
  caseListOf,
  caseListQuery,
  defKey,
  defLabel,
  emptyStep,
  findMention,
  folderChain,
  folderPath,
  mentionsIn,
  placeholders,
  priorityName,
  renameMentions,
  sameDef,
  renamePlaceholder,
  sharedPrecondOf,
  showError,
  suggestedValues,
} from '@/lib/helpers'
import { folderMentionOptions, mentionOptions, type ParamInfo, projectOptions } from '@/lib/mentions'
import { moveItem } from '@/lib/reorder'

import { AIJump, AIPanel } from './case-editor/AIPanel'
import { Code, CodeSteps } from './case-editor/Code'
import { CodeMapTab } from './case-editor/CodeMap'
import { DataEditor, ExpandButton } from './case-editor/Data'
import { History } from './case-editor/History'
import { Issues } from './case-editor/Issues'
import { PreviewRunDialog } from './case-editor/PreviewRun'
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
  definitions: [],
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
    definitions: c.definitions.map((d) => ({ i: d.id, n: d.name, c: d.category, t: d.text })),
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
  return folderChain(folders, id).flatMap((f) => f.preconditions.map((p) => ({ ...p, folder_id: f.id, folder_name: f.name })))
}

/** The tags that a case in the folder gets from it and the folders above it, the top folder first, each one time. */
function inheritedTags(folders: Folder[] | undefined, id: number | null): FolderTag[] {
  const out: FolderTag[] = []
  for (const f of folderChain(folders, id)) for (const tag of f.tags) if (!out.some((x) => x.tag === tag)) out.push({ tag, folder_id: f.id, folder_name: f.name })
  return out
}

function content(c: Case): CaseContent {
  const { title, preconditions, priority, owner_id, tags, steps, params, rows, data_set_id, data_set_name, definitions } = c
  return { title, preconditions, priority, owner_id, tags, steps, params, rows, data_set_id, data_set_name, definitions }
}

/** Each text of the case that can mention a definition: the steps, the preconditions and their setup steps, the own rows. */
function caseTexts(c: CaseContent): string[] {
  const steps = (list: Step[]) => list.flatMap((s) => (s.kind === 'shared' ? [] : [s.action, s.expected]))
  const rows = c.data_set_id === null ? c.rows.flatMap((r) => Object.values(r.values)) : []
  return [...c.preconditions.flatMap((p) => [p.text, ...steps(p.steps)]), ...steps(c.steps), ...rows]
}

/**
 * The content with [[to]] in place of each mention of from: one of its definitions has a new name or category. others are the
 * names of the other definitions that the case can mention: a mention with one of them stays.
 */
function renameInCase(c: CaseContent, from: { name: string; alias?: string }, to: string, others: string[]): CaseContent {
  const r = (t: string) => renameMentions(t, from, to, others)
  const steps = (list: Step[]) => list.map((s) => (s.kind === 'shared' ? s : { ...s, action: r(s.action), expected: r(s.expected) }))
  return {
    ...c,
    preconditions: c.preconditions.map((p) => ({ ...p, text: r(p.text), steps: steps(p.steps) })),
    steps: steps(c.steps),
    rows: c.data_set_id === null ? c.rows.map((row) => ({ ...row, values: Object.fromEntries(Object.entries(row.values).map(([k, v]) => [k, r(v)])) })) : c.rows,
  }
}

/**
 * The start of a new definition for a mention with no definition: "Product: Mug" is the name Mug in the category
 * Product when a definition has that category. Else the whole text is the name.
 */
function fromMention(text: string, defs: { category: string }[]) {
  const at = text.indexOf(':')
  const category = at > 0 ? defs.find((d) => d.category && defKey(d.category) === defKey(text.slice(0, at)))?.category : undefined
  return category ? { name: text.slice(at + 1).trim(), category, text: '' } : { name: text, category: '', text: '' }
}

/**
 * Moves to the column of the parameter in the Test data: the page scrolls to it, and its menu takes the focus. With no
 * menu (a case that cannot change) the section takes the focus.
 */
function showParam(key: string) {
  const section = document.getElementById('test-data')
  if (!section) return
  const menu = [...section.querySelectorAll<HTMLElement>('button[aria-label]')].find((b) => b.getAttribute('aria-label') === `Options for ${key}`)
  const still = window.matchMedia('(prefers-reduced-motion: reduce)').matches
  section.scrollIntoView({ block: 'start', behavior: still ? 'auto' : 'smooth' })
  ;(menu ?? section).focus({ preventScroll: true })
}

export function CaseEditor() {
  const { key = '', number: numberParam } = useParams()
  const number = numberParam ? Number(numberParam) : null
  const me = useMe()
  const project = useProject(key)
  const existing = useCase(key, number)
  // The path above the title: the folders load with the case, not after it.
  useFolders(key, 'case')

  // An old project key in the address still works. Show the current key.
  const navigate = useNavigate()
  useEffect(() => {
    if (project.data && project.data.key !== key.toUpperCase())
      navigate(`/p/${project.data.key}/cases${number ? `/${number}` : '/new'}`, { replace: true })
  }, [project.data, key, number, navigate])

  if (number !== null && existing.isPending)
    return (
      <EditorLayout
        projectKey={key}
        folderId={undefined}
        bar={
          <PageBar title="Test cases" to={`/p/${key}/cases`}>
            {/* In the place of the buttons, so the bar keeps its height when the case comes. */}
            <Bar className="h-9 w-40 rounded-md" />
          </PageBar>
        }
      >
        <SkeletonPage label="Loading the case" tabs={4} />
      </EditorLayout>
    )
  if (number !== null && existing.isError)
    return (
      // The page shows the error of the case: the pane does not say the same again (a project that the member cannot open).
      <EditorLayout projectKey={key} folderId={undefined} hideFolderError bar={<PageBar title="Test cases" to={`/p/${key}/cases`} />}>
        <div className="page-col flex flex-col items-start gap-3 p-6 text-sm">
          <p className="text-red">{errorText(existing.error)}</p>
          <Button asChild variant="outline">
            <Link to={`/p/${key}/cases`}>Back to the test cases</Link>
          </Button>
        </div>
      </EditorLayout>
    )

  return <Loaded projectKey={key} incoming={existing.data ?? null} readOnly={!canWrite(me)} />
}

const paneStorage = 'testgem:case-editor-folders'

function readPaneHidden() {
  try {
    return localStorage.getItem(paneStorage) === 'hidden'
  } catch {
    return false
  }
}

/**
 * The editor page: the folder tree of the test cases at the left (from 1024 px up), the bar and the content to its
 * right. The folder of the case is selected; a click on a folder opens the case list at it, in the sort of the list
 * that the case was opened from. The leave question of the editor asks first when there are changes. "Hide folders"
 * makes the tree a narrow rail; this browser keeps the choice.
 * folderId: the folder of the case (null: no folder), or undefined while the case loads (the folder of the address).
 */
function EditorLayout(props: { projectKey: string; folderId: number | null | undefined; hideFolderError?: boolean; bar: ReactNode; children: ReactNode }) {
  const { projectKey: key } = props
  const navigate = useNavigate()
  const [search] = useSearchParams()
  const [hidden, setHidden] = useState(readPaneHidden)
  // After a click on "Hide folders" or "Show folders", the focus goes to the other button.
  const toggled = useRef(false)
  const showButton = useRef<HTMLButtonElement>(null)
  const hideButton = useRef<HTMLButtonElement>(null)
  useEffect(() => {
    if (!toggled.current) return
    toggled.current = false
    ;(hidden ? showButton : hideButton).current?.focus()
  }, [hidden])
  const toggle = (hide: boolean) => {
    toggled.current = true
    setHidden(hide)
    try {
      if (hide) localStorage.setItem(paneStorage, 'hidden')
      else localStorage.removeItem(paneStorage)
    } catch {
      // A browser that keeps nothing: the choice lasts until the page closes.
    }
  }

  const list = caseListOf(search)
  // While the case loads, the folder of the address ('all' is no folder of the tree).
  const fromAddress = list.folder === 'all' ? '' : (list.folder ?? '')
  const active = props.folderId === undefined ? fromAddress : props.folderId === null ? 'none' : String(props.folderId)
  const pick = (folder: string) => navigate(`/p/${key}/cases${caseListQuery({ ...list, folder: folder || undefined })}`)

  return (
    <SplitPage
      paneWideOnly
      bar={props.bar}
      pane={
        hidden ? (
          <div className="flex w-10 flex-col items-center py-4">
            <Tooltip>
              <TooltipTrigger asChild>
                <button
                  ref={showButton}
                  type="button"
                  aria-label="Show folders"
                  className="flex size-7 items-center justify-center rounded text-muted-foreground hover:bg-accent hover:text-foreground"
                  onClick={() => toggle(false)}
                >
                  <PanelLeftOpen className="size-4" aria-hidden />
                </button>
              </TooltipTrigger>
              <TooltipContent side="right">Show folders</TooltipContent>
            </Tooltip>
          </div>
        ) : (
          <CaseFolderPane projectKey={key} active={active} onPick={pick} onHide={() => toggle(true)} hideRef={hideButton} hideError={props.hideFolderError} />
        )
      }
    >
      {props.children}
    </SplitPage>
  )
}

/**
 * Holds the version that the editor works from. A newer version from the
 * server (another member saved) must not wipe what the person typed. So the
 * editor moves to the newer version only when it has no changes.
 */
function Loaded(props: { projectKey: string; incoming: Case | null; readOnly: boolean }) {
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
  const [search, setSearch] = useSearchParams()
  const users = useUsers()
  const folders = useFolders(key, 'case')
  const create = useCreateCase(key)
  const save = useSaveCase(key, saved?.number ?? 0)
  // A move to a folder and the archive are two requests, each with its own state.
  const move = useMoveCase(key, saved?.number ?? 0)
  const archive = useMoveCase(key, saved?.number ?? 0)
  const duplicate = useDuplicateCase(key, saved?.number ?? 0)
  const quarantine = useQuarantine(key)
  // The list that the case was opened from, in the address: previous and next follow its folder and its sort.
  const caseList = caseListOf(search)
  const neighbors = useCaseNeighbors(key, saved?.number ?? null, caseList)
  const results = useCaseResults(key, saved?.number ?? null)
  // The newest result of each data row. The results come newest first.
  const lastRun = useMemo(() => {
    const out: Record<string, { status: string; run: number }> = {}
    for (const r of results.data ?? [])
      for (const row of r.rows) if (row.row_key && row.status !== 'untested' && !out[row.row_key]) out[row.row_key] = { status: row.status, run: r.run }
    return out
  }, [results.data])

  // The tab is in the address (?tab=code), so that a link opens it; on the Automation tab also the test (?test=12).
  // The other parts of the address (the list that the case was opened from) stay.
  const tabParam = search.get('tab') ?? ''
  const tab = saved && caseTabs.includes(tabParam) ? tabParam : 'steps'
  const tabHref = (t: string, test?: number) => {
    const next = new URLSearchParams(search)
    if (t === 'steps') next.delete('tab')
    else next.set('tab', t)
    if (test) next.set('test', String(test))
    else next.delete('test')
    return `?${next.toString()}`
  }
  const setTab = (t: string) => setSearch(new URLSearchParams(tabHref(t).slice(1)), { replace: true })
  // An automated case shows the steps of its test first, and keeps its own steps one click away, as the
  // guide that the test must follow. A manual case, and a test with no steps to show, has the guide only.
  const automated = saved?.automation === 'automated'
  const code = useCaseCode(key, saved?.number ?? 0, automated)
  const testSteps =
    automated && code.data && code.data.file !== '' && code.data.compare !== 'gone' && (code.data.steps.length > 0 || code.data.background.length > 0) ? code.data : null
  // null: the default (the steps of the test when there are some).
  const [stepsView, setStepsView] = useState<'code' | 'guide' | null>(null)
  const showTestSteps = testSteps !== null && (stepsView ?? 'code') === 'code'
  // Which test covers each data row (by its number), for the gear before the ID of the row. null: no test covers it.
  // 'unknown': no known test covers it, and a test computes its row with no CI report yet, so it can cover it.
  const rowTests = useMemo(() => {
    const tests = code.data?.tests ?? []
    if (!automated || tests.length === 0) return null
    const out = new Map<number, number | null | 'unknown'>()
    for (const n of code.data?.rows.numbers ?? []) {
      const t = tests.find((t) => t.compare !== 'gone' && (t.all_rows || t.rows.includes(n)))
      out.set(n, t ? t.id : code.data?.rows.unknown ? 'unknown' : null)
    }
    return out
  }, [automated, code.data])

  const start = useMemo(() => (saved ? content(saved) : blank), [saved])
  const [draft, setDraft] = useState<CaseContent>(start)
  const [folderId, setFolderId] = useState<number | null>(saved ? saved.folder_id : Number(search.get('folder')) || null)
  // The popup "Move to folder…" is open.
  const [moving, setMoving] = useState(false)
  const [addParam, setAddParam] = useState<string | null>(null)
  // A {name} in the preconditions and the steps shows in colour, with a card of its parameter.
  const paramInfo: ParamInfo = {
    kind: 'case',
    params: draft.params,
    rows: draft.rows,
    editable: !readOnly,
    onShow: showParam,
    onAdd: setAddParam,
  }
  // The test data is open in the large popup. A new case or version makes a new editor, so it closes then.
  const [dataOpen, setDataOpen] = useState(false)
  const expandRef = useRef<HTMLButtonElement>(null)
  // The header links of the preconditions open a new line, or the picker, through the list.
  const preListRef = useRef<{ addNew: () => void; addShared: () => void }>(null)
  const addPreRef = useRef<HTMLButtonElement>(null)
  const addSharedPreRef = useRef<HTMLButtonElement>(null)
  // The setup steps that show in the popup: an own precondition, or one of a folder.
  const [setupOf, setSetupOf] = useState<{
    own: boolean
    index: number
  } | null>(null)
  const set = (patch: Partial<CaseContent>) => setDraft((d) => ({ ...d, ...patch }))
  const fromFolders = useMemo(() => inherited(folders.data, folderId), [folders.data, folderId])
  const tagsFromFolders = useMemo(() => inheritedTags(folders.data, folderId), [folders.data, folderId])
  const tagList = useTags(key)
  // The definitions of the folders of the case and of the project. A move to another folder shows its definitions at once.
  const outerDefs = useDefinitions(key, { folder: folderId })
  const mentionList = useMemo(() => mentionOptions(draft.definitions, outerDefs.data), [draft.definitions, outerDefs.data])
  // The definition that is open: an own one (its place in the list), a new one (-1), or one to read.
  const [defOpen, setDefOpen] = useState<{
    index: number
    name?: string
  } | null>(null)
  const [defView, setDefView] = useState<DefinitionEntry | null>(null)
  const [previewing, setPreviewing] = useState(false)
  const unknownMentions = useMemo(
    () => (outerDefs.data ? mentionsIn(caseTexts(draft).join('\n')).filter((n) => !findMention(n, mentionList)) : []),
    [draft, mentionList, outerDefs.data],
  )

  const dirty = fingerprint(draft) !== fingerprint(start)
  const busy = create.isPending || save.isPending
  // A change from the menu "More actions" runs: the menu button shows the spinner.
  const menuBusy = duplicate.isPending || archive.isPending || quarantine.isPending || move.isPending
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

  const id = saved ? caseId(key, saved.number) : 'New case'

  // The table of the test data, in the page or in the large popup. Only one of them is on the screen at a time.
  const dataEditor = (large: boolean) => (
    <DataEditor
      params={draft.params}
      rows={draft.rows}
      usedInSteps={used}
      readOnly={readOnly}
      onChange={(params, rows) => set({ params, rows })}
      onAddRow={(values) =>
        // The row goes in when the server answers, on the newest test data. A case that uses a data set now gets no row of its own.
        setDraft((d) =>
          d.data_set_id !== null ? d : { ...d, rows: [...d.rows, { row_key: '', number: 0, values: suggestedValues(d.params, values) }] },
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
      caseNumber={saved?.number}
      rowTest={rowTests ? (n) => (rowTests.has(n) ? (rowTests.get(n) ?? null) : undefined) : undefined}
      testHref={(test) => tabHref('code', test)}
      fill={saved && !readOnly ? { number: saved.number, unsaved: dirty } : undefined}
      dataSet={draft.data_set_id !== null ? { id: draft.data_set_id, name: draft.data_set_name } : null}
      onDataSet={(d) =>
        d
          ? set({ data_set_id: d.id, data_set_name: d.name, params: d.params, rows: d.rows })
          : // The case gets its own copy of the rows: new rows, with new keys. They keep their numbers (IDs) when the saved
            // case uses a data set, as the save keeps them. A data set that was only in this draft gave no IDs to the case:
            // its rows are "New" until the save.
            set({
              data_set_id: null,
              data_set_name: '',
              rows: draft.rows.map((row) => ({ ...row, row_key: '', number: saved?.data_set_id != null ? row.number : 0 })),
            })
      }
      large={large}
    />
  )

  return (
    <form onSubmit={submit} className="flex min-h-0 flex-1 flex-col">
      <EditorLayout
        projectKey={key}
        folderId={folderId}
        bar={
          <PageBar title="Test cases" to={`/p/${key}/cases`}>
            <Button
              type="button"
              variant="outline"
              disabled={uploading}
              title={uploading ? 'Wait for the screenshot to upload' : 'See this case as a tester sees it in a run'}
              onClick={() => setPreviewing(true)}
            >
              <Eye aria-hidden />
              Preview run
            </Button>
            {previewing && (
              <PreviewRunDialog
                projectKey={key}
                number={saved?.number ?? null}
                folderId={folderId}
                draft={draft}
                savedVersion={saved?.version ?? 0}
                unsaved={!saved || dirty}
                onClose={() => setPreviewing(false)}
              />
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
            {moving && (
              <MoveToFolderDialog
                projectKey={key}
                description={saved ? `Choose the folder for ${caseId(key, saved.number)}.` : 'Choose the folder for the new case.'}
                currentId={folderId}
                unsaved={saved !== null && dirty}
                onMove={(id) => {
                  // A new case takes the folder when it is created.
                  if (!saved) {
                    setFolderId(id)
                    return Promise.resolve()
                  }
                  // A move is not a version of the case: it is saved at once, and the changes that are not saved stay.
                  return move.mutateAsync(id === null ? { no_folder: true } : { folder_id: id }).then((c) => {
                    setFolderId(c.folder_id)
                    toast.success(
                      c.folder_id === null
                        ? `Moved ${caseId(key, c.number)} out of its folder`
                        : `Moved ${caseId(key, c.number)} to ${folderPath(folders.data ?? [], c.folder_id)}`,
                    )
                  })
                }}
                onClose={() => setMoving(false)}
              />
            )}
            {!saved && !readOnly && (
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button type="button" variant="outline" size="icon" aria-label="More actions">
                    <MoreHorizontal aria-hidden />
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end">
                  <DropdownMenuItem onSelect={() => setMoving(true)}>Move to folder…</DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenu>
            )}
            {saved && canWrite(me) && (
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button type="button" variant="outline" size="icon" aria-label="More actions" loading={menuBusy}>
                    <MoreHorizontal aria-hidden />
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end">
                  {!readOnly && (
                    <>
                      <DropdownMenuItem disabled={menuBusy} onSelect={() => setMoving(true)}>
                        Move to folder…
                      </DropdownMenuItem>
                      <DropdownMenuSeparator />
                    </>
                  )}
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
        }
      >
        {props.notice}

        <div className="page-col flex flex-col gap-6 px-6 py-6">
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
            <div role="status" className="flex min-h-[58px] flex-wrap items-center gap-3 rounded-xl border border-amber/40 bg-amber-soft px-4 py-3 text-[13px] text-amber">
              {/* The height of the line with its button, so that the page does not move when the button goes away on the Automation tab. */}
              <span className="flex-1">
                {saved.code_compare === 'gone' ? (
                  <b className="font-semibold">testgem cannot find a test of this case in the repository.</b>
                ) : (
                  <>
                    <b className="font-semibold">The test does not follow the guide.</b> A person must decide what to change.
                  </>
                )}
              </span>
              {tab !== 'code' && (
                <Button size="sm" variant="outline" className="text-foreground" onClick={() => setTab('code')}>
                  {saved.code_compare === 'gone' ? 'Open the Automation tab' : 'See why'}
                </Button>
              )}
            </div>
          )}

          <div className="flex flex-col gap-3">
            <div className="flex min-h-8 flex-wrap items-center gap-2">
              {/* folderId follows "Move to folder…": a move shows the new path at once, a failed one keeps the old path. */}
              <FolderPath projectKey={key} folders={folders.data} folderId={folderId} kind="case">
                {saved ? <CopyId id={id} /> : <span className="px-2 py-0.5 font-mono text-xs text-ink-soft">{id}</span>}
              </FolderPath>
              {saved && neighbors.data && neighbors.data.position > 0 && (
                <nav aria-label="Cases of this list" className="ml-auto flex shrink-0 items-center gap-1 text-[13px] text-muted-foreground print:hidden">
                  <span className="mr-1 whitespace-nowrap">
                    {neighbors.data.position} of {neighbors.data.total}
                  </span>
                  <Neighbor projectKey={key} number={neighbors.data.prev} list={caseListQuery(caseList)} label="Previous case">
                    <ChevronLeft aria-hidden />
                  </Neighbor>
                  <Neighbor projectKey={key} number={neighbors.data.next} list={caseListQuery(caseList)} label="Next case">
                    <ChevronRight aria-hidden />
                  </Neighbor>
                </nav>
              )}
            </div>
            <TitleField
              placeholder="Title of the test case"
              value={draft.title}
              disabled={readOnly}
              autoFocus={!saved}
              onValue={(title) => set({ title })}
              className="-mx-[5px] w-[calc(100%+10px)] rounded-md border-transparent bg-transparent px-1 hover:border-border focus:border-input focus:outline-2 focus:outline-ring/40 disabled:hover:border-transparent"
            />
            {(saved || draft.rows.length > 0) && (
              <div className="flex min-h-6 flex-wrap items-center gap-2">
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
            )}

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
              <Meta label="Tags" id="tags">
                <TagInput
                  id="tags"
                  tags={draft.tags}
                  suggestions={tagList.data}
                  readOnly={readOnly}
                  onAdd={(t) => set({ tags: [...draft.tags, t] })}
                  onRemove={(t) => set({ tags: draft.tags.filter((x) => x !== t) })}
                  extra={tagsFromFolders
                    .filter((t) => !draft.tags.includes(t.tag))
                    .map((t) => (
                      <FolderTagChip key={`folder-${t.tag}`} tag={t.tag} folder={t.folder_name} />
                    ))}
                />
              </Meta>
            </div>
          </div>

          <Tabs value={tab} onValueChange={setTab}>
            <TabsList>
              <TabsTrigger value="steps">Steps &amp; data</TabsTrigger>
              {saved && <TabsTrigger value="code">Automation</TabsTrigger>}
              {saved && <TabsTrigger value="map">Code</TabsTrigger>}
              {saved && (
                <TabsTrigger value="results">
                  Results
                  {results.data && results.data.length > 0 ? ` · ${results.data.length}` : ''}
                </TabsTrigger>
              )}
              {saved && <TabsTrigger value="history">History · {saved.versions}</TabsTrigger>}
            </TabsList>

            <TabsContent value="steps" className="flex flex-col gap-10 pt-4">
              <MentionProvider options={mentionList} project={projectOptions(outerDefs.data)} ready={outerDefs.data !== undefined}>
                <Block
                  title="Definitions"
                  hint="Objects that a step can mention as [[name]]."
                  actions={!readOnly && <AddLink onClick={() => setDefOpen({ index: -1 })}>Add a definition</AddLink>}
                >
                  <div className="flex flex-col">
                    {draft.definitions.length > 0 && (
                      <DefinitionLines
                        items={draft.definitions}
                        label="Definitions of this case"
                        openLabel={(name) => (readOnly ? `Open the definition ${name}` : `Change the definition ${name}`)}
                        onOpen={(index) =>
                          readOnly
                            ? setDefView({ ...draft.definitions[index], level: 'case', folder_id: null, folder_name: '', case_number: saved?.number ?? null, updated_at: '', updated_by: null })
                            : setDefOpen({ index })
                        }
                      />
                    )}
                    {draft.definitions.length === 0 && <p className="text-[13px] text-muted-foreground">No definitions.</p>}
                    {!readOnly && unknownMentions.length > 0 && (
                      <div className="mt-2 flex flex-wrap items-center gap-2 rounded-lg bg-amber-soft px-3 py-2 text-[13px] text-amber">
                        The case mentions {unknownMentions.length === 1 ? 'a name' : 'names'} with no definition:
                        {unknownMentions.map((n) => (
                          <button
                            key={n}
                            type="button"
                            onClick={() => setDefOpen({ index: -1, name: n })}
                            className="rounded border border-amber/40 bg-card px-2 py-0.5 text-xs hover:bg-amber-soft"
                          >
                            [[{n}]] · Create definition
                          </button>
                        ))}
                      </div>
                    )}
                  </div>
                  {defOpen && (
                    <DefinitionDialog
                      projectKey={key}
                      ownCategories={draft.definitions.map((d) => d.category)}
                      title={defOpen.index < 0 ? 'New definition' : 'Change definition'}
                      where={`A definition of ${saved ? caseId(key, saved.number) : 'this case'}. It takes the place of a definition with the same name and category of a folder or of the project. It saves with the case.`}
                      action={defOpen.index < 0 ? 'Add definition' : 'Change definition'}
                      initial={defOpen.index >= 0 ? draft.definitions[defOpen.index] : defOpen.name ? fromMention(defOpen.name, [...draft.definitions, ...(outerDefs.data ?? [])]) : undefined}
                      taken={(def) =>
                        draft.definitions.some((d, i) => i !== defOpen.index && sameDef(d, def)) ? 'This case has a definition with this name already.' : ''
                      }
                      onSubmit={(v) => {
                        const i = defOpen.index
                        setDraft((d) => {
                          if (i < 0) return { ...d, definitions: [...d.definitions, { id: 0, ...v } satisfies Definition] }
                          const old = d.definitions[i]
                          const next = { ...d, definitions: d.definitions.map((x, j) => (j === i ? { ...x, ...v } : x)) }
                          // A new name or category also changes the mentions of the case.
                          if (!old || defLabel(old) === defLabel(v)) return next
                          const others = mentionList.map((o) => o.name).filter((n) => defKey(n) !== defKey(defLabel(old)))
                          return renameInCase(next, { name: defLabel(old), alias: old.category ? old.name : undefined }, defLabel(v), others)
                        })
                      }}
                      onDelete={defOpen.index >= 0 ? () => setDraft((d) => ({ ...d, definitions: d.definitions.filter((_, j) => j !== defOpen.index) })) : undefined}
                      onClose={() => setDefOpen(null)}
                    />
                  )}
                  {defView && <DefinitionViewDialog projectKey={key} def={defView} onClose={() => setDefView(null)} />}
                </Block>

                <ParamProvider value={paramInfo}>
                  <Block
                    title="Preconditions"
                    hint="What must be true before step 1."
                    actions={
                      !readOnly && (
                        <>
                          <AddLink ref={addPreRef} onClick={() => preListRef.current?.addNew()}>
                            Add a precondition
                          </AddLink>
                          <AddLink ref={addSharedPreRef} onClick={() => preListRef.current?.addShared()}>
                            Add a shared step
                          </AddLink>
                        </>
                      )
                    }
                  >
                    <div className="flex flex-col gap-1">
                      {/* The preconditions of the folders come first, the top folder first: they are true before the ones of the case. */}
                      <FolderPreconditionList
                        projectKey={key}
                        items={fromFolders}
                        onSteps={(index) => setSetupOf({ own: false, index })}
                        mentionsFor={(id) => folderMentionOptions(outerDefs.data, folders.data, id)}
                      />
                      <PreconditionList
                        ref={preListRef}
                        focusAdd={(kind) => (kind === 'new' ? addPreRef : addSharedPreRef).current?.focus()}
                        empty={fromFolders.length === 0 && <p className="text-[13px] text-muted-foreground">No preconditions.</p>}
                        projectKey={key}
                        items={draft.preconditions}
                        canEdit={!readOnly}
                        label="Preconditions of this case"
                        addSharedTo="this case"
                        onAddShared={(x) =>
                          setDraft((d) => ({
                            ...d,
                            preconditions: [...d.preconditions, sharedPrecondOf(x)],
                          }))
                        }
                        onCommit={(i, text) => {
                          setDraft((d) => ({
                            ...d,
                            preconditions:
                              i < d.preconditions.length
                                ? d.preconditions.map((p, j) => (j === i ? { ...p, text } : p))
                                : [...d.preconditions, { text, steps: [], shared_step: false }],
                          }))
                        }}
                        onDelete={(i) =>
                          setDraft((d) => ({
                            ...d,
                            preconditions: d.preconditions.filter((_, j) => j !== i),
                          }))
                        }
                        onMove={(from, to) =>
                          setDraft((d) => ({
                            ...d,
                            preconditions: moveItem(d.preconditions, from, to),
                          }))
                        }
                        onSteps={(index) => setSetupOf({ own: true, index })}
                      />
                    </div>
                    {setupOf?.own && draft.preconditions[setupOf.index] && (
                      // The dialog keeps the focus, so the card of a {name} has no link to the test data behind it.
                      <ParamProvider value={{ ...paramInfo, onShow: undefined }}>
                        <SetupStepsDialog
                          projectKey={key}
                          text={draft.preconditions[setupOf.index].text}
                          steps={draft.preconditions[setupOf.index].steps}
                          mode={readOnly ? 'read' : 'case'}
                          onDone={(steps) =>
                            setDraft((d) => ({
                              ...d,
                              preconditions: d.preconditions.map((p, j) => (j === setupOf.index ? { ...p, steps } : p)),
                            }))
                          }
                          onClose={() => setSetupOf(null)}
                        />
                      </ParamProvider>
                    )}
                    {setupOf && !setupOf.own && fromFolders[setupOf.index] && (
                      // A precondition of a folder mentions the definitions of that folder, not the ones of the case, and has no parameters.
                      <ParamProvider value={null}>
                        <MentionProvider options={folderMentionOptions(outerDefs.data, folders.data, fromFolders[setupOf.index].folder_id)}>
                          <SetupStepsDialog
                            projectKey={key}
                            text={fromFolders[setupOf.index].text}
                            steps={fromFolders[setupOf.index].steps}
                            mode="read"
                            folder={{
                              id: fromFolders[setupOf.index].folder_id,
                              name: fromFolders[setupOf.index].folder_name,
                            }}
                            onClose={() => setSetupOf(null)}
                          />
                        </MentionProvider>
                      </ParamProvider>
                    )}
                  </Block>
                </ParamProvider>

                {saved && (
                  <Block title="Linked issues">
                    <Issues projectKey={key} number={saved.number} readOnly={readOnly} />
                  </Block>
                )}

                <ParamProvider value={paramInfo}>
                  <Block
                    title="Steps"
                    hint={testSteps ? (showTestSteps ? 'The steps of the automated test.' : 'The steps that the test must follow. A run shows them.') : undefined}
                    actions={
                      testSteps && (
                        <div role="radiogroup" aria-label="Steps to show" className="flex rounded-lg border p-0.5 text-[13px]">
                          {(['code', 'guide'] as const).map((v) => (
                            <button
                              key={v}
                              type="button"
                              role="radio"
                              aria-checked={showTestSteps === (v === 'code')}
                              onClick={() => setStepsView(v)}
                              className="rounded-md px-2.5 py-0.5 text-ink-soft transition-colors hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none aria-checked:bg-accent aria-checked:font-semibold aria-checked:text-foreground"
                            >
                              {v === 'code' ? 'Automation' : 'Guide'}
                            </button>
                          ))}
                        </div>
                      )
                    }
                  >
                    {automated && code.isPending && <SkeletonLines lines={3} className="max-w-xl" label="Loading the steps" />}
                    {showTestSteps && (
                      <div className="flex flex-col gap-3">
                        <CodeSteps c={testSteps} />
                        <p className="text-xs text-muted-foreground">
                          From{' '}
                          {testSteps.url ? (
                            <a href={testSteps.url} target="_blank" rel="noreferrer" className="font-mono text-blue hover:underline">
                              {testSteps.file}
                            </a>
                          ) : (
                            <span className="font-mono">{testSteps.file}</span>
                          )}{' '}
                          at the last sync. To change these steps, change the test.
                        </p>
                      </div>
                    )}
                    {/* The editor stays on the page while the steps of the test show: its open rows and its focus are kept. */}
                    <div hidden={showTestSteps || (automated && code.isPending)} className="flex flex-col gap-2.5">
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
                    </div>
                  </Block>
                </ParamProvider>

                <Block
                  id="test-data"
                  title="Test data"
                  note={rowTests && code.data && code.data.rows.total > 0 && <RowKey rows={code.data.rows} href={tabHref('code')} />}
                  actions={draft.params.length > 0 && <ExpandButton ref={expandRef} open={false} onClick={() => setDataOpen(true)} />}
                >
                  {dataOpen ? <p className="text-[13px] text-muted-foreground">The test data is open in a large view.</p> : dataEditor(false)}
                </Block>
                <Dialog open={dataOpen} onOpenChange={setDataOpen}>
                  <DialogContent
                    className="flex h-[90vh] w-[95vw] max-w-none flex-col sm:max-w-none"
                    // The button that opened the popup gets the focus back, also after the table in the page shows again.
                    onCloseAutoFocus={(e) => {
                      e.preventDefault()
                      expandRef.current?.focus()
                    }}
                  >
                    <DialogHeader>
                      <DialogTitle>Test data</DialogTitle>
                      <DialogDescription>
                        {readOnly
                          ? 'Read only.'
                          : draft.data_set_id !== null
                            ? 'The rows come from the data set. Change them with "Edit data set".'
                            : dirty
                            ? 'Changes stay in the case when you close this view. Save the case to keep them.'
                            : 'Edits here change the case. Save the case to keep them.'}
                      </DialogDescription>
                    </DialogHeader>
                    <div className="flex min-h-0 flex-1 flex-col overflow-y-auto">{dataEditor(true)}</div>
                    <DialogFooter>
                      <Button type="button" onClick={() => setDataOpen(false)}>
                        Done
                      </Button>
                    </DialogFooter>
                  </DialogContent>
                </Dialog>
              </MentionProvider>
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
      </EditorLayout>
    </form>
  )
}

/**
 * A link to the previous or the next case of the list, with the list in its address (list). With no such case it is a
 * button that is off.
 */
function Neighbor(props: { projectKey: string; number: number | null; list: string; label: string; children: React.ReactNode }) {
  if (props.number === null)
    return (
      <Button type="button" variant="outline" size="icon-sm" disabled aria-label={`${props.label}: none`}>
        {props.children}
      </Button>
    )
  const id = caseId(props.projectKey, props.number)
  return (
    <Button asChild variant="outline" size="icon-sm">
      <Link to={`/p/${props.projectKey}/cases/${props.number}${props.list}`} aria-label={`${props.label}: ${id}`} title={`${props.label}: ${id}`}>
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

/** The count of the data rows with a test and with no test, next to the title "Test data", and a link to the tests. */
function RowKey({ rows, href }: { rows: CaseTestRows; href: string }) {
  const untested = rows.untested.length
  return (
    <span className="inline-flex flex-wrap items-center gap-1.5 text-[13px] text-muted-foreground">
      <RowGear automated />
      {rows.total - untested} automated
      {untested > 0 && (
        <>
          <span aria-hidden>·</span>
          {rows.unknown ? <RowGear unknown /> : <RowGear automated={false} />}
          {untested} {rows.unknown ? 'not known yet' : 'not automated'}
        </>
      )}
      <span aria-hidden>·</span>
      <Link to={href} className="font-medium text-blue hover:underline">
        See the tests
      </Link>
    </span>
  )
}

/** The tabs of a saved case, as the address names them. */
const caseTabs = ['steps', 'code', 'map', 'results', 'history']

function Block({
  id: sectionId,
  title,
  hint,
  note,
  actions,
  children,
}: {
  id?: string
  title: string
  hint?: string
  note?: ReactNode
  actions?: ReactNode
  children: React.ReactNode
}) {
  const id = useId()
  return (
    // A section with an id can take the focus, for a link to it.
    <section id={sectionId} tabIndex={sectionId ? -1 : undefined} aria-labelledby={id} className="flex flex-col gap-2.5 outline-none">
      <SectionHead id={id} title={title} hint={hint} note={note} actions={actions || undefined} />
      {children}
    </section>
  )
}

