import { type FormEvent, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router'
import { toast } from 'sonner'

import { ApiError, errorText } from '@/api/client'
import {
  canManage,
  useDeleteProject,
  useGroups,
  useInstallRole,
  useKeyCheck,
  useMe,
  useProject,
  useProjectAccess,
  useSaveProjectAccess,
  useSync,
  useUpdateProject,
  useUsers,
} from '@/api/hooks'
import type { Project, ProjectMemberSet, Role } from '@/api/types'
import { PageBar } from '@/components/AppShell'
import { Field } from '@/components/Field'
import { Late, SkeletonLines, SkeletonPage } from '@/components/Loading'
import { RepoField } from '@/components/GitHubNotice'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Textarea } from '@/components/ui/textarea'
import { caseId, keyStatus, roleName, showError, useDebounced } from '@/lib/helpers'

import { RunTypes } from './RunTypes'

export function ProjectSettings() {
  const key = useParams().key!
  const project = useProject(key)
  if (project.isError) return <p className="page-col p-6 text-sm text-red">{errorText(project.error)}</p>
  if (!project.data)
    return (
      <>
        <PageBar crumbs={[<Link key="c1" to="/">Projects</Link>, <b key="c2" className="font-semibold text-foreground">{key}</b>, 'Settings']} />
        <SkeletonPage label="Loading the settings" />
      </>
    )
  return <Settings key={project.data.key + project.data.name + project.data.story_label + project.data.environments.join()} project={project.data} />
}

function Settings({ project }: { project: Project }) {
  const me = useMe()
  const navigate = useNavigate()
  const groups = useGroups()
  const update = useUpdateProject(project.key)
  // Archive and Restore have their own request, so only the button that the person clicked shows a wait.
  const archive = useUpdateProject(project.key)
  const readOnly = !canManage(me)
  // The key, the repository, the group and the archive are for a lead or an admin of the install.
  const own = useInstallRole()
  const installOnly = readOnly || (own !== 'admin' && own !== 'lead')

  const [name, setName] = useState(project.name)
  const [groupId, setGroupId] = useState(project.group_id === null ? 'none' : String(project.group_id))
  const [repo, setRepo] = useState(project.repo_url)
  const [storyLabel, setStoryLabel] = useState(project.story_label)
  const [envs, setEnvs] = useState(project.environments.join(', '))
  const [changeKey, setChangeKey] = useState(false)
  const [deleting, setDeleting] = useState(false)

  function save(e: FormEvent) {
    e.preventDefault()
    // The promise is used, not the callbacks of mutate: a new name or key shows
    // this form again from the start, and the callbacks of a form that is gone do not run.
    update
      .mutateAsync({
        name,
        story_label: storyLabel,
        environments: envs.split(','),
        ...(installOnly ? {} : { repo_url: repo, ...(groupId === 'none' ? { no_group: true } : { group_id: Number(groupId) }) }),
      })
      .then(() => toast.success('Saved'))
      .catch((err) => showError(err))
  }

  return (
    <>
      <PageBar crumbs={[<Link key="c1" to="/">Projects</Link>, <b key="c2" className="font-semibold text-foreground">{project.name}</b>, 'Settings']} />
      <div className="page-col flex flex-col gap-10 px-6 py-7 sm:px-9">
        <form onSubmit={save} className="flex flex-col gap-5">
          <h2 className="font-display text-xl font-semibold">General</h2>
          <Field id="sname" label="Project name">
            <Input id="sname" value={name} disabled={readOnly} onChange={(e) => setName(e.target.value)} />
          </Field>
          <Field id="sgroup" label="Project group">
            <Select value={groupId} disabled={installOnly} onValueChange={setGroupId}>
              <SelectTrigger id="sgroup" className="w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="none">No group</SelectItem>
                {groups.data?.map((g) => (
                  <SelectItem key={g.id} value={String(g.id)}>
                    {g.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </Field>
          <Field
            id="skey"
            label="Key"
            hint={
              <>
                Used in every ID: <span className="font-mono">{caseId(project.key, 1)}</span>, <span className="font-mono">{project.key}-S1</span>,{' '}
                <span className="font-mono">@{caseId(project.key, 1)}</span>.
                {project.old_keys.length > 0 && <> Old keys still accepted: {project.old_keys.join(', ')}.</>}
              </>
            }
          >
            <div className="flex gap-2">
              <Input id="skey" className="w-32 font-mono" value={project.key} readOnly />
              {!installOnly && (
                <Button type="button" variant="outline" onClick={() => setChangeKey(true)}>
                  Change key
                </Button>
              )}
            </div>
          </Field>
          <RepoField
            id="srepo"
            label="Repository"
            hint="The GitHub repository with the Playwright tests and the issues of this project."
            value={repo}
            onChange={setRepo}
            disabled={installOnly}
            placeholder="github.com/acme/checkout-web"
            stored={{ addr: project.repo_url, access: project.repo_access }}
          />
          <Field id="penvs" label="Environments (optional)" hint="The names that the “New run” dialog offers, with a comma between them. For example: staging, production.">
            <Input id="penvs" value={envs} disabled={readOnly} onChange={(e) => setEnvs(e.target.value)} placeholder="staging, production" className="max-w-md" />
          </Field>
          <Field id="slabel" label="Story label (optional)" hint="A GitHub label, for example: story. The AI drafts cases for each open issue with this label that has no case.">
            <Input id="slabel" value={storyLabel} disabled={readOnly} onChange={(e) => setStoryLabel(e.target.value)} placeholder="story" className="max-w-xs" />
          </Field>
          {!readOnly && installOnly && (
            <p className="text-[13px] text-muted-foreground">Only a lead or an admin of the install can change the group, the key and the repository.</p>
          )}
          {!readOnly && (
            <div>
              <Button type="submit" loading={update.isPending} disabled={name.trim() === ''}>
                Save changes
              </Button>
            </div>
          )}
        </form>

        <TestCode key={[project.code_branch, ...project.playwright_dirs, '|', ...project.gherkin_dirs, project.compare_playwright, project.compare_gherkin].join('\n')} project={project} readOnly={installOnly} />

        <Members projectKey={project.key} readOnly={readOnly} />

        <RunTypes projectKey={project.key} readOnly={readOnly} />

        {!installOnly && (
          <section className="flex flex-col gap-4">
            <h2 className="font-display text-xl font-semibold">Danger zone</h2>
            <div className="flex flex-col divide-y rounded-xl border border-red/30">
              <Danger
                title={project.archived ? 'Take the project out of the archive' : 'Archive project'}
                text={project.archived ? 'The project shows in the lists again.' : 'Hides it from the lists. You can restore it any time.'}
              >
                <Button
                  variant="outline"
                  loading={archive.isPending}
                  onClick={() => {
                    const archived = project.archived
                    archive
                      .mutateAsync({ archived: !archived })
                      .then(() => toast.success(archived ? 'Restored' : 'Archived'))
                      .catch((err) => showError(err))
                  }}
                >
                  {project.archived ? 'Restore' : 'Archive'}
                </Button>
              </Danger>
              {me.role === 'admin' && (
                <Danger title="Download a backup" text="One JSON file with each case, shared step, data set, run and result of the project. Secret values are not in it.">
                  <Button asChild variant="outline">
                    <a href={`/api/projects/${project.key}/backup`} download>
                      Download backup
                    </a>
                  </Button>
                </Danger>
              )}
              {me.role === 'admin' && (
                <Danger title="Delete project" text="Deletes all test cases and shared steps, with their history. This can't be undone.">
                  <Button variant="destructive" onClick={() => setDeleting(true)}>
                    Delete project
                  </Button>
                </Danger>
              )}
            </div>
          </section>
        )}
      </div>

      {changeKey && (
        <ChangeKeyDialog
          project={project}
          onClose={() => setChangeKey(false)}
          onChanged={(p) => navigate(`/p/${p.key}/settings`, { replace: true })}
        />
      )}
      {deleting && <DeleteDialog project={project} onClose={() => setDeleting(false)} onDeleted={() => navigate('/')} />}
    </>
  )
}

const projectRoles: Role[] = ['lead', 'tester', 'viewer']

function MembersTitle() {
  return (
    <div className="flex flex-col gap-1">
      <h2 id="pmembers" className="font-display text-xl font-semibold">
        Members
      </h2>
      <p className="text-[13px] text-muted-foreground">
        A member of this list has the role of the list in this project, in place of the role of the install. An admin always has access, as an admin.
      </p>
    </div>
  )
}

/** Who can open the project, and the role of each member in it. */
function Members({ projectKey, readOnly }: { projectKey: string; readOnly: boolean }) {
  const access = useProjectAccess(projectKey)
  if (access.isError) return <p className="text-sm text-red">{errorText(access.error)}</p>
  if (!access.data)
    return (
      <section aria-labelledby="pmembers" className="flex flex-col gap-4">
        <MembersTitle />
        <SkeletonLines lines={4} label="Loading the members" />
      </section>
    )
  // A new form after each save, with the saved state.
  return <MembersForm key={JSON.stringify(access.data)} projectKey={projectKey} readOnly={readOnly} saved={access.data} />
}

function MembersForm(props: { projectKey: string; readOnly: boolean; saved: { visibility: string; members: { user_id: number; name: string; email: string; role: Role; disabled: boolean }[] } }) {
  const { saved, readOnly } = props
  const users = useUsers()
  const save = useSaveProjectAccess(props.projectKey)
  const [visibility, setVisibility] = useState(saved.visibility)
  const [members, setMembers] = useState<ProjectMemberSet[]>(saved.members.map((m) => ({ user_id: m.user_id, role: m.role })))
  const [adding, setAdding] = useState('')
  const dirty = visibility !== saved.visibility || JSON.stringify(members) !== JSON.stringify(saved.members.map((m) => ({ user_id: m.user_id, role: m.role })))
  const person = (id: number) => users.data?.find((u) => u.id === id)
  const canAdd = (users.data ?? []).filter((u) => !u.disabled && u.role !== 'admin' && !members.some((m) => m.user_id === u.id))

  return (
    <section aria-labelledby="pmembers" className="flex flex-col gap-4">
      <MembersTitle />
      <div role="radiogroup" aria-label="Who can open this project" className="flex flex-col gap-2">
        {(
          [
            ['all', 'All members of the install', 'A member who is not in the list below has the role of the install.'],
            ['members', 'Project members only', 'Only the members of the list below, and the admins. Other members do not see the project.'],
          ] as const
        ).map(([value, title, text]) => (
          <label key={value} className="flex cursor-pointer items-start gap-3 rounded-lg border px-3 py-2.5 text-sm has-checked:border-foreground">
            <input type="radio" name="visibility" className="mt-1" value={value} checked={visibility === value} disabled={readOnly} onChange={() => setVisibility(value)} />
            <span className="flex flex-col">
              <span className="font-medium">{title}</span>
              <span className="text-[13px] text-muted-foreground">{text}</span>
            </span>
          </label>
        ))}
      </div>

      {members.length === 0 ? (
        <p className="text-[13px] text-muted-foreground">No member has a role of this project.</p>
      ) : (
        <ul aria-label="Members of the project" className="flex flex-col divide-y rounded-xl border">
          {members.map((m) => {
            const u = person(m.user_id)
            const name = u?.name ?? saved.members.find((x) => x.user_id === m.user_id)?.name ?? 'A member'
            return (
              <li key={m.user_id} className="flex flex-wrap items-center gap-3 px-3 py-2 text-sm">
                <span className="flex min-w-0 flex-1 flex-col">
                  <span className="truncate font-medium">{name}</span>
                  <span className="truncate text-xs text-muted-foreground">
                    {u?.email}
                    {u && ` · ${roleName(u.role)} of the install`}
                    {u?.disabled && ' · account is off'}
                  </span>
                </span>
                <Select value={m.role} disabled={readOnly} onValueChange={(role) => setMembers(members.map((x) => (x.user_id === m.user_id ? { ...x, role: role as Role } : x)))}>
                  <SelectTrigger size="sm" aria-label={`Role of ${name} in this project`} className="w-28">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {projectRoles.map((r) => (
                      <SelectItem key={r} value={r}>
                        {roleName(r)}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
                {!readOnly && (
                  <Button type="button" variant="ghost" size="sm" aria-label={`Remove ${name} from the project`} onClick={() => setMembers(members.filter((x) => x.user_id !== m.user_id))}>
                    Remove
                  </Button>
                )}
              </li>
            )
          })}
        </ul>
      )}

      {!readOnly && (
        <div className="flex flex-wrap items-center gap-2">
          {users.isPending ? (
            // The members of the install load: a gray block in the place of the list, never "No more members to add".
            <span aria-busy="true" aria-label="Loading the members of the install" className="block h-8 w-64">
              <Late>
                <span className="block size-full rounded-md bg-accent" />
              </Late>
            </span>
          ) : (
            <Select
              value={adding}
              onValueChange={(v) => {
                setMembers([...members, { user_id: Number(v), role: 'tester' }])
                setAdding('')
              }}
            >
              <SelectTrigger size="sm" aria-label="Add a member to the project" className="w-64">
                <SelectValue placeholder={canAdd.length === 0 ? 'No more members to add' : 'Add a member…'} />
              </SelectTrigger>
              <SelectContent>
                {canAdd.map((u) => (
                  <SelectItem key={u.id} value={String(u.id)}>
                    {u.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          )}
          <span className="flex-1" />
          <Button
            type="button"
            loading={save.isPending}
            disabled={!dirty}
            onClick={() =>
              // The promise is used, not the callbacks of mutate: the saved state shows
              // this form again from the start, and the callbacks of a form that is gone do not run.
              save
                .mutateAsync({ visibility, members })
                .then(() => toast.success('Saved the members'))
                .catch((err) => showError(err))
            }
          >
            Save members
          </Button>
        </div>
      )}
    </section>
  )
}

/** Where testgem reads the test code of the project, and if it compares the steps. */
function TestCode({ project, readOnly }: { project: Project; readOnly: boolean }) {
  const update = useUpdateProject(project.key)
  const sync = useSync(project.key)
  const [branch, setBranch] = useState(project.code_branch)
  const [pwDirs, setPWDirs] = useState(project.playwright_dirs.join('\n'))
  const [ghDirs, setGHDirs] = useState(project.gherkin_dirs.join('\n'))
  const [comparePW, setComparePW] = useState(project.compare_playwright)
  const [compareGH, setCompareGH] = useState(project.compare_gherkin)
  const lines = (text: string) => text.split('\n').map((l) => l.trim()).filter((l) => l !== '')

  function save(e: FormEvent) {
    e.preventDefault()
    // The promise, not the callbacks of mutate: the saved values show this part again from the start.
    update
      .mutateAsync({ code_branch: branch, playwright_dirs: lines(pwDirs), gherkin_dirs: lines(ghDirs), compare_playwright: comparePW, compare_gherkin: compareGH })
      .then(() => toast.success('Saved. The folders and the branch count from the next sync.'))
      .catch((err) => showError(err))
  }

  return (
    <form onSubmit={save} className="flex flex-col gap-5" aria-labelledby="test-code-title">
      <div className="flex flex-col gap-1">
        <h2 id="test-code-title" className="font-display text-xl font-semibold">
          Test code
        </h2>
        <p className="text-[13px] text-ink-soft">
          testgem reads these folders of the repository at each sync. A test with the tag of a case (for example{' '}
          <span className="font-mono">@{caseId(project.key, 12)}</span>) is linked to that case, and the case becomes automated.
        </p>
      </div>
      <Field id="cbranch" label="Branch (optional)" hint="The branch with the tests. Empty: the default branch of the repository. “AI picks cases” reads this branch too.">
        <Input id="cbranch" value={branch} disabled={readOnly} onChange={(e) => setBranch(e.target.value)} placeholder="main" className="max-w-xs font-mono" />
      </Field>
      <Field id="cpw" label="Playwright folders" hint="One folder for each line, from the top folder of the repository. For example: tests/Playwright/specs">
        <Textarea id="cpw" value={pwDirs} disabled={readOnly} onChange={(e) => setPWDirs(e.target.value)} rows={2} className="max-w-md font-mono" placeholder="tests/e2e" />
      </Field>
      <Field id="cgh" label="Gherkin folders" hint="Folders with .feature files. One folder for each line.">
        <Textarea id="cgh" value={ghDirs} disabled={readOnly} onChange={(e) => setGHDirs(e.target.value)} rows={2} className="max-w-md font-mono" placeholder="tests/features" />
      </Field>
      <div className="flex flex-col gap-3">
        <div className="flex items-start gap-2.5">
          <Checkbox id="ccpw" className="mt-0.5" checked={comparePW} disabled={readOnly} onCheckedChange={(on) => setComparePW(on === true)} />
          <div className="flex flex-col gap-0.5">
            <Label htmlFor="ccpw">Compare the steps of Playwright tests</Label>
            <span className="text-[13px] text-muted-foreground">
              Each <span className="font-mono">test.step()</span> name must have the words of the action of the case step at the same place.
            </span>
          </div>
        </div>
        <div className="flex items-start gap-2.5">
          <Checkbox id="ccgh" className="mt-0.5" checked={compareGH} disabled={readOnly} onCheckedChange={(on) => setCompareGH(on === true)} />
          <div className="flex flex-col gap-0.5">
            <Label htmlFor="ccgh">Compare the steps of Gherkin scenarios</Label>
            <span className="text-[13px] text-muted-foreground">
              A Given or When line is the action of a step. The Then lines after it are its expected result.
            </span>
          </div>
        </div>
      </div>
      {readOnly ? (
        <p className="text-[13px] text-muted-foreground">Only a lead or an admin of the install can change where testgem reads the test code.</p>
      ) : (
        <div className="flex flex-wrap gap-2">
          <Button type="submit" loading={update.isPending}>
            Save test code settings
          </Button>
          <Button
            type="button"
            variant="outline"
            loading={sync.isPending}
            onClick={() =>
              sync.mutateAsync().then(
                (r) => toast.success(r.messages.join(' ')),
                (err) => showError(err),
              )
            }
          >
            Sync now
          </Button>
        </div>
      )}
    </form>
  )
}

function Danger({ title, text, children }: { title: string; text: string; children: React.ReactNode }) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-3 p-4">
      <div className="flex flex-col gap-0.5">
        <span className="text-sm font-semibold">{title}</span>
        <span className="text-[13px] text-muted-foreground">{text}</span>
      </div>
      {children}
    </div>
  )
}

function ChangeKeyDialog(props: { project: Project; onClose: () => void; onChanged: (p: Project) => void }) {
  const { project } = props
  const update = useUpdateProject(project.key)
  const [key, setKey] = useState('')
  const check = useKeyCheck(useDebounced(key), '', project.key).data
  const status = key === project.key ? { ok: false, text: "That's the current key." } : keyStatus(key, check, false)
  const error = update.error instanceof ApiError ? update.error.message : undefined

  function submit(e: FormEvent) {
    e.preventDefault()
    // The promise is used, not the callbacks of mutate: the page shows again with
    // the new key and closes this dialog, and the callbacks of a dialog that is gone do not run.
    update
      .mutateAsync({ key })
      .then((p) => {
        toast.success(`The key is now ${p.key}`)
        props.onChanged(p)
      })
      .catch(() => {}) // The field shows the error.
  }

  return (
    <Dialog open onOpenChange={(open) => !open && props.onClose()}>
      <DialogContent className="sm:max-w-md">
        <form onSubmit={submit} className="flex flex-col gap-4">
          <DialogHeader>
            <DialogTitle>Change the key of {project.name}</DialogTitle>
            <DialogDescription>
              All {project.case_count} test cases and the shared steps get the new key: {caseId(project.key, 1)} becomes {caseId(status.ok ? key : 'NEW', 1)}. Old IDs keep working, so
              links and @{caseId(project.key, 1)} tags in your Playwright tests don't break.
            </DialogDescription>
          </DialogHeader>
          <Field id="newkey" label="New key" error={error} hint={<span className={status.ok ? 'text-green' : undefined}>{status.text}</span>}>
            <Input id="newkey" className="w-32 font-mono" maxLength={6} value={key} autoFocus onChange={(e) => setKey(e.target.value.toUpperCase().replace(/[^A-Z0-9]/g, ''))} />
          </Field>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={props.onClose}>
              Cancel
            </Button>
            <Button type="submit" loading={update.isPending} disabled={!status.ok}>
              Change key
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function DeleteDialog(props: { project: Project; onClose: () => void; onDeleted: () => void }) {
  const { project } = props
  const del = useDeleteProject(project.key)
  const [text, setText] = useState('')

  function submit(e: FormEvent) {
    e.preventDefault()
    // The promise, not the callbacks of mutate. The field shows the error, and the dialog stays open for a new try.
    del
      .mutateAsync(text.trim())
      .then(() => {
        toast.success(`Deleted ${project.name}`)
        props.onDeleted()
      })
      .catch(() => {})
  }

  return (
    <Dialog open onOpenChange={(open) => !open && props.onClose()}>
      <DialogContent className="sm:max-w-md">
        <form onSubmit={submit} className="flex flex-col gap-4">
          <DialogHeader>
            <DialogTitle>Delete {project.name}?</DialogTitle>
            <DialogDescription>
              This permanently deletes {project.name} ({project.key}) for everyone: {project.case_count} test cases and all shared steps, with their history. Only
              want it out of the way? Archive it instead.
            </DialogDescription>
          </DialogHeader>
          <a href={`/api/projects/${project.key}/backup`} download className="self-start text-[13px] text-blue hover:underline">
            Download a backup first (JSON with each case, run and result)
          </a>
          <Field id="confirm" label={`To confirm, type the project name "${project.name}"`} error={del.error ? errorText(del.error) : undefined}>
            <Input id="confirm" value={text} onChange={(e) => setText(e.target.value)} autoComplete="off" autoFocus />
          </Field>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={props.onClose}>
              Cancel
            </Button>
            <Button type="submit" variant="destructive" loading={del.isPending} disabled={text.trim() !== project.name}>
              Delete project
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
