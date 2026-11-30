import { type FormEvent, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router'
import { toast } from 'sonner'

import { ApiError, errorText } from '@/api/client'
import { canManage, useDeleteProject, useGroups, useKeyCheck, useMe, useProject, useUpdateProject } from '@/api/hooks'
import type { Project } from '@/api/types'
import { PageBar } from '@/components/AppShell'
import { Field } from '@/components/Field'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { keyStatus, useDebounced } from '@/lib/helpers'

import { RunTypes } from './RunTypes'

export function ProjectSettings() {
  const key = useParams().key!
  const project = useProject(key)
  if (project.isError) return <p className="p-6 text-sm text-red">{errorText(project.error)}</p>
  if (!project.data) return <p className="p-6 text-sm text-muted-foreground">Loading…</p>
  return <Settings key={project.data.key + project.data.name + project.data.story_label + project.data.environments.join()} project={project.data} />
}

function Settings({ project }: { project: Project }) {
  const me = useMe()
  const navigate = useNavigate()
  const groups = useGroups()
  const update = useUpdateProject(project.key)
  const readOnly = !canManage(me)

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
      .mutateAsync({ name, repo_url: repo, story_label: storyLabel, environments: envs.split(','), ...(groupId === 'none' ? { no_group: true } : { group_id: Number(groupId) }) })
      .then(() => toast.success('Saved'))
      .catch((err) => toast.error(errorText(err)))
  }

  return (
    <>
      <PageBar crumbs={[<Link key="c1" to="/">Projects</Link>, <b key="c2" className="font-semibold text-foreground">{project.name}</b>, 'Settings']} />
      <div className="flex max-w-3xl flex-col gap-10 px-6 py-7 sm:px-9">
        <form onSubmit={save} className="flex flex-col gap-5">
          <h2 className="font-display text-xl font-semibold">General</h2>
          <Field id="sname" label="Project name">
            <Input id="sname" value={name} disabled={readOnly} onChange={(e) => setName(e.target.value)} />
          </Field>
          <Field id="sgroup" label="Project group">
            <Select value={groupId} disabled={readOnly} onValueChange={setGroupId}>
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
                Used in every ID: <span className="font-mono">{project.key}-1</span>, <span className="font-mono">{project.key}-S1</span>,{' '}
                <span className="font-mono">@{project.key}-1</span>.
                {project.old_keys.length > 0 && <> Old keys still accepted: {project.old_keys.join(', ')}.</>}
              </>
            }
          >
            <div className="flex gap-2">
              <Input id="skey" className="w-32 font-mono" value={project.key} readOnly />
              {!readOnly && (
                <Button type="button" variant="outline" onClick={() => setChangeKey(true)}>
                  Change key
                </Button>
              )}
            </div>
          </Field>
          <Field id="srepo" label="Repository" hint="The GitHub repository with the Playwright tests and the issues of this project.">
            <Input id="srepo" value={repo} disabled={readOnly} onChange={(e) => setRepo(e.target.value)} placeholder="github.com/acme/checkout-web" />
          </Field>
          <Field id="penvs" label="Environments (optional)" hint="The names that the “New run” dialog offers, with a comma between them. For example: staging, production.">
            <Input id="penvs" value={envs} disabled={readOnly} onChange={(e) => setEnvs(e.target.value)} placeholder="staging, production" className="max-w-md" />
          </Field>
          <Field id="slabel" label="Story label (optional)" hint="A GitHub label, for example: story. The AI drafts cases for each open issue with this label that has no case.">
            <Input id="slabel" value={storyLabel} disabled={readOnly} onChange={(e) => setStoryLabel(e.target.value)} placeholder="story" className="max-w-xs" />
          </Field>
          {!readOnly && (
            <div>
              <Button type="submit" disabled={update.isPending || name.trim() === ''}>
                Save changes
              </Button>
            </div>
          )}
        </form>

        <RunTypes projectKey={project.key} readOnly={readOnly} />

        {!readOnly && (
          <section className="flex flex-col gap-4">
            <h2 className="font-display text-xl font-semibold">Danger zone</h2>
            <div className="flex flex-col divide-y rounded-xl border border-red/30">
              <Danger
                title={project.archived ? 'Take the project out of the archive' : 'Archive project'}
                text={project.archived ? 'The project shows in the lists again.' : 'Hides it from the lists. You can restore it any time.'}
              >
                <Button
                  variant="outline"
                  onClick={() => update.mutate({ archived: !project.archived }, { onSuccess: () => toast.success(project.archived ? 'Restored' : 'Archived') })}
                >
                  {project.archived ? 'Restore' : 'Archive'}
                </Button>
              </Danger>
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
              All {project.case_count} test cases and the shared steps get the new key: {project.key}-1 becomes {status.ok ? key : 'NEW'}-1. Old IDs keep working, so
              links and @{project.key}-1 tags in your Playwright tests don't break.
            </DialogDescription>
          </DialogHeader>
          <Field id="newkey" label="New key" error={error} hint={<span className={status.ok ? 'text-green' : undefined}>{status.text}</span>}>
            <Input id="newkey" className="w-32 font-mono" maxLength={6} value={key} autoFocus onChange={(e) => setKey(e.target.value.toUpperCase().replace(/[^A-Z0-9]/g, ''))} />
          </Field>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={props.onClose}>
              Cancel
            </Button>
            <Button type="submit" disabled={!status.ok || update.isPending}>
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
    del.mutate(text.trim(), {
      onSuccess: () => {
        toast.success(`Deleted ${project.name}`)
        props.onDeleted()
      },
    })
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
          <Field id="confirm" label={`To confirm, type the project name "${project.name}"`} error={del.error ? errorText(del.error) : undefined}>
            <Input id="confirm" value={text} onChange={(e) => setText(e.target.value)} autoComplete="off" autoFocus />
          </Field>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={props.onClose}>
              Cancel
            </Button>
            <Button type="submit" variant="destructive" disabled={text.trim() !== project.name || del.isPending}>
              Delete project
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
