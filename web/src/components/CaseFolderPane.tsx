import { Folder as FolderIcon, ListChecks, PanelLeftClose } from 'lucide-react'
import type { ReactNode, Ref } from 'react'

import { errorText } from '@/api/client'
import { useFolders, useProject } from '@/api/hooks'
import type { Folder } from '@/api/types'
import { SkeletonList } from '@/components/Loading'
import { FolderTree } from '@/components/FolderTree'
import { cn } from '@/lib/utils'

/**
 * The folder pane of the test cases: "All test cases", the folder tree, and "No folder". The case list and the case
 * editor show the same pane. The case list passes its folder menu and "New folder"; in the editor the pane only moves
 * to the list at a folder, and has "Hide folders" (onHide).
 */
export function CaseFolderPane(props: {
  projectKey: string
  /** The selected folder: its ID as text, '' for all test cases, 'none' for no folder. */
  active: string
  /** A folder ID as text, '' for all test cases, or 'none'. */
  onPick: (folder: string) => void
  menu?: (f: Folder, tabIndex: number) => ReactNode
  actions?: ReactNode
  /** Shows the button "Hide folders" in the heading. */
  onHide?: () => void
  hideRef?: Ref<HTMLButtonElement>
  /** Do not show the error of the folders (the page shows the same error). */
  hideError?: boolean
  /** A folder whose new place the tree opens (a folder that moved). */
  reveal?: number | null
}) {
  const { projectKey: key, active, onPick } = props
  const project = useProject(key)
  const folders = useFolders(key, 'case')
  const list = folders.data ?? []
  const noFolderCount = project.data ? project.data.case_count - list.reduce((n, f) => n + f.count, 0) : undefined

  return (
    <aside aria-label="Folders" className="flex flex-col gap-0.5 px-3 py-4 text-[13px] lg:w-[clamp(260px,20vw,360px)]">
      <FolderRow active={active === ''} onClick={() => onPick('')} icon={<ListChecks />} name="All test cases" count={project.data?.case_count} />
      <FolderTree
        projectKey={key}
        folders={list}
        active={active}
        onPick={(id) => onPick(String(id))}
        reveal={props.reveal}
        actions={
          <>
            {props.actions}
            {props.onHide && (
              <button
                ref={props.hideRef}
                type="button"
                aria-label="Hide folders"
                title="Hide folders"
                className="flex size-6 items-center justify-center rounded hover:bg-accent hover:text-foreground"
                onClick={props.onHide}
              >
                <PanelLeftClose className="size-4" aria-hidden />
              </button>
            )}
          </>
        }
        menu={props.menu}
      />
      {folders.data === undefined ? (
        folders.isError ? (
          !props.hideError && <p className="px-2 py-1 text-red">{errorText(folders.error)}</p>
        ) : (
          <SkeletonList rows={4} label="Loading the folders" row="py-2.5" />
        )
      ) : (
        list.length === 0 && <p className="px-2 py-1 text-muted-foreground">No folders yet.</p>
      )}
      <FolderRow active={active === 'none'} onClick={() => onPick('none')} icon={<FolderIcon />} name="No folder" count={noFolderCount} muted indent />
    </aside>
  )
}

function FolderRow(props: {
  active: boolean
  onClick: () => void
  icon: React.ReactNode
  name: string
  count?: number
  muted?: boolean
  /** Under the folders of the tree: the icon lines up with their icons. */
  indent?: boolean
}) {
  return (
    <div
      className={cn(
        'group flex h-[30px] items-center rounded-[7px] pr-1',
        props.active ? 'bg-sidebar-accent font-semibold text-foreground' : 'text-ink-soft hover:bg-accent/60',
        props.muted && !props.active && 'text-muted-foreground',
      )}
      style={{ paddingLeft: props.indent ? 25 : 8 }}
    >
      <button type="button" onClick={props.onClick} aria-current={props.active} className="flex h-full min-w-0 flex-1 items-center gap-2 text-left [&_svg]:size-3.5 [&_svg]:shrink-0">
        {props.icon}
        <span className="flex-1 truncate" title={props.name}>{props.name}</span>
      </button>
      {props.count !== undefined && <span className="min-w-6 text-right text-xs font-normal text-muted-foreground tabular-nums">{props.count}</span>}
    </div>
  )
}
