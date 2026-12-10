import { type FormEvent, useEffect, useRef, useState } from 'react'
import { toast } from 'sonner'

import { ApiError, errorText } from '@/api/client'
import { useFolders, useRunTypeActions, useRunTypes } from '@/api/hooks'
import type { RunType } from '@/api/types'
import { Field } from '@/components/Field'
import { SkeletonList, SkeletonRows } from '@/components/Loading'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { folderPath, ruleText, showError } from '@/lib/helpers'


function scopeText(t: RunType) {
  if (t.scope_kind === 'tags') return `Tagged ${t.scope_tags.join(' or ')}`
  if (t.scope_kind === 'folders') return `In ${t.scope_folder_ids.length} ${t.scope_folder_ids.length === 1 ? 'folder' : 'folders'}`
  if (t.scope_kind === 'ai') return 'The AI picks the cases for what changed'
  return 'All test cases'
}

/** The "Run types" part of the project settings. */
export function RunTypes({ projectKey, readOnly }: { projectKey: string; readOnly: boolean }) {
  const types = useRunTypes(projectKey)
  const [editing, setEditing] = useState<RunType | 'new' | null>(null)

  return (
    <section className="flex flex-col gap-4">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div className="flex flex-col gap-1">
          <h2 className="font-display text-xl font-semibold">Run types</h2>
          <p className="text-[13px] text-muted-foreground">Each type decides which cases run, and when the run counts as passed.</p>
        </div>
        {!readOnly && (
          <Button variant="outline" onClick={() => setEditing('new')}>
            Add run type
          </Button>
        )}
      </div>
      <div className="overflow-x-auto rounded-xl border">
        <table className="w-full min-w-[560px] text-sm">
          <thead>
            <tr className="border-b bg-surface-soft text-left text-xs text-muted-foreground [&>th]:px-4 [&>th]:py-2.5 [&>th]:font-semibold">
              <th>Type</th>
              <th>Cases</th>
              <th>Passes when</th>
              <th />
            </tr>
          </thead>
          <tbody>
            {types.isPending && <SkeletonRows columns={4} rows={3} label="Loading the run types" rowClass={rowClass} />}
            {types.isError && (
              <tr>
                <td colSpan={4} className="px-4 py-5 text-red">
                  {errorText(types.error)}
                </td>
              </tr>
            )}
            {types.data?.length === 0 && (
              <tr>
                <td colSpan={4} className="px-4 py-5 text-center text-muted-foreground">
                  No run types. A run can still repeat an earlier run.
                </td>
              </tr>
            )}
            {types.data?.map((t) => (
              <tr key={t.id} className={rowClass}>
                <td className="font-medium">{t.name}</td>
                <td className="text-ink-soft">
                  {scopeText(t)}
                  {t.scope_kind !== 'all' && t.always_tags.length > 0 && `, and always the cases tagged ${t.always_tags.join(', ')}`}
                  <span className="block text-xs text-muted-foreground">
                    {startNames[t.started_by] ?? t.started_by}
                    {t.branch && ` on ${t.branch}`} ·{' '}
                    {t.scope_kind === 'ai' ? 'the cases differ for each run' : `${t.case_count} ${t.case_count === 1 ? 'case' : 'cases'} today`}
                  </span>
                </td>
                <td className="text-ink-soft first-letter:uppercase">{ruleText(t)}</td>
                <td className="text-right">
                  {!readOnly && (
                    <Button variant="outline" size="sm" onClick={() => setEditing(t)}>
                      Edit
                    </Button>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {editing && <RunTypeDialog projectKey={projectKey} type={editing === 'new' ? null : editing} onClose={() => setEditing(null)} />}
    </section>
  )
}

const rowClass = 'border-b border-line-soft align-top last:border-b-0 [&>td]:px-4 [&>td]:py-3'

const startNames: Record<string, string> = {
  person: 'A person, by hand',
  ci_schedule: 'CI, on a schedule',
  ci_pr: 'CI, on each pull request',
  ci_deploy: 'CI, after a deploy',
}

function RunTypeDialog({ projectKey, type, onClose }: { projectKey: string; type: RunType | null; onClose: () => void }) {
  const folders = useFolders(projectKey, 'case')
  const { save, remove } = useRunTypeActions(projectKey)
  // False after Cancel or Esc. A save or a delete can still end after that: its error then shows as a message,
  // and its end does not close a dialog that the person opened since.
  const shown = useRef(true)
  useEffect(() => {
    shown.current = true
    return () => {
      shown.current = false
    }
  }, [])
  const [name, setName] = useState(type?.name ?? '')
  const [scope, setScope] = useState(type?.scope_kind ?? 'tags')
  const [tags, setTags] = useState(type?.scope_tags.join(', ') ?? '')
  const [folderIds, setFolderIds] = useState<number[]>(type?.scope_folder_ids ?? [])
  const [rule, setRule] = useState(type?.pass_rule ?? 'all_pass')
  const [share, setShare] = useState(String(type?.pass_share ?? 98))
  const [high, setHigh] = useState(type?.fail_on_high ?? false)
  const [startedBy, setStartedBy] = useState(type?.started_by ?? 'person')
  const [branch, setBranch] = useState(type?.branch ?? '')
  const [always, setAlways] = useState(type?.always_tags.join(', ') ?? '')

  // The AI picks the cases only for a run that a person starts.
  const start = scope === 'ai' ? 'person' : startedBy

  const error = save.error instanceof ApiError ? save.error : null
  const fieldError = (f: string) => (error?.field === f ? error.message : undefined)

  function submit(e: FormEvent) {
    e.preventDefault()
    save
      .mutateAsync({
        id: type?.id ?? null,
        name,
        scope_kind: scope,
        scope_tags: scope === 'tags' ? tags.split(',').map((t) => t.trim()).filter(Boolean) : [],
        scope_folder_ids: scope === 'folders' ? folderIds : [],
        pass_rule: rule,
        pass_share: Number(share) || 0,
        fail_on_high: high,
        started_by: start,
        branch: start === 'person' ? '' : branch,
        always_tags: scope === 'all' ? [] : always.split(',').map((t) => t.trim()).filter(Boolean),
      })
      .then(
        () => {
          toast.success('Saved')
          if (shown.current) onClose()
        },
        // The open dialog shows the error at its field.
        (err) => !shown.current && showError(err),
      )
  }

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-lg">
        <form onSubmit={submit} className="flex flex-col gap-4">
          <DialogHeader>
            <DialogTitle>{type ? `Edit ${type.name}` : 'Add run type'}</DialogTitle>
            <DialogDescription>
              {type
                ? `Used by ${type.run_count} ${type.run_count === 1 ? 'run' : 'runs'}. Changes apply to new runs only. Past runs keep the rule they were judged by.`
                : 'For example: Smoke, Regression, Release check.'}
            </DialogDescription>
          </DialogHeader>

          <Field id="tname" label="Name" error={fieldError('name')}>
            <Input id="tname" value={name} onChange={(e) => setName(e.target.value)} autoFocus={!type} />
          </Field>

          <fieldset className="flex flex-col gap-3">
            <legend className="mb-1.5 text-[13px] font-medium">How it starts</legend>
            <div className="grid gap-3 sm:grid-cols-2">
              <Field id="tstart" label="Started by">
                <Select value={start} onValueChange={setStartedBy} disabled={scope === 'ai'}>
                  <SelectTrigger id="tstart" className="w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {Object.entries(startNames).map(([value, text]) => (
                      <SelectItem key={value} value={value}>
                        {text}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </Field>
              {start !== 'person' && (
                <Field id="tbranch" label="Branch (optional)" error={fieldError('branch')}>
                  <Input id="tbranch" value={branch} onChange={(e) => setBranch(e.target.value)} placeholder="main" />
                </Field>
              )}
            </div>
            <p className="text-[13px] text-muted-foreground">
              {start === 'person' ? (
                'A member starts a run of this type with "New run".'
              ) : (
                <>
                  Your CI decides when the tests run. testgem does not start them. A Playwright report gets this run type when it names it (
                  <span className="font-mono text-xs">TESTGEM_RUN_TYPE={name.trim().toLowerCase() || 'name'}</span>), or when it names no run type and comes from this branch.
                </>
              )}
            </p>
          </fieldset>

          <Field id="tscope" label="Which cases">
            <Select value={scope} onValueChange={setScope}>
              <SelectTrigger id="tscope" className="w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="all">All test cases</SelectItem>
                <SelectItem value="tags">Cases with these tags…</SelectItem>
                <SelectItem value="folders">Cases in these folders…</SelectItem>
                {start === 'person' && <SelectItem value="ai">The AI picks the cases for what changed</SelectItem>}
              </SelectContent>
            </Select>
          </Field>
          {fieldError('scope_kind') && <p className="text-[13px] text-red">{fieldError('scope_kind')}</p>}
          {scope === 'ai' && (
            <p className="rounded-lg bg-muted px-3 py-2 text-[13px] text-ink-soft">
              In "New run", the AI reads which files changed in the GitHub repository since the last run of this type. It proposes the cases for these changes, with a reason
              for each. The person can change the list before the run starts. This needs an AI key, the GitHub token and the repository of the project. It is for a run that a
              person starts: your CI decides what your CI runs.
            </p>
          )}
          {scope === 'tags' && (
            <Field id="ttags" label="Tags" error={fieldError('scope_tags')} hint="Put a comma between the tags. A case with one of them is in the run.">
              <Input id="ttags" value={tags} onChange={(e) => setTags(e.target.value)} placeholder="smoke, regression" />
            </Field>
          )}
          {scope === 'folders' && (
            <fieldset className="flex flex-col gap-2">
              <legend className="mb-1.5 text-[13px] font-medium">Folders</legend>
              <p className="text-[13px] text-muted-foreground">A folder includes the cases of the folders inside it.</p>
              {folders.isPending && <SkeletonList rows={3} label="Loading the folders" className="-mx-2.5" row="py-1.5" />}
              {folders.isError && <p className="text-[13px] text-red">{errorText(folders.error)}</p>}
              {folders.data?.length === 0 && <p className="text-[13px] text-muted-foreground">This project has no folders yet.</p>}
              {folders.data?.map((f) => (
                <label key={f.id} className="flex items-center gap-2 text-sm">
                  <Checkbox
                    checked={folderIds.includes(f.id)}
                    onCheckedChange={(on) => setFolderIds(on ? [...folderIds, f.id] : folderIds.filter((x) => x !== f.id))}
                  />
                  {folderPath(folders.data, f.id)}
                </label>
              ))}
              {fieldError('scope_folder_ids') && <p className="text-[13px] text-red">{fieldError('scope_folder_ids')}</p>}
            </fieldset>
          )}

          {scope !== 'all' && (
            <Field
              id="talways"
              label="Always include the cases with these tags (optional)"
              hint={
                scope === 'ai'
                  ? 'A case with one of these tags is in each pick of the AI, also when no file for it changed. Put a comma between the tags.'
                  : 'A case with one of these tags is in each run of this type, also when it is not one of the cases above. Put a comma between the tags.'
              }
            >
              <Input id="talways" value={always} onChange={(e) => setAlways(e.target.value)} placeholder="smoke" />
            </Field>
          )}

          <Field id="trule" label="Pass rule">
            <Select value={rule} onValueChange={setRule}>
              <SelectTrigger id="trule" className="w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="all_pass">Every case passes</SelectItem>
                <SelectItem value="min_share">At least a share of the cases pass</SelectItem>
                <SelectItem value="no_new_failures">No new failures compared with the last run of this type</SelectItem>
              </SelectContent>
            </Select>
          </Field>
          {rule === 'min_share' && (
            <Field id="tshare" label="Share that must pass (%)" error={fieldError('pass_share')}>
              <Input id="tshare" type="number" min={1} max={100} className="w-24" value={share} onChange={(e) => setShare(e.target.value)} />
            </Field>
          )}
          <label className="flex items-center gap-2 text-sm">
            <Checkbox checked={high} onCheckedChange={(on) => setHigh(on === true)} />
            Also fails if any High-priority case fails
          </label>

          <p className="rounded-lg bg-muted px-3 py-2 text-[13px] text-ink-soft">
            A {name.trim() || 'new'} run passes when {ruleText({ pass_rule: rule, pass_share: Number(share) || 0, fail_on_high: high })}.
          </p>
          {error && !error.field && <p className="text-[13px] text-red">{error.message}</p>}
          {remove.isError && (
            <p role="alert" className="text-[13px] text-red">
              {errorText(remove.error)}
            </p>
          )}

          <DialogFooter className="sm:justify-between">
            {type ? (
              <Button
                type="button"
                variant="ghost"
                className="text-red hover:text-red"
                loading={remove.isPending}
                disabled={save.isPending}
                onClick={() => {
                  if (!confirm(`Delete ${type.name}? The ${type.run_count} past runs keep their results.`)) return
                  // The dialog stays open with the spinner until the list shows the change. A failure shows its message above.
                  remove.mutateAsync(type.id).then(() => shown.current && onClose(), (err) => !shown.current && showError(err))
                }}
              >
                Delete
              </Button>
            ) : (
              <span />
            )}
            <span className="flex gap-2">
              <Button type="button" variant="outline" onClick={onClose}>
                Cancel
              </Button>
              <Button type="submit" loading={save.isPending} disabled={name.trim() === '' || remove.isPending}>
                Save
              </Button>
            </span>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
