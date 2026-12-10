import { type FormEvent, useState } from 'react'
import { toast } from 'sonner'

import { errorText } from '@/api/client'
import { useAllTokens, useInstall, useInstallActions, useUsers } from '@/api/hooks'
import type { InstallSettings, MemberToken, User } from '@/api/types'
import { Field } from '@/components/Field'
import { SkeletonLines, SkeletonRows } from '@/components/Loading'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { ago, showError } from '@/lib/helpers'

function Card({ title, text, children }: { title: string; text?: string; children: React.ReactNode }) {
  return (
    <section aria-label={title} className="flex flex-col gap-4 rounded-xl border p-5">
      <div className="flex flex-col gap-1">
        <h2 className="text-base font-semibold">{title}</h2>
        {text && <p className="text-[13px] text-muted-foreground">{text}</p>}
      </div>
      {children}
    </section>
  )
}

/** Admin › General: the name of the install. */
export function GeneralPanel() {
  const install = useInstall()
  if (install.isError) return <p className="p-6 text-sm text-red">{errorText(install.error)}</p>
  return (
    <div className="flex max-w-2xl flex-col gap-5 px-6 py-6 sm:px-9">
      {install.data ? (
        <NameForm key={install.data.name} saved={install.data} />
      ) : (
        <Card title="Name of this install">
          <SkeletonLines lines={2} label="Loading the settings" />
        </Card>
      )}
    </div>
  )
}

function NameForm({ saved }: { saved: InstallSettings }) {
  const { update } = useInstallActions()
  const [name, setName] = useState(saved.name)
  function submit(e: FormEvent) {
    e.preventDefault()
    update
      .mutateAsync({ name })
      .then(() => toast.success('Saved the name'))
      .catch((err) => showError(err))
  }
  return (
    <Card title="Name of this install" text="The name of your team or company. It shows in the menu and in the tab of the browser. With no name, they show “testgem”.">
      <form onSubmit={submit} className="flex flex-wrap items-end gap-3">
        <Field id="iname" label="Name">
          <Input id="iname" value={name} maxLength={60} onChange={(e) => setName(e.target.value)} placeholder="Acme QA" className="w-72" />
        </Field>
        <Button type="submit" loading={update.isPending} disabled={name.trim() === saved.name}>
          Save name
        </Button>
      </form>
    </Card>
  )
}

/** Admin › Security: the rules for passwords and sign-ins, the sign-ins of members, and all API tokens. */
export function SecurityPanel() {
  const install = useInstall()
  if (install.isError) return <p className="p-6 text-sm text-red">{errorText(install.error)}</p>
  return (
    <div className="flex max-w-3xl flex-col gap-5 px-6 py-6 sm:px-9">
      {install.data ? (
        <RulesForm key={`${install.data.min_password}-${install.data.session_days}`} saved={install.data} />
      ) : (
        <Card title="Passwords and sign-in">
          <SkeletonLines lines={3} label="Loading the sign-in rules" />
        </Card>
      )}
      <SignIns />
      <Tokens />
    </div>
  )
}

function RulesForm({ saved }: { saved: InstallSettings }) {
  const { update } = useInstallActions()
  const [min, setMin] = useState(String(saved.min_password))
  const [days, setDays] = useState(String(saved.session_days))
  const dirty = min !== String(saved.min_password) || days !== String(saved.session_days)
  function submit(e: FormEvent) {
    e.preventDefault()
    update
      .mutateAsync({ min_password: Number(min), session_days: Number(days) })
      .then(() => toast.success('Saved the sign-in rules'))
      .catch((err) => showError(err))
  }
  return (
    <Card title="Passwords and sign-in" text="testgem sends no email. An admin sets a new password for a member who forgot it, in Admin › Members.">
      <form onSubmit={submit} className="flex flex-col gap-4">
        <div className="flex flex-wrap gap-5">
          <Field id="minpass" label="Shortest password" hint="8 to 64 characters. This is for each new password. A password that a member has now keeps working.">
            <Input id="minpass" type="number" min={8} max={64} value={min} onChange={(e) => setMin(e.target.value)} className="w-28" />
          </Field>
          <Field id="sdays" label="A sign-in lasts (days)" hint="1 to 90 days. After that the member signs in again. A shorter time also ends the sign-ins that are older than it.">
            <Input id="sdays" type="number" min={1} max={90} value={days} onChange={(e) => setDays(e.target.value)} className="w-28" />
          </Field>
        </div>
        <div>
          <Button type="submit" loading={update.isPending} disabled={!dirty}>
            Save rules
          </Button>
        </div>
      </form>
    </Card>
  )
}

function SignIns() {
  const users = useUsers()
  return (
    <Card title="Sign-ins of members" text="Sign a member out on all devices, for example after a lost laptop. The member signs in again with the password. The API tokens of the member stay: delete them below.">
      {users.isError && <p className="text-[13px] text-red">{errorText(users.error)}</p>}
      {users.isPending && <SkeletonLines lines={3} label="Loading the members" />}
      {users.data && (
        <ul aria-label="Members" className="flex flex-col divide-y">
          {users.data.map((u) => (
            <SignInRow key={u.id} user={u} />
          ))}
        </ul>
      )}
    </Card>
  )
}

/** One member, with its own request for "Sign out on all devices": only the clicked row shows a wait. */
function SignInRow({ user: u }: { user: User }) {
  const { signOut } = useInstallActions()
  return (
    <li className="flex flex-wrap items-center gap-3 py-2 text-sm">
      <span className="flex min-w-0 flex-1 flex-col">
        <span className="font-medium">{u.name}</span>
        <span className="text-xs text-muted-foreground">
          {u.email}
          {u.disabled && ' · account is off'}
        </span>
      </span>
      <Button
        variant="outline"
        size="sm"
        aria-label={`Sign ${u.name} out on all devices`}
        loading={signOut.isPending}
        onClick={() => {
          if (!confirm(`Sign ${u.name} out on all devices?`)) return
          signOut
            .mutateAsync(u.id)
            .then((r) => toast.success(r.sessions === 0 ? `${u.name} was not signed in` : `Ended ${r.sessions} ${r.sessions === 1 ? 'sign-in' : 'sign-ins'} of ${u.name}`))
            .catch((err) => showError(err))
        }}
      >
        Sign out on all devices
      </Button>
    </li>
  )
}

function Tokens() {
  const tokens = useAllTokens()
  return (
    <Card title="API tokens of all members" text="A token acts as its member. testgem never shows a token again: this list has its name and its last 4 characters.">
      {tokens.isError && <p className="text-[13px] text-red">{errorText(tokens.error)}</p>}
      {tokens.isPending && (
        <table className="w-full border-collapse text-[13px]">
          <tbody>
            <SkeletonRows columns={4} rows={3} label="Loading the API tokens" rowClass={tokenRow} />
          </tbody>
        </table>
      )}
      {tokens.data?.length === 0 && <p className="text-[13px] text-muted-foreground">No member has an API token.</p>}
      {tokens.data && tokens.data.length > 0 && (
        <div className="overflow-x-auto">
          <table aria-label="API tokens of all members" className="w-full min-w-[560px] border-collapse text-[13px]">
            <thead>
              <tr className="border-b text-left text-xs text-muted-foreground [&>th]:py-2 [&>th]:pr-3 [&>th]:font-semibold">
                <th>Token</th>
                <th>Member</th>
                <th>Last used</th>
                <th>Made</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {tokens.data.map((t) => (
                <TokenRow key={t.id} token={t} />
              ))}
            </tbody>
          </table>
        </div>
      )}
    </Card>
  )
}

const tokenRow = 'border-b border-line-soft last:border-b-0 [&>td]:py-2 [&>td]:pr-3'

/** One API token, with its own request for "Delete": only the clicked row shows a wait. */
function TokenRow({ token: t }: { token: MemberToken }) {
  const { removeToken } = useInstallActions()
  return (
    <tr className={tokenRow}>
      <td>
        <span className="font-medium">{t.name}</span> <span className="font-mono text-xs text-muted-foreground">tgm_…{t.hint}</span>
      </td>
      <td>
        {t.member.name}
        {t.member_disabled && <span className="text-muted-foreground"> (account is off)</span>}
      </td>
      <td className="text-muted-foreground">{t.last_used_at ? ago(t.last_used_at) : 'Never'}</td>
      <td className="text-muted-foreground">{ago(t.created_at)}</td>
      <td className="text-right">
        <Button
          variant="outline"
          size="sm"
          aria-label={`Delete the token ${t.name} of ${t.member.name}`}
          loading={removeToken.isPending}
          onClick={() => {
            if (!confirm(`Delete the token "${t.name}" of ${t.member.name}? A program that uses it stops to work.`)) return
            // The promise, not the callbacks of mutate: the row is gone when the delete is done.
            removeToken
              .mutateAsync(t.id)
              .then(() => toast.success('Deleted the token'))
              .catch((err) => showError(err))
          }}
        >
          Delete
        </Button>
      </td>
    </tr>
  )
}
