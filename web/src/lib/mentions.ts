import { createContext } from 'react'

import type { DataRow, DefinitionEntry, Folder, Param, RunDefinition, SharedParam } from '@/api/types'
import { defKey, defLabel } from '@/lib/helpers'

/**
 * A definition that a text field can mention: its name in a text ("Category: name"), where it comes from, and its text.
 * alias: its name with no category, which finds it too.
 */
export type MentionOption = {
  name: string
  alias?: string
  from: string
  text: string
  level: DefinitionEntry['level']
}

/** The definitions that the text fields inside can mention. No value: the fields offer no mentions. */
export const MentionContext = createContext<MentionOption[] | null>(null)

/** Where a definition comes from, in a few words: "This case", a folder name, or "Project". */
export function defFrom(e: Pick<DefinitionEntry, 'level' | 'folder_name'>) {
  return e.level === 'case' ? 'This case' : e.level === 'folder' ? e.folder_name : 'Project'
}

/**
 * The options of the mention list: the own definitions of a case first (own), then the others in their order (the
 * nearest first). A name shows one time: the first one, which is the one that a mention finds.
 */
export function mentionOptions(own: { name: string; category: string; text: string }[], others: DefinitionEntry[] | undefined): MentionOption[] {
  const out: MentionOption[] = []
  const add = (o: MentionOption) => {
    if (o.name.trim() !== '' && !out.some((x) => defKey(x.name) === defKey(o.name))) out.push(o)
  }
  const names = (d: { name: string; category: string }) => ({ name: defLabel(d), alias: d.category ? d.name : undefined })
  for (const d of own) add({ ...names(d), from: 'This case', text: d.text, level: 'case' })
  for (const d of others ?? []) add({ ...names(d), from: defFrom(d), text: d.text, level: d.level })
  return out
}

/**
 * The definitions that a text of the folder folderId can mention, for a precondition of a folder seen from a case or
 * from a folder inside it: the ones of that folder and of the folders above it (the nearest first), then the ones of
 * the project. defs can hold more (the case's own, or folders nearer to the case): they are left out.
 */
export function folderMentionOptions(defs: DefinitionEntry[] | undefined, folders: Folder[] | undefined, folderId: number): MentionOption[] {
  const path: number[] = []
  for (let f = folders?.find((x) => x.id === folderId); f && path.length < 50; f = folders?.find((x) => x.id === f?.parent_id)) path.push(f.id)
  const near = (d: DefinitionEntry) => (d.level === 'project' ? path.length : d.folder_id === null ? -1 : path.indexOf(d.folder_id))
  const kept = (defs ?? []).filter((d) => near(d) >= 0)
  return mentionOptions(
    [],
    kept.sort((a, b) => near(a) - near(b)),
  )
}

/**
 * What the mention tags inside a MentionProvider need besides its options. project: the definitions of the project, for
 * a line of a shared step (null: the options of the project level). ready: the definitions are there. Before (or when
 * their load fails) a tag shows in blue with no card, so a name is not marked "no definition" by mistake.
 */
export type MentionInfo = { project: MentionOption[] | null; ready: boolean }
export const MentionInfoContext = createContext<MentionInfo>({ project: null, ready: true })

/**
 * The definitions of the project, from all the definitions that a text can mention. They come from the whole list, not
 * from the options: there a definition of the case or of a folder with the same name takes the place of the one of the
 * project.
 */
export const projectOptions = (defs: DefinitionEntry[] | undefined) => mentionOptions([], (defs ?? []).filter((d) => d.level === 'project'))

/** The definitions of the run item that shows: a mention in its text opens the one with its name. */
export const RunDefsContext = createContext<RunDefinition[]>([])

/** Where a definition of a run comes from, in a few words: a folder name, a case ID, or "Project". */
export const runDefFrom = (d: RunDefinition) => d.from || 'Project'

/**
 * The parameters that a {name} in the text fields inside can name: the ones of a case (kind case, with its data rows)
 * or of a shared step (kind shared, with a default each). onShow moves to the parameter in the test data (none inside a dialog, which keeps the
 * focus: the card has no link then); onAdd opens
 * the dialog that adds a parameter with that name (a case only). No value: a {name} has no colour.
 */
export type ParamInfo = {
  kind: 'case' | 'shared'
  params: (Param | SharedParam)[]
  rows: DataRow[]
  editable: boolean
  onShow?: (key: string) => void
  onAdd: (name: string) => void
}
export const ParamContext = createContext<ParamInfo | null>(null)
