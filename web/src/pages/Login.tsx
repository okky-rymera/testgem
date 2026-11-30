import { useQueryClient } from '@tanstack/react-query'
import { Sparkles } from 'lucide-react'
import { type FormEvent, useState } from 'react'
import { Navigate, useLocation, useNavigate, useSearchParams } from 'react-router'

import { api, ApiError, errorText } from '@/api/client'
import { useSession } from '@/api/hooks'
import { Field } from '@/components/Field'
import { Logo } from '@/components/Logo'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'

const githubErrors: Record<string, string> = {
  unknown: 'No testgem member has the email of this GitHub account. Ask an admin to add you first.',
  failed: 'The sign-in with GitHub did not work. Try again.',
  off: 'GitHub sign-in is not set up on this server.',
}

/** The sign-in page. On a new server it is the page that makes the first admin account. */
export function Login() {
  const { data: session } = useSession()
  const qc = useQueryClient()
  const navigate = useNavigate()
  const location = useLocation()
  const [search] = useSearchParams()
  const setup = session!.setup_needed

  const [name, setName] = useState('')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<{ field?: string; text: string } | null>(() => {
    const gh = search.get('github')
    return gh ? { text: githubErrors[gh] ?? githubErrors.failed } : null
  })

  if (session!.user) return <Navigate to="/" replace />

  async function submit(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError(null)
    try {
      if (setup) await api('POST', '/setup', { name, email, password })
      else await api('POST', '/login', { email, password })
      await qc.invalidateQueries({ queryKey: ['session'] })
      navigate((location.state as { from?: string } | null)?.from ?? '/', { replace: true })
    } catch (err) {
      setError({ field: err instanceof ApiError ? err.field : undefined, text: errorText(err) })
    } finally {
      setBusy(false)
    }
  }
  const fieldError = (f: string) => (error?.field === f ? error.text : undefined)

  return (
    <div className="flex min-h-screen flex-wrap">
      <div className="flex min-h-screen flex-[1_1_520px] flex-col justify-between bg-card px-6 py-10 sm:px-12">
        <Logo />

        <div className="mx-auto my-12 flex w-full max-w-[400px] flex-col gap-6">
          <div className="flex flex-col gap-2">
            <h1 className="font-display text-[32px] leading-tight font-semibold tracking-tight">
              {setup ? 'Set up testgem' : 'Sign in to testgem'}
            </h1>
            <p className="text-[15px] leading-normal text-muted-foreground">
              {setup
                ? 'This server has no account yet. Make the first one. It becomes the admin.'
                : 'Welcome back. Use your work email.'}
            </p>
          </div>

          {!setup && session!.github_enabled && (
            <>
              <Button asChild variant="outline" className="h-11">
                <a href="/api/auth/github/start">
                  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden>
                    <path d="M9 19c-4.300 1.400-4.300-2.500-6-3m12 5v-3.500c0-1 .1-1.400-.5-2 2.800-.3 5.500-1.400 5.500-6a4.600 4.600 0 0 0-1.300-3.200 4.200 4.200 0 0 0-.1-3.200s-1.100-.3-3.500 1.300a12.300 12.300 0 0 0-6.200 0C6.500 2.800 5.400 3.100 5.400 3.100a4.200 4.200 0 0 0-.1 3.200A4.600 4.600 0 0 0 4 9.500c0 4.600 2.700 5.700 5.500 6-.6.6-.6 1.200-.5 2V21" />
                  </svg>
                  Continue with GitHub
                </a>
              </Button>
              <div className="flex items-center gap-3 text-xs text-muted-foreground">
                <span className="h-px flex-1 bg-border" />
                or with email
                <span className="h-px flex-1 bg-border" />
              </div>
            </>
          )}

          <form onSubmit={submit} className="flex flex-col gap-4" noValidate>
            {setup && (
              <Field id="name" label="Your name" error={fieldError('name')}>
                <Input id="name" className="h-11" value={name} onChange={(e) => setName(e.target.value)} autoComplete="name" autoFocus />
              </Field>
            )}
            <Field id="email" label="Work email" error={fieldError('email')}>
              <Input
                id="email"
                type="email"
                className="h-11"
                placeholder="you@company.com"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                autoComplete="username"
                autoFocus={!setup}
              />
            </Field>
            <Field
              id="password"
              label="Password"
              error={fieldError('password')}
              hint={setup ? `Use ${session?.min_password ?? 10} characters or more.` : undefined}
            >
              <Input
                id="password"
                type="password"
                className="h-11"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                autoComplete={setup ? 'new-password' : 'current-password'}
              />
            </Field>
            {error && !error.field && (
              <p role="alert" className="rounded-lg bg-red-soft px-3 py-2 text-[13px] text-red">
                {error.text}
              </p>
            )}
            <Button type="submit" className="h-11 font-semibold" disabled={busy}>
              {setup ? 'Create the admin account' : 'Sign in'}
            </Button>
          </form>

          {!setup && (
            <p className="text-center text-[13px] text-muted-foreground">
              Forgot your password? Ask an admin to set a new one.
            </p>
          )}
        </div>

        <p className="text-xs text-muted-foreground">Self-hosted</p>
      </div>

      <div className="flex flex-[1_1_520px] flex-col justify-center gap-9 bg-primary px-6 py-16 text-[#F4F4F1] sm:px-14">
        <div className="flex max-w-[520px] flex-col gap-3.5">
          <span className="font-mono text-xs tracking-wider text-[#A9B8F5]">AI-FIRST TEST MANAGEMENT</span>
          <h2 className="font-display text-[40px] leading-[1.1] font-semibold tracking-tight">
            Your tests, run by an AI you control.
          </h2>
          <p className="text-base leading-relaxed text-[#C9CAD0]">
            Bring your own model key. testgem drafts cases and sorts failures, and you decide which changes it can
            make without a review.
          </p>
        </div>
        <div className="flex max-w-[520px] items-start gap-3 rounded-[14px] border border-[#33353C] bg-[#22242A] p-[18px]">
          <Sparkles className="mt-0.5 size-4 shrink-0 text-[#A9B8F5]" aria-hidden />
          <p className="text-sm leading-relaxed text-[#E6E6E2]">
            Each AI change goes to an inbox first. Each change that is accepted without a review is logged, and you
            can undo it for 7 days.
          </p>
        </div>
      </div>
    </div>
  )
}
