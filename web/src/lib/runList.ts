// The list of the cases of a run: which cases a tab and a search show, and the rows of the list with the folder
// headings. This file has no imports but types, so that a browser test file can check it with no page.

import type { RunFolder, RunListItem } from '@/api/types'

export type RunTab = 'todo' | 'failed' | 'all'

type Item = Pick<RunListItem, 'id' | 'case_number' | 'title' | 'folder_id' | 'status' | 'results'>

/** A case with a data row that has no result. A case whose first row failed can still have rows to do. */
export const isToDo = (i: Pick<Item, 'results'>) => i.results.some((r) => r.status === 'untested')

export const inTab = (i: Item, tab: RunTab) => (tab === 'all' ? true : tab === 'todo' ? isToDo(i) : i.status === 'failed' || i.status === 'blocked')

/** The words are in the title, or they are the ID of the case: CHK-TC12, @CHK-TC12, TC12, 12, or the old form CHK-12. */
export function matchesSearch(projectKey: string, i: Item, words: string): boolean {
  const w = words.trim().toLowerCase()
  if (!w) return true
  const key = projectKey.toLowerCase()
  const id = w.replace(/^@/, '')
  const n = i.case_number
  return i.title.toLowerCase().includes(w) || [`${key}-tc${n}`, `tc${n}`, `${n}`, `${key}-${n}`].includes(id)
}

/** The folder ID of the heading "No folder". */
export const NO_FOLDER = 0

export type RunRow<T extends Item = RunListItem> =
  | { kind: 'folder'; id: number; name: string; depth: number; open: boolean; done: number; total: number }
  | { kind: 'case'; item: T; depth: number }

/**
 * The rows of the list, from the folders and the cases in the order of the server (a folder, its own cases, then the
 * folders inside it). A folder shows when a case of `shown` is in it or below it. Its count is of `all`: the cases
 * that the tab and the search do not change. A closed folder hides what is in it. A run with no folder has no headings.
 */
export function runRows<T extends Item>(folders: RunFolder[], all: T[], shown: T[], closed: ReadonlySet<number>): RunRow<T>[] {
  if (folders.length === 0) return shown.map((item) => ({ kind: 'case', item, depth: 0 }))
  const parent = new Map(folders.map((f) => [f.id, f.parent_id]))
  const folderOf = (i: Item) => (i.folder_id !== null && parent.has(i.folder_id) ? i.folder_id : NO_FOLDER)
  /** The folder and the ones above it, nearest first. The server gives no loops. */
  const path = (id: number) => {
    const out = [id]
    for (let up = parent.get(id); up != null; up = parent.get(up)) out.push(up)
    return out
  }
  const count = (items: T[]) => {
    const out = new Map<number, number>()
    for (const i of items) for (const id of path(folderOf(i))) out.set(id, (out.get(id) ?? 0) + 1)
    return out
  }
  const inside = count(shown)
  const total = count(all)
  const done = count(all.filter((i) => !isToDo(i)))
  const own = new Map<number, T[]>()
  for (const i of shown) {
    const id = folderOf(i)
    if (!own.has(id)) own.set(id, [])
    own.get(id)!.push(i)
  }

  const rows: RunRow<T>[] = []
  for (const f of [...folders, { id: NO_FOLDER, parent_id: null, name: 'No folder' }]) {
    const above = path(f.id).slice(1)
    if (!inside.has(f.id) || above.some((id) => closed.has(id))) continue
    const open = !closed.has(f.id)
    rows.push({ kind: 'folder', id: f.id, name: f.name, depth: above.length, open, done: done.get(f.id) ?? 0, total: total.get(f.id) ?? 0 })
    if (open) for (const item of own.get(f.id) ?? []) rows.push({ kind: 'case', item, depth: above.length + 1 })
  }
  return rows
}

/** The folder of a case in the list and the folders above it: the ones that must be open to show the case. */
export function foldersAbove(folders: RunFolder[], item: Pick<Item, 'folder_id'>): number[] {
  const parent = new Map(folders.map((f) => [f.id, f.parent_id]))
  if (item.folder_id === null || !parent.has(item.folder_id)) return [NO_FOLDER]
  const out: number[] = []
  for (let id: number | null | undefined = item.folder_id; id != null; id = parent.get(id)) out.push(id)
  return out
}
