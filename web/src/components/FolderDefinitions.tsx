import { useState } from 'react'

import type { DefinitionEntry, Folder } from '@/api/types'
import { DefinitionDialog, DefinitionLines, DefinitionViewDialog } from '@/components/Definitions'
import { SkeletonLines } from '@/components/Loading'
import { AddLink } from '@/components/Preconditions'
import { SectionHead } from '@/components/SectionHead'
import { useDefinitionActions } from '@/api/hooks'
import { errorText } from '@/api/client'
import { sameDef } from '@/lib/helpers'
import { cn } from '@/lib/utils'

/**
 * The definitions of an open folder of cases, below its preconditions. Each case in the folder and in the folders
 * inside it can mention them. Each one saves at once, in a dialog. The definitions of the folders above and of the
 * project do not show here: the [[ list of a text offers them.
 *
 * With no own definition, "Add a definition" is in the folder heading: it sets adding. With some, it is on the right of
 * the title Definitions.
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
  onAddingEnd: () => void
}) {
  const { folder, canEdit } = props
  const actions = useDefinitionActions(props.projectKey)
  const [open, setOpen] = useState<DefinitionEntry | 'new' | null>(null)
  const own = (props.defs ?? []).filter((d) => d.level === 'folder' && d.folder_id === folder.id)
  const taken = (except: number) => (def: { name: string; category: string }) =>
    own.some((d) => d.id !== except && sameDef(d, def)) ? `The folder ${folder.name} has a definition with this name already.` : ''

  if (props.loading) return <SkeletonLines lines={1} label="Loading the definitions" className="mt-3 max-w-60" />
  if (props.error) return <p className="mt-3 text-[13px] text-red">{errorText(props.error)}</p>
  const add = canEdit && own.length > 0
  if (own.length === 0 && !props.adding) return null

  return (
    <div className={cn('flex flex-col', own.length > 0 ? 'mt-8 gap-2.5' : 'mt-0.5')}>
      {own.length > 0 && <SectionHead title="Definitions" actions={add && <AddLink onClick={() => setOpen('new')}>Add a definition</AddLink>} />}
      {own.length > 0 && (
        <DefinitionLines
          items={own}
          label={`Definitions of ${folder.name}`}
          openLabel={(name) => (canEdit ? `Change the definition ${name}` : `Open the definition ${name}`)}
          onOpen={(i) => setOpen(own[i])}
        />
      )}

      {(props.adding || open === 'new') && (
        <DefinitionDialog
          projectKey={props.projectKey}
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
            projectKey={props.projectKey}
            title="Change definition"
            where={`A definition of the folder ${folder.name}. A new name or category changes each mention of it.`}
            action="Save definition"
            initial={open}
            usageOf={open.id}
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
