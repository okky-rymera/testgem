import { ChevronRight, Folder as FolderIcon, ListChecks, Loader2, MoreHorizontal, Plus, Sparkles } from 'lucide-react'
import { useRef, useState } from 'react'
import { toast } from 'sonner'
import { Link, useParams, useSearchParams } from 'react-router'

import { errorText } from '@/api/client'
import { canWrite, useBulkCases, useCaseCounts, useCases, useFolderActions, useFolders, useMe, useProject, useTags, useUsers } from '@/api/hooks'
import type { CaseBulk, Folder } from '@/api/types'
import { Empty, PageBar, SplitPage } from '@/components/AppShell'
import { Bar, Late, Reloading, SkeletonCount, SkeletonList } from '@/components/Loading'
import { Avatar, Pill, StatusPill, Tag } from '@/components/case-bits'
import { DraftDialog } from '@/components/DraftDialog'
import { FolderHeading } from '@/components/FolderHeading'
import { FolderPreconditions } from '@/components/FolderPreconditions'
import { AddLink } from '@/components/Preconditions'
import { NameDialog } from '@/components/NameDialog'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { cn } from '@/lib/utils'
import { caseId, folderPath, priorityName, resultColor, resultName, showError, useDebounced } from '@/lib/helpers'


const PAGE = 50
const cols = 'grid grid-cols-[112px_minmax(220px,1fr)_104px_88px_minmax(120px,200px)_96px_150px]'

type FolderDialog = { mode: 'new'; parent: number | null } | null

export function Cases() {
  const key = useParams().key!
  const me = useMe()
  const project = useProject(key)
  const folders = useFolders(key, 'case')
  const tags = useTags(key)
  const counts = useCaseCounts(key)
  const actions = useFolderActions(key)
  const [search, setSearch] = useSearchParams()
  const [dialog, setDialog] = useState<FolderDialog>(null)
  const [drafting, setDrafting] = useState(false)
  const users = useUsers()
  const bulk = useBulkCases(key)
  const [picked, setPicked] = useState<{ view: string; numbers: number[] }>({ view: '', numbers: [] })
  const [addingTag, setAddingTag] = useState(false)
  // The folder whose first precondition is open in a new line, from the link in the heading.
  const [addingPre, setAddingPre] = useState<number | null>(null)
  const addPreButton = useRef<HTMLButtonElement>(null)
  const preList = useRef<{ addNew: () => void; addShared: () => void }>(null)

  const folder = search.get('folder') ?? ''
  const text = search.get('q') ?? ''
  const page = Number(search.get('page') ?? '1')
  const set = (name: string, value: string) =>
    setSearch(
      (prev) => {
        const next = new URLSearchParams(prev)
        if (value) next.set(name, value)
        else next.delete(name)
        if (name !== 'page') next.delete('page')
        return next
      },
      { replace: true },
    )

  const params: Record<string, string> = { limit: String(PAGE), offset: String((page - 1) * PAGE) }
  const q = useDebounced(text)
  if (q) params.q = q
  for (const name of ['folder', 'priority', 'tag', 'status', 'owner'])
    if (search.get(name)) params[name] = search.get(name)!
  // "status" is one filter on the screen, and three separate fields on the server.
  if (params.status) {
    const s = params.status
    delete params.status
    if (s === 'flaky') params.flaky = '1'
    else if (s === 'quarantined') params.quarantined = '1'
    else if (s === 'ready') params.ready = '1'
    else if (s === 'draft') params.review_state = 'draft'
    else if (s === 'drifted') params.sync_state = 'drifted'
    else params.automation = s
  }
  const cases = useCases(key, params)

  const list = folders.data ?? []
  const current = list.find((f) => String(f.id) === folder)
  // A folder in the address waits for the list of folders: its name is not known yet.
  const folderWaits = folder !== '' && folder !== 'none' && folders.isPending
  const heading = folder === 'none' ? 'No folder' : (current?.name ?? (folderWaits ? 'Test cases' : 'All test cases'))
  const total = cases.data?.total ?? 0
  // The rows wait for the first answer, and for the folder of the address (the folders inside it are rows too).
  // An empty old view is no guide to the new one: "No test cases" and "0 cases" wait for the answer too.
  const rowsWait = cases.isPending || folderWaits || (cases.isPlaceholderData && total === 0)
  // The delayed search text, as the server gets it: the folder rows and the cases change at the same moment.
  const filtered = Boolean(q || search.get('priority') || search.get('tag') || search.get('status') || search.get('owner'))
  // An open folder shows the folders inside it above its own cases, as a file manager does.
  // A search or a filter is for cases only, so it hides them.
  const subfolders = current && !filtered ? list.filter((f) => f.parent_id === current.id) : []
  const children = page === 1 ? subfolders : []
  // The heading counts what the folder holds: the folders inside, then the cases. It is for the whole
  // folder, not for one page, so page 2 still counts the folders that page 1 shows.
  const plural = (n: number, word: string) => `${n} ${word}${n === 1 ? '' : 's'}`
  const shownCount = [
    subfolders.length > 0 && plural(subfolders.length, 'folder'),
    (total > 0 || subfolders.length === 0) && plural(total, 'case'),
  ]
    .filter(Boolean)
    .join(' · ')

  // The selection is for one view of the list. Another folder, filter or page starts with no selection.
  const view = search.toString()
  const shown = (cases.data?.cases ?? []).map((c) => c.number)
  const selected = picked.view === view ? picked.numbers.filter((n) => shown.includes(n)) : []
  const select = (numbers: number[]) => setPicked({ view, numbers })
  const pickedTags = [...new Set((cases.data?.cases ?? []).filter((c) => selected.includes(c.number)).flatMap((c) => c.tags))].sort()
  const editable = canWrite(me)
  // The name of the bulk change that runs, for the bar: "Moving 12 cases…".
  const [doing, setDoing] = useState('')
  const change = (what: Partial<CaseBulk>, done: string, work: string) => {
    setDoing(work)
    return bulk.mutateAsync({ numbers: selected, ...what }).then(() => {
      toast.success(`${done} ${selected.length} ${selected.length === 1 ? 'case' : 'cases'}`)
      select([])
    })
  }
  const bulkCount = bulk.variables?.numbers?.length ?? selected.length
  // A change from the bar or a menu says a failure in a red message. The dialog "Add tag" says it inside.
  const run = (what: Partial<CaseBulk>, done: string, work: string) => void change(what, done, work).catch(showError)

  return (
    <>
      <SplitPage
        bar={
          <PageBar crumbs={[<Link key="c1" to="/">Projects</Link>, <b key="c2" className="font-semibold text-foreground">{project.data?.name ?? key}</b>, 'Test cases']}>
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
          <aside aria-label="Folders" className="flex flex-col gap-0.5 px-3 py-4 text-[13px] lg:w-[clamp(260px,20vw,360px)]">
            <FolderRow active={folder === ''} onClick={() => set('folder', '')} icon={<ListChecks />} name="All test cases" count={project.data?.case_count} />

            <div className="mt-4 flex items-center justify-between px-2 pb-1 text-[11px] font-semibold tracking-wider text-muted-foreground">
              FOLDERS
              {canWrite(me) && (
                <button
                  type="button"
                  aria-label="New folder"
                  className="flex size-6 items-center justify-center rounded hover:bg-accent"
                  onClick={() => setDialog({ mode: 'new', parent: null })}
                >
                  <Plus className="size-4" aria-hidden />
                </button>
              )}
            </div>
            {folders.data === undefined ? (
              folders.isError ? (
                // The case list shows the same error (a project that the member cannot open): say it one time.
                !cases.isError && <p className="px-2 py-1 text-red">{errorText(folders.error)}</p>
              ) : (
                <SkeletonList rows={4} label="Loading the folders" row="py-2.5" />
              )
            ) : (
              list.length === 0 && <p className="px-2 py-1 text-muted-foreground">No folders yet.</p>
            )}
            <FolderTree
              folders={list}
              parent={null}
              depth={0}
              active={folder}
              onPick={(id) => set('folder', String(id))}
              menu={
                canWrite(me)
                  ? (f) => {
                      // The menu closes at the click: its button shows the spinner until the folder is gone.
                      const deleting = actions.remove.isPending && actions.remove.variables === f.id
                      return (
                      <DropdownMenu>
                        <DropdownMenuTrigger asChild>
                          <button
                            type="button"
                            aria-label={`Actions for folder ${f.name}`}
                            aria-busy={deleting || undefined}
                            className={cn(
                              'flex size-6 items-center justify-center rounded opacity-0 group-hover:opacity-100 hover:bg-background focus-visible:opacity-100 data-[state=open]:opacity-100',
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
                          <DropdownMenuItem
                            variant="destructive"
                            disabled={deleting}
                            onSelect={() => {
                              if (confirm(`Delete the folder "${f.name}" and the folders in it? The test cases stay in the project, with no folder.`)) {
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
            <FolderRow active={folder === 'none'} onClick={() => set('folder', 'none')} icon={<FolderIcon />} name="No folder" muted />

            <div className="mt-4 px-2 pb-1 text-[11px] font-semibold tracking-wider text-muted-foreground">SMART VIEWS</div>
            {(
              [
                ['draft', 'AI drafts to review', counts.data?.drafts, 'bg-blue'],
                ['drifted', 'Drifted from code', counts.data?.drifted, 'bg-amber'],
                ['flaky', 'Flaky', counts.data?.flaky, 'bg-purple'],
                ['manual', 'Manual only', counts.data?.manual, 'bg-muted-foreground'],
              ] as const
            ).map(([value, name, n, dot]) => (
              <FolderRow
                key={value}
                active={search.get('status') === value && folder === ''}
                onClick={() =>
                  setSearch(search.get('status') === value && folder === '' ? {} : { status: value }, { replace: true })
                }
                icon={<span className={cn('size-2 rounded-full', dot)} />}
                name={name}
                count={n}
              />
            ))}
          </aside>
        }
      >
        <section aria-label={heading} className="page-col flex min-w-0 flex-col">
          <header className="px-5 pt-[18px] pb-4">
            {current ? (
              <>
                <FolderHeading
                  key={current.id}
                  folder={current}
                  canEdit={canWrite(me)}
                  onSave={(change) => actions.update.mutateAsync({ id: current.id, ...change })}
                  addPrecondition={
                    canWrite(me) && current.preconditions.length === 0 && addingPre !== current.id ? (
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
                        <AddLink onClick={() => preList.current?.addShared()}>Add a shared step</AddLink>
                      </>
                    ) : undefined
                  }
                />
                <FolderPreconditions
                  key={`pre-${current.id}`}
                  projectKey={key}
                  folder={current}
                  folders={list}
                  canEdit={canWrite(me)}
                  adding={addingPre === current.id}
                  listRef={preList}
                  onAddingEnd={(focusAdd) => {
                    setAddingPre(null)
                    if (focusAdd) requestAnimationFrame(() => addPreButton.current?.focus())
                  }}
                />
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
          <div role="search" className="flex flex-wrap items-center gap-2 border-b px-5 pb-3.5">
            <Input
              type="search"
              aria-label="Search cases"
              placeholder="Search, or try “priority:high automated:no”"
              title="Filters in the search: priority:high, automated:no, status:draft, status:quarantined, tag:smoke, owner:me, owner:none"
              className="h-[34px] w-full sm:w-72"
              value={text}
              onChange={(e) => set('q', e.target.value)}
            />
            <Filter label="Status" value={search.get('status')} onChange={(v) => set('status', v)}
              options={[['manual', 'Manual'], ['automated', 'Automated'], ['draft', 'AI draft'], ['drifted', 'Drifted'], ['flaky', 'Flaky'], ['quarantined', 'Quarantined'], ['ready', 'Ready to automate']]} />
            <Filter label="Priority" value={search.get('priority')} onChange={(v) => set('priority', v)}
              options={[['high', 'High'], ['medium', 'Medium'], ['low', 'Low']]} />
            <Filter label="Owner" value={search.get('owner')} onChange={(v) => set('owner', v)}
              options={[...(users.data ?? []).filter((u) => !u.disabled || search.get('owner') === String(u.id)).map((u) => [String(u.id), u.name]), ['none', 'No owner']]} />
            <Filter label="Tag" value={search.get('tag')} onChange={(v) => set('tag', v)} options={(tags.data ?? []).map((t) => [t, t])} />
            <span className="ml-auto text-[13px] whitespace-nowrap text-muted-foreground">
              {cases.isError ? null : rowsWait ? <Late><SkeletonCount /></Late> : shownCount}
            </span>
          </div>

          {cases.isError && <p className="p-5 text-sm text-red">{errorText(cases.error)}</p>}

          {(selected.length > 0 || bulk.isPending) && (
            <div role="toolbar" aria-label="Actions for the selected cases" aria-busy={bulk.isPending || undefined} className="flex flex-wrap items-center gap-2 border-b bg-blue-soft px-5 py-2.5 text-[13px]">
              {/* While a change runs, the count names the work. The buttons wait for it. */}
              <span aria-live="polite" className="mr-1 flex items-center gap-1.5 font-semibold">
                {bulk.isPending ? (
                  <>
                    <Loader2 className="size-3.5 animate-spin motion-reduce:animate-none" aria-hidden />
                    {doing} {bulkCount} {bulkCount === 1 ? 'case' : 'cases'}…
                  </>
                ) : (
                  `${selected.length} selected`
                )}
              </span>
              <BulkMenu label="Move to folder" busy={bulk.isPending}>
                {list.map((f) => (
                  <DropdownMenuItem key={f.id} onSelect={() => run({ folder_id: f.id }, 'Moved', 'Moving')}>
                    {folderPath(list, f.id)}
                  </DropdownMenuItem>
                ))}
                <DropdownMenuItem onSelect={() => run({ no_folder: true }, 'Moved', 'Moving')}>No folder</DropdownMenuItem>
              </BulkMenu>
              <BulkMenu label="Set priority" busy={bulk.isPending}>
                {Object.entries(priorityName).map(([value, name]) => (
                  <DropdownMenuItem key={value} onSelect={() => run({ priority: value }, 'Changed', 'Changing')}>
                    {name}
                  </DropdownMenuItem>
                ))}
              </BulkMenu>
              <BulkMenu label="Set owner" busy={bulk.isPending}>
                {(users.data ?? []).filter((u) => !u.disabled).map((u) => (
                  <DropdownMenuItem key={u.id} onSelect={() => run({ owner_id: u.id }, 'Changed', 'Changing')}>
                    {u.name}
                  </DropdownMenuItem>
                ))}
                <DropdownMenuItem onSelect={() => run({ no_owner: true }, 'Changed', 'Changing')}>No owner</DropdownMenuItem>
              </BulkMenu>
              <Button variant="outline" size="sm" disabled={bulk.isPending} onClick={() => setAddingTag(true)}>
                Add tag
              </Button>
              {pickedTags.length > 0 && (
                <BulkMenu label="Remove tag" busy={bulk.isPending}>
                  {pickedTags.map((t) => (
                    <DropdownMenuItem key={t} onSelect={() => run({ remove_tags: [t] }, 'Changed', 'Changing')}>
                      {t}
                    </DropdownMenuItem>
                  ))}
                </BulkMenu>
              )}
              <Button
                variant="outline"
                size="sm"
                disabled={bulk.isPending}
                onClick={() => {
                  if (confirm(`Archive ${selected.length} ${selected.length === 1 ? 'case' : 'cases'}? Runs do not take an archived case. You can restore it from the case.`))
                    run({ archived: true }, 'Archived', 'Archiving')
                }}
              >
                Archive
              </Button>
              <Button variant="ghost" size="sm" className="ml-auto" disabled={bulk.isPending} onClick={() => select([])}>
                Clear selection
              </Button>
            </div>
          )}

          {/* A new search, filter, folder or page keeps the old rows, lighter, until the new ones come. */}
          <Reloading busy={cases.isPlaceholderData}>
          {cases.isSuccess && !rowsWait && total === 0 && children.length === 0 ? (
            <Empty icon={<ListChecks aria-hidden />} title={filtered ? 'No cases match' : 'No test cases here yet'}>
              {filtered ? (
                <>
                  <p>Change the search or the filters.{current && ' They look in this folder only, not in the folders inside it.'}</p>
                  {folder && (
                    <Button variant="outline" onClick={() => set('folder', '')}>
                      Look in all folders
                    </Button>
                  )}
                </>
              ) : (
                <>
                  <p>A test case says what to do, step by step, and what must happen.</p>
                  {canWrite(me) && (
                    <Button asChild>
                      <Link to={`/p/${key}/cases/new${current ? `?folder=${current.id}` : ''}`}>Write the first case</Link>
                    </Button>
                  )}
                </>
              )}
            </Empty>
          ) : (
            <div className="overflow-x-auto">
              <div className="min-w-[944px]">
                <div className="flex items-center border-b bg-surface-soft">
                  {editable && (
                    <span className="flex w-11 shrink-0 justify-end">
                      {shown.length > 0 && (
                        <Checkbox
                          aria-label="Select all cases"
                          checked={selected.length > 0 && selected.length === shown.length ? true : selected.length > 0 ? 'indeterminate' : false}
                          onCheckedChange={(on) => select(on === true ? shown : [])}
                        />
                      )}
                    </span>
                  )}
                <div className={cn(cols, 'flex-1 items-center text-xs font-semibold text-muted-foreground [&>span]:px-3 [&>span]:py-2.5', !editable && '[&>span:first-child]:pl-5')}>
                  <span>ID</span>
                  <span>Title</span>
                  <span>Status</span>
                  <span>Priority</span>
                  <span>Tags</span>
                  <span>Last 5 runs</span>
                  <span>Owner</span>
                </div>
                </div>
                {rowsWait && <CaseRowsSkeleton editable={editable} />}
                {!rowsWait && children.map((f) => (
                  <div key={`folder-${f.id}`} className="flex items-center border-b border-line-soft hover:bg-surface-soft">
                    {editable && <span className="w-11 shrink-0" />}
                    <button
                      type="button"
                      onClick={() => set('folder', String(f.id))}
                      className={cn(cols, 'min-h-[52px] flex-1 items-center text-left text-[13px] [&>span]:px-3', !editable && '[&>span:first-child]:pl-5')}
                    >
                      <span className="text-muted-foreground">
                        <FolderIcon className="size-4" aria-hidden />
                        <span className="sr-only">Folder</span>
                      </span>
                      {/* Only the name: the tree on the left has the count. The columns of a case stay empty. */}
                      <span className="truncate text-sm font-medium">{f.name}</span>
                    </button>
                  </div>
                ))}
                {!rowsWait && cases.data?.cases.map((c) => (
                  <div key={c.number} className={cn('flex items-center border-b border-line-soft hover:bg-surface-soft', selected.includes(c.number) && 'bg-blue-soft/60')}>
                  {editable && (
                    <span className="flex w-11 shrink-0 justify-end">
                      <Checkbox
                        aria-label={`Select ${caseId(key, c.number)}`}
                        checked={selected.includes(c.number)}
                        onCheckedChange={(on) => select(on === true ? [...selected, c.number] : selected.filter((n) => n !== c.number))}
                      />
                    </span>
                  )}
                  <Link
                    to={`/p/${key}/cases/${c.number}`}
                    className={cn(cols, 'min-h-[52px] flex-1 items-center text-[13px] [&>span]:px-3', !editable && '[&>span:first-child]:pl-5')}
                  >
                    <span className="font-mono text-xs whitespace-nowrap text-muted-foreground">
                      {caseId(key, c.number)}
                    </span>
                    <span className="truncate text-sm font-medium">{c.title}</span>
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
                  </div>
                ))}
              </div>
            </div>
          )}

          </Reloading>

          {total > PAGE && (
            <nav aria-label="Pagination" className="flex items-center gap-1.5 px-5 py-3.5 text-[13px] text-muted-foreground">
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
      {addingTag && (
        <NameDialog
          title={`Add a tag to ${selected.length} ${selected.length === 1 ? 'case' : 'cases'}`}
          label="Tag"
          action="Add tag"
          onClose={() => setAddingTag(false)}
          onSubmit={(tag) => change({ add_tags: [tag] }, 'Changed', 'Changing')}
        />
      )}
      {dialog?.mode === 'new' && (
        <NameDialog
          title="New folder"
          label="Folder name"
          action="Create folder"
          onClose={() => setDialog(null)}
          onSubmit={(name) => actions.create.mutateAsync({ name, description: null, parent_id: dialog.parent, kind: 'case' })}
        />
      )}
    </>
  )
}

function FolderRow(props: {
  active: boolean
  onClick: () => void
  icon: React.ReactNode
  name: string
  count?: number
  depth?: number
  muted?: boolean
  menu?: React.ReactNode
}) {
  return (
    <div
      className={cn(
        'group flex h-[30px] items-center rounded-[7px] pr-1',
        props.active ? 'bg-sidebar-accent font-semibold text-foreground' : 'text-ink-soft hover:bg-accent/60',
        props.muted && !props.active && 'text-muted-foreground',
      )}
      style={{ paddingLeft: 8 + (props.depth ?? 0) * 14 }}
    >
      <button type="button" onClick={props.onClick} aria-current={props.active} className="flex h-full min-w-0 flex-1 items-center gap-2 text-left [&_svg]:size-3.5 [&_svg]:shrink-0">
        {props.icon}
        <span className="flex-1 truncate" title={props.name}>{props.name}</span>
      </button>
      {props.menu}
      {props.count !== undefined && <span className="px-1 text-xs font-normal text-muted-foreground">{props.count}</span>}
    </div>
  )
}

function FolderTree(props: {
  folders: Folder[]
  parent: number | null
  depth: number
  active: string
  onPick: (id: number) => void
  menu?: (f: Folder) => React.ReactNode
}) {
  return props.folders
    .filter((f) => f.parent_id === props.parent)
    .map((f) => (
      <div key={f.id}>
        <FolderRow
          active={String(f.id) === props.active}
          onClick={() => props.onPick(f.id)}
          icon={props.folders.some((x) => x.parent_id === f.id) ? <ChevronRight className="rotate-90" /> : <FolderIcon />}
          name={f.name}
          count={f.count}
          depth={props.depth}
          menu={props.menu?.(f)}
        />
        <FolderTree {...props} parent={f.id} depth={props.depth + 1} />
      </div>
    ))
}

/** The rows of the case list while it loads for the first time: gray bars in the columns of a case. */
function CaseRowsSkeleton({ editable }: { editable: boolean }) {
  const widths = [62, 48, 74, 55, 68, 42]
  return (
    <Late>
      <div aria-busy="true" aria-label="Loading the cases">
        {widths.map((w, r) => (
          <div key={r} className="flex items-center border-b border-line-soft">
            {editable && <span className="w-11 shrink-0" />}
            <span className={cn(cols, 'min-h-[52px] flex-1 items-center [&>span]:px-3', !editable && '[&>span:first-child]:pl-5')}>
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

/** A button of the bulk action bar that opens a list of choices. */
function BulkMenu(props: { label: string; busy: boolean; children: React.ReactNode }) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="outline" size="sm" disabled={props.busy}>
          {props.label}
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="max-h-72 overflow-y-auto">
        {props.children}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

function Filter(props: { label: string; value: string | null; options: string[][]; onChange: (v: string) => void }) {
  return (
    <Select value={props.value ?? 'all'} onValueChange={(v) => props.onChange(v === 'all' ? '' : v)}>
      <SelectTrigger size="sm" aria-label={props.label} className="h-[34px] text-[13px]">
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        <SelectItem value="all">{props.label}: all</SelectItem>
        {props.options.map(([value, label]) => (
          <SelectItem key={value} value={value}>
            {label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  )
}
