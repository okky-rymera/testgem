import { type FormEvent, useState } from 'react'
import { toast } from 'sonner'

import { ApiError, errorText } from '@/api/client'
import { useCreateUser, useMe, usePasswordMin, useUpdateUser, useUsers } from '@/api/hooks'
import type { Role, User } from '@/api/types'
import { Avatar, Pill } from '@/components/case-bits'
import { Field } from '@/components/Field'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { SaveStatus, SkeletonRows } from '@/components/Loading'
import { roleName, useSaveState } from '@/lib/helpers'

const roles = [
  ['admin', 'Everything, including members and AI keys'],
  ['lead', 'Manage projects, approve AI changes'],
  ['tester', 'Write cases, run tests'],
  ['viewer', 'Read only'],
]

/** The members part of the Admin page. */
export function MembersPanel() {
  const me = useMe()
  const users = useUsers()
  const [adding, setAdding] = useState(false)
  const [password, setPassword] = useState<User | null>(null)

  return (
    <>
      <div className="flex flex-col gap-5 px-6 py-6 sm:px-9">
        <div>
          <Button onClick={() => setAdding(true)}>Add member</Button>
        </div>
        <ul className="grid gap-x-8 gap-y-1 text-[13px] text-muted-foreground sm:grid-cols-2">
          {roles.map(([r, text]) => (
            <li key={r}>
              <b className="font-semibold text-foreground">{roleName(r)}:</b> {text}
            </li>
          ))}
        </ul>
        <div className="overflow-x-auto rounded-xl border">
          <table className="w-full min-w-[640px] text-sm">
            <thead>
              <tr className="border-b bg-surface-soft text-left text-xs text-muted-foreground [&>th]:px-4 [&>th]:py-2.5 [&>th]:font-semibold">
                <th>Member</th>
                <th>Role</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {users.isPending ? (
                <SkeletonRows columns={3} rows={4} label="Loading the members" rowClass={rowClass} />
              ) : (
                users.data?.map((u) => <MemberRow key={u.id} user={u} me={u.id === me.id} onPassword={() => setPassword(u)} />)
              )}
            </tbody>
          </table>
        </div>
        <p className="text-[13px] text-muted-foreground">
          testgem does not send email yet. Give the new member the email and the password yourself.
        </p>
      </div>
      {adding && <AddMember onClose={() => setAdding(false)} />}
      {password && <SetPassword user={password} onClose={() => setPassword(null)} />}
    </>
  )
}

const rowClass = 'border-b border-line-soft last:border-b-0 [&>td]:px-4 [&>td]:py-2.5'

/**
 * One member. The role and "Disable" save at once: the new value shows at once with "Saving…", then
 * "Saved". If the save fails, the old value comes back with a message. Each row has its own request,
 * so a change in one row never hides the state of another.
 */
function MemberRow({ user: u, me, onPassword }: { user: User; me: boolean; onPassword: () => void }) {
  const update = useUpdateUser()
  const sent = update.variables
  const role = update.isPending && sent?.role ? sent.role : u.role
  const togglingNow = update.isPending && sent?.disabled !== undefined
  const status = useSaveState(update, sent?.role !== undefined)
  return (
    <tr className={rowClass}>
      <td>
        <span className="flex items-center gap-3">
          <Avatar name={u.name} id={u.id} />
          <span className="flex flex-col">
            <span className="flex items-center gap-2 font-medium">
              {u.name}
              {me && <span className="text-xs font-normal text-muted-foreground">(you)</span>}
              {u.disabled && <Pill className="bg-accent text-ink-soft">Disabled</Pill>}
            </span>
            <span className="text-[13px] text-muted-foreground">{u.email}</span>
          </span>
        </span>
      </td>
      <td>
        <span className="flex items-center gap-3">
          <Select value={role} onValueChange={(r) => update.mutate({ id: u.id, role: r as Role })}>
            <SelectTrigger size="sm" aria-label={`Role of ${u.name}`} className="w-28">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {roles.map(([r]) => (
                <SelectItem key={r} value={r}>
                  {roleName(r)}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <SaveStatus state={status} />
        </span>
        {update.isError && <p className="mt-1 max-w-64 text-[13px] text-red">{errorText(update.error)}</p>}
      </td>
      <td>
        <span className="flex justify-end gap-2">
          <Button variant="outline" size="sm" onClick={onPassword}>
            Set password
          </Button>
          {!me && (
            <Button variant="outline" size="sm" loading={togglingNow} onClick={() => update.mutate({ id: u.id, disabled: !u.disabled })}>
              {u.disabled ? 'Enable' : 'Disable'}
            </Button>
          )}
        </span>
      </td>
    </tr>
  )
}

function AddMember({ onClose }: { onClose: () => void }) {
  const passwordMin = usePasswordMin()
  const create = useCreateUser()
  const [name, setName] = useState('')
  const [email, setEmail] = useState('')
  const [role, setRole] = useState<Role>('tester')
  const [password, setPassword] = useState('')
  const error = create.error instanceof ApiError ? create.error : null
  const fieldError = (f: string) => (error?.field === f ? error.message : undefined)

  function submit(e: FormEvent) {
    e.preventDefault()
    create.mutate(
      { name, email, role, password },
      {
        onSuccess: (u) => {
          toast.success(`Added ${u.name}`)
          onClose()
        },
      },
    )
  }

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="sm:max-w-md">
        <form onSubmit={submit} className="flex flex-col gap-4" noValidate>
          <DialogHeader>
            <DialogTitle>Add member</DialogTitle>
            <DialogDescription>The member signs in with this email and password.</DialogDescription>
          </DialogHeader>
          <Field id="mname" label="Name" error={fieldError('name')}>
            <Input id="mname" value={name} onChange={(e) => setName(e.target.value)} autoFocus />
          </Field>
          <Field id="memail" label="Email" error={fieldError('email')}>
            <Input id="memail" type="email" value={email} onChange={(e) => setEmail(e.target.value)} autoComplete="off" />
          </Field>
          <Field id="mrole" label="Role" error={fieldError('role')}>
            <Select value={role} onValueChange={(v) => setRole(v as Role)}>
              <SelectTrigger id="mrole" className="w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {roles.map(([r]) => (
                  <SelectItem key={r} value={r}>
                    {roleName(r)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </Field>
          <Field id="mpass" label="First password" error={fieldError('password')} hint={`Use ${passwordMin} characters or more.`}>
            <Input id="mpass" type="text" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="off" />
          </Field>
          {error && !error.field && <p className="text-[13px] text-red">{error.message}</p>}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>
              Cancel
            </Button>
            <Button type="submit" loading={create.isPending}>
              Add member
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function SetPassword({ user, onClose }: { user: User; onClose: () => void }) {
  const passwordMin = usePasswordMin()
  const update = useUpdateUser()
  const [password, setPassword] = useState('')

  function submit(e: FormEvent) {
    e.preventDefault()
    update.mutate(
      { id: user.id, password },
      {
        onSuccess: () => {
          toast.success(`New password set for ${user.name}`)
          onClose()
        },
      },
    )
  }

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="sm:max-w-md">
        <form onSubmit={submit} className="flex flex-col gap-4">
          <DialogHeader>
            <DialogTitle>Set a new password for {user.name}</DialogTitle>
            <DialogDescription>
              This signs {user.name} out on all devices and removes each API token of {user.name}.
            </DialogDescription>
          </DialogHeader>
          <Field id="newpass" label="New password" error={update.error ? errorText(update.error) : undefined} hint={`Use ${passwordMin} characters or more.`}>
            <Input id="newpass" type="text" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="off" autoFocus />
          </Field>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>
              Cancel
            </Button>
            <Button type="submit" loading={update.isPending} disabled={password.length < 10}>
              Set password
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
