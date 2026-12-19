import { FolderKanban, Loader2, Star } from 'lucide-react'
import { type FormEvent, useState } from 'react'
import { Link, useNavigate } from 'react-router'
import { toast } from 'sonner'

import { ApiError, errorText } from '@/api/client'
import { canManage, useCreateGroup, useCreateProject, useGroupActions, useGroups, useKeyCheck, useMe, useMoveProject, useProjects, useStarProject } from '@/api/hooks'
import type { Group, Project } from '@/api/types'
import { Empty, PageBar } from '@/components/AppShell'
import { Pill } from '@/components/case-bits'
import { Field } from '@/components/Field'
import { Bar, Late, SkeletonCount } from '@/components/Loading'
import { RepoField } from '@/components/GitHubNotice'
import { NameDialog } from '@/components/NameDialog'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { cn } from '@/lib/utils'
import { ago, keyStatus, showError, useDebounced } from '@/lib/helpers'

const healthPill: Record<string, [string, string]> = {
  healthy: ['Healthy', 'bg-green-soft text-green'],
  needs_triage: ['Needs triage', 'bg-amber-soft text-amber'],
  failing: ['Failing', 'bg-red-soft text-red'],
}

const sorts: Record<string, string> = { name: 'Name', run: 'Last run', cases: 'Most cases' }

export function Projects() {
  const me = useMe()
  const projects = useProjects()
  const groups = useGroups()
  const [tab, setTab] = useState('active')
  const [filter, setFilter] = useState('')
  const [newProject, setNewProject] = useState(false)
  const [newGroup, setNewGroup] = useState(false)
  const [renaming, setRenaming] = useState<Group | null>(null)
  const groupActions = useGroupActions()
  const move = useMoveProject()
  const [sort, setSort] = useState('name')
  // The key of the project that the person drags, and the group that it is over ("none": no group).
  const [dragged, setDragged] = useState<string | null>(null)
  const [over, setOver] = useState<number | 'none' | null>(null)
  const manage = canManage(me)
  // The page shows the projects when both lists are there: a project shows in its group at once.
  const loading = projects.isPending || groups.isPending
  // A project that moves shows in its new group at once, lighter, until the server saved it.
  const moving = move.isPending ? move.variables : undefined
  const groupOf = (p: Project) => (moving?.key === p.key ? moving.group : p.group_id)

  const all = projects.data ?? []
  const shown = all
    .filter(
      (p) =>
        p.archived === (tab === 'archived') &&
        (tab !== 'starred' || p.card?.starred) &&
        (tab !== 'mine' || p.card?.mine) &&
        (p.name.toLowerCase().includes(filter.toLowerCase()) || p.key.includes(filter.toUpperCase())),
    )
    .sort((a, b) => {
      // The server gives the projects in the order of their names.
      if (sort === 'cases') return b.case_count - a.case_count
      if (sort === 'run') return (b.card?.last_run?.closed_at ?? '').localeCompare(a.card?.last_run?.closed_at ?? '')
      return 0
    })
  // A group with no projects shows only as a place to drop a project.
  const dropTargets = manage && tab === 'active' && filter === ''
  const sections: { group: Group | null; projects: Project[] }[] = [
    ...(groups.data ?? []).map((g) => ({ group: g, projects: shown.filter((p) => groupOf(p) === g.id) })),
    { group: null, projects: shown.filter((p) => groupOf(p) === null) },
  ].filter((s) => !loading && (s.projects.length > 0 || (dropTargets && (s.group !== null || dragged !== null) && all.length > 0)))

  function drop(group: number | null) {
    const p = all.find((x) => x.key === dragged)
    setDragged(null)
    setOver(null)
    if (!p || p.group_id === group || move.isPending) return
    // The promise, not the callbacks of mutate: the message shows also when the person left the page.
    move
      .mutateAsync({ key: p.key, group })
      .then(() => toast.success(`Moved ${p.name} to ${group === null ? 'no group' : (groups.data?.find((g) => g.id === group)?.name ?? 'the group')}`))
      .catch((err) => showError(err))
  }

  const activeCount = all.filter((p) => !p.archived).length

  return (
    <>
      <PageBar title="Projects">
        {canManage(me) && (
          <>
            <Button variant="outline" onClick={() => setNewGroup(true)}>
              New group
            </Button>
            <Button onClick={() => setNewProject(true)}>New project</Button>
          </>
        )}
      </PageBar>
      <div className="page-col flex flex-col gap-5 px-6 pt-5 pb-12">
        <p className="min-h-5 text-sm text-muted-foreground">
          {loading ? (
            <Late>
              <SkeletonCount className="w-40" />
            </Late>
          ) : (
            <>
              {activeCount} {activeCount === 1 ? 'project' : 'projects'} in {groups.data?.length ?? 0}{' '}
              {groups.data?.length === 1 ? 'group' : 'groups'}.{manage && activeCount > 0 && (groups.data?.length ?? 0) > 0 && ' Drag a project onto a group to move it.'}
            </>
          )}
        </p>

        <div className="flex flex-wrap items-center justify-between gap-3 border-b pb-2">
          <Tabs value={tab} onValueChange={setTab}>
            <TabsList>
              <TabsTrigger value="active">All</TabsTrigger>
              <TabsTrigger value="starred">Starred</TabsTrigger>
              <TabsTrigger value="mine">My projects</TabsTrigger>
              <TabsTrigger value="archived">Archived</TabsTrigger>
            </TabsList>
          </Tabs>
          <div className="flex flex-wrap items-center gap-2">
            <Input
              type="search"
              aria-label="Filter projects"
              placeholder="Filter projects"
              className="h-[34px] w-56"
              value={filter}
              onChange={(e) => setFilter(e.target.value)}
            />
            <Select value={sort} onValueChange={setSort}>
              <SelectTrigger size="sm" aria-label="Sort" className="h-[34px] text-[13px]">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {Object.entries(sorts).map(([value, name]) => (
                  <SelectItem key={value} value={value}>
                    Sort: {name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
        </div>

        {projects.isError && <p className="text-sm text-red">{errorText(projects.error)}</p>}
        {groups.isError && !projects.isError && <p className="text-sm text-red">{errorText(groups.error)}</p>}
        {loading && !projects.isError && !groups.isError && <SkeletonCards />}

        {!loading && projects.isSuccess && shown.length === 0 && (
          <Empty icon={<FolderKanban aria-hidden />} title={all.length === 0 ? 'No projects yet' : 'No projects match'}>
            {all.length === 0 ? (
              <>
                <p>A project holds the test cases and runs of one product or one code repository.</p>
                {canManage(me) ? (
                  <Button onClick={() => setNewProject(true)}>Create the first project</Button>
                ) : (
                  <p>Ask an admin or a lead to create one.</p>
                )}
              </>
            ) : tab === 'starred' && filter === '' ? (
              <p>You have no projects with a star. Select the star on the card of a project to keep it here.</p>
            ) : tab === 'mine' && filter === '' ? (
              <p>A project is yours when you made it, own one of its cases, or have a case in one of its open runs.</p>
            ) : (
              <p>Change the filter, or look in the other tab.</p>
            )}
          </Empty>
        )}

        {sections.map(({ group, projects }) => (
          <section
            key={group?.id ?? 'none'}
            aria-label={group?.name ?? 'No group'}
            className={cn('flex flex-col gap-3 rounded-xl', dragged !== null && over === (group?.id ?? 'none') && 'outline-2 outline-offset-4 outline-blue')}
            onDragOver={(e) => {
              if (dragged === null) return
              e.preventDefault() // this lets the project drop here
              setOver(group?.id ?? 'none')
            }}
            onDragLeave={(e) => !e.currentTarget.contains(e.relatedTarget as Node | null) && setOver(null)}
            onDrop={(e) => {
              e.preventDefault()
              drop(group?.id ?? null)
            }}
          >
            <div className="flex items-center gap-2.5">
              <span className="size-2.5 rounded-[3px]" style={{ background: group?.color ?? '#9A9BA1' }} />
              <h2 className="text-[15px] font-semibold">{group?.name ?? 'No group'}</h2>
              <span className="text-[13px] text-muted-foreground">
                {projects.length} {projects.length === 1 ? 'project' : 'projects'}
              </span>
              <span className="h-px flex-1 bg-accent" />
              {group && canManage(me) && (
                <span className="flex gap-3 text-[13px] text-muted-foreground">
                  <button type="button" className="hover:text-foreground hover:underline" onClick={() => setRenaming(group)}>
                    Rename
                  </button>
                  <DeleteGroup group={group} count={projects.length} />
                </span>
              )}
            </div>
            <div className="grid grid-cols-[repeat(auto-fill,minmax(280px,1fr))] gap-3.5">
              {projects.length === 0 && (
                <p className="rounded-xl border border-dashed px-4 py-6 text-center text-[13px] text-muted-foreground">
                  {dragged !== null ? 'Drop the project here.' : 'No projects in this group. Drag a project here.'}
                </p>
              )}
              {projects.map((p) => (
                <ProjectCard
                  key={p.id}
                  p={p}
                  draggable={manage && !p.archived && !move.isPending}
                  dragged={dragged === p.key}
                  moving={moving?.key === p.key}
                  onDragStart={() => setDragged(p.key)}
                  onDragEnd={() => {
                    setDragged(null)
                    setOver(null)
                  }}
                />
              ))}
            </div>
          </section>
        ))}

        {newProject && <NewProjectDialog groups={groups.data ?? []} onClose={() => setNewProject(false)} />}
        {newGroup && <NewGroupDialog onClose={() => setNewGroup(false)} />}
        {renaming && (
          <NameDialog
            title="Rename group"
            label="Group name"
            initial={renaming.name}
            action="Rename"
            onClose={() => setRenaming(null)}
            onSubmit={(name) => groupActions.rename.mutateAsync({ id: renaming.id, name, color: renaming.color })}
          />
        )}
      </div>
    </>
  )
}

/** The cards of the projects while the page loads: gray bars in the shape of a group and its cards. */
function SkeletonCards() {
  return (
    <Late>
      <div aria-busy="true" aria-label="Loading the projects" className="flex flex-col gap-3">
        <div className="flex h-[22.5px] items-center gap-2.5">
          <Bar className="w-28" />
          <span className="h-px flex-1 bg-accent" />
        </div>
        <div className="grid grid-cols-[repeat(auto-fill,minmax(280px,1fr))] gap-3.5">
          {[62, 48, 74].map((w) => (
            <div key={w} className="flex h-[136px] flex-col gap-3.5 rounded-xl border bg-card p-[18px]">
              <Bar className="h-3" style={{ width: `${w}%` }} />
              <Bar className="w-16" />
              <Bar className="mt-auto h-1.5 w-full" />
              <Bar className="w-1/2" />
            </div>
          ))}
        </div>
      </div>
    </Late>
  )
}

/**
 * The card of one project. The star fills at once and goes back with a message when the save fails.
 * A project that moves to another group shows there at once, lighter, with a small spinner.
 */
function ProjectCard(props: { p: Project; draggable: boolean; dragged: boolean; moving: boolean; onDragStart: () => void; onDragEnd: () => void }) {
  const { p } = props
  const star = useStarProject()
  // The new state shows while the server saves it; a failed save shows the old state again.
  const starred = star.isPending && star.variables ? star.variables.on : (p.card?.starred ?? false)
  return (
    <article
      aria-label={p.name}
      aria-busy={props.moving || undefined}
      draggable={props.draggable}
      onDragStart={(e) => {
        e.dataTransfer.effectAllowed = 'move'
        e.dataTransfer.setData('text/plain', p.key)
        props.onDragStart()
      }}
      onDragEnd={props.onDragEnd}
      className={cn('relative flex flex-col gap-3.5 rounded-xl border bg-card p-[18px] hover:border-line-strong', (props.dragged || props.moving) && 'opacity-50')}
    >
      <div className="flex items-start gap-2">
        <div className="flex min-w-0 flex-1 flex-col gap-0.5">
          {/* The link covers the card, so a click on the card opens the project. */}
          <Link to={`/p/${p.key}`} className="text-[15px] font-semibold after:absolute after:inset-0 after:rounded-xl">
            {p.name}
          </Link>
          <span className="truncate font-mono text-xs text-muted-foreground">
            {p.key}
            {p.repo_url && ` · ${p.repo_url.replace(/^https?:\/\/(www\.)?github\.com\//, '')}`}
          </span>
        </div>
        {props.moving && <Loader2 role="status" aria-label={`Moving ${p.name}`} className="mt-1 size-3.5 shrink-0 animate-spin text-muted-foreground motion-reduce:animate-none" />}
        {p.card?.health && <Pill className={healthPill[p.card.health][1]}>{healthPill[p.card.health][0]}</Pill>}
        <button
          type="button"
          aria-pressed={starred}
          aria-label={starred ? `Remove the star from ${p.name}` : `Give ${p.name} a star`}
          title={starred ? 'Remove the star' : 'Give a star'}
          onClick={() => star.mutate({ key: p.key, on: !starred }, { onError: (err) => showError(err) })}
          className="relative z-10 -m-1 flex size-7 shrink-0 items-center justify-center rounded-md text-muted-foreground hover:bg-accent hover:text-foreground"
        >
          <Star className={cn('size-4', starred && 'fill-star text-star')} aria-hidden />
        </button>
      </div>
      {p.card?.last_run ? (
        <div className="flex flex-col gap-1.5">
          <div className="flex justify-between gap-2 text-xs text-muted-foreground">
            <span className="truncate">Last run · {ago(p.card.last_run.closed_at)}</span>
            <span className="shrink-0 font-medium text-foreground">{p.card.last_run.pass_rate}% passed</span>
          </div>
          <div className="h-1.5 overflow-hidden rounded-full bg-track" aria-hidden>
            <div className={cn('h-full rounded-full', p.card.last_run.rule_met ? 'bg-green' : 'bg-red')} style={{ width: `${p.card.last_run.pass_rate}%` }} />
          </div>
        </div>
      ) : (
        <span className="text-xs text-muted-foreground">No closed run yet</span>
      )}
      <div className="flex flex-wrap gap-x-4 gap-y-1 text-xs text-ink-soft">
        <span>
          <strong className="font-semibold">{p.case_count}</strong> {p.case_count === 1 ? 'case' : 'cases'}
        </span>
        <span>
          <strong className="font-semibold">{p.card?.automated ?? 0}%</strong> automated
        </span>
        <span>
          <strong className="font-semibold">{p.card?.flaky ?? 0}</strong> flaky
        </span>
      </div>
    </article>
  )
}

/** "Delete group" of the heading of a group: a spinner in its place while the server deletes the group. */
function DeleteGroup({ group, count }: { group: Group; count: number }) {
  const { remove } = useGroupActions()
  const busy = remove.isPending
  return (
    <button
      type="button"
      aria-busy={busy || undefined}
      className={cn('relative hover:text-red hover:underline', busy && 'cursor-default hover:no-underline')}
      onClick={() => {
        if (busy) return
        if (!window.confirm(`Delete the group "${group.name}"? Its ${count} ${count === 1 ? 'project stays' : 'projects stay'}, with no group.`)) return
        // The promise, not the callbacks of mutate: the heading is gone when the delete is done.
        remove.mutateAsync(group.id).catch((err) => showError(err))
      }}
    >
      <span className={cn(busy && 'text-transparent')}>Delete group</span>
      {busy && <Loader2 aria-hidden className="absolute inset-0 m-auto size-3.5 animate-spin text-muted-foreground motion-reduce:animate-none" />}
    </button>
  )
}

function NewProjectDialog({ groups, onClose }: { groups: Group[]; onClose: () => void }) {
  const navigate = useNavigate()
  const create = useCreateProject()
  const [name, setName] = useState('')
  // null: the person did not type a key, so the key follows the suggestion.
  const [typedKey, setTypedKey] = useState<string | null>(null)
  const [suggestion, setSuggestion] = useState('')
  const keyEdited = typedKey !== null
  const key = typedKey ?? suggestion
  const [groupId, setGroupId] = useState('none')
  const [repo, setRepo] = useState('')

  const check = useKeyCheck(useDebounced(key), useDebounced(name)).data
  // Keep the last suggestion while the next answer loads, so the field does not go empty.
  if (check && check.suggestion !== suggestion) setSuggestion(check.suggestion)

  const status = keyStatus(key, check, !keyEdited)
  const error = create.error instanceof ApiError ? create.error : null

  function submit(e: FormEvent) {
    e.preventDefault()
    create.mutate(
      { name, key, group_id: groupId === 'none' ? null : Number(groupId), repo_url: repo },
      {
        onSuccess: (p) => {
          toast.success(`Created ${p.name}`)
          navigate(`/p/${p.key}/cases`)
        },
      },
    )
  }

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent>
        <form onSubmit={submit} className="flex flex-col gap-5">
          <DialogHeader>
            <DialogTitle>New project</DialogTitle>
            <DialogDescription>A project holds the test cases and runs of one product.</DialogDescription>
          </DialogHeader>

          <Field id="pname" label="Project name" error={error?.field === 'name' ? error.message : undefined}>
            <Input id="pname" value={name} onChange={(e) => setName(e.target.value)} placeholder="Checkout Web" autoFocus />
          </Field>

          <Field
            id="pkey"
            label="Key"
            error={error?.field === 'key' ? error.message : undefined}
            hint={
              <span className={status.ok ? 'text-green' : undefined}>
                {status.text}
                {keyEdited && check?.suggestion && check.suggestion !== key && (
                  <button
                    type="button"
                    className="ml-2 text-blue underline-offset-2 hover:underline"
                    onClick={() => setTypedKey(null)}
                  >
                    Use suggestion ({check.suggestion})
                  </button>
                )}
              </span>
            }
          >
            <Input
              id="pkey"
              className="w-48 font-mono uppercase"
              maxLength={16}
              value={key}
              onChange={(e) => setTypedKey(e.target.value.toUpperCase().replace(/[^A-Z0-9]/g, ''))}
            />
          </Field>

          <Field id="pgroup" label="Project group">
            <Select value={groupId} onValueChange={setGroupId}>
              <SelectTrigger id="pgroup" className="w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="none">No group</SelectItem>
                {groups.map((g) => (
                  <SelectItem key={g.id} value={String(g.id)}>
                    {g.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </Field>

          <RepoField
            id="prepo"
            label="Repository (optional)"
            hint="The address of the code repository with the Playwright tests."
            value={repo}
            onChange={setRepo}
            placeholder="github.com/acme/checkout-web"
          />

          {error && !error.field && <p className="text-[13px] text-red">{error.message}</p>}

          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>
              Cancel
            </Button>
            <Button type="submit" loading={create.isPending} disabled={!status.ok || name.trim() === ''}>
              Create project
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

const groupColors = ['#2D55E0', '#C2570C', '#1E7B4A', '#6941C6', '#5E6068']

function NewGroupDialog({ onClose }: { onClose: () => void }) {
  const create = useCreateGroup()
  const [name, setName] = useState('')
  const [color, setColor] = useState(groupColors[0])

  function submit(e: FormEvent) {
    e.preventDefault()
    create.mutate({ name, color }, { onSuccess: onClose })
  }

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent>
        <form onSubmit={submit} className="flex flex-col gap-5">
          <DialogHeader>
            <DialogTitle>New group</DialogTitle>
            <DialogDescription>A group puts related projects together on this page.</DialogDescription>
          </DialogHeader>
          <Field id="gname" label="Group name" error={create.error ? errorText(create.error) : undefined}>
            <Input id="gname" value={name} onChange={(e) => setName(e.target.value)} placeholder="Web" autoFocus />
          </Field>
          <div role="radiogroup" aria-label="Color" className="flex gap-2">
            {groupColors.map((c) => (
              <button
                key={c}
                type="button"
                role="radio"
                aria-checked={c === color}
                aria-label={`Color ${c}`}
                onClick={() => setColor(c)}
                className="size-7 rounded-md ring-offset-2 ring-offset-card aria-checked:ring-2 aria-checked:ring-foreground"
                style={{ background: c }}
              />
            ))}
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>
              Cancel
            </Button>
            <Button type="submit" loading={create.isPending} disabled={name.trim() === ''}>
              Create group
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
