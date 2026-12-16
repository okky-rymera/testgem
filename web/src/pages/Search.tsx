import { FileCheck2, Folder as FolderIcon, Search as SearchIcon, X } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { Link, useParams } from 'react-router'

import { errorText } from '@/api/client'
import { canWrite, useFolders, useMe, useProject, useSearch, useTags, useUsers } from '@/api/hooks'
import type { Folder, SearchFacet, SearchItem } from '@/api/types'
import { PageBar, SplitPage } from '@/components/AppShell'
import { BulkBar } from '@/components/BulkBar'
import { CopyIdButton } from '@/components/CopyId'
import { Avatar, Pill, StatusPill, Tag } from '@/components/case-bits'
import { Highlight } from '@/components/Highlight'
import { Bar, Late, Reloading } from '@/components/Loading'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { cn } from '@/lib/utils'
import { ago, caseId, folderPath, hasCaseFilter, priorityName, useDebounced, useSearchChange } from '@/lib/helpers'

const PAGE = 50

/** The filter groups of the column, in order, with their names on the screen. */
const groups: [string, string][] = [
  ['status', 'Status'],
  ['priority', 'Priority'],
  ['owner', 'Owner'],
  ['tag', 'Tag'],
]
const statusNames: [string, string][] = [
  ['manual', 'Manual'],
  ['automated', 'Automated'],
  ['draft', 'AI draft'],
  ['drifted', 'Drifted'],
  ['flaky', 'Flaky'],
  ['quarantined', 'Quarantined'],
  ['ready', 'Ready to automate'],
]
const sorts: [string, string][] = [
  ['best', 'Best match'],
  ['id', 'ID'],
  ['title', 'Title'],
  ['updated', 'Last updated'],
]

/**
 * The search page of a project (GitHub search, the VA and NSW design systems): a full-width field that keeps the
 * words, the filters in a column at the left edge, then the count and the sort above one list of folders and
 * cases. Each result shows where it is, its title, and its details; the matched words are bold. Each state is in
 * the address, so the link of the page can be shared.
 */
export function SearchPage() {
  const key = useParams().key!
  const me = useMe()
  const project = useProject(key)
  const folders = useFolders(key, 'case')
  const [search, change] = useSearchChange()
  const [picked, setPicked] = useState<{ view: string; numbers: number[] }>({ view: '', numbers: [] })
  const editable = canWrite(me)

  const set = (changes: Record<string, string>) =>
    change((next) => {
      for (const [name, value] of Object.entries(changes)) {
        if (value) next.set(name, value)
        else next.delete(name)
      }
      if (!('page' in changes)) next.delete('page')
    })
  // The field keeps its own text, and writes it to the address after a pause. A field that shows the address
  // loses letters of fast typing: the address changes a moment after each key.
  const inAddress = search.get('q') ?? ''
  const [text, setText] = useState(inAddress)
  const [wrote, setWrote] = useState(inAddress)
  const [seen, setSeen] = useState(inAddress)
  if (inAddress !== seen) {
    setSeen(inAddress)
    // Another change of the address (a link, Back, the quick search) shows in the field.
    if (inAddress !== wrote) {
      setText(inAddress)
      setWrote(inAddress)
    }
  }
  const pause = useRef<number | undefined>(undefined)
  useEffect(() => () => window.clearTimeout(pause.current), [])
  const type = (value: string, at = 250) => {
    setText(value)
    window.clearTimeout(pause.current)
    pause.current = window.setTimeout(() => {
      setWrote(value)
      set({ q: value })
    }, at)
  }
  const words = useDebounced(text).trim()
  const folder = search.get('folder') ?? ''
  const sort = search.get('sort') ?? 'best'
  const page = Number(search.get('page') ?? '1')
  const chosen = (name: string) => (search.get(name) ?? '').split(',').filter(Boolean)
  const caseFilters = groups.reduce((n, [name]) => n + chosen(name).length, 0)
  // A filter of cases (in the column or in the words) hides the folders, so "Folders" then shows as "All".
  const casesOnly = caseFilters > 0 || hasCaseFilter(words)
  const kind = search.get('kind') === 'folders' && casesOnly ? 'all' : (search.get('kind') ?? 'all')
  const filterCount = caseFilters + (folder ? 1 : 0)

  const params: Record<string, string> = { kind, sort, limit: String(PAGE), offset: String((page - 1) * PAGE) }
  if (words) params.q = words
  for (const name of ['folder', 'status', 'priority', 'owner', 'tag']) if (search.get(name)) params[name] = search.get(name)!
  const waitsForInput = !words && filterCount === 0
  const found = useSearch(key, params, !waitsForInput)
  const data = waitsForInput ? undefined : found.data
  const list = folders.data ?? []
  const total = kind === 'folders' ? (data?.folders ?? 0) : kind === 'cases' ? (data?.cases ?? 0) : (data?.folders ?? 0) + (data?.cases ?? 0)
  const loading = !waitsForInput && (found.isPending || (found.isPlaceholderData && total === 0))

  // The selection is for one view of the list. Other words, filters or page start with no selection.
  const view = search.toString()
  const shownCases = (data?.items ?? []).flatMap((it) => (it.case ? [it.case] : []))
  const shown = shownCases.map((c) => c.number)
  const selected = picked.view === view ? picked.numbers.filter((n) => shown.includes(n)) : []
  const select = (numbers: number[]) => setPicked({ view, numbers })
  const pickedTags = [...new Set(shownCases.filter((c) => selected.includes(c.number)).flatMap((c) => c.tags))].sort()

  const toggle = (name: string, value: string, on: boolean) => {
    const cur = chosen(name).filter((v) => v !== value)
    set({ [name]: (on ? [...cur, value] : cur).join(',') })
  }
  const clearAll = () => set({ folder: '', status: '', priority: '', owner: '', tag: '' })
  const plural = (n: number, word: string) => `${n} ${word}${n === 1 ? '' : 's'}`

  return (
    <SplitPage
      bar={<PageBar crumbs={[<Link key="c1" to="/">Projects</Link>, <b key="c2" className="font-semibold text-foreground">{project.data?.name ?? key}</b>, 'Search']} />}
      pane={
        <FilterColumn
          projectKey={key}
          folders={list}
          facets={data?.facets ?? []}
          active={!waitsForInput && data !== undefined}
          kind={kind}
          counts={{ all: (data?.folders ?? 0) + (data?.cases ?? 0), folders: data?.folders ?? 0, cases: data?.cases ?? 0 }}
          casesOnly={casesOnly}
          folder={folder}
          chosen={chosen}
          onKind={(v) => set({ kind: v === 'all' ? '' : v })}
          onFolder={(v) => set({ folder: v })}
          onToggle={toggle}
        />
      }
    >
      <section aria-label="Search" className="page-col flex min-w-0 flex-col">
        <h1 className="sr-only">Search</h1>
        <div role="search" className="px-6 pt-5">
          <div className="flex h-11 items-center gap-2.5 rounded-[10px] border border-line-strong bg-card pr-2 pl-3.5 text-muted-foreground focus-within:border-ring focus-within:ring-[3px] focus-within:ring-ring/50">
            <SearchIcon className="size-[18px] shrink-0" aria-hidden />
            <input
              type="search"
              autoFocus
              aria-label="Search folders and cases"
              placeholder="Search folders and cases, or try “priority:high”"
              value={text}
              onChange={(e) => type(e.target.value)}
              className="min-w-0 flex-1 bg-transparent text-base text-foreground outline-none placeholder:text-muted-foreground [&::-webkit-search-cancel-button]:hidden"
            />
            {text && (
              <button type="button" aria-label="Clear the words" onClick={() => type('', 0)} className="flex size-6 items-center justify-center rounded-md hover:bg-accent hover:text-foreground">
                <X className="size-3.5" aria-hidden />
              </button>
            )}
          </div>
        </div>

        {waitsForInput ? (
          <div className="px-6 py-10 text-center text-sm text-muted-foreground">
            <p className="text-[15px] font-semibold text-foreground">Type words, or pick a filter on the left</p>
            <p className="mt-1">The search looks at case titles and IDs, folder names and descriptions, and the folder of each case.</p>
          </div>
        ) : (
          <>
            <div className="flex min-h-[60px] flex-wrap items-center justify-between gap-3 px-6 pt-4 pb-3 text-sm text-ink-soft">
              <span className="flex items-center gap-3">
                {editable && shown.length > 0 && (
                  <Checkbox
                    aria-label={`Select all ${plural(shown.length, 'case')}`}
                    checked={selected.length > 0 && selected.length === shown.length ? true : selected.length > 0 ? 'indeterminate' : false}
                    onCheckedChange={(on) => select(on === true ? shown : [])}
                  />
                )}
                <span role="status">
                  {found.isError ? null : loading ? (
                    <Late>
                      <Bar className="w-40" />
                    </Late>
                  ) : (
                    <>
                      <b className="font-semibold text-foreground">
                        {kind === 'folders' ? plural(total, 'folder') : kind === 'cases' || casesOnly ? plural(total, 'case') : plural(total, 'result')}
                      </b>
                      {words && <> for “{words}”</>}
                      {filterCount > 0 && <> with {plural(filterCount, 'filter')}</>}
                    </>
                  )}
                </span>
              </span>
              <Select value={sort} onValueChange={(v) => set({ sort: v === 'best' ? '' : v })}>
                <SelectTrigger size="sm" aria-label="Sort" className="h-8 text-[13px]">
                  <span className="text-muted-foreground">Sort:</span>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent align="end">
                  {sorts.map(([v, name]) => (
                    <SelectItem key={v} value={v}>
                      {name}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>

            {filterCount > 0 && (
              <div className="flex flex-wrap items-center gap-2 px-6 pb-3">
                {folder && (
                  <Chip label={`Folder: ${folder === 'none' ? 'No folder' : folderPath(list, Number(folder)) || '…'}`} onRemove={() => set({ folder: '' })} />
                )}
                {groups.flatMap(([name, title]) =>
                  chosen(name).map((v) => (
                    <Chip key={`${name}-${v}`} label={`${title}: ${optionLabel(name, v, data?.facets ?? [])}`} onRemove={() => toggle(name, v, false)} />
                  )),
                )}
                <button type="button" onClick={clearAll} className="rounded px-1 text-[13px] text-blue hover:underline">
                  Clear all
                </button>
              </div>
            )}

            {found.isError && <p className="px-6 pb-4 text-sm text-red">{errorText(found.error)}</p>}

            <BulkBar projectKey={key} selected={selected} tags={pickedTags} onDone={() => select([])} />

            {loading ? (
              <ResultsSkeleton />
            ) : found.isSuccess && total === 0 ? (
              <div className="px-6 pb-8">
                <div className="flex flex-col items-center gap-2 rounded-[10px] border border-dashed border-line-strong px-6 py-7 text-center">
                  <span className="text-[15px] font-semibold">
                    No results{words && <> for “{words}”</>}
                    {filterCount > 0 && <> with {plural(filterCount, 'filter')}</>}
                  </span>
                  <span className="max-w-sm text-[13px] text-muted-foreground">
                    {filterCount > 0 ? 'Check the words, or remove a filter.' : 'Check the words.'} The search does not look in the steps of a case.
                  </span>
                  {filterCount > 0 && (
                    <Button variant="outline" size="sm" className="mt-1" onClick={clearAll}>
                      Clear filters
                    </Button>
                  )}
                </div>
              </div>
            ) : (
              <Reloading busy={found.isPlaceholderData}>
                <ol aria-label="Results" className="border-t">
                  {(data?.items ?? []).map((it) => (
                    <Result
                      key={it.folder ? `f${it.folder.id}` : `c${it.case!.number}`}
                      item={it}
                      projectKey={key}
                      folders={list}
                      words={words}
                      editable={editable}
                      selected={it.case ? selected.includes(it.case.number) : false}
                      onSelect={(on) => {
                        const n = it.case!.number
                        select(on ? [...selected, n] : selected.filter((x) => x !== n))
                      }}
                    />
                  ))}
                </ol>
              </Reloading>
            )}

            {total > PAGE && (
              <nav aria-label="Pagination" className="flex items-center gap-1.5 px-6 py-3.5 text-[13px] text-muted-foreground">
                <span className="flex-1">
                  {(page - 1) * PAGE + 1}–{Math.min(page * PAGE, total)} of {total}
                </span>
                <Button variant="outline" size="sm" disabled={page <= 1} onClick={() => set({ page: String(page - 1) })}>
                  Previous
                </Button>
                <Button variant="outline" size="sm" disabled={page * PAGE >= total} onClick={() => set({ page: String(page + 1) })}>
                  Next
                </Button>
              </nav>
            )}
          </>
        )}
      </section>
    </SplitPage>
  )
}

function optionLabel(name: string, value: string, facets: SearchFacet[]) {
  const o = facets.find((f) => f.name === name)?.options.find((x) => x.value === value)
  if (o) return o.label
  if (name === 'status') return statusNames.find(([v]) => v === value)?.[1] ?? value
  if (name === 'priority') return priorityName[value] ?? value
  if (name === 'owner' && value === 'none') return 'No owner'
  return value
}

function Chip(props: { label: string; onRemove: () => void }) {
  return (
    <span className="inline-flex h-7 max-w-full items-center gap-1 rounded-full bg-accent pr-1 pl-2.5 text-[13px]">
      <span className="truncate">{props.label}</span>
      <button type="button" aria-label={`Remove the filter ${props.label}`} onClick={props.onRemove} className="flex size-[22px] shrink-0 items-center justify-center rounded-full text-muted-foreground hover:bg-line-strong/60 hover:text-foreground">
        <X className="size-3" aria-hidden />
      </button>
    </span>
  )
}

/** The filter column at the left edge: the kind of result, the folder, and the filters of cases with counts. */
function FilterColumn(props: {
  projectKey: string
  folders: Folder[]
  facets: SearchFacet[]
  /** True when the counts are for the words and filters of now. */
  active: boolean
  kind: string
  counts: { all: number; folders: number; cases: number }
  /** A filter of cases is on: the folders do not show. */
  casesOnly: boolean
  folder: string
  chosen: (name: string) => string[]
  onKind: (v: string) => void
  onFolder: (v: string) => void
  onToggle: (name: string, value: string, on: boolean) => void
}) {
  const users = useUsers()
  const tags = useTags(props.projectKey)
  const [more, setMore] = useState<Record<string, boolean>>({})
  // With no words and no filter, the options come from the project, with no counts.
  const optionsOf = (name: string): { value: string; label: string; count?: number }[] => {
    const f = props.facets.find((x) => x.name === name)
    if (props.active && f && f.options.length > 0) return f.options
    // No case matches: each option shows 0, so a filter can still be changed.
    const zero = props.active ? 0 : undefined
    if (name === 'status') return statusNames.map(([value, label]) => ({ value, label, count: zero }))
    if (name === 'priority') return Object.entries(priorityName).map(([value, label]) => ({ value, label, count: zero }))
    if (name === 'owner')
      return [...(users.data ?? []).filter((u) => !u.disabled).map((u) => ({ value: String(u.id), label: u.name, count: zero })), { value: 'none', label: 'No owner', count: zero }]
    return (tags.data ?? []).map((t) => ({ value: t, label: t, count: zero }))
  }
  // With no counts yet, the owners and the tags come from their own lists.
  const loadingOf = (name: string) =>
    !(props.active && props.facets.some((x) => x.name === name && x.options.length > 0)) &&
    ((name === 'owner' && users.isPending) || (name === 'tag' && tags.isPending))
  const kinds: [string, string, number][] = [
    ['all', 'All', props.counts.all],
    ['folders', 'Folders', props.counts.folders],
    ['cases', 'Cases', props.counts.cases],
  ]
  return (
    <aside aria-label="Filters" className="flex flex-col gap-3 px-4 py-5 text-[13px] lg:w-[280px]">
      <h2 className="text-sm font-semibold">Filter by</h2>
      <div role="radiogroup" aria-label="Kind of result" className="flex flex-col gap-0.5">
        {kinds.map(([value, name, n]) => {
          const on = props.kind === value
          // A filter of cases hides the folders, so "Folders" has nothing to show.
          const off = value === 'folders' && props.casesOnly
          return (
            <button
              key={value}
              type="button"
              role="radio"
              aria-checked={on}
              disabled={off}
              onClick={() => props.onKind(value)}
              className={cn(
                'relative flex h-8 items-center gap-2 rounded-[7px] px-2.5 text-left disabled:text-muted-foreground',
                on ? 'bg-accent font-semibold before:absolute before:top-1.5 before:bottom-1.5 before:-left-4 before:w-[3px] before:rounded-r before:bg-blue' : 'hover:bg-accent/60',
              )}
            >
              <span className="flex-1">{name}</span>
              {props.active && <span className="text-xs font-medium text-muted-foreground tabular-nums">{n}</span>}
            </button>
          )
        })}
      </div>
      <div className="h-px bg-border" />
      <div className="flex flex-col gap-1.5">
        <span className="text-xs font-semibold text-ink-soft">Folder</span>
        <Select value={props.folder || 'any'} onValueChange={(v) => props.onFolder(v === 'any' ? '' : v)}>
          <SelectTrigger aria-label="Folder" className="h-auto min-h-8 w-full py-1.5 text-left text-[13px] whitespace-normal [&>span]:line-clamp-2">
            <SelectValue />
          </SelectTrigger>
          <SelectContent className="max-h-80">
            <SelectItem value="any">Any folder</SelectItem>
            {props.folders.map((f) => (
              <SelectItem key={f.id} value={String(f.id)}>
                {folderPath(props.folders, f.id)}
              </SelectItem>
            ))}
            <SelectItem value="none">No folder</SelectItem>
          </SelectContent>
        </Select>
      </div>
      <div className="h-px bg-border" />
      <p className="text-xs leading-snug text-muted-foreground">For cases. A case filter hides the folders.</p>
      {groups.map(([name, title]) => {
        const options = optionsOf(name)
        const chosen = props.chosen(name)
        const shownOptions = more[name] ? options : options.slice(0, 5)
        return (
          <fieldset key={name} className="flex min-w-0 flex-col gap-0.5">
            <legend className="pb-1.5 text-xs font-semibold text-ink-soft">{title}</legend>
            {loadingOf(name) ? (
              <span aria-busy="true" aria-label={`Loading the ${title.toLowerCase()} options`} className="flex flex-col gap-2 px-1 py-1.5">
                <Bar className="w-28" />
                <Bar className="w-20" />
              </span>
            ) : (
              options.length === 0 && <span className="px-1 text-muted-foreground">None</span>
            )}
            {shownOptions.map((o) => (
              <label key={o.value} className="flex min-h-7 cursor-pointer items-center gap-2 px-1">
                <Checkbox checked={chosen.includes(o.value)} onCheckedChange={(on) => props.onToggle(name, o.value, on === true)} />
                <span className="min-w-0 flex-1 truncate" title={o.label}>
                  {o.label}
                </span>
                {o.count !== undefined && <span className="text-xs text-muted-foreground tabular-nums">{o.count}</span>}
              </label>
            ))}
            {options.length > 5 && (
              <button type="button" onClick={() => setMore({ ...more, [name]: !more[name] })} className="self-start rounded px-1 py-0.5 text-xs text-blue hover:underline">
                {more[name] ? 'Show less' : `Show ${options.length - 5} more`}
              </button>
            )}
          </fieldset>
        )
      })}
    </aside>
  )
}

/** One result: where it is, its title, then its details. */
function Result(props: {
  item: SearchItem
  projectKey: string
  folders: Folder[]
  words: string
  editable: boolean
  selected: boolean
  onSelect: (on: boolean) => void
}) {
  const { item, words } = props
  const key = props.projectKey
  const f = item.folder
  const c = item.case
  const where = f ? (f.parent_id !== null ? folderPath(props.folders, f.parent_id) : '') : c?.folder_id != null ? folderPath(props.folders, c.folder_id) : 'No folder'
  const to = f ? `/p/${key}/cases?folder=${f.id}` : `/p/${key}/cases/${c!.number}`
  return (
    <li className={cn('group relative flex items-start gap-2.5 border-b border-line-soft py-3.5 pr-6 pl-4 hover:bg-surface-soft', props.selected && 'bg-blue-soft/60')}>
      {/* The checkbox stays above the link area of the row. */}
      <span className="relative z-10 mt-[17px] flex h-[22px] w-5 shrink-0 items-center justify-center">
        {c && props.editable && (
          <Checkbox aria-label={`Select ${caseId(key, c.number)}`} checked={props.selected} onCheckedChange={(on) => props.onSelect(on === true)} />
        )}
      </span>
      {f ? (
        <FolderIcon role="img" aria-label="Folder" className="mt-[21px] size-[18px] shrink-0 text-muted-foreground" />
      ) : (
        <FileCheck2 role="img" aria-label="Test case" className="mt-[21px] size-[18px] shrink-0 text-muted-foreground" />
      )}
      <div className="flex min-w-0 flex-1 flex-col gap-[3px]">
        <span className="min-h-[17px] text-xs leading-snug text-muted-foreground">{where && <Highlight text={where} words={words} />}</span>
        <span className="flex items-baseline gap-2.5 text-[15px] leading-snug">
          {c && (
            <span className="inline-flex items-center gap-0.5">
              <span className="font-mono text-xs whitespace-nowrap text-muted-foreground">{caseId(key, c.number)}</span>
              {/* Above the stretched link area, like the checkbox. */}
              <CopyIdButton id={caseId(key, c.number)} className="relative z-10 -my-1 size-5 opacity-0 group-hover:opacity-100 focus-visible:opacity-100" />
            </span>
          )}
          {/* The title is the link; the stretched area makes the whole row open it. */}
          <Link to={to} className="font-medium text-foreground after:absolute after:inset-0 group-hover:underline focus-visible:underline">
            <Highlight text={f ? f.name : c!.title} words={words} />
          </Link>
        </span>
        {f?.description_match && (
          <span className="text-[13px] leading-snug text-ink-soft">
            <Highlight text={f.description} words={words} />
          </span>
        )}
        <span className="mt-[3px] flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
          {f ? (
            <span>
              {f.case_count} {f.case_count === 1 ? 'case' : 'cases'}
              {f.folder_count > 0 && ` · ${f.folder_count} ${f.folder_count === 1 ? 'folder' : 'folders'} inside`}
            </span>
          ) : (
            c && (
              <>
                <StatusPill c={c} />
                {c.quarantined && <Pill className="bg-purple-soft text-purple">Quarantined</Pill>}
                <span>{priorityName[c.priority]}</span>
                {c.owner && (
                  <>
                    <Dot />
                    <span className="flex items-center gap-1.5">
                      <Avatar name={c.owner.name} id={c.owner.id} />
                      {c.owner.name}
                    </span>
                  </>
                )}
                {c.tags.length > 0 && <Dot />}
                {c.tags.slice(0, 3).map((t) => (
                  <Tag key={t}>{t}</Tag>
                ))}
                {c.tags.length > 3 && <span title={c.tags.slice(3).join(', ')}>+{c.tags.length - 3}</span>}
                <Dot />
                <span>Updated {ago(c.updated_at)}</span>
              </>
            )
          )}
        </span>
      </div>
    </li>
  )
}

function Dot() {
  return <span aria-hidden className="size-[3px] rounded-full bg-muted-foreground/70" />
}

function ResultsSkeleton() {
  const widths = [58, 72, 46, 66, 52]
  return (
    <Late>
      <div aria-busy="true" aria-label="Loading the results" className="border-t">
        {widths.map((w, i) => (
          <div key={i} className="flex gap-3 border-b border-line-soft px-6 py-3.5">
            <Bar className="size-[18px] shrink-0 rounded" />
            <span className="flex flex-1 flex-col gap-2">
              <Bar className="h-2 w-2/5" />
              <Bar style={{ width: `${w}%` }} />
              <Bar className="h-2 w-[30%]" />
            </span>
          </div>
        ))}
      </div>
    </Late>
  )
}

