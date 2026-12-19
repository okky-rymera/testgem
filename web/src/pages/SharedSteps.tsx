import { Folder as FolderIcon, Loader2, MoreHorizontal, Plus, Repeat2 } from 'lucide-react'
import { useState, type CSSProperties } from 'react'
import { Link, useParams, useSearchParams } from 'react-router'

import { errorText } from '@/api/client'
import { canWrite, useFolderActions, useFolders, useMe, useSharedList } from '@/api/hooks'
import type { Folder } from '@/api/types'
import { Empty, PageBar, SplitPage } from '@/components/AppShell'
import { FolderHeading } from '@/components/FolderHeading'
import { FolderHistoryDialog } from '@/components/FolderHistory'
import { Bar, SkeletonCount, SkeletonList } from '@/components/Loading'
import { NameDialog } from '@/components/NameDialog'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import { cn } from '@/lib/utils'
import { formatDate, idTextWidth, showError } from '@/lib/helpers'

// The ID column is 96 px, or wider for a long project key (--id-col, set by the list).
const cols = 'grid grid-cols-[var(--id-col,96px)_minmax(200px,3fr)_80px_96px_minmax(150px,1.5fr)_150px]'

/** The list of the shared steps of a project, by folder. A row opens the editor page. */
export function SharedSteps() {
  const { key = '' } = useParams()
  const me = useMe()
  const list = useSharedList(key)
  const folders = useFolders(key, 'shared')
  const folderActions = useFolderActions(key)
  const [search, setSearch] = useSearchParams()
  const [text, setText] = useState('')
  const [newFolder, setNewFolder] = useState(false)
  // "": all shared steps. "none": the ones with no folder. Else the ID of a folder.
  const folder = search.get('folder') ?? ''
  const pickFolder = (id: string) => setSearch(id ? { folder: id } : {}, { replace: true })
  const openFolder = folders.data?.find((f) => String(f.id) === folder)
  const inFolder = (id: number | null) => (folder === '' ? true : folder === 'none' ? id === null : String(id) === folder)
  const shown = (list.data ?? []).filter(
    (x) => inFolder(x.folder_id) && (text === '' || `${x.title} ${key}-S${x.number}`.toLowerCase().includes(text.toLowerCase())),
  )
  const q = folder ? `?folder=${folder}` : ''
  const heading = folder === '' ? 'All shared steps' : folder === 'none' ? 'No folder' : (openFolder?.name ?? '')

  return (
    <>
      <SplitPage
        bar={
          <PageBar title="Shared steps" headingBelow>
            {canWrite(me) && (
              <Button asChild>
                <Link to={`/p/${key}/shared/new${q}`}>New shared step</Link>
              </Button>
            )}
          </PageBar>
        }
        pane={
          <aside aria-label="Folders of shared steps" className="flex flex-col gap-0.5 px-3 py-4 text-[13px] lg:w-[clamp(260px,20vw,360px)]">
            <FolderButton active={folder === ''} onClick={() => pickFolder('')} name="All shared steps" count={list.data?.length} />
            <div className="mt-4 flex items-center justify-between px-2 pb-1 text-[11px] font-semibold tracking-wider text-muted-foreground">
              FOLDERS
              {canWrite(me) && (
                <button type="button" aria-label="New folder" className="flex size-6 items-center justify-center rounded hover:bg-accent" onClick={() => setNewFolder(true)}>
                  <Plus className="size-4" aria-hidden />
                </button>
              )}
            </div>
            {folders.isPending && <SkeletonList rows={3} label="Loading the folders" row="py-2.5" />}
            {folders.data?.length === 0 && <p className="px-2 py-1 text-muted-foreground">No folders yet.</p>}
            {folders.data?.map((f) => (
              <FolderButton
                key={f.id}
                active={folder === String(f.id)}
                onClick={() => pickFolder(String(f.id))}
                name={f.name}
                count={list.data?.filter((x) => x.folder_id === f.id).length}
                // The open folder is gone: the list shows all shared steps. The address of now, not of the click.
                menu={canWrite(me) && <FolderMenu projectKey={key} folder={f} onDeleted={() => new URLSearchParams(window.location.search).get('folder') === String(f.id) && pickFolder('')} />}
              />
            ))}
            <FolderButton active={folder === 'none'} onClick={() => pickFolder('none')} name="No folder" count={list.data?.filter((x) => x.folder_id === null).length} />
          </aside>
        }
      >
        <section aria-label={heading} className="page-col flex min-w-0 flex-col">
          <header className="px-6 pt-[18px] pb-4">
            {openFolder ? (
              <FolderHeading
                key={openFolder.id}
                folder={openFolder}
                canEdit={canWrite(me)}
                onSave={(change) => folderActions.update.mutateAsync({ id: openFolder.id, ...change })}
              />
            ) : (
              <h1 className="flex h-9 items-center font-display text-xl leading-tight font-semibold">
                {/* A folder from the address: its name is not known until the folders came. */}
                {heading || (folders.isPending ? <Bar className="h-4 w-40" /> : null)}
              </h1>
            )}
          </header>
          <div role="search" className="flex flex-wrap items-center gap-2 border-b px-6 pb-3.5">
            <Input type="search" aria-label="Search shared steps" placeholder="Search shared steps by title" className="h-[34px] w-full sm:w-80" value={text} onChange={(e) => setText(e.target.value)} />
            <span className="ml-auto text-[13px] whitespace-nowrap text-muted-foreground">
              {list.data === undefined ? <SkeletonCount /> : `${shown.length} ${shown.length === 1 ? 'shared step' : 'shared steps'}`}
            </span>
          </div>

          {list.isError && <p className="px-6 py-5 text-sm text-red">{errorText(list.error)}</p>}
          {list.isPending && (
            <div className="overflow-x-auto">
              <div className="min-w-[760px]">
                <TableHead />
                <SkeletonList rows={6} label="Loading the shared steps" row="border-b border-line-soft py-4 pl-6" />
              </div>
            </div>
          )}
          {list.data?.length === 0 ? (
            <Empty icon={<Repeat2 aria-hidden />} title="No shared steps yet">
              <p>
                A shared step is a list of steps that many test cases use, for example "Sign in". Change it in one place, and each case that uses it
                changes too.
              </p>
            </Empty>
          ) : (
            list.data &&
            (shown.length === 0 ? (
              <p className="px-6 py-5 text-[13px] text-muted-foreground">{text ? 'No shared steps match the search.' : 'No shared steps in this folder.'}</p>
            ) : (
              <div className="overflow-x-auto" style={{ '--id-col': `${Math.max(96, idTextWidth(key.length + 6) + 36)}px` } as CSSProperties}>
                <div className="min-w-[calc(664px+var(--id-col))] text-[13px]">
                  <TableHead />
                  {shown.map((x) => (
                    <Link
                      key={x.number}
                      to={`/p/${key}/shared/${x.number}`}
                      className={cn(cols, 'items-center border-b border-line-soft hover:bg-surface-soft [&>span]:px-3 [&>span]:py-3 [&>span:first-child]:pl-6')}
                    >
                      <span className="font-mono text-xs text-muted-foreground">
                        {key}-S{x.number}
                      </span>
                      <span className="text-sm font-medium text-foreground">
                        {x.title}
                      </span>
                      <span className="text-ink-soft">
                        {x.step_count} {x.step_count === 1 ? 'step' : 'steps'}
                      </span>
                      <span className="text-ink-soft">
                        {x.used_in} {x.used_in === 1 ? 'case' : 'cases'}
                      </span>
                      <span className="flex flex-wrap gap-1">
                        {x.params.length === 0 ? (
                          <span className="text-muted-foreground">None</span>
                        ) : (
                          x.params.map((p) => (
                            <span key={p} className="rounded bg-green-soft px-1.5 py-px font-mono text-xs text-green">
                              {p}
                            </span>
                          ))
                        )}
                      </span>
                      <span className="flex flex-col">
                        <span className="text-ink-soft">{formatDate(x.updated_at)}</span>
                        <span className="text-xs text-muted-foreground">{x.by_ai ? 'AI' : (x.updated_by?.name ?? 'A removed member')}</span>
                      </span>
                    </Link>
                  ))}
                </div>
              </div>
            ))
          )}
          {shown.length > 0 && <p className="px-6 py-4 text-[13px] text-muted-foreground">Open a shared step to see its steps, the cases that use it, and its history.</p>}
        </section>
      </SplitPage>
      {newFolder && (
        <NameDialog
          title="New folder"
          label="Folder name"
          action="Create folder"
          onClose={() => setNewFolder(false)}
          onSubmit={(name) => folderActions.create.mutateAsync({ name, description: null, parent_id: null, kind: 'shared' })}
        />
      )}
    </>
  )
}

function TableHead() {
  return (
    <div aria-hidden className={cn(cols, 'border-b bg-surface-soft text-xs font-semibold text-muted-foreground [&>span]:px-3 [&>span]:py-2.5 [&>span:first-child]:pl-6')}>
      <span>ID</span>
      <span>Title</span>
      <span>Steps</span>
      <span>Used in</span>
      <span>Parameters</span>
      <span>Last change</span>
    </div>
  )
}

/**
 * The menu of one folder. The menu closes at the click, so its button shows the spinner until the
 * folder is deleted. Each folder has its own request, so the spinner shows only on the folder that the
 * person deletes.
 */
function FolderMenu(props: { projectKey: string; folder: Folder; onDeleted: () => void }) {
  const remove = useFolderActions(props.projectKey).remove
  const f = props.folder
  const [history, setHistory] = useState(false)
  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger asChild disabled={remove.isPending}>
          <button
            type="button"
            aria-label={`Actions for folder ${f.name}`}
            aria-busy={remove.isPending || undefined}
            className={cn(
              'flex size-6 items-center justify-center rounded opacity-0 group-hover:opacity-100 hover:bg-background focus-visible:opacity-100 data-[state=open]:opacity-100',
              remove.isPending && 'opacity-100',
            )}
          >
            {remove.isPending ? <Loader2 className="size-4 animate-spin motion-reduce:animate-none" aria-hidden /> : <MoreHorizontal className="size-4" aria-hidden />}
          </button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="start">
          <DropdownMenuItem onSelect={() => setHistory(true)}>History</DropdownMenuItem>
          <DropdownMenuItem
            variant="destructive"
            onSelect={() => {
              if (confirm(`Delete the folder "${f.name}"? Its shared steps stay in the project, with no folder.`)) {
                remove.mutateAsync(f.id).then(props.onDeleted, showError)
              }
            }}
          >
            Delete folder
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
      {history && <FolderHistoryDialog projectKey={props.projectKey} folder={f} onClose={() => setHistory(false)} />}
    </>
  )
}

function FolderButton(props: { active: boolean; onClick: () => void; name: string; count?: number; menu?: React.ReactNode }) {
  return (
    <div className={cn('group flex h-[30px] items-center rounded-[7px] pr-1 pl-2', props.active ? 'bg-sidebar-accent font-semibold text-foreground' : 'text-ink-soft hover:bg-accent/60')}>
      <button type="button" onClick={props.onClick} aria-current={props.active} className="flex h-full min-w-0 flex-1 items-center gap-2 text-left">
        <FolderIcon className="size-3.5 shrink-0" aria-hidden />
        <span className="flex-1 truncate" title={props.name}>{props.name}</span>
      </button>
      {props.menu}
      {props.count !== undefined && <span className="px-1 text-xs font-normal text-muted-foreground">{props.count}</span>}
    </div>
  )
}
