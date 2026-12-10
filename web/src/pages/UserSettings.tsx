import { Check, Copy } from 'lucide-react'
import { type FormEvent, useRef, useState } from 'react'
import { Link } from 'react-router'
import { toast } from 'sonner'

import { ApiError, errorText } from '@/api/client'
import { useAIStatus, useMe, usePasswordMin, useSession, useTokenActions, useTokens, usePhotoActions, useUpdateProfile } from '@/api/hooks'
import type { Token } from '@/api/types'
import { PageBar } from '@/components/AppShell'
import { Field } from '@/components/Field'
import { SaveStatus, SkeletonList, SkeletonLines } from '@/components/Loading'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { ago, initials, roleName, showError, useSaveState } from '@/lib/helpers'

/** The photo of the member, with "Change photo" and "Remove photo". */
function Photo() {
  const me = useMe()
  const { upload, remove } = usePhotoActions()
  const input = useRef<HTMLInputElement>(null)
  const error = upload.error ?? remove.error
  return (
    <div className="flex flex-col gap-2">
      <div className="flex items-center gap-4">
        {me.photo ? (
          <img src={me.photo} alt="Your photo" className="size-16 shrink-0 rounded-full object-cover" />
        ) : (
          <span role="img" aria-label="Your initials" className="flex size-16 shrink-0 items-center justify-center rounded-full bg-blue-soft-hover text-xl font-bold text-blue-dark">
            {initials(me.name)}
          </span>
        )}
        <input
          ref={input}
          type="file"
          aria-label="Photo file"
          accept="image/png,image/jpeg,image/gif,image/webp"
          className="sr-only"
          onChange={(e) => {
            const file = e.target.files?.[0]
            e.target.value = '' // the same file can be chosen again
            if (file) upload.mutateAsync(file).then(() => toast.success('Photo saved'), () => {})
          }}
        />
        <Button type="button" variant="outline" loading={upload.isPending} disabled={remove.isPending} onClick={() => input.current?.click()}>
          Change photo
        </Button>
        {me.photo && (
          <Button type="button" variant="ghost" loading={remove.isPending} disabled={upload.isPending} onClick={() => remove.mutateAsync().then(() => toast.success('Photo removed'), () => {})}>
            Remove photo
          </Button>
        )}
      </div>
      <p className="text-[13px] text-muted-foreground">A PNG, JPEG, GIF or WebP picture of 1 MB or less. The other members see it next to your name.</p>
      {error && (
        <p role="alert" className="text-[13px] text-red">
          {errorText(error)}
        </p>
      )}
    </div>
  )
}

const tokenWords = (n: number) => `${n} API ${n === 1 ? 'token' : 'tokens'}`

function Profile() {
  const me = useMe()
  const passwordMin = usePasswordMin()
  const update = useUpdateProfile()
  // A new password removes the API tokens of the member: the form says so before the save.
  // No count while the list of tokens did not load: the note then names no number, because
  // the save removes the tokens also when the screen cannot count them.
  const tokenCount = useTokens().data?.length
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
        onSuccess: (saved) => {
          // The server says how many tokens it removed: the list on the screen can be old, or not loaded.
          const removed = saved.tokens_removed
          toast.success(
            !next
              ? 'Saved'
              : removed > 0
                ? `Saved. Your other devices are signed out, and your ${tokenWords(removed)} ${removed === 1 ? 'is' : 'are'} removed.`
                : 'Saved. Your other devices are signed out.',
          )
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
      <Photo />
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
      {next !== '' && tokenCount !== 0 && (
        <p role="status" className="max-w-xl rounded-lg border border-amber/40 bg-amber-soft px-3.5 py-3 text-[13px] leading-normal text-amber">
          A new password signs you out on your other devices and removes your {tokenCount === undefined ? 'API tokens' : tokenWords(tokenCount)}. Make new tokens for your
          programs after the save.
        </p>
      )}
      {error && !error.field && <p className="text-[13px] text-red">{error.message}</p>}
      <div>
        <Button type="submit" loading={update.isPending} disabled={name.trim() === '' || (name === me.name && next === '')}>
          Save changes
        </Button>
      </div>
    </form>
  )
}

const themes: [string, string, string][] = [
  ['system', 'As the device', 'Light or dark, as your device is set.'],
  ['light', 'Light', ''],
  ['dark', 'Dark', ''],
]

/** The time zones that the browser knows, for example "Asia/Makassar". An old browser gives none. */
function timeZones(): string[] {
  try {
    return Intl.supportedValuesOf('timeZone')
  } catch {
    return []
  }
}

/**
 * The appearance and the time zone. Each change is saved at once: the new choice shows with "Saving…",
 * then "Saved". A failed save shows the old choice again, with the message next to it.
 */
function Preferences() {
  const prefs = useSession().data?.prefs
  // Each control has its own request, so each shows its own state.
  const themeSave = useUpdateProfile()
  const zoneSave = useUpdateProfile()
  const themeStatus = useSaveState(themeSave)
  const zoneStatus = useSaveState(zoneSave)
  const zones = timeZones()
  const device = Intl.DateTimeFormat().resolvedOptions().timeZone
  if (!prefs) return null
  const theme = themeSave.isPending && themeSave.variables?.theme ? themeSave.variables.theme : prefs.theme
  const zone = zoneSave.isPending && zoneSave.variables?.time_zone != null ? zoneSave.variables.time_zone : prefs.time_zone
  // "Saving…", "Saved" and an error show next to the control.
  const save = (m: typeof themeSave, patch: { theme?: string; time_zone?: string }) => m.mutate(patch)
  return (
    <section aria-labelledby="prefs" className="flex flex-col gap-4">
      <div className="flex flex-col gap-1">
        <h2 id="prefs" className="font-display text-xl font-semibold">
          Appearance and time zone
        </h2>
        <p className="text-[13px] text-muted-foreground">These are for you only. A change is saved at once.</p>
      </div>
      <fieldset className="flex flex-col gap-2">
        <legend className="mb-1.5 text-[13px] font-medium">Appearance</legend>
        <div className="flex flex-wrap items-center gap-2">
          {themes.map(([value, name]) => (
            <label key={value} className="flex cursor-pointer items-center gap-2 rounded-lg border px-3 py-2 text-sm has-checked:border-foreground has-checked:font-medium">
              <input type="radio" name="theme" value={value} checked={theme === value} onChange={() => save(themeSave, { theme: value })} />
              {name}
            </label>
          ))}
          <SaveStatus state={themeStatus} className="ml-1" />
        </div>
        {themeSave.isError && <p className="text-[13px] text-red">{errorText(themeSave.error)}</p>}
      </fieldset>
      <Field
        id="tz"
        label="Time zone"
        error={zoneSave.isError ? errorText(zoneSave.error) : undefined}
        hint={`For the dates and times that testgem shows. Your device uses ${device}.`}
      >
        <span className="flex items-center gap-3">
          <select
            id="tz"
            className="h-9 w-full max-w-sm rounded-md border border-input bg-card px-3 text-sm"
            value={zone}
            onChange={(e) => save(zoneSave, { time_zone: e.target.value })}
          >
            <option value="">The time zone of the device</option>
            {/* A zone that the member has and the browser does not know stays in the list. */}
            {zone && !zones.includes(zone) && <option value={zone}>{zone}</option>}
            {zones.map((z) => (
              <option key={z} value={z}>
                {z}
              </option>
            ))}
          </select>
          <SaveStatus state={zoneStatus} />
        </span>
      </Field>
    </section>
  )
}

/** What the AI of this install is, for a member who is not an admin. */
function Assistant() {
  const me = useMe()
  const ai = useAIStatus()
  const status = ai.data
  if (!status)
    return ai.isError ? null : (
      <section aria-labelledby="assistant" className="flex flex-col gap-2">
        <h2 id="assistant" className="font-display text-xl font-semibold">
          AI assistant
        </h2>
        <SkeletonLines lines={2} label="Loading the AI assistant" />
      </section>
    )
  return (
    <section aria-labelledby="assistant" className="flex flex-col gap-2">
      <h2 id="assistant" className="font-display text-xl font-semibold">
        AI assistant
      </h2>
      <p className="rounded-xl border border-blue-line bg-blue-faint px-4 py-3 text-sm text-blue-dark">
        {status.state === 'off' ? (
          <>The AI of this install is off. It has no AI key.</>
        ) : (
          <>
            This install uses <b className="font-semibold">{status.model}</b>. Each AI change waits in the AI inbox of its project until a person accepts it, or a rule of an admin
            accepts it.
          </>
        )}
      </p>
      <p className="text-[13px] text-muted-foreground">
        {me.role === 'admin' ? (
          <>
            You manage the key, the model and the rules in{' '}
            <Link to="/admin/ai" className="text-blue hover:underline">
              Admin › AI
            </Link>
            .
          </>
        ) : (
          'An admin manages the key, the model and the rules.'
        )}{' '}
        The help says{' '}
        <Link to="/help/ai-data" className="text-blue hover:underline">
          what goes to the model
        </Link>
        .
      </p>
    </section>
  )
}

export function UserSettings() {
  const tokens = useTokens()
  const { create } = useTokenActions()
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
      onError: (err) => showError(err),
    })
  }

  return (
    <>
      <PageBar crumbs={[<b key="c1" className="font-semibold">Your settings</b>]} />
      <div className="page-col flex flex-col gap-10 px-6 py-7 sm:px-9">
        <Profile />
        <Preferences />
        <Assistant />

        <section className="flex flex-col gap-4">
          <div className="flex flex-col gap-1">
            <h2 className="font-display text-xl font-semibold">API tokens</h2>
            <p className="text-[13px] text-muted-foreground">
              A token lets a program work in testgem as you. The Playwright reporter needs one, as the variable TESTGEM_TOKEN in your CI secrets.
            </p>
          </div>

          <form onSubmit={submit} className="flex flex-wrap gap-2">
            <Input aria-label="Token name" placeholder="Token name, for example: GitHub Actions" className="max-w-xs" value={name} onChange={(e) => setName(e.target.value)} />
            <Button type="submit" loading={create.isPending} disabled={name.trim() === ''}>
              New token
            </Button>
          </form>

          {/* A new password removes the tokens: a token that is gone must not stay on the screen. It stays when the list did not load. */}
          {fresh && (tokens.isFetching || tokens.isError || tokens.data?.some((t) => t.id === fresh.id)) && (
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

          {tokens.isPending ? (
            <div className="rounded-xl border px-1.5 py-2">
              <SkeletonList rows={2} label="Loading your API tokens" row="py-3" />
            </div>
          ) : (
            <ul className="flex flex-col overflow-hidden rounded-xl border">
              {tokens.isError && <li className="px-4 py-5 text-sm text-red">{errorText(tokens.error)}</li>}
              {tokens.data?.length === 0 && <li className="px-4 py-5 text-center text-sm text-muted-foreground">No tokens yet.</li>}
              {tokens.data?.map((t) => (
                <TokenRow key={t.id} token={t} onRevoked={() => fresh?.id === t.id && setFresh(null)} />
              ))}
            </ul>
          )}
        </section>
      </div>
    </>
  )
}

/** One API token, with its own request for "Revoke": only the clicked row shows a wait. */
function TokenRow({ token: t, onRevoked }: { token: Token; onRevoked: () => void }) {
  const { remove } = useTokenActions()
  return (
    <li className="flex flex-wrap items-center gap-3 border-b border-line-soft px-4 py-3 last:border-b-0">
      <span className="flex min-w-0 flex-1 flex-col">
        <span className="text-sm font-medium">{t.name}</span>
        <span className="text-xs text-muted-foreground">
          <span className="font-mono">tgm_••••{t.hint}</span> · made {ago(t.created_at)} · {t.last_used_at ? `used ${ago(t.last_used_at)}` : 'not used yet'}
        </span>
      </span>
      <Button
        variant="outline"
        size="sm"
        loading={remove.isPending}
        onClick={() => {
          if (!confirm(`Revoke the token "${t.name}"? A program that uses it stops to work.`)) return
          // The promise, not the callbacks of mutate: the row is gone when the token is revoked.
          remove
            .mutateAsync(t.id)
            .then(onRevoked)
            .catch((err) => showError(err))
        }}
      >
        Revoke
      </Button>
    </li>
  )
}
