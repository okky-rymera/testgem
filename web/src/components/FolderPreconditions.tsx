import { type Ref, useState } from 'react'
import { toast } from 'sonner'

import { ApiError } from '@/api/client'
import { useSaveFolderPreconditions } from '@/api/hooks'
import type { DefinitionEntry, Folder, FolderPrecondition, Precondition } from '@/api/types'
import { MentionProvider } from '@/components/Mentions'
import { FolderPreconditionList, PreconditionList, SetupStepsDialog } from '@/components/Preconditions'
import { sharedPrecondOf, showError } from '@/lib/helpers'
import { folderMentionOptions } from '@/lib/mentions'
import { moveItem } from '@/lib/reorder'
import { cn } from '@/lib/utils'

/**
 * The preconditions of an open folder of cases, below its name and
 * description. Each case in the folder and in the folders inside it gets them.
 * Each line saves on its own, as the name and the description do, and so
 * does a new order. A delete offers Undo. The preconditions of the folders
 * above show in one closed line.
 *
 * With no own precondition, "Add a precondition" and "Add a shared step" are
 * in the folder heading (next to "Add a description" when that is empty too).
 * "Add a precondition" sets adding, and opens a new line through listRef;
 * "Add a shared step" opens the picker through listRef.
 */
export function FolderPreconditions(props: {
  projectKey: string
  folder: Folder
  folders: Folder[]
  /** The definitions that the folder can mention: its own, the ones of the folders above it, then the project. */
  defs: DefinitionEntry[] | undefined
  canEdit: boolean
  adding: boolean
  onAddingEnd: (focusAdd: boolean) => void
  listRef: Ref<{ addNew: () => void; addShared: () => void }>
}) {
  const { folder, canEdit } = props
  const save = useSaveFolderPreconditions(props.projectKey, folder.id)
  // The setup steps in the popup: an own precondition, or one of a folder above.
  const [setupOf, setSetupOf] = useState<{
    own: boolean
    index: number
  } | null>(null)
  // The shared steps that are being added: the section shows with their lines while they save.
  const [addingShared, setAddingShared] = useState(0)

  const above: FolderPrecondition[] = []
  for (let f = props.folders.find((x) => x.id === folder.parent_id); f && above.length < 500; f = props.folders.find((x) => x.id === f?.parent_id))
    above.unshift(...f.preconditions.map((p) => ({ ...p, folder_id: f!.id, folder_name: f!.name })))

  const own = folder.preconditions
  const section = own.length > 0 || props.adding || addingShared > 0
  if (!section && above.length === 0 && !canEdit) return null

  // The saves run one after the other, each on the newest list. A save that
  // ends first can move the lines, so a save finds its line by the line that
  // the person saw at the click, not by its place on the screen.
  function remove(i: number) {
    const gone = own[i]
    return save((list) => {
      const at = placeOf(list, gone, i)
      return at < 0 ? list : list.filter((_, j) => j !== at)
    }).then(() => {
      toast.success(`Precondition deleted from ${folder.name}`, {
        action: {
          label: 'Undo',
          onClick: () => {
            // The message closes at the click: a new one says that the line comes back.
            const wait = toast.loading(`Putting the precondition back in ${folder.name}…`)
            save((list) => [...list.slice(0, i), gone, ...list.slice(i)]).then(
              () => toast.success(`Precondition put back in ${folder.name}`, { id: wait }),
              (err) => {
                toast.dismiss(wait)
                showError(err)
              },
            )
          },
        },
      })
    })
  }

  return (
    // The title shows also above the line of the folders above: below the definitions, the line needs its part.
    <div className={cn('flex flex-col', section || above.length > 0 ? 'mt-3' : 'mt-0.5')}>
      {(section || above.length > 0) && <h2 className="mb-0.5 text-sm leading-normal font-semibold text-foreground">Preconditions</h2>}
      <PreconditionList
        projectKey={props.projectKey}
        items={own}
        addSharedTo={folder.name}
        // A new precondition saves at once, at the end of the newest list. The list shows "Saved" at its place.
        onAddShared={(x) => {
          let at = 0
          setAddingShared((n) => n + 1)
          return save((list) => {
            at = list.length
            return [...list, sharedPrecondOf(x)]
          })
            .then(() => at)
            .finally(() => setAddingShared((n) => n - 1))
        }}
        canEdit={canEdit}
        label={`Preconditions of ${folder.name}`}
        hideAdd={own.length === 0}
        ref={props.listRef}
        onNewClosed={props.onAddingEnd}
        onCommit={(i, text) => {
          const seen = own[i]
          return save((list): Precondition[] => {
            if (!seen) return [...list, { text, steps: [], shared_step: false }]
            const at = found(list, seen, i)
            return list.map((p, j) => (j === at ? { ...p, text } : p))
          })
        }}
        onDelete={remove}
        // The line goes to the place of the line that the person saw there. When another save changed either line first, the move stops.
        onMove={(from, to) => {
          const seen = own[from]
          const there = own[to]
          return save((list) => moveItem(list, found(list, seen, from), found(list, there, to)))
        }}
        onSteps={(index) => setSetupOf({ own: true, index })}
      />
      <FolderPreconditionList
        projectKey={props.projectKey}
        items={above}
        hasOwn={own.length > 0}
        onSteps={(index) => setSetupOf({ own: false, index })}
        mentionsFor={(id) => folderMentionOptions(props.defs, props.folders, id)}
      />
      {setupOf?.own && own[setupOf.index] && (
        <SetupStepsDialog
          projectKey={props.projectKey}
          text={own[setupOf.index].text}
          steps={own[setupOf.index].steps}
          mode={canEdit ? 'folder' : 'read'}
          folderName={folder.name}
          onDone={(steps) => {
            const seen = own[setupOf.index]
            const i = setupOf.index
            return save((list) => {
              const at = found(list, seen, i)
              return list.map((p, j) => (j === at ? { ...p, steps } : p))
            })
          }}
          onClose={() => setSetupOf(null)}
        />
      )}
      {setupOf && !setupOf.own && above[setupOf.index] && (
        // A precondition of a folder above mentions the definitions of that folder, not the ones of this folder.
        <MentionProvider options={folderMentionOptions(props.defs, props.folders, above[setupOf.index].folder_id)}>
          <SetupStepsDialog
            projectKey={props.projectKey}
            text={above[setupOf.index].text}
            steps={above[setupOf.index].steps}
            mode="read"
            folder={{
              id: above[setupOf.index].folder_id,
              name: above[setupOf.index].folder_name,
            }}
            onClose={() => setSetupOf(null)}
          />
        </MentionProvider>
      )}
    </div>
  )
}

/** The place of the line that the person saw: at its place on the screen, else the nearest line that is the same. -1 when it is gone. */
function placeOf(list: Precondition[], seen: Precondition, i: number) {
  const same = (p: Precondition) => p.text === seen.text && JSON.stringify(p.steps) === JSON.stringify(seen.steps)
  if (list[i] && same(list[i])) return i
  let best = -1
  list.forEach((p, j) => {
    if (same(p) && (best < 0 || Math.abs(j - i) < Math.abs(best - i))) best = j
  })
  return best
}

/** placeOf for a change: a line that another save changed or removed first cannot take this change. */
function found(list: Precondition[], seen: Precondition, i: number) {
  const at = placeOf(list, seen, i)
  if (at < 0) throw new ApiError(409, 'This precondition changed while another change was saved. Look at the list, then make your change again.')
  return at
}
