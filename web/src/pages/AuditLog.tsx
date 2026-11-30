import { Sparkles } from 'lucide-react'
import { useState } from 'react'

import { errorText } from '@/api/client'
import { useAudit, useProjects, useUsers } from '@/api/hooks'
import type { Activity } from '@/api/types'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { useDebounced } from '@/lib/helpers'

/** The audit log of the install: who did what, newest first. For admins. */
export function AuditLog() {
  const projects = useProjects()
  const users = useUsers()
  const [project, setProject] = useState('all')
  const [actor, setActor] = useState('all')
  const [text, setText] = useState('')
  const q = useDebounced(text)

  const params = new URLSearchParams()
  if (project !== 'all') params.set('project', project)
  if (actor !== 'all') params.set('actor', actor)
  if (q) params.set('q', q)
  const filter = params.toString()

  const log = useAudit(filter)
  const entries: Activity[] = log.data?.pages.flatMap((p) => p.entries) ?? []

  return (
    <div className="flex flex-col gap-4 px-6 py-6 sm:px-9">
      <div className="flex flex-col gap-1">
        <h1 className="text-base font-semibold">Audit log</h1>
        <p className="max-w-3xl text-[13px] text-muted-foreground">
          What members and the AI changed: members, API tokens, the AI key and rules, GitHub, projects, runs that closed, and each AI change that was accepted, rejected or
          undone. The entries of a project go away when the project is deleted.
        </p>
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <Input type="search" aria-label="Search the audit log" placeholder="Search the text" className="h-[34px] w-full sm:w-64" value={text} onChange={(e) => setText(e.target.value)} />
        <Select value={actor} onValueChange={setActor}>
          <SelectTrigger size="sm" aria-label="Who" className="h-[34px] text-[13px]">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="all">Who: all</SelectItem>
            <SelectItem value="ai">testgem AI</SelectItem>
            {users.data?.map((u) => (
              <SelectItem key={u.id} value={String(u.id)}>
                {u.name}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <Select value={project} onValueChange={setProject}>
          <SelectTrigger size="sm" aria-label="Project" className="h-[34px] text-[13px]">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="all">Project: all</SelectItem>
            <SelectItem value="none">No project (the install)</SelectItem>
            {projects.data?.map((p) => (
              <SelectItem key={p.id} value={p.key}>
                {p.name}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <span className="flex-1" />
        <Button asChild variant="outline" size="sm">
          <a href={`/api/admin/audit.csv?${filter}`} download>
            Download CSV
          </a>
        </Button>
      </div>

      {log.isError && <p className="text-sm text-red">{errorText(log.error)}</p>}
      {log.isSuccess && entries.length === 0 && <p className="text-sm text-muted-foreground">{filter ? 'No entries match.' : 'Nothing yet.'}</p>}
      {entries.length > 0 && (
        <div className="overflow-x-auto rounded-xl border">
          <table aria-label="Audit log" className="w-full min-w-[640px] border-collapse text-[13px]">
            <thead>
              <tr className="border-b bg-[#FAFAF8] text-left text-xs text-muted-foreground [&>th]:px-3 [&>th]:py-2.5 [&>th]:font-semibold">
                <th className="w-44">Time</th>
                <th className="w-44">Who</th>
                <th className="w-24">Project</th>
                <th>What</th>
              </tr>
            </thead>
            <tbody>
              {entries.map((a) => (
                <tr key={a.id} className="border-b border-[#F0EFEA] align-top last:border-b-0 [&>td]:px-3 [&>td]:py-2">
                  <td className="whitespace-nowrap text-muted-foreground">
                    <time dateTime={a.created_at}>{new Date(a.created_at).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' })}</time>
                  </td>
                  <td>
                    {a.actor_kind === 'ai' ? (
                      <span className="flex items-center gap-1.5 text-blue-dark">
                        <Sparkles className="size-3.5 shrink-0" aria-hidden />
                        testgem AI
                      </span>
                    ) : (
                      (a.actor?.name ?? 'A removed member')
                    )}
                  </td>
                  <td className="font-mono text-xs text-ink-soft">{a.project}</td>
                  <td>{a.text}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {log.hasNextPage && (
        <div>
          <Button variant="outline" size="sm" disabled={log.isFetchingNextPage} onClick={() => log.fetchNextPage()}>
            Show older entries
          </Button>
        </div>
      )}
    </div>
  )
}
