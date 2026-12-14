import { BookText } from 'lucide-react'
import { useState } from 'react'
import { Link, useParams, useSearchParams } from 'react-router'

import { errorText } from '@/api/client'
import { canManage, canWrite, useDefinition, useDefinitionActions, useDefinitions, useMe, useProject } from '@/api/hooks'
import type { DefinitionDetail, DefinitionEntry, DefinitionUse } from '@/api/types'
import { Empty, PageBar, SplitPage } from '@/components/AppShell'
import { DefinitionBody, DefinitionDialog, FromTag } from '@/components/Definitions'
import { Bar, Late, SkeletonLines, SkeletonList } from '@/components/Loading'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { caseId, defKey, formatDate } from '@/lib/helpers'
import { defFrom } from '@/lib/mentions'
import { cn } from '@/lib/utils'

/**
 * The definitions of a project and of its folders: a list at the left, the open definition at the right with the
 * places that mention it and its changes. The address keeps the open definition (?id=).
 */
export function DefinitionsPage() {
  const { key = '' } = useParams()
  const me = useMe()
  const project = useProject(key)
  const list = useDefinitions(key, { all: true })
  const actions = useDefinitionActions(key)
  const [search, setSearch] = useSearchParams()
  const [text, setText] = useState('')
  const [dialog, setDialog] = useState<'new' | 'edit' | null>(null)

  const all = list.data ?? []
  const shown = all.filter((d) => text === '' || `${d.name} ${d.text} ${d.folder_name}`.toLowerCase().includes(text.toLowerCase()))
  // The open definition: the one of the address, else the first of the list.
  const id = Number(search.get('id')) || all[0]?.id || 0
  const open = (n: number) => setSearch(n ? { id: String(n) } : {}, { replace: true })
  const detail = useDefinition(key, id)
  const current = all.find((d) => d.id === id)

  return (
    <>
      <SplitPage
        bar={
          <PageBar
            crumbs={[
              <Link key="c1" to="/">
                Projects
              </Link>,
              <b key="c2" className="font-semibold text-foreground">
                {project.data?.name ?? key}
              </b>,
              'Definitions',
            ]}
          >
            {canWrite(me) && <Button onClick={() => setDialog('new')}>New definition</Button>}
          </PageBar>
        }
        pane={
          <aside aria-label="Definitions of the project" className="flex flex-col gap-2 px-3 py-4 text-[13px] lg:w-[clamp(260px,20vw,360px)]">
            <Input
              type="search"
              aria-label="Search definitions"
              placeholder="Search definitions"
              className="h-[34px]"
              value={text}
              onChange={(e) => setText(e.target.value)}
            />
            {list.isPending && <SkeletonList rows={5} label="Loading the definitions" row="py-2.5" />}
            {list.data && all.length === 0 && <p className="px-2 py-1 text-muted-foreground">No definitions yet.</p>}
            {list.data && all.length > 0 && shown.length === 0 && <p className="px-2 py-1 text-muted-foreground">No definitions match the search.</p>}
            <nav aria-label="Definitions" className="flex flex-col gap-0.5">
              {shown.map((d) => (
                <button
                  key={d.id}
                  type="button"
                  aria-current={d.id === id ? 'true' : undefined}
                  onClick={() => open(d.id)}
                  className={cn(
                    'flex min-h-9 items-center gap-2 rounded-md px-2 py-1.5 text-left hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none',
                    d.id === id && 'bg-accent font-medium text-foreground',
                  )}
                >
                  <span className="min-w-0 flex-1 wrap-anywhere">{d.name}</span>
                  <FromTag>{defFrom(d)}</FromTag>
                </button>
              ))}
            </nav>
          </aside>
        }
      >
        <section aria-label={current?.name ?? 'Definition'} className="page-col flex min-w-0 flex-col px-6 py-5">
          {list.isError ? (
            <div className="flex flex-col items-start gap-3 text-sm">
              <p className="text-red">{errorText(list.error)}</p>
              <Button variant="outline" loading={list.isFetching} onClick={() => void list.refetch()}>
                Try again
              </Button>
            </div>
          ) : list.isPending ? (
            <Late>
              <Bar className="h-6 w-56" />
              <SkeletonLines lines={4} label="Loading the definition" className="mt-4 max-w-xl" />
            </Late>
          ) : all.length === 0 ? (
            <Empty icon={<BookText aria-hidden />} title="No definitions yet">
              <p>A definition describes an object that the tests need, for example a product with its prices. Mention it in a step as [[name]].</p>
              {canWrite(me) && <Button onClick={() => setDialog('new')}>New definition</Button>}
            </Empty>
          ) : detail.isError ? (
            <div className="flex flex-col items-start gap-3 text-sm">
              <p className="text-red">{errorText(detail.error)}</p>
              <Button variant="outline" loading={detail.isFetching} onClick={() => void detail.refetch()}>
                Try again
              </Button>
            </div>
          ) : !detail.data ? (
            <Late>
              <Bar className="h-6 w-56" />
              <SkeletonLines lines={4} label="Loading the definition" className="mt-4 max-w-xl" />
            </Late>
          ) : (
            <Detail projectKey={key} def={detail.data} canEdit={canWrite(me)} onEdit={() => setDialog('edit')} />
          )}
        </section>
      </SplitPage>

      {dialog === 'new' && (
        <DefinitionDialog
          title="New definition"
          where="A definition of the project. Each case, shared step and data set can mention it."
          action="Create definition"
          taken={(name) =>
            all.some((d) => d.level === 'project' && defKey(d.name) === defKey(name)) ? 'The project has a definition with this name already.' : ''
          }
          onSubmit={(v) => actions.create.mutateAsync({ ...v, folder_id: null }).then((d) => open(d.id))}
          onClose={() => setDialog(null)}
        />
      )}
      {dialog === 'edit' && detail.data && (
        <EditDialog
          projectKey={key}
          def={detail.data}
          all={all}
          canDelete={detail.data.level === 'folder' || canManage(me)}
          onDeleted={() => open(0)}
          onClose={() => setDialog(null)}
        />
      )}
    </>
  )
}

function EditDialog(props: {
  projectKey: string
  def: DefinitionDetail
  all: DefinitionEntry[]
  canDelete: boolean
  onDeleted: () => void
  onClose: () => void
}) {
  const d = props.def
  const actions = useDefinitionActions(props.projectKey)
  const where = d.level === 'folder' ? `A definition of the folder ${d.folder_name}.` : 'A definition of the project.'
  return (
    <DefinitionDialog
      title="Change definition"
      where={`${where} A new name changes each mention of it.`}
      action="Save definition"
      initial={d}
      taken={(name) =>
        props.all.some((x) => x.id !== d.id && x.level === d.level && x.folder_id === d.folder_id && defKey(x.name) === defKey(name))
          ? `The ${d.level === 'folder' ? 'folder' : 'project'} has a definition with this name already.`
          : ''
      }
      onSubmit={(v) => actions.save.mutateAsync({ id: d.id, ...v, folder_id: null })}
      onDelete={
        props.canDelete
          ? () => {
              if (!window.confirm(`Delete the definition “${d.name}”?`)) return false
              return actions.remove.mutateAsync(d.id).then(props.onDeleted)
            }
          : undefined
      }
      onClose={props.onClose}
    />
  )
}

/** The link to a place that mentions a definition. A data set has no page of its own: its name shows. */
function UseLink({ projectKey, use }: { projectKey: string; use: DefinitionUse }) {
  const link = 'underline-offset-3 hover:underline'
  switch (use.kind) {
    case 'case':
      return (
        <Link to={`/p/${projectKey}/cases/${use.number}`} className={link}>
          <span className="font-mono text-xs text-muted-foreground">{caseId(projectKey, use.number)}</span> {use.title}
        </Link>
      )
    case 'shared_step':
      return (
        <Link to={`/p/${projectKey}/shared/${use.number}`} className={link}>
          <span className="font-mono text-xs text-muted-foreground">
            {projectKey}-S{use.number}
          </span>{' '}
          {use.title}
        </Link>
      )
    case 'folder':
      return (
        <Link to={`/p/${projectKey}/cases?folder=${use.id}`} className={link}>
          The folder {use.title}
        </Link>
      )
    default:
      return <span>The data set {use.title}</span>
  }
}

function Detail(props: { projectKey: string; def: DefinitionDetail; canEdit: boolean; onEdit: () => void }) {
  const d = props.def
  return (
    <div className="flex max-w-3xl flex-col gap-6">
      <header className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex min-w-0 flex-col gap-1">
          <h1 className="font-display text-xl leading-tight font-semibold wrap-anywhere">{d.name}</h1>
          <p className="text-[13px] text-muted-foreground">
            {d.level === 'folder' ? (
              <>
                A definition of the folder{' '}
                <Link className="underline underline-offset-3 hover:text-foreground" to={`/p/${props.projectKey}/cases?folder=${d.folder_id}`}>
                  {d.folder_name}
                </Link>
              </>
            ) : (
              'A definition of the project'
            )}{' '}
            · a step mentions it as [[{d.name}]]
          </p>
        </div>
        {props.canEdit && (
          <Button variant="outline" onClick={props.onEdit}>
            Change definition
          </Button>
        )}
      </header>

      <DefinitionBody text={d.text} className="max-w-[70ch] text-foreground" />

      <section className="flex flex-col gap-2">
        <h2 className="text-sm font-semibold">Used in</h2>
        {d.used_in.length === 0 ? (
          <p className="text-[13px] text-muted-foreground">No text mentions it yet.</p>
        ) : (
          <ul className="flex flex-col gap-1 text-[13px]">
            {d.used_in.map((u) => (
              <li key={`${u.kind}-${u.id}-${u.number}`}>
                <UseLink projectKey={props.projectKey} use={u} />
              </li>
            ))}
          </ul>
        )}
      </section>

      <section className="flex flex-col gap-2">
        <h2 className="text-sm font-semibold">History</h2>
        <ul className="flex flex-col gap-1 text-[13px]">
          {d.history.map((h, i) => (
            <li key={i} className="flex flex-wrap gap-x-2">
              <span>{h.summary}</span>
              <span className="text-muted-foreground">
                {h.by?.name ?? 'A removed member'} · {formatDate(h.at)}
              </span>
            </li>
          ))}
        </ul>
      </section>
    </div>
  )
}
