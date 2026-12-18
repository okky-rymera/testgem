import { useQueryClient } from '@tanstack/react-query'
import { BookText, Code2, FileText, Home, Inbox, LayoutGrid, LifeBuoy, ListChecks, Loader2, LogOut, Play, Repeat2, Search, Settings2, ShieldCheck } from 'lucide-react'
import { type ReactNode, useEffect, useState } from 'react'
import { Link, NavLink, useMatch, useNavigate } from 'react-router'

import { api } from '@/api/client'
import { useAIStatus, useMe, useProject, useSession } from '@/api/hooks'
import { cn } from '@/lib/utils'
import { initials, modKey, roleName, showError } from '@/lib/helpers'

import { TopLine } from './Loading'
import { LogoMark } from './Logo'
import { QuickSearch } from './QuickSearch'

export function AppShell({ children }: { children: ReactNode }) {
  const me = useMe()
  const qc = useQueryClient()
  const navigate = useNavigate()
  const key = useMatch('/p/:key/*')?.params.key
  // A page that is one form gets the narrow column; each other page the wide one.
  const projectSettings = useMatch('/p/:key/settings') !== null
  const ownSettings = useMatch('/settings') !== null
  const project = useProject(key ?? '', key !== undefined)
  const installName = useSession().data?.install_name ?? ''
  // The tab of the browser shows the name of the install.
  useEffect(() => {
    document.title = installName ? `${installName} · testgem` : 'testgem'
  }, [installName])

  // "Search or jump to…" is for the project that the page is in. ⌘K (Ctrl+K) opens it from each page of it.
  const [searching, setSearching] = useState(false)
  useEffect(() => {
    if (!key) return
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && !e.altKey && !e.shiftKey && e.key.toLowerCase() === 'k') {
        // Not on top of another dialog: it would take the focus from a form that is half done.
        if (document.querySelector('[role="dialog"]:not([data-state="closed"]), [role="alertdialog"]:not([data-state="closed"])')) return
        e.preventDefault()
        setSearching(true)
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [key])

  const [leaving, setLeaving] = useState(false)
  async function signOut() {
    if (leaving) return
    setLeaving(true)
    try {
      await api('POST', '/logout')
    } catch (err) {
      setLeaving(false)
      showError(err)
      return
    }
    qc.clear()
    navigate('/login')
    await qc.invalidateQueries({ queryKey: ['session'] })
  }

  return (
    <div className="flex min-h-screen flex-col md:flex-row">
      <nav aria-label="Main" className="flex shrink-0 flex-col gap-1 px-3 py-4 md:sticky md:top-0 md:h-screen md:w-60 print:hidden">
        <div className="flex items-center gap-2.5 px-2 pb-3">
          <LogoMark className="size-[26px] rounded-[7px]" />
          <span className="flex min-w-0 flex-col">
            <span className="font-display text-base leading-tight font-bold tracking-tight">testgem</span>
            {installName && <span className="truncate text-xs text-muted-foreground">{installName}</span>}
          </span>
        </div>

        {key && (
          // "Advanced search" has its own row under the box, always there and empty until the pointer or the
          // focus is on the box or the link, so it moves and covers nothing. On a touch screen it always shows.
          <div className="group/search flex flex-col">
            <button
              type="button"
              onClick={() => setSearching(true)}
              className="flex h-9 items-center gap-1.5 rounded-lg border bg-card px-2 text-[13px] text-muted-foreground hover:border-line-strong hover:bg-surface-soft focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 focus-visible:outline-none"
            >
              <Search className="size-[15px] shrink-0" aria-hidden />
              <span className="min-w-0 flex-1 truncate text-left">Search or jump to…</span>
              <kbd className="shrink-0 rounded border px-1 py-px font-sans text-[11px] whitespace-nowrap">{modKey === '⌘' ? '⌘K' : 'Ctrl K'}</kbd>
            </button>
            <div className="mt-0.5 mb-1.5 flex h-5 justify-end">
              <Link
                to={`/p/${key}/search`}
                className="rounded px-1 text-xs leading-5 font-medium text-blue opacity-0 group-hover/search:opacity-100 group-focus-within/search:opacity-100 hover:underline focus-visible:opacity-100 focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-ring [@media(hover:none)]:opacity-100"
              >
                Advanced search
              </Link>
            </div>
          </div>
        )}

        <Item to="/" end icon={<LayoutGrid />}>
          All projects
        </Item>

        {key && (
          <>
            <Section>{project.data?.name ?? key}</Section>
            <Item to={`/p/${key}`} end icon={<Home />}>
              Overview
            </Item>
            <Item to={`/p/${key}/inbox`} icon={<Inbox />} badge={project.data?.inbox_count}>
              AI inbox
            </Item>
            <Item to={`/p/${key}/cases`} icon={<ListChecks />} count={project.data?.case_count}>
              Test cases
            </Item>
            <Item to={`/p/${key}/shared`} icon={<Repeat2 />}>
              Shared steps
            </Item>
            <Item to={`/p/${key}/definitions`} icon={<BookText />}>
              Definitions
            </Item>
            <Item to={`/p/${key}/runs`} icon={<Play />}>
              Runs
            </Item>
            <Item to={`/p/${key}/automation`} icon={<Code2 />}>
              Automation
            </Item>
            <Item to={`/p/${key}/settings`} icon={<Settings2 />}>
              Settings
            </Item>
          </>
        )}

        {me.role === 'admin' && (
          <>
            <Section>{installName || 'Workspace'}</Section>
            <Item to="/admin" icon={<ShieldCheck />}>
              Admin
            </Item>
          </>
        )}

        <div className="flex-1" />

        <Item to="/help" icon={<LifeBuoy />}>
          Help
        </Item>
        <div className="flex items-center gap-2.5 rounded-lg px-2.5 py-2">
          {me.photo ? (
            <img src={me.photo} alt="" className="size-7 shrink-0 rounded-full object-cover" />
          ) : (
            <span className="flex size-7 shrink-0 items-center justify-center rounded-full bg-blue-soft-hover text-xs font-bold text-blue-dark">
              {initials(me.name)}
            </span>
          )}
          <NavLink to="/settings" title="Your settings" className="flex min-w-0 flex-1 flex-col hover:underline">
            <span className="truncate text-[13px] font-semibold">{me.name}</span>
            <span className="text-xs text-muted-foreground">{roleName(me.role)}</span>
          </NavLink>
          <button
            type="button"
            onClick={signOut}
            aria-label="Sign out"
            aria-busy={leaving || undefined}
            title="Sign out"
            className="flex size-8 items-center justify-center rounded-md text-muted-foreground hover:bg-sidebar-accent hover:text-foreground"
          >
            {leaving ? <Loader2 className="size-4 animate-spin motion-reduce:animate-none" aria-hidden /> : <LogOut className="size-4" aria-hidden />}
          </button>
        </div>
      </nav>

      {/* The widths of the page column (page-col, page-narrow) are in index.css. */}
      <main className={cn('flex min-w-0 flex-1 flex-col border-t bg-card md:border-t-0 md:border-l print:border-0', (projectSettings || ownSettings) && 'page-narrow')}>
        <TopLine />
        {/* The main menu does not print, so paper gets the name of the project here. */}
        {key && <p className="page-col hidden px-6 pt-4 text-sm text-muted-foreground print:block">{project.data?.name ?? key}</p>}
        <AIBanner admin={me.role === 'admin'} />
        {children}
      </main>
      {key && <QuickSearch projectKey={key} projectName={project.data?.name ?? key} open={searching} onOpenChange={setSearching} />}
    </div>
  )
}

/** Tells every member when the AI is paused or slow. All other work goes on. */
function AIBanner({ admin }: { admin: boolean }) {
  const { data } = useAIStatus()
  if (!data || (data.state !== 'paused' && data.state !== 'delayed')) return null
  const n = data.waiting.length
  if (data.state === 'delayed')
    return (
      <div role="status" className="border-b border-blue-line bg-blue-faint text-[13px] text-blue-dark">
        <p className="page-col px-6 py-2.5">
          <b className="font-semibold">AI is slower than usual.</b> The provider is busy, so testgem tries again automatically. {n} {n === 1 ? 'task waits' : 'tasks wait'}. Nothing for you to do.
        </p>
      </div>
    )
  return (
    <div role="alert" className="border-b border-amber/30 bg-amber-soft text-[13px] text-amber">
      <div className="page-col flex flex-wrap items-center gap-3 px-6 py-2.5">
        <span className="flex-1">
          <b className="font-semibold">AI is paused.</b> The AI key does not work. Runs, results and the Playwright reporter still work. {n} AI {n === 1 ? 'task waits' : 'tasks wait'} and will run when the key works again.
        </span>
        {admin ? (
          <NavLink to="/admin/ai" className="rounded-md border border-amber/40 bg-card px-2.5 py-1 font-medium">
            Fix the key
          </NavLink>
        ) : (
          <span>An admin must fix it.</span>
        )}
      </div>
    </div>
  )
}

function Section({ children }: { children: ReactNode }) {
  return (
    <div className="truncate px-2.5 pt-4 pb-1.5 text-[11px] font-semibold tracking-wider text-muted-foreground uppercase">
      {children}
    </div>
  )
}

function Item(props: { to: string; end?: boolean; icon: ReactNode; count?: number; badge?: number; children: ReactNode }) {
  return (
    <NavLink
      to={props.to}
      end={props.end}
      className={({ isActive }) =>
        cn(
          'flex h-[34px] items-center gap-2.5 rounded-lg px-2.5 text-sm font-medium text-ink-soft [&_svg]:size-4',
          isActive ? 'bg-sidebar-accent font-semibold text-foreground' : 'hover:bg-sidebar-accent/60',
        )
      }
    >
      {props.icon}
      <span className="flex-1">{props.children}</span>
      {props.count !== undefined && <span className="text-xs font-normal text-muted-foreground">{props.count}</span>}
      {props.badge !== undefined && props.badge > 0 && <span className="rounded-full bg-blue-soft px-1.5 py-px text-[11px] font-semibold text-blue-dark">{props.badge}</span>}
    </NavLink>
  )
}

/**
 * A page with a side list (folders, help topics, the cases of a run). From 1024 px up, the list is at the
 * left edge of the panel from top to bottom, and the bar and the content use the space to its right, each in
 * its own centered column (page-col). Below 1024 px: the bar, the list, then the content. The page gives the
 * list its width (lg:w-…), never a width that follows the content: that would move the page when a folder
 * opens or closes. The list does not print. paneWideOnly: no list below 1024 px (the case editor, where the path
 * above the title moves around in its place).
 *
 * Tab order: the list comes first in the page, as on a wide screen (the list on the left, then the bar).
 * reading-flow makes the Tab key and a screen reader follow the order on the screen at each width
 * (Chrome and Edge since 137). Firefox and Safari follow the page order, so below 1024 px they reach the
 * list before the bar.
 */
export function SplitPage({ bar, pane, paneWideOnly, children }: { bar: ReactNode; pane: ReactNode; paneWideOnly?: boolean; children: ReactNode }) {
  return (
    <div className="grid min-h-0 flex-1 grid-cols-[minmax(0,1fr)] grid-rows-[auto_auto_1fr] [grid-template-areas:'bar'_'pane'_'main'] lg:grid-cols-[auto_minmax(0,1fr)] lg:grid-rows-[auto_1fr] lg:[grid-template-areas:'pane_bar'_'pane_main'] [reading-flow:grid-rows] print:block">
      <div className={cn('min-w-0 flex-col border-b [grid-area:pane] lg:border-r lg:border-b-0 print:hidden', paneWideOnly ? 'hidden lg:flex' : 'flex')}>{pane}</div>
      <div className="min-w-0 [grid-area:bar]">{bar}</div>
      <div className="flex min-w-0 flex-col [grid-area:main]">{children}</div>
    </div>
  )
}

/**
 * The top bar of a page: the name of the section in the main menu on the left, the actions on the right. It looks the
 * same on each page: a list, a folder, and one item. The project is not in it: the main menu shows it.
 * - `to`: on the page of an item, the name is a link back to the section. The path and the ID of the item are not in
 *   the bar: they are above its title (FolderPath).
 * - `headingBelow`: the content has the main heading (the open folder, the run), so the page keeps one h1.
 */
export function PageBar({ title, to, headingBelow, children }: { title: string; to?: string; headingBelow?: boolean; children?: ReactNode }) {
  const Title = headingBelow ? 'p' : 'h1'
  return (
    <div className="border-b">
      {/* The height of a button also with no button, so the bar is the same on each page. */}
      <div className="page-col flex min-h-[72px] flex-wrap items-center justify-between gap-3 px-6 py-[18px]">
        <Title className="font-display text-xl leading-tight font-semibold">
          {to ? (
            <Link to={to} className="underline-offset-4 hover:underline">
              {title}
            </Link>
          ) : (
            title
          )}
        </Title>
        {children && <div className="flex flex-wrap gap-2 print:hidden">{children}</div>}
      </div>
    </div>
  )
}

export function Empty({ icon, title, children }: { icon?: ReactNode; title: string; children?: ReactNode }) {
  return (
    <div className="flex flex-col items-center gap-3 px-6 py-16 text-center">
      <span className="text-muted-foreground [&_svg]:size-8">{icon ?? <FileText aria-hidden />}</span>
      <h2 className="text-base font-semibold">{title}</h2>
      <div className="flex max-w-md flex-col items-center gap-4 text-sm text-muted-foreground">{children}</div>
    </div>
  )
}
