import { Loader2 } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'

import { useBulkCases, useFolders, useUsers } from '@/api/hooks'
import type { CaseBulk } from '@/api/types'
import { NameDialog } from '@/components/NameDialog'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { folderPath, priorityName, showError } from '@/lib/helpers'

/**
 * The actions for the selected cases of a list (the case list, the search page): move to a folder, set the
 * priority or the owner, add or remove a tag, archive. One request changes all the cases or none. It shows while
 * cases are selected, and while a change runs.
 */
export function BulkBar(props: {
  projectKey: string
  selected: number[]
  /** The tags of the selected cases, for "Remove tag". */
  tags: string[]
  onDone: () => void
}) {
  const { selected } = props
  const folders = useFolders(props.projectKey, 'case')
  const users = useUsers()
  const bulk = useBulkCases(props.projectKey)
  const [addingTag, setAddingTag] = useState(false)
  // The name of the bulk change that runs, for the bar: "Moving 12 cases…".
  const [doing, setDoing] = useState('')
  const list = folders.data ?? []
  const word = (n: number) => `${n} ${n === 1 ? 'case' : 'cases'}`
  const change = (what: Partial<CaseBulk>, done: string, work: string) => {
    setDoing(work)
    return bulk.mutateAsync({ numbers: selected, ...what }).then(() => {
      toast.success(`${done} ${word(selected.length)}`)
      props.onDone()
    })
  }
  const bulkCount = bulk.variables?.numbers?.length ?? selected.length
  // A change from the bar or a menu says a failure in a red message. The dialog "Add tag" says it inside.
  const run = (what: Partial<CaseBulk>, done: string, work: string) => void change(what, done, work).catch(showError)

  if (selected.length === 0 && !bulk.isPending) return null
  return (
    <>
      <div role="toolbar" aria-label="Actions for the selected cases" aria-busy={bulk.isPending || undefined} className="flex flex-wrap items-center gap-2 border-b bg-blue-soft px-5 py-2.5 text-[13px]">
        {/* While a change runs, the count names the work. The buttons wait for it. */}
        <span aria-live="polite" className="mr-1 flex items-center gap-1.5 font-semibold">
          {bulk.isPending ? (
            <>
              <Loader2 className="size-3.5 animate-spin motion-reduce:animate-none" aria-hidden />
              {doing} {word(bulkCount)}…
            </>
          ) : (
            `${selected.length} selected`
          )}
        </span>
        <BulkMenu label="Move to folder" busy={bulk.isPending}>
          {list.map((f) => (
            <DropdownMenuItem key={f.id} onSelect={() => run({ folder_id: f.id }, 'Moved', 'Moving')}>
              {folderPath(list, f.id)}
            </DropdownMenuItem>
          ))}
          <DropdownMenuItem onSelect={() => run({ no_folder: true }, 'Moved', 'Moving')}>No folder</DropdownMenuItem>
        </BulkMenu>
        <BulkMenu label="Set priority" busy={bulk.isPending}>
          {Object.entries(priorityName).map(([value, name]) => (
            <DropdownMenuItem key={value} onSelect={() => run({ priority: value }, 'Changed', 'Changing')}>
              {name}
            </DropdownMenuItem>
          ))}
        </BulkMenu>
        <BulkMenu label="Set owner" busy={bulk.isPending}>
          {(users.data ?? []).filter((u) => !u.disabled).map((u) => (
            <DropdownMenuItem key={u.id} onSelect={() => run({ owner_id: u.id }, 'Changed', 'Changing')}>
              {u.name}
            </DropdownMenuItem>
          ))}
          <DropdownMenuItem onSelect={() => run({ no_owner: true }, 'Changed', 'Changing')}>No owner</DropdownMenuItem>
        </BulkMenu>
        <Button variant="outline" size="sm" disabled={bulk.isPending} onClick={() => setAddingTag(true)}>
          Add tag
        </Button>
        {props.tags.length > 0 && (
          <BulkMenu label="Remove tag" busy={bulk.isPending}>
            {props.tags.map((t) => (
              <DropdownMenuItem key={t} onSelect={() => run({ remove_tags: [t] }, 'Changed', 'Changing')}>
                {t}
              </DropdownMenuItem>
            ))}
          </BulkMenu>
        )}
        <Button
          variant="outline"
          size="sm"
          disabled={bulk.isPending}
          onClick={() => {
            if (confirm(`Archive ${word(selected.length)}? Runs do not take an archived case. You can restore it from the case.`))
              run({ archived: true }, 'Archived', 'Archiving')
          }}
        >
          Archive
        </Button>
        <Button variant="ghost" size="sm" className="ml-auto" disabled={bulk.isPending} onClick={props.onDone}>
          Clear selection
        </Button>
      </div>
      {addingTag && (
        <NameDialog
          title={`Add a tag to ${word(selected.length)}`}
          label="Tag"
          action="Add tag"
          onClose={() => setAddingTag(false)}
          onSubmit={(tag) => change({ add_tags: [tag] }, 'Changed', 'Changing')}
        />
      )}
    </>
  )
}

/** A button of the bulk action bar that opens a list of choices. */
function BulkMenu(props: { label: string; busy: boolean; children: React.ReactNode }) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="outline" size="sm" disabled={props.busy}>
          {props.label}
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="max-h-72 overflow-y-auto">
        {props.children}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
