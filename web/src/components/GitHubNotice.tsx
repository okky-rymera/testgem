import { Check, LoaderCircle, TriangleAlert } from 'lucide-react'
import { type ReactNode, useState } from 'react'
import { Link } from 'react-router'

import { useInstallRole, useRepoCheck } from '@/api/hooks'
import type { Project, RepoAccess } from '@/api/types'
import { Field } from '@/components/Field'
import { Input } from '@/components/ui/input'
import { formatDateTime } from '@/lib/helpers'

const still = 'Runs, results and the Playwright reporter still work.'

/**
 * Tells the members of a project that testgem cannot read its GitHub
 * repository, below the page bar of the overview and the Automation page.
 * Nothing shows while the access is fine or not checked yet.
 */
export function GitHubBanner({ project }: { project: Project | undefined }) {
  const role = useInstallRole()
  const a = project?.repo_access
  if (!project || !a) return null
  const admin = role === 'admin'
  const fixesAddress = admin || role === 'lead'
  const settings = `/p/${project.key}/settings`
  let lead: ReactNode
  let text: string
  let action: ReactNode
  switch (a.state) {
    case 'no_token':
      lead = 'GitHub is not connected.'
      text = `testgem cannot read the issues and the test code of this project. ${still}`
      action = admin ? <BannerLink to="/admin/integrations">Connect GitHub</BannerLink> : 'An admin must connect it.'
      break
    case 'refused':
      lead = a.refused_at ? `GitHub refused the token on ${formatDateTime(a.refused_at)}.` : 'GitHub refused the token.'
      text = `The sync of issues and test code stopped. ${still}`
      action = admin ? <BannerLink to="/admin/integrations">Add a new token</BannerLink> : 'An admin must fix it.'
      break
    case 'unseen':
      lead = (
        <>
          The GitHub token cannot see <span className="font-mono">{a.repo}</span>.
        </>
      )
      text = 'The sync of issues and test code stopped. Check the address, or give the token access to the repository on GitHub.'
      action = fixesAddress ? <BannerLink to={settings}>Check the address</BannerLink> : 'Ask an admin or a lead.'
      break
    case 'bad_address':
      lead = 'The repository address is not the address of a GitHub repository.'
      text = 'testgem cannot read the issues and the test code of this project.'
      action = fixesAddress ? <BannerLink to={settings}>Check the address</BannerLink> : 'Ask an admin or a lead.'
      break
    default:
      return null
  }
  return (
    <div role="alert" className="border-b border-amber/30 bg-amber-soft text-[13px] text-amber">
      <div className="page-col flex flex-wrap items-center gap-3 px-6 py-2.5 sm:px-9">
        <span className="flex min-w-0 flex-[1_1_420px] items-start gap-3 leading-normal">
          <TriangleAlert className="mt-0.5 size-4 shrink-0" aria-hidden />
          <span>
            <b className="font-semibold">{lead}</b> {text}
          </span>
        </span>
        {typeof action === 'string' ? <span className="whitespace-nowrap">{action}</span> : action}
      </div>
    </div>
  )
}

function BannerLink({ to, children }: { to: string; children: ReactNode }) {
  return (
    <Link to={to} className="rounded-md border border-amber/40 bg-card px-2.5 py-1 font-medium whitespace-nowrap text-foreground hover:bg-accent">
      {children}
    </Link>
  )
}

/**
 * The line below a Repository field: what testgem knows about the access to
 * the address. checking: a check of a changed address runs. fresh: the access
 * is the result of a check of a changed address, so a good result shows too.
 * It always takes one line of room, so the form does not move.
 */
export function RepoStatus({ id, access, checking, fresh }: { id: string; access: RepoAccess | null | undefined; checking: boolean; fresh: boolean }) {
  const role = useInstallRole()
  const admin = role === 'admin'
  let icon: ReactNode = null
  let tone = 'text-amber'
  let text: ReactNode = null
  if (checking) {
    icon = <LoaderCircle className="mt-0.5 size-[15px] shrink-0 animate-spin motion-reduce:animate-none" aria-hidden />
    tone = 'text-muted-foreground'
    text = 'Checking access…'
  } else if (access) {
    const warn = <TriangleAlert className="mt-0.5 size-[15px] shrink-0" aria-hidden />
    switch (access.state) {
      case 'ok':
        if (fresh) {
          icon = <Check className="mt-0.5 size-[15px] shrink-0" strokeWidth={2.4} aria-hidden />
          tone = 'text-green'
          text = 'testgem can read this repository.'
        }
        break
      case 'no_token':
        icon = warn
        text = admin ? (
          <>
            GitHub is not connected, so testgem cannot read this repository yet.{' '}
            <Link to="/admin/integrations" className="font-medium text-blue hover:underline">
              Connect GitHub
            </Link>
          </>
        ) : (
          'GitHub is not connected, so testgem cannot read this repository yet. An admin connects it in Admin › Integrations.'
        )
        break
      case 'refused':
        icon = warn
        text = admin ? (
          <>
            GitHub refused the token, so testgem cannot read this repository.{' '}
            <Link to="/admin/integrations" className="font-medium text-blue hover:underline">
              Add a new token
            </Link>
          </>
        ) : (
          'GitHub refused the token, so testgem cannot read this repository. An admin adds a new token in Admin › Integrations.'
        )
        break
      case 'unseen':
        icon = warn
        text = 'The GitHub token cannot see this repository. Check the address, or give the token access on GitHub.'
        break
      case 'bad_address':
        icon = warn
        text = 'This is not the address of a GitHub repository. Enter it as github.com/owner/name.'
        break
    }
  }
  return (
    <span id={id} role="status" className={`flex min-h-[19px] items-start gap-1.5 text-[13px] leading-snug ${tone}`}>
      {icon}
      {text && <span>{text}</span>}
    </span>
  )
}

/**
 * The Repository field of the project settings and of "New project". When
 * the person leaves the field after a change, testgem checks if it can read
 * the repository, and says so below the field. The warning never blocks the
 * save: an admin can connect GitHub later. stored is the address that the
 * project has, with its access (none for a new project).
 */
export function RepoField(props: {
  id: string
  label: string
  hint: string
  value: string
  onChange: (value: string) => void
  disabled?: boolean
  placeholder: string
  stored?: { addr: string; access: RepoAccess | null }
}) {
  const check = useRepoCheck()
  const [checked, setChecked] = useState<{ addr: string; access: RepoAccess } | null>(null)
  const addr = props.value.trim()
  const statusId = `${props.id}-access`

  function leave() {
    if (addr === '' || addr === props.stored?.addr || addr === checked?.addr || (check.isPending && check.variables === addr)) return
    check.mutateAsync(addr).then(
      (access) => setChecked({ addr, access }),
      () => setChecked(null), // no answer: say nothing, the save still works
    )
  }

  let access: RepoAccess | null | undefined
  let fresh = false
  if (checked?.addr === addr && addr !== '') {
    access = checked.access
    fresh = true
  } else if (props.stored && addr === props.stored.addr) {
    access = props.stored.access
  }
  return (
    <div className="flex flex-col gap-1.5">
      <Field id={props.id} label={props.label} hint={props.hint}>
        <Input
          id={props.id}
          value={props.value}
          disabled={props.disabled}
          onChange={(e) => props.onChange(e.target.value)}
          onBlur={leave}
          placeholder={props.placeholder}
          aria-describedby={statusId}
          className="font-mono"
        />
      </Field>
      <RepoStatus id={statusId} access={access} checking={check.isPending && check.variables === addr} fresh={fresh} />
    </div>
  )
}
