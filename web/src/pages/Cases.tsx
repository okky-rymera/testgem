import { ArrowDown, ArrowUp, ArrowUpDown, ListChecks, Loader2, MoreHorizontal, Plus, Sparkles } from 'lucide-react'
import { useRef, useState, type CSSProperties } from 'react'
import { Link, Navigate, useParams } from 'react-router'
import { toast } from 'sonner'

import { errorText } from '@/api/client'
import type { Folder } from '@/api/types'
import { canWrite, useCases, useDefinitions, useFolderActions, useFolders, useMe } from '@/api/hooks'
import { Empty, PageBar, SplitPage } from '@/components/AppShell'
import { CopyIdButton } from '@/components/CopyId'
import { Bar, Late, Reloading, SkeletonCount } from '@/components/Loading'
import { Avatar, Pill, StatusPill, Tag } from '@/components/case-bits'
import { BulkBar } from '@/components/BulkBar'
import { DraftDialog } from '@/components/DraftDialog'
import { FolderIdTag } from '@/components/Definitions'
import { FolderPath } from '@/components/FolderPath'
import { FolderDefinitions } from '@/components/FolderDefinitions'
import { FolderHeading } from '@/components/FolderHeading'
import { FolderHistoryDialog } from '@/components/FolderHistory'
import { MentionProvider } from '@/components/Mentions'
import { FolderPreconditions } from '@/components/FolderPreconditions'
import { FolderTags } from '@/components/FolderTags'
import { CaseFolderPane } from '@/components/CaseFolderPane'
import { AddLink } from '@/components/Preconditions'
import { MoveToFolderDialog } from '@/components/MoveToFolderDialog'
import { NameDialog } from '@/components/NameDialog'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { mentionOptions, projectOptions } from '@/lib/mentions'
import { cn } from '@/lib/utils'
import { ClampedTitle } from '@/components/ClampedTitle'
import { caseId, caseListQuery, idTextWidth, caseSortOf, folderPath, folderTotals, preconditionsAbove, priorityName, resultColor, resultName, showError, useDelayed, useSearchChange, type CaseSort } from '@/lib/helpers'


const PAGE = 50
// The ID column is 136 px, or wider for a long project key (--id-col, set by the list).
const cols = 'grid grid-cols-[var(--id-col,136px)_minmax(220px,1fr)_104px_88px_minmax(120px,200px)_96px_150px]'

type FolderDialog = { mode: 'new'; parent: number | null } | { mode: 'history'; id: number } | { mode: 'move'; id: number } | null

export function Cases() {
  const key = useParams().key!
  const me = useMe()
  const folders = useFolders(key, 'case')
  const actions = useFolderActions(key)
  const [search, change] = useSearchChange()
  const [dialog, setDialog] = useState<FolderDialog>(null)
  const [drafting, setDrafting] = useState(false)
  const [picked, setPicked] = useState<{ view: string; numbers: number[] }>({ view: '', numbers: [] })
  // The folder whose first precondition is open in a new line, from the link in the heading.
  const [addingPre, setAddingPre] = useState<number | null>(null)
  // The folder whose field "Add a tag" is open.
  const [addingTag, setAddingTag] = useState<number | null>(null)
  const addPreButton = useRef<HTMLButtonElement>(null)
  const addSharedPreButton = useRef<HTMLButtonElement>(null)
  // The folder whose first definition is open in the dialog, from the link in the heading.
  const [addingDef, setAddingDef] = useState<number | null>(null)
  const preList = useRef<{ addNew: () => void; addShared: () => void }>(null)
  // The column heading that was clicked last, for its spinner while the new order loads.
  const [sorting, setSorting] = useState<CaseSort | null>(null)

  const folder = search.get('folder') ?? ''
  const page = Number(search.get('page') ?? '1')
  const set = (name: string, value: string) => {
    setSorting(null)
    change((next) => {
      if (value) next.set(name, value)
      else next.delete(name)
      if (name !== 'page') next.delete('page')
    })
  }

  const list = folders.data ?? []
  const current = list.find((f) => String(f.id) === folder)
  const historyOf = dialog?.mode === 'history' ? list.find((f) => f.id === dialog.id) : undefined
  const movingOf = dialog?.mode === 'move' ? list.find((f) => f.id === dialog.id) : undefined
  // The folder that moved last: the tree opens its new place, so it stays in view.
  const [revealed, setRevealed] = useState<number | null>(null)

  /** Moves a folder, with all that is in it, and says where. The message has "Undo", which moves it back. */
  function moveFolder(f: Folder, parent: number | null) {
    const from = f.parent_id
    const place = (id: number | null) => (id === null ? 'to the top level' : `into “${folderPath(list, id)}”`)
    const there = place(parent)
    const back = place(from)
    return actions.move.mutateAsync({ id: f.id, parent }).then(() => {
      setRevealed(f.id)
      toast.success(`Moved “${f.name}” ${there}`, {
        action: {
          label: 'Undo',
          onClick: () => {
            // The message closes at the click: a new one says that the folder goes back.
            const wait = toast.loading(`Moving “${f.name}” back…`)
            actions.move.mutateAsync({ id: f.id, parent: from }).then(
              () => toast.success(`Moved “${f.name}” back ${back}`, { id: wait }),
              (err) => {
                toast.dismiss(wait)
                showError(err)
              },
            )
          },
        },
      })
    })
  }
  // The definitions that the open folder can mention: its own, the ones of the folders above, and the project.
  const defs = useDefinitions(key, { folder: current?.id ?? null }, current !== undefined)
  const ownDefs = (defs.data ?? []).filter((d) => d.level === 'folder' && d.folder_id === current?.id).length
  // The heading has the add links of the parts that are empty: "Add a definition" while the folder has no own
  // definition, "Add a tag" while it has no tag and no own precondition, "Add a precondition" and "Add a shared step"
  // while no precondition shows (none of its own, none of the folders above: else they are by the title Preconditions).
  const noPrecondition = current !== undefined && canWrite(me) && current.preconditions.length === 0 && addingPre !== current.id
  const tagInHeading = noPrecondition && current.tags.length === 0 && addingTag !== current.id
  const preInHeading = noPrecondition && preconditionsAbove(list, current).length === 0
  const addDefinition = current !== undefined && canWrite(me) && defs.data !== undefined && ownDefs === 0
  const params: Record<string, string> = { limit: String(PAGE), offset: String((page - 1) * PAGE) }
  if (folder) params.folder = folder
  // The sort of a column. With no sort in the address: by title, A to Z.
  const shownSort = caseSortOf(search) ?? { sort: 'title' as const, desc: false }
  params.sort = shownSort.sort
  if (shownSort.desc) params.dir = 'desc'
  // A case opened from the list goes on in its order: previous and next follow the folder and the sort of the list.
  const caseList = caseListQuery({ folder: folder || 'all', ...shownSort })
  // A click on the sorted column turns the direction; another column sorts ascending. A new sort goes to page 1.
  const sortOn = (col: CaseSort) => {
    const desc = shownSort.sort === col ? !shownSort.desc : false
    setSorting(col)
    change((next) => {
      if (col === 'title' && !desc) next.delete('sort')
      else next.set('sort', col)
      if (desc) next.set('dir', 'desc')
      else next.delete('dir')
      next.delete('page')
    })
  }
  const sortHeading = (col: CaseSort, name: string) => (
    <SortHeading
      name={name}
      dir={shownSort.sort === col ? (shownSort.desc ? 'descending' : 'ascending') : null}
      busy={cases.isPlaceholderData && sorting === col}
      onClick={() => sortOn(col)}
    />
  )
  // A folder in the address waits for the list of folders: the switch needs it.
  const folderWaits = folder !== '' && folder !== 'none' && folders.isPending
  // An old address with a search or a filter goes to the search page (below), with no request of the list.
  const moved = ['q', 'status', 'priority', 'owner', 'tag'].filter((n) => search.get(n))
  const cases = useCases(key, params, !folderWaits && moved.length === 0)

  const heading = folder === 'none' ? 'No folder' : (current?.name ?? (folderWaits ? 'Test cases' : 'All test cases'))
  const total = cases.data?.total ?? 0
  // The rows wait for the first answer, and for the folder of the address.
  // An empty old view is no guide to the new one: "No test cases" and "0 cases" wait for the answer too.
  const rowsWait = cases.isPending || folderWaits || (cases.isPlaceholderData && total === 0)
  const totals = folderTotals(list)
  // The cases of the folders inside the open one, for the empty list of a folder with no own case.
  const inside = current ? (totals.get(current.id) ?? 0) - current.count : 0

  // The selection is for one view of the list. Another folder or page starts with no selection.
  const view = search.toString()
  const shown = (cases.data?.cases ?? []).map((c) => c.number)
  const selected = picked.view === view ? picked.numbers.filter((n) => shown.includes(n)) : []
  const select = (numbers: number[]) => setPicked({ view, numbers })
  const pickedTags = [...new Set((cases.data?.cases ?? []).filter((c) => selected.includes(c.number)).flatMap((c) => c.tags))].sort()
  const editable = canWrite(me)

  // The search and the filters are on the search page now: an old address with them goes there.
  if (moved.length > 0) {
    const to = new URLSearchParams()
    for (const n of [...moved, 'folder']) if (search.get(n)) to.set(n, search.get(n)!)
    return <Navigate to={`/p/${key}/search?${to}`} replace />
  }

  return (
    <>
      <SplitPage
        bar={
          <PageBar title="Test cases" headingBelow>
            {canWrite(me) && (
              <>
                <Button variant="outline" className="border-blue-line bg-blue-soft text-blue-dark hover:bg-blue-soft-hover hover:text-blue-dark" onClick={() => setDrafting(true)}>
                  <Sparkles aria-hidden /> Draft cases with AI
                </Button>
                <Button asChild>
                  <Link to={`/p/${key}/cases/new${current ? `?folder=${current.id}` : ''}`}>New case</Link>
                </Button>
              </>
            )}
          </PageBar>
        }
        pane={
          <CaseFolderPane
            projectKey={key}
            active={folder}
            onPick={(f) => set('folder', f)}
            reveal={revealed}
            // The case list shows the same error (a project that the member cannot open): say it one time.
            hideError={cases.isError}
            actions={
              canWrite(me) && (
                <button
                  type="button"
                  aria-label="New folder"
                  title="New folder"
                  className="flex size-6 items-center justify-center rounded hover:bg-accent hover:text-foreground"
                  onClick={() => setDialog({ mode: 'new', parent: null })}
                >
                  <Plus className="size-4" aria-hidden />
                </button>
              )
            }
            menu={
              canWrite(me)
                ? (f, tabIndex) => {
                    // The menu closes at the click: its button shows the spinner until the folder is gone.
                    const deleting = actions.remove.isPending && actions.remove.variables === f.id
                    return (
                    <DropdownMenu>
                      <DropdownMenuTrigger asChild>
                        <button
                          type="button"
                          tabIndex={tabIndex}
                          aria-label={`Actions for folder ${f.name}`}
                          aria-busy={deleting || undefined}
                          className={cn(
                            'flex size-6 items-center justify-center rounded opacity-0 group-hover:opacity-100 group-focus-within:opacity-100 group-aria-selected:opacity-100 hover:bg-background focus-visible:opacity-100 data-[state=open]:opacity-100 [@media(hover:none)]:opacity-100',
                            deleting && 'opacity-100',
                          )}
                        >
                          {deleting ? (
                            <Loader2 className="size-4 animate-spin motion-reduce:animate-none" aria-hidden />
                          ) : (
                            <MoreHorizontal className="size-4" aria-hidden />
                          )}
                        </button>
                      </DropdownMenuTrigger>
                      <DropdownMenuContent align="start">
                        <DropdownMenuItem disabled={deleting} onSelect={() => setDialog({ mode: 'new', parent: f.id })}>New folder inside</DropdownMenuItem>
                        <DropdownMenuItem disabled={deleting} onSelect={() => setDialog({ mode: 'move', id: f.id })}>Move to folder…</DropdownMenuItem>
                        <DropdownMenuItem disabled={deleting} onSelect={() => setDialog({ mode: 'history', id: f.id })}>History</DropdownMenuItem>
                        <DropdownMenuItem
                          variant="destructive"
                          disabled={deleting}
                          onSelect={() => {
                            if (confirm(`Delete the folder "${f.name}" and the folders in it, with their preconditions and definitions? The test cases stay in the project, with no folder.`)) {
                              actions.remove.mutateAsync(f.id).then(() => {
                                // The open folder is gone: the list shows all cases. The address of now, not of the click.
                                if (new URLSearchParams(window.location.search).get('folder') === String(f.id)) set('folder', '')
                              }, showError)
                            }
                          }}
                        >
                          Delete folder
                        </DropdownMenuItem>
                      </DropdownMenuContent>
                    </DropdownMenu>
                    )
                  }
                : undefined
            }
          />
        }
      >
        <section aria-label={heading} className="page-col flex min-w-0 flex-col">
          <header className="px-6 pt-[18px] pb-2">
            {current ? (
              <>
                {/* The folders that this folder is in; its own name is the title below. */}
                <FolderPath projectKey={key} folders={list} folderId={current.parent_id} kind="case">
                  <FolderIdTag projectKey={key} id={current.id} />
                </FolderPath>
                <FolderHeading
                  key={current.id}
                  folder={current}
                  canEdit={canWrite(me)}
                  onSave={(change) => actions.update.mutateAsync({ id: current.id, ...change })}
                  addLinks={
                    tagInHeading || addDefinition || preInHeading ? (
                      <>
                        {tagInHeading && <AddLink onClick={() => setAddingTag(current.id)}>Add a tag</AddLink>}
                        {addDefinition && <AddLink onClick={() => setAddingDef(current.id)}>Add a definition</AddLink>}
                        {preInHeading && (
                          <>
                            <AddLink
                              ref={addPreButton}
                              onClick={() => {
                                setAddingPre(current.id)
                                preList.current?.addNew()
                              }}
                            >
                              Add a precondition
                            </AddLink>
                            <AddLink ref={addSharedPreButton} onClick={() => preList.current?.addShared()}>
                              Add a shared step
                            </AddLink>
                          </>
                        )}
                      </>
                    ) : undefined
                  }
                />
                <FolderTags
                  key={`tags-${current.id}`}
                  projectKey={key}
                  folder={current}
                  canEdit={canWrite(me)}
                  adding={addingTag === current.id}
                  onAddingChange={(on) => setAddingTag(on ? current.id : null)}
                  inHeading={noPrecondition}
                />
                <FolderDefinitions
                  key={`def-${current.id}`}
                  projectKey={key}
                  folder={current}
                  defs={defs.data}
                  loading={defs.isPending}
                  error={defs.error}
                  canEdit={canWrite(me)}
                  adding={addingDef === current.id}
                  onAddingEnd={() => setAddingDef(null)}
                />
                <MentionProvider options={mentionOptions([], defs.data)} project={projectOptions(defs.data)} ready={defs.data !== undefined}>
                  <FolderPreconditions
                    key={`pre-${current.id}`}
                    projectKey={key}
                    folder={current}
                    folders={list}
                    defs={defs.data}
                    canEdit={canWrite(me)}
                    adding={addingPre === current.id}
                    listRef={preList}
                    onAddingEnd={() => setAddingPre(null)}
                    focusHeadingAdd={(kind) => (kind === 'new' ? addPreButton : addSharedPreButton).current?.focus()}
                  />
                </MentionProvider>
              </>
            ) : folderWaits ? (
              // The name of the folder comes with the list of folders.
              <div aria-busy="true" aria-label="Loading the folder" className="flex h-9 items-center">
                <Late>
                  <Bar className="h-5 w-48" />
                </Late>
              </div>
            ) : (
              <h1 className="flex h-9 items-center font-display text-xl leading-tight font-semibold">{heading}</h1>
            )}
          </header>
          <div className="flex min-h-[34px] flex-wrap items-center gap-2 border-b px-6 pb-3.5">
            <span className="ml-auto text-[13px] whitespace-nowrap text-muted-foreground">
              {cases.isError ? null : rowsWait ? <Late><SkeletonCount /></Late> : `${total} ${total === 1 ? 'case' : 'cases'}`}
            </span>
          </div>

          {cases.isError && <p className="px-6 py-5 text-sm text-red">{errorText(cases.error)}</p>}

          <BulkBar projectKey={key} selected={selected} tags={pickedTags} onDone={() => select([])} />

          {/* Another folder or page keeps the old rows, lighter, until the new ones come. */}
          <Reloading busy={cases.isPlaceholderData}>
          {cases.isSuccess && !rowsWait && total === 0 ? (
            <Empty icon={<ListChecks aria-hidden />} title={inside > 0 ? 'No cases directly in this folder' : 'No test cases here yet'}>
              {inside > 0 ? (
                <p>
                  The folders inside it have {inside} {inside === 1 ? 'case' : 'cases'}. Open one in the folder list.
                </p>
              ) : (
                <p>A test case says what to do, step by step, and what must happen.</p>
              )}
              {canWrite(me) && (
                <Button asChild>
                  <Link to={`/p/${key}/cases/new${current ? `?folder=${current.id}` : ''}`}>Write the first case</Link>
                </Button>
              )}
            </Empty>
          ) : (
            <div className="overflow-x-auto" style={{ '--id-col': `${caseIdColumn(key)}px` } as CSSProperties}>
              <div className="min-w-[calc(808px+var(--id-col))]">
                <div className="flex items-center border-b bg-surface-soft">
                  {editable && (
                    <span className="flex w-10 shrink-0 justify-end">
                      {shown.length > 0 && (
                        <Checkbox
                          aria-label="Select all cases"
                          checked={selected.length > 0 && selected.length === shown.length ? true : selected.length > 0 ? 'indeterminate' : false}
                          onCheckedChange={(on) => select(on === true ? shown : [])}
                        />
                      )}
                    </span>
                  )}
                <div role="row" className={cn(cols, 'flex-1 items-center text-xs font-semibold text-muted-foreground [&>span]:px-3 [&>span]:py-2.5', !editable && '[&>span:first-child]:pl-6')}>
                  {sortHeading('id', 'ID')}
                  {sortHeading('title', 'Title')}
                  {sortHeading('status', 'Status')}
                  {sortHeading('priority', 'Priority')}
                  <span role="columnheader">Tags</span>
                  <span role="columnheader">Last 5 runs</span>
                  {sortHeading('owner', 'Owner')}
                </div>
                </div>
                {rowsWait && <CaseRowsSkeleton editable={editable} />}
                {!rowsWait && cases.data?.cases.map((c) => (
                  <div key={c.number} className={cn('group relative flex items-center border-b border-line-soft hover:bg-surface-soft', selected.includes(c.number) && 'bg-blue-soft/60')}>
                  {editable && (
                    <span className="flex w-10 shrink-0 justify-end">
                      <Checkbox
                        aria-label={`Select ${caseId(key, c.number)}`}
                        checked={selected.includes(c.number)}
                        onCheckedChange={(on) => select(on === true ? [...selected, c.number] : selected.filter((n) => n !== c.number))}
                      />
                    </span>
                  )}
                  <Link
                    to={`/p/${key}/cases/${c.number}${caseList}`}
                    className={cn(cols, 'min-h-[52px] flex-1 items-center text-[13px] [&>span]:px-3', !editable && '[&>span:first-child]:pl-6')}
                  >
                    <span className="font-mono text-xs whitespace-nowrap text-muted-foreground">
                      {caseId(key, c.number)}
                    </span>
                    <span className="min-w-0 py-2">
                      <ClampedTitle text={c.title} className="text-sm font-medium" />
                    </span>
                    <span className="flex flex-wrap items-center gap-1">
                      <StatusPill c={c} />
                      {c.quarantined && <Pill className="bg-purple-soft text-purple">Quarantined</Pill>}
                    </span>
                    <span className="text-ink-soft">{priorityName[c.priority]}</span>
                    <span className="flex min-w-0 items-center gap-1 overflow-hidden">
                      {c.tags.slice(0, 2).map((t) => (
                        <Tag key={t}>{t}</Tag>
                      ))}
                      {c.tags.length > 2 && (
                        <span title={c.tags.slice(2).join(', ')} className="rounded border border-line-strong px-1.5 text-xs font-medium text-ink-soft">
                          +{c.tags.length - 2}
                        </span>
                      )}
                    </span>
                    <span className="flex items-center gap-[3px]">
                      {c.last_runs.length === 0 ? (
                        <span className="text-xs text-muted-foreground">Not run yet</span>
                      ) : (
                        <span role="img" aria-label={`Last ${c.last_runs.length} runs, oldest first: ${c.last_runs.map((s) => resultName[s]).join(', ')}`} className="flex gap-[3px]">
                          {c.last_runs.map((s, i) => (
                            <span key={i} title={resultName[s]} className={cn('h-3.5 w-2 rounded-sm', resultColor[s])} />
                          ))}
                        </span>
                      )}
                    </span>
                    <span className="flex items-center gap-2 truncate text-ink-soft">
                      {c.owner && (
                        <>
                          <Avatar name={c.owner.name} id={c.owner.id} />
                          <span className="truncate">{c.owner.name}</span>
                        </>
                      )}
                    </span>
                  </Link>
                  {/* The copy button sits over the right end of the ID cell, outside the link (no button inside a link). The ID
                      cell is --id-col wide, after the checkbox column (40 px) of an editable list. */}
                  <CopyIdButton
                    id={caseId(key, c.number)}
                    className={cn(
                      'absolute opacity-0 group-hover:opacity-100 focus-visible:opacity-100',
                      editable ? 'left-[calc(var(--id-col)+12px)]' : 'left-[calc(var(--id-col)-24px)]',
                    )}
                  />
                  </div>
                ))}
              </div>
            </div>
          )}

          </Reloading>

          {total > PAGE && (
            <nav aria-label="Pagination" className="flex items-center gap-1.5 px-6 py-3.5 text-[13px] text-muted-foreground">
              <span className="flex-1">
                {(page - 1) * PAGE + 1}–{Math.min(page * PAGE, total)} of {total}
              </span>
              <Button variant="outline" size="sm" disabled={page <= 1} onClick={() => set('page', String(page - 1))}>
                Previous
              </Button>
              <Button variant="outline" size="sm" disabled={page * PAGE >= total} onClick={() => set('page', String(page + 1))}>
                Next
              </Button>
            </nav>
          )}
        </section>
      </SplitPage>

      {drafting && <DraftDialog projectKey={key} folderId={current?.id ?? null} onClose={() => setDrafting(false)} />}
      {dialog?.mode === 'new' && (
        <NameDialog
          title="New folder"
          label="Folder name"
          action="Create folder"
          onClose={() => setDialog(null)}
          // The new folder opens, so the tree also opens the folders above it.
          onSubmit={(name) => actions.create.mutateAsync({ name, description: null, parent_id: dialog.parent, kind: 'case' }).then((f) => set('folder', String(f.id)))}
        />
      )}
      {historyOf && <FolderHistoryDialog projectKey={key} folder={historyOf} onClose={() => setDialog(null)} />}
      {movingOf && (
        <MoveToFolderDialog
          projectKey={key}
          description={`Choose the new place of the folder “${movingOf.name}”. The folders and the test cases in it move with it.`}
          currentId={movingOf.parent_id}
          noneLabel="Top level"
          moving={movingOf.id}
          onMove={(parent) => moveFolder(movingOf, parent)}
          onClose={() => setDialog(null)}
        />
      )}
    </>
  )
}

/** A column heading that sorts the list: a button with the arrow of the sorted column, and `aria-sort`. */
function SortHeading({ name, dir, busy, onClick }: { name: string; dir: 'ascending' | 'descending' | null; busy: boolean; onClick: () => void }) {
  const Arrow = dir === 'descending' ? ArrowDown : ArrowUp
  // The arrow turns at once; after LOAD_DELAY a spinner shows in its place until the new order comes.
  const late = useDelayed(busy)
  return (
    <span role="columnheader" aria-sort={dir ?? undefined}>
      <button
        type="button"
        onClick={onClick}
        className={cn(
          'group/sort -mx-1 -my-0.5 inline-flex items-center gap-1 rounded px-1 py-0.5 hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-ring [&_svg]:size-3.5',
          dir && 'text-foreground',
        )}
      >
        {name}
        {late ? (
          <Loader2 aria-hidden className="animate-spin motion-reduce:animate-none" />
        ) : dir ? (
          <Arrow aria-hidden />
        ) : (
          <ArrowUpDown aria-hidden className="opacity-0 group-hover/sort:opacity-100 group-focus-visible/sort:opacity-100 [@media(hover:none)]:opacity-100" />
        )}
      </button>
    </span>
  )
}

/** The width of the ID column: KEY-TC and 5 digits, with the padding of the first cell (24 px left, 12 px right). */
function caseIdColumn(key: string) {
  return Math.max(136, idTextWidth(key.length + 8) + 36)
}

/** The rows of the case list while it loads for the first time: gray bars in the columns of a case. */
function CaseRowsSkeleton({ editable }: { editable: boolean }) {
  const widths = [62, 48, 74, 55, 68, 42]
  return (
    <Late>
      <div aria-busy="true" aria-label="Loading the cases">
        {widths.map((w, r) => (
          <div key={r} className="flex items-center border-b border-line-soft">
            {editable && <span className="w-10 shrink-0" />}
            <span className={cn(cols, 'min-h-[52px] flex-1 items-center [&>span]:px-3', !editable && '[&>span:first-child]:pl-6')}>
              <span><Bar className="w-14" /></span>
              <span><Bar style={{ width: `${w}%` }} /></span>
              <span><Bar className="w-14" /></span>
              <span><Bar className="w-12" /></span>
              <span><Bar className="w-16" /></span>
              <span><Bar className="w-16" /></span>
              <span><Bar className="w-24" /></span>
            </span>
          </div>
        ))}
      </div>
    </Late>
  )
}
