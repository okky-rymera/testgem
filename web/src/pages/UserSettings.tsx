import { Check, Copy } from 'lucide-react'
import { type FormEvent, useState } from 'react'
import { toast } from 'sonner'

import { ApiError, errorText } from '@/api/client'
import { useMe, usePasswordMin, useTokenActions, useTokens, useUpdateProfile } from '@/api/hooks'
import type { Token } from '@/api/types'
import { PageBar } from '@/components/AppShell'
import { Field } from '@/components/Field'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { ago, roleName } from '@/lib/helpers'

function Profile() {
  const me = useMe()
  const passwordMin = usePasswordMin()
  const update = useUpdateProfile()
  const [name, setName] = useState(me.name)
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const error = update.error instanceof ApiError ? update.error : null
  const fieldError = (f: string) => (error?.field === f ? error.message : undefined)

  function submit(e: FormEvent) {
    e.preventDefault()
    update.mutate(
      { name, ...(next ? { current_password: current, new_password: next } : {}) },
      {
        onSuccess: () => {
          toast.success(next ? 'Saved. Your other devices are signed out.' : 'Saved')
          setCurrent('')
          setNext('')
        },
      },
    )
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-4">
      <div className="flex flex-col gap-1">
        <h2 className="font-display text-xl font-semibold">Profile</h2>
        <p className="text-[13px] text-muted-foreground">
          {me.email} · {roleName(me.role)}. An admin changes your email and your role.
        </p>
      </div>
      <Field id="myname" label="Full name" error={fieldError('name')}>
        <Input id="myname" className="max-w-sm" value={name} onChange={(e) => setName(e.target.value)} />
      </Field>
      <div className="grid max-w-xl gap-4 sm:grid-cols-2">
        <Field id="curpass" label="Current password" error={fieldError('current_password')}>
          <Input id="curpass" type="password" autoComplete="current-password" value={current} onChange={(e) => setCurrent(e.target.value)} />
        </Field>
        <Field id="newpass" label="New password" error={fieldError('new_password')} hint={`Use ${passwordMin} characters or more. Leave empty to keep your password.`}>
          <Input id="newpass" type="password" autoComplete="new-password" value={next} onChange={(e) => setNext(e.target.value)} />
        </Field>
      </div>
      {error && !error.field && <p className="text-[13px] text-red">{error.message}</p>}
      <div>
        <Button type="submit" disabled={update.isPending || name.trim() === '' || (name === me.name && next === '')}>
          Save changes
        </Button>
      </div>
    </form>
  )
}

export function UserSettings() {
  const tokens = useTokens()
  const { create, remove } = useTokenActions()
  const [name, setName] = useState('')
  const [fresh, setFresh] = useState<Token | null>(null)
  const [copied, setCopied] = useState(false)

  function submit(e: FormEvent) {
    e.preventDefault()
    create.mutate(name, {
      onSuccess: (t) => {
        setFresh(t)
        setCopied(false)
        setName('')
      },
      onError: (err) => toast.error(errorText(err)),
    })
  }

  return (
    <>
      <PageBar crumbs={[<b key="c1" className="font-semibold">Your settings</b>]} />
      <div className="flex max-w-2xl flex-col gap-10 px-6 py-7 sm:px-9">
        <Profile />

        <section className="flex flex-col gap-4">
          <div className="flex flex-col gap-1">
            <h2 className="font-display text-xl font-semibold">API tokens</h2>
            <p className="text-[13px] text-muted-foreground">
              A token lets a program work in testgem as you. The Playwright reporter needs one, as the variable TESTGEM_TOKEN in your CI secrets.
            </p>
          </div>

          <form onSubmit={submit} className="flex flex-wrap gap-2">
            <Input aria-label="Token name" placeholder="Token name, for example: GitHub Actions" className="max-w-xs" value={name} onChange={(e) => setName(e.target.value)} />
            <Button type="submit" disabled={name.trim() === '' || create.isPending}>
              New token
            </Button>
          </form>

          {fresh && (
            <div role="status" className="flex flex-col gap-2 rounded-xl border border-green/30 bg-green-soft p-4">
              <p className="text-sm font-semibold text-green">Copy the token now. testgem does not show it again.</p>
              <div className="flex flex-wrap items-center gap-2">
                <code className="min-w-0 flex-1 rounded-md bg-card px-3 py-2 font-mono text-[13px] break-all">{fresh.secret}</code>
                <Button
                  type="button"
                  variant="outline"
                  onClick={async () => {
                    await navigator.clipboard.writeText(fresh.secret ?? '')
                    setCopied(true)
                  }}
                >
                  {copied ? <Check aria-hidden /> : <Copy aria-hidden />}
                  {copied ? 'Copied' : 'Copy'}
                </Button>
              </div>
            </div>
          )}

          <ul className="flex flex-col overflow-hidden rounded-xl border">
            {tokens.data?.length === 0 && <li className="px-4 py-5 text-center text-sm text-muted-foreground">No tokens yet.</li>}
            {tokens.data?.map((t) => (
              <li key={t.id} className="flex flex-wrap items-center gap-3 border-b border-[#F0EFEA] px-4 py-3 last:border-b-0">
                <span className="flex min-w-0 flex-1 flex-col">
                  <span className="text-sm font-medium">{t.name}</span>
                  <span className="text-xs text-muted-foreground">
                    <span className="font-mono">tgm_••••{t.hint}</span> · made {ago(t.created_at)} · {t.last_used_at ? `used ${ago(t.last_used_at)}` : 'not used yet'}
                  </span>
                </span>
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => {
                    if (!confirm(`Revoke the token "${t.name}"? A program that uses it stops to work.`)) return
                    remove.mutate(t.id)
                    if (fresh?.id === t.id) setFresh(null)
                  }}
                >
                  Revoke
                </Button>
              </li>
            ))}
          </ul>
        </section>
      </div>
    </>
  )
}
