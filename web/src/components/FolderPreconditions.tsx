import { type Ref, useState } from 'react'
import { toast } from 'sonner'

import { errorText } from '@/api/client'
import { useSaveFolderPreconditions } from '@/api/hooks'
import type { Folder, FolderPrecondition, Precondition } from '@/api/types'
import { FolderPreconditionList, PreconditionList, SetupStepsDialog } from '@/components/Preconditions'
import { cn } from '@/lib/utils'

/**
 * The preconditions of an open folder of cases, below its name and
 * description. Each case in the folder and in the folders inside it gets them.
 * Each line saves on its own, as the name and the description do. A delete
 * offers Undo. The preconditions of the folders above show in one closed line.
 *
 * With no own precondition, "Add a precondition" is in the folder heading
 * (next to "Add a description" when that is empty too). Its click sets adding,
 * and opens a new line through listRef.
 */
export function FolderPreconditions(props: {
  projectKey: string
  folder: Folder
  folders: Folder[]
  canEdit: boolean
  adding: boolean
  onAddingEnd: (focusAdd: boolean) => void
  listRef: Ref<{ addNew: () => void }>
}) {
  const { folder, canEdit } = props
  const save = useSaveFolderPreconditions(props.projectKey, folder.id)
  // The setup steps in the popup: an own precondition, or one of a folder above.
  const [setupOf, setSetupOf] = useState<{ own: boolean; index: number } | null>(null)

  const above: FolderPrecondition[] = []
  for (let f = props.folders.find((x) => x.id === folder.parent_id); f && above.length < 500; f = props.folders.find((x) => x.id === f?.parent_id))
    above.unshift(...f.preconditions.map((p) => ({ ...p, folder_id: f!.id, folder_name: f!.name })))

  const own = folder.preconditions
  const section = own.length > 0 || props.adding
  if (!section && above.length === 0 && !canEdit) return null

  function remove(i: number) {
    const gone = own[i]
    return save((list) => list.filter((_, j) => j !== i)).then(() => {
      toast.success(`Precondition deleted from ${folder.name}`, {
        action: {
          label: 'Undo',
          onClick: () =>
            void save((list) => [...list.slice(0, i), gone, ...list.slice(i)]).catch((err) => toast.error(errorText(err))),
        },
      })
    })
  }

  return (
    <div className={cn('flex flex-col', section ? 'mt-3' : 'mt-0.5')}>
      {section && <h2 className="mb-0.5 text-sm leading-normal font-semibold text-foreground">Preconditions</h2>}
      <PreconditionList
        items={own}
        canEdit={canEdit}
        label={`Preconditions of ${folder.name}`}
        hideAdd={own.length === 0}
        ref={props.listRef}
        onNewClosed={props.onAddingEnd}
        onCommit={(i, text) =>
          save((list): Precondition[] => (i < list.length ? list.map((p, j) => (j === i ? { ...p, text } : p)) : [...list, { text, steps: [] }]))
        }
        onDelete={remove}
        onSteps={(index) => setSetupOf({ own: true, index })}
      />
      <FolderPreconditionList projectKey={props.projectKey} items={above} hasOwn={own.length > 0} onSteps={(index) => setSetupOf({ own: false, index })} />
      {setupOf?.own && own[setupOf.index] && (
        <SetupStepsDialog
          projectKey={props.projectKey}
          text={own[setupOf.index].text}
          steps={own[setupOf.index].steps}
          mode={canEdit ? 'folder' : 'read'}
          folderName={folder.name}
          onDone={(steps) => save((list) => list.map((p, j) => (j === setupOf.index ? { ...p, steps } : p)))}
          onClose={() => setSetupOf(null)}
        />
      )}
      {setupOf && !setupOf.own && above[setupOf.index] && (
        <SetupStepsDialog
          projectKey={props.projectKey}
          text={above[setupOf.index].text}
          steps={above[setupOf.index].steps}
          mode="read"
          folder={{ id: above[setupOf.index].folder_id, name: above[setupOf.index].folder_name }}
          onClose={() => setSetupOf(null)}
        />
      )}
    </div>
  )
}
