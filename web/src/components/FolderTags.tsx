import { useEffect, useRef, useState } from 'react'

import { useSaveFolderTags, useTags } from '@/api/hooks'
import type { Folder } from '@/api/types'
import { Tag } from '@/components/case-bits'
import { SaveStatus } from '@/components/Loading'
import { AddLink } from '@/components/Preconditions'
import { TagInput } from '@/components/TagInput'
import { showError } from '@/lib/helpers'

/**
 * The tags of an open folder of cases, below its name and description. Each
 * case in the folder and in the folders inside it counts as having them. Each
 * add and each remove saves at once, as the name and the description do. A new
 * tag shows at once with "Saving…"; a failed save takes it away again.
 *
 * With no tag, "Add a tag" is in the folder heading next to "Add a precondition"
 * when the folder has no precondition (inHeading): the heading calls onAdd.
 */
export function FolderTags(props: {
  projectKey: string
  folder: Folder
  canEdit: boolean
  adding: boolean
  onAddingChange: (adding: boolean) => void
  /** "Add a tag" of a folder with no tag is in the folder heading. */
  inHeading: boolean
}) {
  const { folder, canEdit } = props
  const save = useSaveFolderTags(props.projectKey, folder.id)
  const suggestions = useTags(props.projectKey)
  // The tags that save now: the adds show at once, the removes show a spinner on their chip.
  const [adds, setAdds] = useState<string[]>([])
  const [removes, setRemoves] = useState<string[]>([])
  const [status, setStatus] = useState<'saving' | 'saved' | null>(null)
  const timer = useRef<number | undefined>(undefined)
  const addButton = useRef<HTMLButtonElement>(null)
  useEffect(() => () => window.clearTimeout(timer.current), [])

  const tags = [...folder.tags, ...adds.filter((t) => !folder.tags.includes(t))]
  if (tags.length === 0 && !props.adding && (props.inHeading || !canEdit)) return null

  // run gives false when the save failed, so the field gets the typed tag back.
  function run(change: (list: string[]) => string[], start: () => void, end: () => void): Promise<boolean> {
    start()
    setStatus('saving')
    window.clearTimeout(timer.current)
    return save(change)
      .then(() => {
        end()
        setStatus('saved')
        timer.current = window.setTimeout(() => setStatus(null), 2000)
        return true
      })
      .catch((err) => {
        end()
        setStatus(null)
        showError(err)
        return false
      })
  }
  const add = (t: string) =>
    run(
      (list) => (list.includes(t) ? list : [...list, t]),
      () => setAdds((x) => [...x, t]),
      () => setAdds((x) => x.filter((y) => y !== t)),
    )
  const remove = (t: string) =>
    void run(
      (list) => list.filter((x) => x !== t),
      () => setRemoves((x) => [...x, t]),
      () => setRemoves((x) => x.filter((y) => y !== t)),
    )

  return (
    <div className="mt-1 flex flex-col gap-1">
      <div role="group" aria-label="Folder tags" className="flex flex-wrap items-center gap-x-3 gap-y-1">
        {!canEdit ? (
          <div className="flex flex-wrap items-center gap-1">
            {tags.map((t) => (
              <Tag key={t}>{t}</Tag>
            ))}
          </div>
        ) : props.adding ? (
          <TagInput
            label="Add a tag"
            tags={tags}
            suggestions={suggestions.data}
            busy={removes}
            onAdd={add}
            onRemove={remove}
            autoFocus
            placeholder="Add a tag, then Enter"
            onClose={() => {
              props.onAddingChange(false)
              requestAnimationFrame(() => addButton.current?.focus())
            }}
            className="min-w-72"
          />
        ) : (
          <>
            {tags.length > 0 && (
              <TagInput tags={tags} busy={removes} onAdd={add} onRemove={remove} noField className="border-transparent px-0" />
            )}
            <AddLink ref={addButton} onClick={() => props.onAddingChange(true)}>
              Add a tag
            </AddLink>
          </>
        )}
        {canEdit && status && <SaveStatus state={status} />}
      </div>
      {tags.length > 0 && <p className="text-[13px] text-muted-foreground">Each case in this folder and its subfolders has these tags.</p>}
    </div>
  )
}
