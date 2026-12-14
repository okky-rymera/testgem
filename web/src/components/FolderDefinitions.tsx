import { useState } from 'react'

import type { DefinitionEntry, Folder } from '@/api/types'
import { DefinitionDialog, DefinitionLines, DefinitionViewDialog, InheritedDefinitions } from '@/components/Definitions'
import { SkeletonLines } from '@/components/Loading'
import { AddLink } from '@/components/Preconditions'
import { useDefinitionActions } from '@/api/hooks'
import { errorText } from '@/api/client'
import { defKey } from '@/lib/helpers'
import { cn } from '@/lib/utils'

/**
 * The definitions of an open folder of cases, below its preconditions. Each case in the folder and in the folders
 * inside it can mention them. Each one saves at once, in a dialog. The definitions of the folders above and of the
 * project show in one closed line.
 *
 * With no own definition, "Add a definition" is in the folder heading: it sets adding.
 */
export function FolderDefinitions(props: {
  projectKey: string
  folder: Folder
  /** The definitions that the folder can mention: its own, the ones of the folders above it, then the project. */
  defs: DefinitionEntry[] | undefined
  loading: boolean
  error: unknown
  canEdit: boolean
  adding: boolean
  /** With no own definition: show "Add a definition" here (it is not in the heading). */
  showAdd: boolean
  onAddingEnd: () => void
}) {
  const { folder, canEdit } = props
  const actions = useDefinitionActions(props.projectKey)
  const [open, setOpen] = useState<DefinitionEntry | 'new' | null>(null)
  const own = (props.defs ?? []).filter((d) => d.level === 'folder' && d.folder_id === folder.id)
  const outer = (props.defs ?? []).filter((d) => !(d.level === 'folder' && d.folder_id === folder.id))
  const taken = (except: number) => (name: string) =>
    own.some((d) => d.id !== except && defKey(d.name) === defKey(name)) ? `The folder ${folder.name} has a definition with this name already.` : ''

  if (props.loading) return <SkeletonLines lines={1} label="Loading the definitions" className="mt-3 max-w-60" />
  if (props.error) return <p className="mt-3 text-[13px] text-red">{errorText(props.error)}</p>
  const add = canEdit && (own.length > 0 || props.showAdd)
  if (own.length === 0 && outer.length === 0 && !props.adding && !add) return null

  return (
    <div className={cn('flex flex-col', own.length > 0 ? 'mt-3' : 'mt-0.5')}>
      {own.length > 0 && <h2 className="mb-0.5 text-sm leading-normal font-semibold text-foreground">Definitions</h2>}
      {own.length > 0 && (
        <DefinitionLines
          items={own}
          label={`Definitions of ${folder.name}`}
          openLabel={(name) => (canEdit ? `Change the definition ${name}` : `Open the definition ${name}`)}
          onOpen={(i) => setOpen(own[i])}
        />
      )}
      {add && <AddLink onClick={() => setOpen('new')}>Add a definition</AddLink>}
      <InheritedDefinitions projectKey={props.projectKey} items={outer} own={own.map((d) => d.name)} />

      {(props.adding || open === 'new') && (
        <DefinitionDialog
          title="New definition"
          where={`A definition of the folder ${folder.name}. Each case in the folder and in its folders can mention it.`}
          action="Create definition"
          taken={taken(0)}
          onSubmit={(v) => actions.create.mutateAsync({ ...v, folder_id: folder.id })}
          onClose={() => {
            setOpen(null)
            props.onAddingEnd()
          }}
        />
      )}
      {open &&
        open !== 'new' &&
        (canEdit ? (
          <DefinitionDialog
            title="Change definition"
            where={`A definition of the folder ${folder.name}. A new name changes each mention of it.`}
            action="Save definition"
            initial={open}
            taken={taken(open.id)}
            onSubmit={(v) => actions.save.mutateAsync({ id: open.id, ...v, folder_id: null })}
            onDelete={() => {
              if (!window.confirm(`Delete the definition “${open.name}” of the folder ${folder.name}?`)) return false
              return actions.remove.mutateAsync(open.id)
            }}
            onClose={() => setOpen(null)}
          />
        ) : (
          <DefinitionViewDialog projectKey={props.projectKey} def={open} onClose={() => setOpen(null)} />
        ))}
    </div>
  )
}
