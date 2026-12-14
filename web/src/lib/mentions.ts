import { createContext } from 'react'

import type { DefinitionEntry, RunDefinition } from '@/api/types'
import { defKey } from '@/lib/helpers'

/** A definition that a text field can mention: its name, where it comes from, and its text. */
export type MentionOption = { name: string; from: string; text: string; level: DefinitionEntry['level'] }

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
export function mentionOptions(own: { name: string; text: string }[], others: DefinitionEntry[] | undefined): MentionOption[] {
  const out: MentionOption[] = []
  const add = (o: MentionOption) => {
    if (o.name.trim() !== '' && !out.some((x) => defKey(x.name) === defKey(o.name))) out.push(o)
  }
  for (const d of own) add({ name: d.name, from: 'This case', text: d.text, level: 'case' })
  for (const d of others ?? []) add({ name: d.name, from: defFrom(d), text: d.text, level: d.level })
  return out
}

/** The definitions of the run item that shows: a mention in its text opens the one with its name. */
export const RunDefsContext = createContext<RunDefinition[]>([])

/** Where a definition of a run comes from, in a few words: a folder name, a case ID, or "Project". */
export const runDefFrom = (d: RunDefinition) => d.from || 'Project'
