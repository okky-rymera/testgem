// Small helpers with no screen parts of their own. They are in one file so
// that the component files export components only (live reload needs that).

import { useCallback, useEffect, useRef, useState } from 'react'
import { useSearchParams } from 'react-router'
import { toast } from 'sonner'

import { errorText } from '@/api/client'

import type { Folder, FolderPrecondition, KeyCheck, Param, Precondition, RunCounts, RunItem, RunResult, SharedPick, Step } from '@/api/types'
import { placeholderPattern } from '@/lib/textParts'

export type CaseState = { automation: string; review_state: string; sync_state: string; code_compare?: string; untested_rows?: number }

const roleNames: Record<string, string> = { admin: 'Admin', lead: 'Lead', tester: 'Tester', viewer: 'Viewer' }

export function initials(name: string) {
  const parts = name.trim().split(/\s+/)
  return ((parts[0]?.[0] ?? '') + (parts.length > 1 ? parts[parts.length - 1][0] : '')).toUpperCase()
}

export const roleName = (role: string) => roleNames[role] ?? role

/**
 * The one status word of a case. A case has three separate facts; this shows the one that needs attention most.
 * The sort of the case list by status follows the same order: caseListOrder in internal/server/cases.go.
 */
export function caseStatus(c: CaseState) {
  if (c.review_state === 'draft') return { text: 'AI draft', className: 'bg-blue-soft text-blue-dark' }
  if (c.sync_state === 'drifted') return { text: 'Drifted', className: 'bg-amber-soft text-amber' }
  // The test or the case changed, and the AI did not check it yet: never green.
  if (c.automation === 'automated' && c.code_compare === 'waiting') return { text: 'Not checked', className: 'bg-accent text-ink-soft' }
  // Some data rows have no test: CI runs leave them out, and a person tests them.
  if (c.automation === 'automated' && (c.untested_rows ?? 0) > 0) return { text: 'Partly automated', className: 'bg-accent text-ink-soft' }
  // An automated case whose test code follows its steps.
  if (c.automation === 'automated' && c.code_compare === 'same') return { text: 'Follows steps', className: 'bg-green-soft text-green' }
  if (c.automation === 'automated') return { text: 'Automated', className: 'bg-green-soft text-green' }
  return { text: 'Manual', className: 'bg-accent text-ink-soft' }
}

/** The columns that sort the case list (the values of `sort` of the case list route). */
export const caseSorts = ['id', 'title', 'status', 'priority', 'owner'] as const
export type CaseSort = (typeof caseSorts)[number]

/**
 * The sort of the case list in the address: a column and a direction, or null for the default order (by title,
 * A to Z). An unknown value counts as the default.
 */
export function caseSortOf(search: URLSearchParams): { sort: CaseSort; desc: boolean } | null {
  const sort = caseSorts.find((s) => s === search.get('sort'))
  const desc = search.get('dir') === 'desc'
  if (!sort) return null
  return { sort, desc }
}

/** The case list that a case was opened from: its folder (a folder ID, "none" or "all") and its sort. */
export type CaseListContext = { folder?: string; sort: CaseSort; desc: boolean }

const isFolderId = (folder?: string) => folder !== undefined && /^\d+$/.test(folder)

/**
 * The case list in the address of a case, for the previous and next case. With no folder, the server takes the
 * folder of the case; with no sort, the default of the list (by title, A to Z).
 */
export function caseListOf(search: URLSearchParams): CaseListContext {
  const f = search.get('folder') ?? ''
  const folder = f === 'all' || f === 'none' || isFolderId(f) ? f : undefined
  return { folder, ...(caseSortOf(search) ?? { sort: 'title', desc: false }) }
}

/** The address part ("?folder=…&sort=…") that carries a case list to a case, with no default values. */
export function caseListQuery(list: CaseListContext): string {
  const q = new URLSearchParams()
  if (list.folder) q.set('folder', list.folder)
  if (list.sort !== 'title' || list.desc) q.set('sort', list.sort)
  if (list.desc) q.set('dir', 'desc')
  const text = q.toString()
  return text ? `?${text}` : ''
}

export const priorityName: Record<string, string> = { high: 'High', medium: 'Medium', low: 'Low' }

// The time zone that the member chose in "Your settings". Empty: the time zone of the browser.
let timeZone = ''

/** Sets the time zone for all dates that the screens show. */
export function setTimeZone(zone: string) {
  timeZone = zone
}

const zoneOption = () => (timeZone ? { timeZone } : {})

/** "Nov 30, 2026" in the time zone of the member. */
export function formatDate(iso: string | Date) {
  return new Date(iso).toLocaleDateString(undefined, { year: 'numeric', month: 'short', day: 'numeric', ...zoneOption() })
}

/** "Nov 30, 2026, 2:05 PM" in the time zone of the member. */
export function formatDateTime(iso: string | Date) {
  return new Date(iso).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short', ...zoneOption() })
}

/** "Nov 30" for the date of today in the time zone of the member, for the name of a new run. */
export function formatDay(date: Date) {
  return date.toLocaleDateString(undefined, { month: 'short', day: 'numeric', ...zoneOption() })
}

/** "2 hours ago" for a time from the server. */
export function ago(iso: string) {
  const s = (Date.now() - new Date(iso).getTime()) / 1000
  if (s < 60) return 'just now'
  const units: [number, string][] = [
    [60, 'minute'],
    [3600, 'hour'],
    [86400, 'day'],
  ]
  let text = ''
  for (const [size, unit] of units) {
    if (s >= size) {
      const n = Math.floor(s / size)
      text = `${n} ${unit}${n === 1 ? '' : 's'} ago`
    }
  }
  if (s >= 86400 * 30) return formatDate(iso)
  return text
}

export const resultName: Record<string, string> = {
  passed: 'Passed',
  failed: 'Failed',
  blocked: 'Blocked',
  skipped: 'Skipped',
  untested: 'To do',
}

/** Result colors differ in lightness too, not in hue only. */
export const resultColor: Record<string, string> = {
  passed: 'bg-green',
  failed: 'bg-red',
  blocked: 'bg-orange',
  skipped: 'bg-skipped',
  untested: 'bg-track',
}

export const resultPill: Record<string, string> = {
  passed: 'bg-green-soft text-green',
  failed: 'bg-red-soft text-red',
  blocked: 'bg-amber-soft text-amber',
  skipped: 'bg-accent text-ink-soft',
  untested: 'bg-accent text-ink-soft',
}

/** The pass rule of a run or a run type, as one sentence. */
export function ruleText(r: { pass_rule: string; pass_share: number; fail_on_high: boolean }) {
  const main =
    r.pass_rule === 'min_share'
      ? `${r.pass_share}% or more of the cases pass`
      : r.pass_rule === 'no_new_failures'
        ? 'no case fails that passed in the last run of this type'
        : 'every case passes'
  return r.fail_on_high ? `${main}, and no High-priority case fails` : main
}

export function passRate(c: RunCounts) {
  const counted = c.total - c.skipped
  return counted === 0 ? 0 : Math.round((c.passed / counted) * 1000) / 10
}

export function folderPath(folders: Folder[], id: number): string {
  const f = folders.find((x) => x.id === id)
  if (!f) return ''
  return f.parent_id === null ? f.name : `${folderPath(folders, f.parent_id)} › ${f.name}`
}

/**
 * The folder and the folders above it, the top folder first. At most 50 steps, so a loop in the list
 * (a move that is not saved yet) cannot hang the screen. Empty for no folder or an unknown one.
 */
export function folderChain(folders: Folder[] | undefined, id: number | null): Folder[] {
  const path: Folder[] = []
  for (let f = folders?.find((x) => x.id === id); f && path.length < 50; f = folders?.find((x) => x.id === f?.parent_id)) path.unshift(f)
  return path
}

/** "⌘" on a Mac, "Ctrl" elsewhere: the key that goes with K and Enter. */
export const modKey = /Mac|iPhone|iPad/.test(navigator.userAgent) ? '⌘' : 'Ctrl'

/** The text in parts, with the places of the words marked (any letter case), for bold matches. */
export function matchParts(text: string, words: string): { text: string; hit: boolean }[] {
  const w = words.trim().toLowerCase()
  if (!w) return [{ text, hit: false }]
  const low = text.toLowerCase()
  const out: { text: string; hit: boolean }[] = []
  let i = 0
  while (i < text.length) {
    const j = low.indexOf(w, i)
    if (j < 0) {
      out.push({ text: text.slice(i), hit: false })
      break
    }
    if (j > i) out.push({ text: text.slice(i, j), hit: false })
    out.push({ text: text.slice(j, j + w.length), hit: true })
    i = j + w.length
  }
  return out
}

/** The case count of each folder with the cases of the folders inside it, from the own counts of the list. */
export function folderTotals(folders: Folder[]): Map<number, number> {
  const out = new Map<number, number>()
  const total = (id: number, seen: Set<number>): number => {
    if (seen.has(id)) return 0
    seen.add(id)
    const own = folders.find((f) => f.id === id)?.count ?? 0
    return own + folders.filter((f) => f.parent_id === id).reduce((n, f) => n + total(f.id, seen), 0)
  }
  for (const f of folders) out.set(f.id, total(f.id, new Set()))
  return out
}

/** The folders above a folder, top first. */
export function folderAncestors(folders: Folder[], id: number): number[] {
  const out: number[] = []
  const seen = new Set<number>()
  let f = folders.find((x) => x.id === id)
  while (f?.parent_id != null && !seen.has(f.parent_id)) {
    seen.add(f.parent_id)
    out.unshift(f.parent_id)
    const parent: number = f.parent_id
    f = folders.find((x) => x.id === parent)
  }
  return out
}

/**
 * The params of the address, and a function that changes some of them and keeps the others. React Router gives
 * its change function the params of the last draw (react-router, dom/lib.js, useSearchParams), so a second change
 * before the next draw loses the first one: a click, then a key at once. This one starts from the newest params.
 */
export function useSearchChange(): [URLSearchParams, (change: (next: URLSearchParams) => void) => void] {
  const [search, setSearch] = useSearchParams()
  // The params of the last change, until the page draws them.
  const pending = useRef<string | null>(null)
  useEffect(() => {
    pending.current = null
  }, [search])
  const change = useCallback(
    (fn: (next: URLSearchParams) => void) => {
      const next = new URLSearchParams(pending.current ?? window.location.search)
      fn(next)
      pending.current = next.toString()
      setSearch(next, { replace: true })
    },
    [setSearch],
  )
  return [search, change]
}

/**
 * True when the words hold a filter of cases that the search understands ("priority:high", "tag:smoke"). The same
 * rules as `parseCaseSearch` of the server: such a filter hides the folders of the results.
 */
export function hasCaseFilter(words: string): boolean {
  return /(^|\s)(priority:(high|medium|low)|automated:(yes|no|true|false)|(status|is):(manual|automated|draft|drifted|flaky|quarantined)|tag:\S|owner:\S)/i.test(words)
}

/** Gives the value some time after the last change, so that typing does not send a request for each letter. */
export function useDebounced<T>(value: T, ms = 250): T {
  const [v, setV] = useState(value)
  useEffect(() => {
    const t = setTimeout(() => setV(value), ms)
    return () => clearTimeout(t)
  }, [value, ms])
  return v
}

/**
 * The ID of a case that people see: CHK-TC128. "TC" (test case) tells a case apart from an issue
 * key of the same look (CHK-128 in Jira). The tag in test code is this ID with an "@".
 */
export function caseId(key: string, n: number) {
  return `${key}-TC${n}`
}

/**
 * The ID of a data row: CHK-TC128-2 is the row with the number 2 of CHK-TC128. The number stays when the row moves,
 * and no other row of the case gets it again. The tag of the row in test code is this ID with an "@".
 */
export function rowId(key: string, n: number, row: number) {
  return `${caseId(key, n)}-${row}`
}

/**
 * The width in px of an ID of `chars` characters in the mono font at 12 px (`font-mono text-xs`): each character of
 * JetBrains Mono is 0.6 em wide. A list with a column of IDs uses it, so that the ID of a project key of 16 characters
 * stays on one line and a short key keeps the column as it was.
 */
export function idTextWidth(chars: number) {
  return Math.ceil(chars * 12 * 0.6)
}

/** The ID of a folder that people see: CHK-F12. */
export function folderId(key: string, id: number) {
  return `${key}-F${id}`
}

/** Puts a text on the clipboard. It fails when the page has no clipboard (not HTTPS or localhost) or the browser refuses. */
export function copyText(text: string): Promise<void> {
  if (!navigator.clipboard?.writeText) return Promise.reject(new Error('no clipboard'))
  return navigator.clipboard.writeText(text)
}

/** A mention of a definition in a text: [[name]]. The server finds the definition by the name. */
export const mentionPattern = /\[\[([^[\]\n]{1,300})\]\]/g

/** The form of a name that two names are compared in: any letter case, each run of spaces as one space. */
export const defKey = (name: string) => name.trim().split(/\s+/).join(' ').toLowerCase()

/** The name of a definition in a text: "Category: name", or the name alone when it has no category (defLabel of the server). */
export const defLabel = (d: { name: string; category: string }) => (d.category ? `${d.category}: ${d.name}` : d.name)

/** Two definitions of one place cannot have both: the same name, or the same label ("A: B" is also "B" in the category "A"). */
export const sameDef = (a: { name: string; category: string }, b: { name: string; category: string }) =>
  defKey(a.name) === defKey(b.name) || defKey(defLabel(a)) === defKey(defLabel(b))

/** The text with one space between its words, and none at its ends. */
export const oneSpace = (s: string) => s.trim().split(/\s+/).join(' ')

/** The problem with a category before it goes to the server, or "". A colon ends the category in a step. */
export function categoryProblem(category: string) {
  if (/[[\]:]/.test(category)) return 'Use a category with no [, ] or colon.'
  if ([...oneSpace(category)].length > 40) return 'Use 40 characters or less.'
  return ''
}

/** The categories of the definitions, each one time in any letter case, in the order of the alphabet. */
export function categoriesOf(defs: readonly { category: string }[]): string[] {
  const out = new Map<string, string>()
  for (const d of defs) if (d.category && !out.has(defKey(d.category))) out.set(defKey(d.category), d.category)
  return [...out.values()].sort((a, b) => a.localeCompare(b))
}

/** The names that a text mentions, in their order, each one time. */
export function mentionsIn(text: string): string[] {
  const out: string[] = []
  for (const m of text.matchAll(mentionPattern)) if (!out.some((x) => defKey(x) === defKey(m[1]))) out.push(m[1])
  return out
}

/** The text with each mention as its name only: for an aria-label, a title or a message. */
export const withoutBrackets = (text: string) => text.replace(mentionPattern, '$1')

/** The text with the values of one data row in place of the {names}. */
export const withValues = (text: string, values: Record<string, string>) => text.replace(/\{([a-z][a-z0-9_]*)\}/g, (all, key: string) => values[key] || all)

/** The text with the values of one data row in place of the {names}, as plain text: a mention is its name. */
export const plain = (text: string, values: Record<string, string>) => withoutBrackets(withValues(text, values))

/** The values of a data row of a run item in one line, with no secret value. */
export function rowSummary(item: Pick<RunItem, 'params'>, r: Pick<RunResult, 'values'>) {
  return item.params
    .filter((p) => p.type !== 'secret' && r.values[p.key])
    .map((p) => withoutBrackets(r.values[p.key]))
    .join(' · ')
}

/**
 * The definition that a mention finds, and the keys of its path into the JSON of the definition: "Order.items.0.price"
 * is the definition "Order" and the keys items, 0, price. The whole text as a name comes first, so a name with a dot
 * ("v2.0 plan") finds its definition. Else the longest name before a dot. The keys stay as they are written: JSON
 * keys are case-sensitive. The server splits a mention in the same way (splitMention).
 *
 * name is the label of a definition (defLabel). alias is its name with no category: it finds the definition too, when
 * no label does. The save then writes the label.
 */
export function findMention<T extends { name: string; alias?: string }>(text: string, defs: readonly T[]): { def: T; keys: string[] } | undefined {
  for (const nameOf of [(d: T) => d.name, (d: T) => d.alias]) {
    const find = (n: string) =>
      defs.find((d) => {
        const own = nameOf(d)
        return own !== undefined && defKey(own) === defKey(n)
      })
    const whole = find(text)
    if (whole) return { def: whole, keys: [] }
    for (let i = text.lastIndexOf('.'); i > 0; i = text.lastIndexOf('.', i - 1)) {
      const def = find(text.slice(0, i))
      if (def) return { def, keys: text.slice(i + 1).split('.') }
    }
  }
  return undefined
}

/** The name of a mention for a title: the name of its definition, then each key, with › between them. */
export const mentionTitle = (name: string, keys: string[]) => [name, ...keys].join(' › ')

/**
 * The value at the keys in the JSON text of a definition. A list item has its number (from 0) as its key. notJson: the
 * text is not JSON. missing: the first key that is not there.
 */
export function jsonPart(text: string, keys: string[]): { value: unknown } | { notJson: true } | { missing: string } {
  let v: unknown = definitionJson(text)
  if (v === undefined) return { notJson: true }
  for (const k of keys) {
    if (Array.isArray(v) && /^\d+$/.test(k) && Number(k) < v.length) v = v[Number(k)]
    else if (typeof v === 'object' && v !== null && !Array.isArray(v) && Object.hasOwn(v, k)) v = (v as Record<string, unknown>)[k]
    else return { missing: k }
  }
  return { value: v }
}

/** One short line about a value of JSON, for a list: the value, or what an object or a list holds. */
export function jsonPreview(v: unknown) {
  if (Array.isArray(v)) return `[${v.length} ${v.length === 1 ? 'item' : 'items'}]`
  if (typeof v === 'object' && v !== null) {
    const n = Object.keys(v).length
    return `{${n} ${n === 1 ? 'key' : 'keys'}}`
  }
  return typeof v === 'string' ? v : String(v)
}

/**
 * The text with a new name in each mention of the old name. The names are labels (defLabel). A mention of a key keeps its path: [[Old.price]] becomes
 * [[New.price]]. others are the names of the other definitions that the text can mention: a mention finds its
 * definition with them too, so [[Old.note]] and [[Old.note.x]] stay when there is a definition "Old.note".
 */
export const renameMentions = (text: string, from: { name: string; alias?: string }, to: string, others: readonly string[] = []) => {
  const defs = [from, ...others.map((name) => ({ name }))]
  return text.replace(mentionPattern, (all, name: string) => {
    const m = findMention(name, defs)
    return m?.def === defs[0] ? `[[${[to, ...m.keys].join('.')}]]` : all
  })
}

/**
 * The text of a definition as JSON, when it is an object or a list that parses: the screens show it as a tree.
 * undefined: the text is plain text.
 */
export function definitionJson(text: string): object | undefined {
  const t = text.trim()
  if (!/^[[{]/.test(t)) return undefined
  try {
    const v: unknown = JSON.parse(t)
    return typeof v === 'object' && v !== null ? v : undefined
  } catch {
    return undefined
  }
}

/** The text of a definition starts as JSON does, so the person meant JSON. */
export const looksLikeJson = (text: string) => /^\s*[[{]/.test(text)

/** One short line about the text of a definition, for a list: the keys of JSON, else the first line. */
export function definitionPreview(text: string) {
  const json = definitionJson(text)
  if (json === undefined) return text.split('\n')[0]
  if (Array.isArray(json)) return `JSON · ${json.length} ${json.length === 1 ? 'item' : 'items'}`
  return `JSON · ${Object.keys(json).join(', ')}`
}

/** The key field text below the input, as in the design. */
export function keyStatus(key: string, check: KeyCheck | undefined, suggested: boolean) {
  if (key === '') return { ok: false, text: 'Enter a key, or type a name to get a suggestion.' }
  if (!/^[A-Z][A-Z0-9]{1,15}$/.test(key)) return { ok: false, text: 'Use 2–16 letters or digits, starting with a letter.' }
  if (!check || check.key !== key) return { ok: false, text: 'Checking…' }
  if (!check.available) return { ok: false, text: `${key} is already used by ${check.used_by}.` }
  return { ok: true, text: suggested ? 'Suggested from the name. You can change it.' : 'Available' }
}

/** "Card type" becomes "card_type". */
export function paramKey(name: string) {
  return name
    .trim()
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '_')
    .replace(/^_+|_+$/g, '')
    .replace(/^(\d)/, 'p_$1')
}

/** An empty step that the person fills in. */
export const emptyStep = (): Step => ({ kind: 'inline', action: '', expected: '', shared_number: null, shared: null, image: null })

/** The classes of a dialog while it shows the picker "Insert shared steps" (SharedPicker.tsx). */
export const pickerFrame = 'max-h-[calc(100dvh-2rem)] gap-0 overflow-y-auto p-0 sm:max-w-[860px]'

/** A precondition that a picked shared step makes: the shared step is its one setup step, and its title is its text. */
export const sharedPrecondOf = (x: SharedPick): Precondition => ({ text: x.title, steps: [sharedStepOf(x)], shared_step: true })

/** The preconditions of the folders above a folder, the top folder first, each with the ID and the name of its folder. */
export function preconditionsAbove(folders: Folder[], folder: Folder): FolderPrecondition[] {
  const above: FolderPrecondition[] = []
  for (let f = folders.find((x) => x.id === folder.parent_id); f && above.length < 500; f = folders.find((x) => x.id === f?.parent_id))
    above.unshift(...f.preconditions.map((p) => ({ ...p, folder_id: f!.id, folder_name: f!.name })))
  return above
}

/** A step that uses a shared step, from the picker. It has the lines of the shared step, so the row shows them before the save. */
export const sharedStepOf = (x: SharedPick): Step => ({
  kind: 'shared',
  action: '',
  expected: '',
  shared_number: x.number,
  shared: { number: x.number, title: x.title, version: x.version, steps: x.steps, params: x.params },
  image: null,
})

/**
 * Adds a step at the end. It takes the place of an empty last step (no text and no screenshot), as the steps of the
 * AI do, unless keepLast: a screenshot uploads for that step.
 */
export function addAtEnd(cur: Step[], step: Step, keepLast = false): Step[] {
  const last = cur[cur.length - 1]
  const empty = last?.kind === 'inline' && last.action.trim() === '' && last.expected.trim() === '' && !last.image
  return empty && !keepLast ? [...cur.slice(0, -1), step] : [...cur, step]
}

/**
 * Finds the words of a search of shared steps in a text, as the server finds them: any letter case, and any
 * run of characters that are not a letter or a digit between two words ("sign in" finds "sign-in").
 * null: the search has no words.
 */
export function searchPattern(q: string): RegExp | null {
  // \p{Nd}, not \p{N}: the server counts the digits only (unicode.IsDigit), not "²" or "½".
  const words = q.toLowerCase().split(/[^\p{L}\p{Nd}]+/u).filter(Boolean)
  if (words.length === 0) return null
  // A word holds letters and digits only, so it needs no escape.
  return new RegExp(words.join('[^\\p{L}\\p{Nd}]+'), 'giu')
}

/** The address of the file of a step screenshot of a case or a shared step. */
export const stepImageURL = (projectKey: string, id: string) => `/api/projects/${projectKey}/step-images/${id}`

/** The picture types of a step screenshot. The server reads the type from the bytes too. */
export const pictureTypes = ['image/png', 'image/jpeg', 'image/gif', 'image/webp']
export const maxPictureBytes = 10 * 1024 * 1024

/** What is wrong with a file for a step screenshot, as the end of a sentence, or null. */
export function pictureProblem(file: File): string | null {
  if (!pictureTypes.includes(file.type)) return 'use a PNG, JPEG, GIF or WebP picture.'
  if (file.size > maxPictureBytes) return `this picture is ${Math.ceil(file.size / 1048576)} MB. Use a picture of 10 MB or less.`
  return null
}

/** The picture files of a paste or a drop. */
export function pictureFiles(data: DataTransfer | null): File[] {
  if (!data) return []
  return [...data.files].filter((f) => f.type.startsWith('image/'))
}

/** A size in KB or MB. */
export const formatSize = (bytes: number) => (bytes > 1048576 ? `${(bytes / 1048576).toFixed(1)} MB` : `${Math.max(1, Math.round(bytes / 1024))} KB`)

/** An error message of the server as the end of a sentence after "Step 3: ". */
export const afterColon = (text: string) => text.charAt(0).toLowerCase() + text.slice(1)

/** The {name} placeholders in the text of the steps. */
export function placeholders(steps: Pick<Step, 'action' | 'expected'>[]): string[] {
  const found = new Set<string>()
  for (const st of steps)
    for (const text of [st.action, st.expected])
      for (const m of text.matchAll(new RegExp(placeholderPattern.source, 'g'))) found.add(m[0].slice(1, -1))
  return [...found]
}

/** How many days are left until the time, rounded up. 0 when the time is over. */
export function daysLeft(iso: string) {
  return Math.max(0, Math.ceil((new Date(iso).getTime() - Date.now()) / 86_400_000))
}

/**
 * Reads CSV text into lines of cells. A cell in double quotes can hold commas,
 * line ends and "" for one quote. Empty lines are left out.
 */
export function parseCSV(text: string): string[][] {
  const out: string[][] = []
  let line: string[] = []
  let cell = ''
  let quoted = false
  const endLine = () => {
    line.push(cell)
    cell = ''
    if (line.some((c) => c.trim() !== '')) out.push(line)
    line = []
  }
  const t = text.replace(/^\uFEFF/, '')
  for (let i = 0; i < t.length; i++) {
    const ch = t[i]
    if (quoted) {
      if (ch === '"' && t[i + 1] === '"') {
        cell += '"'
        i++
      } else if (ch === '"') quoted = false
      else if (ch !== '\r' || t[i + 1] !== '\n') cell += ch
    } else if (ch === '"' && cell === '') quoted = true
    else if (ch === ',') {
      line.push(cell)
      cell = ''
    } else if (ch === '\n') endLine()
    else if (ch !== '\r') cell += ch
  }
  if (cell !== '' || line.length > 0) endLine()
  return out
}

/** Changes {old} to {new} in a text of a step. */
/**
 * A change of a list: the new list, or a function that makes it from the
 * newest list. A change that ends after a wait (an upload, a request to the
 * server) uses the function, so it does not undo what changed in between.
 */
export type ListChange<T> = T[] | ((cur: T[]) => T[])

export const applyChange = <T,>(cur: T[], next: ListChange<T>): T[] => (typeof next === 'function' ? next(cur) : next)

/**
 * The values of a data row that the AI suggests, for the parameters as they
 * are now: no value for a secret, for a name that is not a parameter any more,
 * or for a list value that is not an option.
 */
export function suggestedValues(params: Param[], values: Record<string, string>): Record<string, string> {
  const out: Record<string, string> = {}
  for (const p of params) {
    const v = values[p.key]
    if (!v || p.type === 'secret' || (p.type === 'list' && !p.options.includes(v))) continue
    out[p.key] = v
  }
  return out
}

export const renamePlaceholder = (text: string, from: string, to: string) => text.split(`{${from}}`).join(`{${to}}`)

/** "1.2 s" or "350 ms" for a duration. */
export function duration(ms: number) {
  return ms >= 1000 ? `${Math.round(ms / 100) / 10} s` : `${ms} ms`
}

/** The part of the page around an element that scrolls up and down. */
export function scrollerOf(el: HTMLElement) {
  for (let p = el.parentElement; p; p = p.parentElement) {
    if (/auto|scroll/.test(getComputedStyle(p).overflowY) && p.scrollHeight > p.clientHeight) return p
  }
  return document.scrollingElement
}

/** The longest description of a folder, in characters. The server has the same limit. */
export const maxFolderDescription = 10000

/** The number of characters as the server counts them: an emoji is one character, not two. */
export const charCount = (s: string) => [...s].length

/** The text cut at `max` characters, counted as the server counts them (see `charCount`). */
export function cutText(s: string, max: number) {
  if (s.length <= max) return s
  const chars = [...s]
  return chars.length <= max ? s : chars.slice(0, max).join('')
}

/**
 * How long a page, a list or a part waits for data before it shows gray bars or the moving line
 * (owner, 2026-12-10). A faster answer shows no flash; each longer wait shows a sign.
 */
export const LOAD_DELAY = 300

/** True when `on` stays true for `ms`: a sign of loading for a wait that people can notice. */
export function useDelayed(on: boolean, ms = LOAD_DELAY): boolean {
  const [late, setLate] = useState(false)
  useEffect(() => {
    if (!on) return
    const t = setTimeout(() => setLate(true), ms)
    return () => {
      clearTimeout(t)
      setLate(false)
    }
  }, [on, ms])
  return on && late
}

/**
 * The state of a control that saves at once: "saving" while the request runs, then "saved" for
 * 2 seconds. `mine` says if the last request was for this control (a list of rows shares one request).
 */
export function useSaveState(m: { isPending: boolean; isSuccess: boolean; submittedAt: number }, mine = true): 'saving' | 'saved' | null {
  // The submit time of the last save whose "Saved" is over.
  const [over, setOver] = useState(0)
  useEffect(() => {
    if (!m.isSuccess) return
    const at = m.submittedAt
    const t = setTimeout(() => setOver(at), 2000)
    return () => clearTimeout(t)
  }, [m.isSuccess, m.submittedAt])
  if (!mine) return null
  if (m.isPending) return 'saving'
  return m.isSuccess && over !== m.submittedAt ? 'saved' : null
}

/**
 * Orders the saves of a value that shows at once and saves at once, when the person can change it again
 * before the last save ends (the folder of a case). A failure puts back the newest value that the server
 * took, and only when no newer change was sent: a late failure of an old change does not undo a newer one.
 * `stored` is the value that the server has when the control shows.
 */
export function useLastChangeWins<T>(stored: T) {
  const r = useRef({ sent: 0, good: stored, goodAt: 0, failedAt: 0 })
  return (value: T, request: Promise<unknown>, show: (value: T) => void) => {
    const at = ++r.current.sent
    request.then(
      () => {
        const x = r.current
        if (at <= x.goodAt) return
        x.good = value
        x.goodAt = at
        // The newest change failed before this older one ended: the screen shows what the server has now.
        if (x.failedAt === x.sent) show(value)
      },
      () => {
        const x = r.current
        if (at !== x.sent) return
        x.failedAt = at
        show(x.good)
      },
    )
  }
}

/** A red message at the bottom right that stays until the person closes it. */
export function showError(err: unknown) {
  toast.error(typeof err === 'string' ? err : errorText(err), { duration: Infinity, closeButton: true })
}

/** The lines of a part of the code map for the screen: "120-148" is "120–148", "3-5,9" is "3–5, 9". */
export function rangeText(range: string) {
  return range.replaceAll('-', '–').replaceAll(',', ', ')
}

/** The address of the file on GitHub, from the address of its lines (with no "#L…" part). */
export function fileURL(linesURL: string) {
  return linesURL.split('#')[0]
}

/** A tag as the server stores it: lower case, letters, digits, ".", "_", "-" and ":" (area:checkout), "-" in place of each other sign (with a ":" next to it), no "-" or ":" at the start or end. "" when nothing is left. */
export const cleanTag = (text: string) =>
  text
    .trim()
    .toLowerCase()
    .replace(/:*[^a-z0-9._:-]+:*/g, '-')
    .replace(/^[-:]+|[-:]+$/g, '')

/**
 * A virtual anchor for a card above a part of a text (a Radix Popover.Anchor virtualRef): a 0-width box on the line
 * of el under the point at, at its x; with no point, at the middle of the first line. It keeps its place in el, so
 * the box moves with the text when the page scrolls.
 */
export function textAnchor(el: Element, at?: { x: number; y: number }) {
  const lines = el.getClientRects()
  let index = 0
  if (at && lines.length > 1) {
    const dist = (r: DOMRect) => (at.y < r.top ? r.top - at.y : at.y > r.bottom ? at.y - r.bottom : 0)
    for (let i = 1; i < lines.length; i++) if (dist(lines[i]) < dist(lines[index])) index = i
  }
  const first = lines[index] ?? el.getBoundingClientRect()
  const dx = at ? Math.min(Math.max(at.x - first.left, 0), first.width) : first.width / 2
  return {
    contextElement: el,
    getBoundingClientRect() {
      const box = el.getClientRects()[index] ?? el.getBoundingClientRect()
      return new DOMRect(box.left + Math.min(dx, box.width), box.top, 0, box.height)
    },
  }
}

/** One line of a compare of two texts: in both ("same"), only in the old text ("del") or only in the new one ("add"). */
export type DiffLine = { op: 'same' | 'del' | 'add'; text: string }

/**
 * Compares two texts line by line (the longest common list of lines). It is for the code of one test: a text
 * that is too long for the table (over 2,000 lines on a side) shows as all old lines, then all new lines.
 */
export function lineDiff(oldText: string, newText: string): DiffLine[] {
  const a = oldText.replace(/\n+$/, '').split('\n')
  const b = newText.replace(/\n+$/, '').split('\n')
  const n = a.length
  const m = b.length
  if (n > 2000 || m > 2000) return [...a.map((text) => ({ op: 'del' as const, text })), ...b.map((text) => ({ op: 'add' as const, text }))]
  // lcs[i][j]: the length of the common list of a[i:] and b[j:].
  const lcs = Array.from({ length: n + 1 }, () => new Uint16Array(m + 1))
  for (let i = n - 1; i >= 0; i--) for (let j = m - 1; j >= 0; j--) lcs[i][j] = a[i] === b[j] ? lcs[i + 1][j + 1] + 1 : Math.max(lcs[i + 1][j], lcs[i][j + 1])
  const out: DiffLine[] = []
  let i = 0
  let j = 0
  while (i < n || j < m) {
    if (i < n && j < m && a[i] === b[j]) {
      out.push({ op: 'same', text: a[i] })
      i++
      j++
    } else if (j >= m || (i < n && lcs[i + 1][j] >= lcs[i][j + 1])) out.push({ op: 'del', text: a[i++] })
    else out.push({ op: 'add', text: b[j++] })
  }
  return out
}

/** "Row 1", "Rows 1 and 2", "Rows 1, 2 and 3". */
export const rowList = (ns: number[]) => (ns.length === 1 ? `Row ${ns[0]}` : `Rows ${ns.slice(0, -1).join(', ')} and ${ns[ns.length - 1]}`)

/** Which data rows have more than one test, in one sentence. No row numbers: the case has no data rows. */
export function clashText(clashes: { rows: number[]; tests: unknown[] }[]) {
  const rows = clashes.flatMap((x) => x.rows).sort((a, b) => a - b)
  if (rows.length === 0) return `This case has ${clashes[0]?.tests.length ?? 0} tests.`
  if (rows.length === 1) return `${rowList(rows)} has ${clashes[0].tests.length} tests.`
  return `${rowList(rows)} have more than one test.`
}
