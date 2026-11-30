import { FolderKanban } from 'lucide-react'
import { type FormEvent, useState } from 'react'
import { Link, useNavigate } from 'react-router'
import { toast } from 'sonner'

import { ApiError, errorText } from '@/api/client'
import { canManage, useCreateGroup, useCreateProject, useGroupActions, useGroups, useKeyCheck, useMe, useProjects } from '@/api/hooks'
import type { Group, Project } from '@/api/types'
import { Empty } from '@/components/AppShell'
import { Field } from '@/components/Field'
import { NameDialog } from '@/components/NameDialog'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { keyStatus, useDebounced } from '@/lib/helpers'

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

  const all = projects.data ?? []
  const shown = all.filter(
    (p) =>
      p.archived === (tab === 'archived') &&
      (p.name.toLowerCase().includes(filter.toLowerCase()) || p.key.includes(filter.toUpperCase())),
  )
  const sections: { group: Group | null; projects: Project[] }[] = [
    ...(groups.data ?? []).map((g) => ({ group: g, projects: shown.filter((p) => p.group_id === g.id) })),
    { group: null, projects: shown.filter((p) => p.group_id === null) },
  ].filter((s) => s.projects.length > 0)

  const activeCount = all.filter((p) => !p.archived).length

  return (
    <div className="flex flex-col gap-6 px-6 pt-7 pb-12 sm:px-9">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div className="flex flex-col gap-1">
          <h1 className="font-display text-[28px] font-semibold tracking-tight">Projects</h1>
          <p className="text-sm text-muted-foreground">
            {activeCount} {activeCount === 1 ? 'project' : 'projects'} in {groups.data?.length ?? 0}{' '}
            {groups.data?.length === 1 ? 'group' : 'groups'}.
          </p>
        </div>
        {canManage(me) && (
          <div className="flex flex-wrap gap-2">
            <Button variant="outline" onClick={() => setNewGroup(true)}>
              New group
            </Button>
            <Button onClick={() => setNewProject(true)}>New project</Button>
          </div>
        )}
      </div>

      <div className="flex flex-wrap items-center justify-between gap-3 border-b pb-2">
        <Tabs value={tab} onValueChange={setTab}>
          <TabsList>
            <TabsTrigger value="active">All</TabsTrigger>
            <TabsTrigger value="archived">Archived</TabsTrigger>
          </TabsList>
        </Tabs>
        <Input
          type="search"
          aria-label="Filter projects"
          placeholder="Filter projects"
          className="h-[34px] w-56"
          value={filter}
          onChange={(e) => setFilter(e.target.value)}
        />
      </div>

      {projects.isError && <p className="text-sm text-red">{errorText(projects.error)}</p>}

      {projects.isSuccess && shown.length === 0 && (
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
          ) : (
            <p>Change the filter, or look in the other tab.</p>
          )}
        </Empty>
      )}

      {sections.map(({ group, projects }) => (
        <section key={group?.id ?? 'none'} className="flex flex-col gap-3">
          <div className="flex items-center gap-2.5">
            <span className="size-2.5 rounded-[3px]" style={{ background: group?.color ?? '#9A9BA1' }} />
            <h2 className="text-[15px] font-semibold">{group?.name ?? 'No group'}</h2>
            <span className="text-[13px] text-muted-foreground">
              {projects.length} {projects.length === 1 ? 'project' : 'projects'}
            </span>
            <span className="h-px flex-1 bg-[#EEEDE8]" />
            {group && canManage(me) && (
              <span className="flex gap-3 text-[13px] text-muted-foreground">
                <button type="button" className="hover:text-foreground hover:underline" onClick={() => setRenaming(group)}>
                  Rename
                </button>
                <button
                  type="button"
                  className="hover:text-red hover:underline"
                  onClick={() => window.confirm(`Delete the group "${group.name}"? Its ${projects.length} ${projects.length === 1 ? 'project stays' : 'projects stay'}, with no group.`) && groupActions.remove.mutate(group.id)}
                >
                  Delete group
                </button>
              </span>
            )}
          </div>
          <div className="grid grid-cols-[repeat(auto-fill,minmax(280px,1fr))] gap-3.5">
            {projects.map((p) => (
              <Link
                key={p.id}
                to={`/p/${p.key}`}
                className="flex flex-col gap-3.5 rounded-xl border bg-card p-[18px] hover:border-[#C9C8C1]"
              >
                <div className="flex flex-col gap-0.5">
                  <span className="text-[15px] font-semibold">{p.name}</span>
                  <span className="truncate font-mono text-xs text-muted-foreground">
                    {p.key}
                    {p.repo_url && ` · ${p.repo_url.replace(/^https?:\/\/(www\.)?github\.com\//, '')}`}
                  </span>
                </div>
                <span className="text-xs text-ink-soft">
                  <strong className="font-semibold">{p.case_count}</strong> {p.case_count === 1 ? 'case' : 'cases'}
                </span>
              </Link>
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
              className="w-32 font-mono uppercase"
              maxLength={6}
              value={key}
              onChange={(e) => setTypedKey(e.target.value.toUpperCase().replace(/[^A-Z0-9]/g, ''))}
            />
          </Field>
          {status.ok && (
            <p className="-mt-2 rounded-lg bg-muted px-3 py-2 text-[13px] text-ink-soft">
              Cases get IDs like <span className="font-mono">{key}-1</span>, shared steps{' '}
              <span className="font-mono">{key}-S1</span>, and the Playwright tag is{' '}
              <span className="font-mono">@{key}-1</span>.
            </p>
          )}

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

          <Field id="prepo" label="Repository (optional)" hint="The address of the code repository with the Playwright tests.">
            <Input id="prepo" value={repo} onChange={(e) => setRepo(e.target.value)} placeholder="github.com/acme/checkout-web" />
          </Field>

          {error && !error.field && <p className="text-[13px] text-red">{error.message}</p>}

          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>
              Cancel
            </Button>
            <Button type="submit" disabled={!status.ok || name.trim() === '' || create.isPending}>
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
            <Button type="submit" disabled={name.trim() === '' || create.isPending}>
              Create group
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
