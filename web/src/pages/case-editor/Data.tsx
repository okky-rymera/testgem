import { Maximize2, Minimize2, MoreHorizontal, Sparkles, Trash2 } from 'lucide-react'
import { type CSSProperties, type FormEvent, type Ref, useContext, useId, useLayoutEffect, useRef, useState } from 'react'
import { Link } from 'react-router'
import { toast } from 'sonner'

import { errorText } from '@/api/client'
import { canManage, useDataSetActions, useDataSets, useDefinitions, useMe, useRowSuggestionActions, useRowSuggestions } from '@/api/hooks'
import type { DataRow, DataSet, Param, ParamType } from '@/api/types'
import { CopyId } from '@/components/CopyId'
import { RowGear, type RowTest } from '@/components/case-bits'
import { DragHandle, DropLine, MoveStatus } from '@/components/DragHandle'
import { Field } from '@/components/Field'
import { Bar, Late, SkeletonLines, SkeletonList } from '@/components/Loading'
import { MentionProvider } from '@/components/Mentions'
import { NameDialog } from '@/components/NameDialog'
import { AddLink } from '@/components/Preconditions'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { cn } from '@/lib/utils'
import { findMention, mentionsIn, paramKey, parseCSV, resultColor, resultName, rowId, showError } from '@/lib/helpers'
import { MentionContext, type MentionOption, mentionOptions } from '@/lib/mentions'
import { moveItem, useReorder } from '@/lib/reorder'

import { GrowText, IconButton } from './Steps'

const typeHelp: Record<string, string> = {
  text: 'Any value.',
  list: 'Each row picks one of the options, so values stay consistent.',
  secret: 'Masked for viewers and in the history. Never sent to the AI model.',
}

/**
 * The message for rows that mention a definition of the case or of a folder, or '' when they mention none. A data set
 * is for many cases, so it links to definitions of the project only: such a mention would lose its definition.
 */
function localMentions(rows: DataRow[], options: MentionOption[] | null) {
  const names = new Set<string>()
  for (const n of mentionsIn(rows.flatMap((r) => Object.values(r.values)).join('\n'))) {
    const d = findMention(n, options ?? [])?.def
    if (d && d.level !== 'project') names.add(`“${d.name}” (${d.level === 'case' ? 'this case' : `folder ${d.from}`})`)
  }
  if (names.size === 0) return ''
  return `A data set can mention only project definitions. The rows mention ${[...names].join(', ')}. Use a project definition, or remove the mention from the rows.`
}

export function DataEditor(props: {
  params: Param[]
  rows: DataRow[]
  usedInSteps: string[]
  readOnly: boolean
  onChange: (params: Param[], rows: DataRow[]) => void
  /** Opens the "add parameter" dialog with this name filled in. */
  addRequest: string | null
  onAddRequestDone: () => void
  /** A parameter got another name. The steps that use {from} must change too. */
  onRename?: (from: string, to: string) => void
  /** The last result of each data row, by the key of the row. */
  lastRun?: Record<string, { status: string; run: number }>
  /** The results of this case load for the first time: a row with no result yet is not "Not run". */
  lastRunLoading?: boolean
  projectKey?: string
  /** The number of a saved case: the table shows the ID of each row (CHK-TC12-2). */
  caseNumber?: number
  /**
   * The test of a row of an automated case, by the number of the row: null when no test covers the row, or
   * undefined for a row that the saved case does not have yet. Without it, the rows show no gear.
   */
  rowTest?: (row: number) => RowTest | undefined
  /** The address of the Automation tab at a test. */
  testHref?: (test: number) => string
  /** The data set that the case uses, or null. Without onDataSet the table has no data set actions. */
  dataSet?: { id: number; name: string } | null
  /** The case starts to use a data set, or (null) goes back to its own rows. */
  onDataSet?: (set: DataSet | null) => void
  /** "Fill with AI" for a saved case. unsaved: the case has changes that the AI cannot see yet. */
  fill?: { number: number; unsaved: boolean }
  /** Adds a row that the AI suggests, on the newest test data, when the server answers. Without it, the suggestions do not show. */
  onAddRow?: (values: Record<string, string>) => void
  /** The editor fills a large popup: the table takes the free height and scrolls inside it. */
  large?: boolean
}) {
  const { params, rows, onChange } = props
  const linked = props.dataSet != null
  // The rows of a data set change in the data set, not in the case.
  const readOnly = props.readOnly || linked
  const canLink = !props.readOnly && props.onDataSet !== undefined && props.projectKey !== undefined
  const [setDialog, setSetDialog] = useState<'pick' | 'make' | 'edit' | null>(null)
  const sets = useDataSetActions(props.projectKey ?? '')
  // The definitions that the case can mention, for the check before "Make reusable".
  const mentions = useContext(MentionContext)
  const [adding, setAdding] = useState(false)
  const [editing, setEditing] = useState<Param | null>(null)
  const fileInput = useRef<HTMLInputElement>(null)
  const showLast = props.lastRun !== undefined && rows.some((r) => r.row_key !== '')
  // The ID of each row, for its tag in test code. A row gets its number when the case is saved.
  const showId = props.caseNumber !== undefined && props.projectKey !== undefined
  // The first cell of a row: its ID (a click copies it), "New" until the save, or its place where rows have no ID.
  const rowLabel = (row: DataRow, r: number) =>
    !showId ? (
      r + 1
    ) : row.number > 0 ? (
      <span className="inline-flex items-center gap-0.5 whitespace-nowrap">
        <RowAutomation id={rowId(props.projectKey ?? '', props.caseNumber ?? 0, row.number)} test={props.rowTest?.(row.number)} href={props.testHref} />
        <CopyId id={rowId(props.projectKey ?? '', props.caseNumber ?? 0, row.number)} hint={false} />
      </span>
    ) : (
      <span className="px-2 text-xs" title="The row gets its ID when you save the case.">
        New
      </span>
    )
  // The results of the case load for the first time: a row with no result yet is not "Not run".

  // The columns and the rows take a new order by the handle of each. A row keeps its key, so its last result goes with it.
  const columns = useReorder({
    count: params.length,
    disabled: readOnly,
    axis: 'x',
    name: (i) => `the column ${params[i].key}`,
    onMove: (from, to) => onChange(moveItem(params, from, to), rows),
    live: true,
  })
  // The columns in the order to show: while a column is dragged, at its new place.
  const shown = columns.view(params)
  // The name of the anchor of each header cell: the handle of the column sits on it. A page can have two tables.
  const anchorBase = '--col-' + useId().replace(/[^a-zA-Z0-9]/g, '')
  // The handle of a column sits over the part of its header cell that shows, inside the table box: a column that the
  // box cuts (a wide table that scrolls, or the "#" column over it) would put it outside the table. Placed again on
  // each scroll of the box and each change of size of the box or of a header cell.
  const tableBox = useRef<HTMLDivElement>(null)
  const columnKeys = shown.map((p) => p.key).join('\n')
  useLayoutEffect(() => {
    const box = tableBox.current
    if (!box || !columns.on) return
    const place = () => placeGrips(box)
    const sizes = new ResizeObserver(place)
    sizes.observe(box)
    box.querySelectorAll('thead th').forEach((th) => sizes.observe(th))
    box.addEventListener('scroll', place, { passive: true })
    return () => {
      sizes.disconnect()
      box.removeEventListener('scroll', place)
    }
  }, [columnKeys, columns.on])
  const rowOrder = useReorder({
    count: rows.length,
    disabled: readOnly,
    name: (i) => `row ${i + 1}`,
    onMove: (from, to) => onChange(params, moveItem(rows, from, to)),
  })
  const rowGrips = !readOnly && rows.length > 1

  /** Saves the "edit parameter" dialog: another name, another type, or other options. */
  function changeParam(old: Param, p: Param) {
    onChange(
      params.map((x) => (x.key === old.key ? p : x)),
      rows.map((row) => {
        const values = { ...row.values }
        let v = values[old.key] ?? ''
        // The values of a secret do not become readable text. A list keeps only its options.
        if (old.type === 'secret' && p.type !== 'secret') v = ''
        if (p.type === 'list' && !p.options.includes(v)) v = ''
        delete values[old.key]
        if (v !== '') values[p.key] = v
        return { ...row, values }
      }),
    )
    if (p.key !== old.key) props.onRename?.(old.key, p.key)
  }

  /** Adds the lines of a CSV file as rows. The first line holds the parameter names. */
  async function importCSV(file: File) {
    const lines = parseCSV(await file.text())
    const names = (lines[0] ?? []).map(paramKey)
    if (lines.length < 2 || names.every((n) => n === '')) {
      showError('The file needs one line with the parameter names, and one line or more with values.')
      return
    }
    if (new Set(names.filter(Boolean)).size !== names.filter(Boolean).length) {
      showError('The first line has the same parameter name two times.')
      return
    }
    const added: Param[] = names.filter((n) => n !== '' && !params.some((p) => p.key === n)).map((key) => ({ key, type: 'text', options: [] }))
    const all = [...params, ...added]
    let dropped = 0
    const newRows: DataRow[] = lines.slice(1).map((cells) => {
      const values: Record<string, string> = {}
      names.forEach((name, i) => {
        const p = all.find((x) => x.key === name)
        let v = (cells[i] ?? '').trim()
        // A secret is a one-line masked field, so a new line becomes a space.
        if (p?.type === 'secret') v = v.replace(/\s*\r?\n\s*/g, ' ')
        if (!p || v === '') return
        if (p.type === 'list' && !p.options.includes(v)) dropped++
        else values[name] = v
      })
      return { row_key: '', number: 0, values }
    })
    onChange(all, [...rows, ...newRows])
    const parts = [`${newRows.length} ${newRows.length === 1 ? 'row' : 'rows'}`]
    if (added.length > 0) parts.push(`${added.length} ${added.length === 1 ? 'parameter' : 'parameters'}`)
    toast.success(`Added ${parts.join(' and ')}. Save the case to keep them.`)
    if (dropped > 0) toast.warning(`${dropped} ${dropped === 1 ? 'value is' : 'values are'} not an option of a list parameter, and stayed empty.`)
  }
  const dialogOpen = adding || props.addRequest !== null

  const setCell = (r: number, key: string, value: string) =>
    onChange(
      params,
      rows.map((row, i) => (i === r ? { ...row, values: { ...row.values, [key]: value } } : row)),
    )

  return (
    <div className={cn('flex flex-col gap-3', props.large && 'min-h-0 flex-1')}>
      {linked && (
        <div role="status" className="flex flex-wrap items-center gap-2 rounded-lg border border-blue-line bg-blue-faint px-3 py-2 text-[13px] text-blue-dark">
          <span className="flex-1">
            This case uses the data set <b className="font-semibold">{props.dataSet?.name}</b>. A change to the data set changes each case that uses it.
          </span>
          {canLink && (
            <>
              <Button type="button" variant="outline" size="sm" onClick={() => setSetDialog('edit')}>
                Edit data set
              </Button>
              <Button type="button" variant="outline" size="sm" onClick={() => props.onDataSet?.(null)}>
                Use own rows
              </Button>
            </>
          )}
        </div>
      )}
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="text-[13px] text-muted-foreground">
          {params.length === 0
            ? 'No test data. The case runs one time.'
            : `${params.length} ${params.length === 1 ? 'parameter' : 'parameters'} · ${rows.length} ${rows.length === 1 ? 'row' : 'rows'} · the case runs once per row`}
        </p>
        {!readOnly && (
          <div className="flex flex-wrap gap-2">
            <Button type="button" variant="outline" size="sm" onClick={() => setAdding(true)}>
              Add parameter
            </Button>
            <Button type="button" variant="outline" size="sm" onClick={() => fileInput.current?.click()}>
              Import CSV
            </Button>
            {props.fill && !linked && props.projectKey && params.some((p) => p.type !== 'secret') && (
              <FillButton projectKey={props.projectKey} number={props.fill.number} unsaved={props.fill.unsaved} />
            )}
            {canLink && params.length > 0 && (
              <Button type="button" variant="outline" size="sm" onClick={() => setSetDialog('make')}>
                Make reusable
              </Button>
            )}
            {canLink && (
              <Button type="button" variant="outline" size="sm" onClick={() => setSetDialog('pick')}>
                Use a data set
              </Button>
            )}
            <input
              ref={fileInput}
              type="file"
              accept=".csv,text/csv"
              aria-label="CSV file with data rows"
              className="sr-only"
              tabIndex={-1}
              onChange={(e) => {
                const file = e.target.files?.[0]
                e.target.value = '' // the same file can be chosen again
                if (file) void importCSV(file)
              }}
            />
          </div>
        )}
      </div>

      {params.length > 0 && (
        // The table scrolls both ways inside its box. The header row and the "#" column stay in place.
        // The handle of a column reaches 8 px above the table: 8 px more room keeps 12 px between it and the buttons.
        <div
          ref={tableBox}
          {...columns.listProps}
          // The scroll padding is the width of the "#" column: a cell that comes into view is not under it.
          className={cn(
            'overflow-auto rounded-xl border bg-card',
            rowGrips ? 'scroll-pl-16' : 'scroll-pl-11',
            props.large ? 'min-h-40' : 'max-h-[70vh]',
            columns.on && 'mt-2',
          )}
        >
          <table className="w-full min-w-max border-collapse text-sm">
            <thead>
              <tr className="text-left text-xs text-muted-foreground">
                {/* The ID of each row (its text lines up with the header: the copy button has its own padding), or its place
                    where the rows have no ID: a case that is not saved yet, a data set. w-px with no wrap: the column is as
                    wide as its longest ID, and the other columns get the rest. */}
                <th
                  className={cn(
                    headCell,
                    'left-0 z-20 py-2.5 font-semibold whitespace-nowrap',
                    showId ? (rowGrips ? 'w-px pr-3 pl-11' : 'w-px pr-3 pl-5') : rowGrips ? 'w-16 pr-3 pl-9' : 'w-11 px-3',
                  )}
                >
                  {showId ? 'ID' : '#'}
                </th>
                {shown.map((p, i) => (
                  <th
                    key={p.key}
                    {...columns.itemProps(i)}
                    style={{ anchorName: `${anchorBase}-${i}` } as CSSProperties}
                    // A handle that gets the keyboard focus brings its column into view: the handle is outside the cell.
                    onFocus={(e) => {
                      if (e.target.closest('.col-grip')) e.currentTarget.scrollIntoView({ block: 'nearest', inline: 'nearest' })
                    }}
                    // The name starts where the values of the column start: the cell (6 px), the field (10 px) and its border (1 px).
                    className={cn(headCell, 'group/col py-2 pl-[17px] font-semibold', readOnly ? 'pr-3' : 'pr-1.5', columns.dragging === i && 'opacity-50')}
                  >
                    {/* The handle sits on the top edge of the table, above the name (col-grip in index.css), so the name keeps its place. */}
                    {columns.on && (
                      <DragHandle
                        reorder={columns}
                        index={i}
                        label={`Move the column ${p.key}`}
                        style={{ positionAnchor: `${anchorBase}-${i}` } as CSSProperties}
                        className={cn(
                          'col-grip opacity-0 group-hover/col:opacity-100 group-has-[:focus-visible]/col:opacity-100 has-[[aria-expanded=true]]:opacity-100 [@media(hover:none)]:opacity-100',
                          columns.dragging !== null && 'opacity-0 group-hover/col:opacity-0',
                        )}
                      />
                    )}
                    <span className="flex items-center gap-1.5">
                      <span className="font-mono text-foreground">{p.key}</span>
                      {p.type !== 'text' && <span className="rounded bg-accent px-1.5 py-px text-[10px] font-medium">{p.type}</span>}
                      {!props.usedInSteps.includes(p.key) && (
                        <span title="No step uses this parameter yet." className="rounded bg-amber-soft px-1.5 py-px text-[10px] font-medium text-amber">
                          not used
                        </span>
                      )}
                      {/* At the right end of the cell. It shows on hover and focus (always on a touch screen), and keeps its room. */}
                      {!readOnly && (
                        <DropdownMenu>
                          <DropdownMenuTrigger asChild>
                            <button
                              type="button"
                              aria-label={`Options for ${p.key}`}
                              title={`Options for ${p.key}: rename, change type, delete`}
                              className="ml-auto flex size-7 shrink-0 items-center justify-center rounded-md opacity-0 group-hover/col:opacity-100 group-has-[:focus-visible]/col:opacity-100 hover:bg-accent hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none data-[state=open]:opacity-100 [@media(hover:none)]:opacity-100 [&_svg]:size-3.5"
                            >
                              <MoreHorizontal aria-hidden />
                            </button>
                          </DropdownMenuTrigger>
                          <DropdownMenuContent align="start">
                            <DropdownMenuItem onSelect={() => setEditing(p)}>Rename or change type</DropdownMenuItem>
                            <DropdownMenuItem
                              variant="destructive"
                              onSelect={() => {
                                if (!confirm(`Delete the parameter "${p.key}" and its values in all rows?`)) return
                                onChange(
                                  params.filter((x) => x.key !== p.key),
                                  rows.map((row) => {
                                    const values = { ...row.values }
                                    delete values[p.key]
                                    return { ...row, values }
                                  }),
                                )
                              }}
                            >
                              Delete parameter
                            </DropdownMenuItem>
                          </DropdownMenuContent>
                        </DropdownMenu>
                      )}
                    </span>
                  </th>
                ))}
                {showLast && <th className={cn(headCell, 'px-3 py-2.5 font-semibold')}>Last run</th>}
                <th className={cn(headCell, 'w-10')} />
              </tr>
            </thead>
            <tbody>
              {rows.length === 0 && (
                <tr>
                  <td colSpan={params.length + 2 + (showLast ? 1 : 0)} className="px-3 py-5 text-center text-muted-foreground">
                    No rows yet. Add a row to give the parameters values.
                  </td>
                </tr>
              )}
              {rows.map((row, r) => (
                <tr
                  key={r}
                  {...rowOrder.itemProps(r)}
                  className={cn('group/row relative border-b border-line-soft last:border-b-0', rowOrder.dragging === r && 'opacity-50')}
                >
                  {rowGrips ? (
                    <td className={cn(firstCell, 'pr-3 pl-1 align-top text-[13px] whitespace-nowrap text-muted-foreground', showId ? 'pt-2' : 'pt-1.5')}>
                      <span className="flex items-center gap-1">
                        <DragHandle
                          reorder={rowOrder}
                          index={r}
                          label={`Move row ${r + 1}`}
                          className="opacity-0 group-hover/row:opacity-100 group-has-[:focus-visible]/row:opacity-100 [@media(hover:none)]:opacity-100"
                        />
                        {rowLabel(row, r)}
                      </span>
                    </td>
                  ) : (
                    <td className={cn(firstCell, 'px-3 align-top text-[13px] whitespace-nowrap text-muted-foreground', showId ? 'pt-[11px]' : 'pt-3')}>
                      {rowLabel(row, r)}
                    </td>
                  )}
                  {shown.map((p, c) => (
                    <td key={p.key} className={cn('p-1.5 align-top', columns.dragging === c && 'opacity-50')}>
                      {p.type === 'list' ? (
                        <Select value={row.values[p.key] || undefined} disabled={readOnly} onValueChange={(v) => setCell(r, p.key, v)}>
                          <SelectTrigger size="sm" aria-label={`Row ${r + 1} ${p.key}`} className="min-w-32">
                            <SelectValue placeholder="Choose…" />
                          </SelectTrigger>
                          <SelectContent>
                            {p.options.map((o) => (
                              <SelectItem key={o} value={o}>
                                {o}
                              </SelectItem>
                            ))}
                          </SelectContent>
                        </Select>
                      ) : p.type === 'secret' ? (
                        <Input
                          aria-label={`Row ${r + 1} ${p.key}`}
                          type="password"
                          autoComplete="off"
                          placeholder="Add value"
                          className="h-8 min-w-32 border-transparent shadow-none hover:border-border"
                          value={row.values[p.key] ?? ''}
                          disabled={readOnly}
                          onChange={(e) => setCell(r, p.key, e.target.value)}
                        />
                      ) : (
                        <GrowText
                          aria-label={`Row ${r + 1} ${p.key}`}
                          autoComplete="off"
                          placeholder="Add value"
                          className="block min-h-8 min-w-32 py-1.5"
                          value={row.values[p.key] ?? ''}
                          disabled={readOnly}
                          onChange={(e) => setCell(r, p.key, e.target.value)}
                        />
                      )}
                    </td>
                  ))}
                  {showLast && (
                    <td className="px-3 pt-3 align-top text-[13px] whitespace-nowrap">
                      <LastRun last={props.lastRun?.[row.row_key]} loading={props.lastRunLoading ?? false} projectKey={props.projectKey ?? ''} row={r + 1} />
                    </td>
                  )}
                  <td className="pt-1.5 pr-2 align-top text-muted-foreground">
                    {/* Not in the sticky "#" cell: a sticky cell holds the line, and it must go across the row. */}
                    {rowGrips && <DropLine at={rowOrder.lineAt(r)} />}
                    {!readOnly && (
                      <IconButton label={`Delete row ${r + 1}`} onClick={() => onChange(params, rows.filter((_, i) => i !== r))}>
                        <Trash2 />
                      </IconButton>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          <MoveStatus text={columns.liveText} />
          <MoveStatus text={rowOrder.liveText} />
        </div>
      )}

      {params.length > 0 && !readOnly && (
        <div>
          <Button type="button" variant="outline" size="sm" onClick={() => onChange(params, [...rows, { row_key: '', number: 0, values: {} }])}>
            + Add row
          </Button>
        </div>
      )}

      {props.fill && props.onAddRow && !linked && !readOnly && props.projectKey && (
        <SuggestedRows projectKey={props.projectKey} number={props.fill.number} params={params} onAdd={props.onAddRow} />
      )}

      {dialogOpen && (
        <AddParam
          taken={params.map((p) => p.key)}
          initial={props.addRequest ?? ''}
          onClose={() => {
            setAdding(false)
            props.onAddRequestDone()
          }}
          onAdd={(p) => onChange([...params, p], rows)}
        />
      )}
      {setDialog === 'make' && (
        <NameDialog
          title="Make this test data reusable"
          label="Name of the data set"
          action="Make data set"
          onClose={() => setSetDialog(null)}
          onSubmit={async (name) => {
            const local = localMentions(rows, mentions)
            if (local) throw new Error(local)
            props.onDataSet?.(await sets.create.mutateAsync({ name, params, rows }))
          }}
        />
      )}
      {setDialog === 'pick' && (
        <PickDataSet
          projectKey={props.projectKey ?? ''}
          replaces={params.length > 0}
          onPick={(d) => props.onDataSet?.(d)}
          onClose={() => setSetDialog(null)}
        />
      )}
      {setDialog === 'edit' && props.dataSet && (
        <EditDataSet projectKey={props.projectKey ?? ''} id={props.dataSet.id} onSaved={(d) => props.onDataSet?.(d)} onClose={() => setSetDialog(null)} />
      )}
      {editing && (
        <AddParam
          taken={params.filter((p) => p.key !== editing.key).map((p) => p.key)}
          initial={editing.key}
          edit={editing}
          onClose={() => setEditing(null)}
          onAdd={(p) => changeParam(editing, p)}
        />
      )}
    </div>
  )
}

// A cell of the header row: it stays at the top while the table scrolls. The line below it is a shadow, because the
// border of the row does not move with a sticky cell.
/**
 * Puts the handle of each column of the table in the box over the middle of the part of its header cell that shows:
 * right of the "#" column and inside the box. When that part is narrower than the handle, the handle stays inside the
 * box at its edge. The shift goes in the CSS variable --grip-shift of the handle (col-grip in index.css).
 */
function placeGrips(box: HTMLElement) {
  const cells = box.querySelectorAll<HTMLElement>('thead th')
  if (cells.length === 0) return
  const view = box.getBoundingClientRect()
  const left = Math.max(cells[0].getBoundingClientRect().right, view.left + box.clientLeft)
  const right = view.left + box.clientLeft + box.clientWidth
  cells.forEach((th) => {
    const grip = th.querySelector<HTMLElement>('.col-grip')
    if (!grip) return
    const cell = th.getBoundingClientRect()
    const half = grip.offsetWidth / 2
    const shown = (Math.max(cell.left, left) + Math.min(cell.right, right)) / 2
    const center = Math.min(Math.max(shown, left + half), right - half)
    grip.style.setProperty('--grip-shift', `${Math.round(center - (cell.left + cell.width / 2))}px`)
  })
}

const headCell = 'sticky top-0 z-10 bg-surface-soft shadow-[inset_0_-1px_0_var(--border)]'
// A "#" cell of a row: it stays at the left while the table scrolls. It needs a background, so no text shows through.
const firstCell = 'sticky left-0 z-[1] bg-card'

/** "Expand" opens the test data in a large view; "Shrink" makes it small again. */
/**
 * The gear before the ID of a row of an automated case: blue with a check, a link to the test of the row; or gray
 * with an X when no test covers the row; or amber when more than one test does. Nothing for a row that the saved case does not have yet.
 */
function RowAutomation({ id, test, href }: { id: string; test: RowTest | undefined; href?: (test: number) => string }) {
  if (test === undefined) return null
  if (test === 'unknown')
    return (
      <span role="img" aria-label={`${id}: not known yet if a test covers it`} title="Known after the next CI run" className="inline-flex size-6 shrink-0 items-center justify-center">
        <RowGear unknown />
      </span>
    )
  if (test === null)
    return (
      <span role="img" aria-label={`${id} is not automated`} title="Not automated" className="inline-flex size-6 shrink-0 items-center justify-center">
        <RowGear automated={false} />
      </span>
    )
  return (
    <Link
      to={href?.(test.id) ?? '?tab=code'}
      aria-label={test.count > 1 ? `${id} has ${test.count} tests. Open its tests` : `${id} is automated. Open its test`}
      title={test.count > 1 ? `${test.count} tests: a row must have one` : 'Automated'}
      className="inline-flex size-6 shrink-0 items-center justify-center rounded-md outline-none hover:bg-blue-soft focus-visible:ring-2 focus-visible:ring-ring"
    >
      <RowGear automated clash={test.count > 1} />
    </Link>
  )
}

export function ExpandButton(props: { ref?: Ref<HTMLButtonElement>; open: boolean; onClick: () => void }) {
  const Icon = props.open ? Minimize2 : Maximize2
  return (
    <AddLink ref={props.ref} icon={Icon} label={props.open ? 'Shrink the test data' : 'Expand the test data'} onClick={props.onClick}>
      {props.open ? 'Shrink' : 'Expand'}
    </AddLink>
  )
}

/** Asks the AI for data rows. The rows show below the table when the AI is done. */
function FillButton(props: { projectKey: string; number: number; unsaved: boolean }) {
  const { ask } = useRowSuggestionActions(props.projectKey, props.number)
  const waiting = useRowSuggestions(props.projectKey, props.number).data?.waiting ?? false
  return (
    <Button
      type="button"
      variant="outline"
      size="sm"
      className="border-blue-line bg-blue-soft text-blue-dark hover:bg-blue-soft-hover hover:text-blue-dark"
      disabled={props.unsaved || waiting}
      loading={ask.isPending}
      title={props.unsaved ? 'Save the case first. The AI reads the saved case.' : 'The AI reads the steps and the rows of this case, without the secret values, and suggests new rows.'}
      // The large view of the test data can close during the request, and take this button away: the message must still show.
      onClick={() =>
        ask
          .mutateAsync()
          .then((q) => toast.success(q.message))
          .catch(showError)
      }
    >
      <Sparkles aria-hidden /> {waiting ? 'The AI looks for rows…' : 'Fill with AI'}
    </Button>
  )
}

/** The rows that the AI suggests. A row goes into the case only when the person adds it, and saves the case. */
function SuggestedRows(props: { projectKey: string; number: number; params: Param[]; onAdd: (values: Record<string, string>) => void }) {
  const list = useRowSuggestions(props.projectKey, props.number)
  const { decide } = useRowSuggestionActions(props.projectKey, props.number)
  const rows = list.data?.rows ?? []
  if (rows.length === 0) return null
  const shown = props.params.filter((p) => p.type !== 'secret')
  // One request at a time: each answer is the whole list, so two at once could bring back a decided row.
  // The clicked button shows the spinner; the others wait.
  const busy = decide.isPending ? decide.variables : undefined
  const failed = decide.isError ? decide.variables?.id : undefined
  return (
    <section aria-label="Rows that the AI suggests" className="flex flex-col gap-2 rounded-xl border border-blue-line bg-blue-faint p-3">
      <div className="flex flex-wrap items-center gap-2 text-[13px] text-blue-dark">
        <Sparkles className="size-4" aria-hidden />
        <b className="font-semibold">The AI suggests {rows.length === 1 ? 'this row' : 'these rows'}</b>
        <span>Nothing is saved until you add a row and save the case.</span>
      </div>
      <ul className="flex flex-col gap-2">
        {rows.map((row) => {
          const text = shown.map((p) => `${p.key}: ${row.values[p.key] ?? '—'}`).join(' · ')
          return (
            <li key={row.id} className="flex flex-wrap items-center gap-2 rounded-lg border bg-card px-3 py-2 text-sm">
              <span className="flex min-w-0 flex-1 flex-col">
                <span className="font-medium whitespace-pre-line">{text}</span>
                {row.why && <span className="text-[13px] text-muted-foreground">{row.why}</span>}
              </span>
              <Button
                type="button"
                size="sm"
                aria-label={`Add the row ${text}`}
                loading={busy?.id === row.id && busy.status === 'added'}
                disabled={busy !== undefined && !(busy.id === row.id && busy.status === 'added')}
                onClick={() =>
                  // The parent checks the values against the parameters as they are when the server answers.
                  decide
                    .mutateAsync({ id: row.id, status: 'added' })
                    .then(() => props.onAdd(row.values))
                    .catch(() => {}) // the row shows the error
                }
              >
                Add row
              </Button>
              <Button
                type="button"
                variant="outline"
                size="sm"
                aria-label={`Dismiss the row ${text}`}
                loading={busy?.id === row.id && busy.status === 'dismissed'}
                disabled={busy !== undefined && !(busy.id === row.id && busy.status === 'dismissed')}
                onClick={() => decide.mutate({ id: row.id, status: 'dismissed' })}
              >
                Dismiss
              </Button>
              {failed === row.id && (
                <p role="alert" className="basis-full text-[13px] text-red">
                  {errorText(decide.error)}
                </p>
              )}
            </li>
          )
        })}
      </ul>
    </section>
  )
}

/** The list of the data sets of the project, to choose one for the case. */
function PickDataSet(props: { projectKey: string; replaces: boolean; onPick: (d: DataSet) => void; onClose: () => void }) {
  const me = useMe()
  const list = useDataSets(props.projectKey)
  return (
    <Dialog open onOpenChange={(open) => !open && props.onClose()}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Use a data set</DialogTitle>
          <DialogDescription>
            A data set is test data that more than one case uses.{props.replaces && ' The data set replaces the test data that this case has now.'}
          </DialogDescription>
        </DialogHeader>
        {list.data?.length === 0 && (
          <p className="text-sm text-muted-foreground">This project has no data sets yet. Add parameters and rows to a case, then select "Make reusable".</p>
        )}
        {list.isPending && <SkeletonList rows={3} row="py-4" className="gap-2" label="Loading the data sets" />}
        <ul aria-label="Data sets" className="flex max-h-80 flex-col gap-2 overflow-y-auto">
          {list.data?.map((d) => (
            <DataSetRow
              key={d.id}
              projectKey={props.projectKey}
              set={d}
              canDelete={canManage(me) && d.used_in === 0}
              onUse={() => {
                props.onPick(d)
                props.onClose()
              }}
            />
          ))}
        </ul>
        {list.isError && <p className="text-[13px] text-red">{errorText(list.error)}</p>}
        <DialogFooter>
          <Button type="button" variant="outline" onClick={props.onClose}>
            Cancel
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

/** One data set in the list of the picker. Delete has its own request, so its spinner and its error stay on this row. */
function DataSetRow(props: { projectKey: string; set: DataSet; canDelete: boolean; onUse: () => void }) {
  const d = props.set
  const { remove } = useDataSetActions(props.projectKey)
  return (
    <li className="flex flex-wrap items-center gap-2 rounded-lg border px-3 py-2 text-sm">
      <span className="flex min-w-0 flex-1 flex-col">
        <span className="truncate font-medium">{d.name}</span>
        <span className="text-xs text-muted-foreground">
          {d.params.map((p) => p.key).join(', ')} · {d.rows.length} {d.rows.length === 1 ? 'row' : 'rows'} · used in {d.used_in}{' '}
          {d.used_in === 1 ? 'case' : 'cases'}
        </span>
      </span>
      {props.canDelete && (
        <Button
          type="button"
          variant="ghost"
          size="sm"
          aria-label={`Delete the data set ${d.name}`}
          loading={remove.isPending}
          onClick={() => {
            if (confirm(`Delete the data set "${d.name}"? No case uses it.`)) remove.mutate(d.id)
          }}
        >
          Delete
        </Button>
      )}
      <Button type="button" variant="outline" size="sm" aria-label={`Use the data set ${d.name}`} disabled={remove.isPending} onClick={props.onUse}>
        Use
      </Button>
      {remove.isError && (
        <p role="alert" className="basis-full text-[13px] text-red">
          {errorText(remove.error)}
        </p>
      )}
    </li>
  )
}

/** Changes the name, the parameters and the rows of a data set. The save is at once, for all cases that use it. */
function EditDataSet(props: { projectKey: string; id: number; onSaved: (d: DataSet) => void; onClose: () => void }) {
  const list = useDataSets(props.projectKey)
  // The form starts from the newest state of the data set, not from a list that the browser kept.
  const found = list.isFetching ? undefined : list.data?.find((d) => d.id === props.id)
  if (!found)
    return (
      <Dialog open onOpenChange={(open) => !open && props.onClose()}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Edit data set</DialogTitle>
            <DialogDescription className={list.isError ? 'text-red' : 'sr-only'}>{list.isError ? errorText(list.error) : 'The data set loads.'}</DialogDescription>
          </DialogHeader>
          {!list.isError && <SkeletonLines lines={4} label="Loading the data set" />}
        </DialogContent>
      </Dialog>
    )
  return <EditDataSetForm {...props} start={found} />
}

function EditDataSetForm(props: { projectKey: string; start: DataSet; onSaved: (d: DataSet) => void; onClose: () => void }) {
  const { save } = useDataSetActions(props.projectKey)
  const [name, setName] = useState(props.start.name)
  const [params, setParams] = useState(props.start.params)
  const [rows, setRows] = useState(props.start.rows)
  // The dialog grows to nearly the whole screen, for a wide table.
  const [big, setBig] = useState(false)
  const others = props.start.used_in - 1
  // A data set is for many cases: its rows mention the definitions of the project only.
  const defs = useDefinitions(props.projectKey)
  return (
    <MentionProvider options={mentionOptions([], defs.data)} ready={defs.data !== undefined}>
      <Dialog open onOpenChange={(open) => !open && props.onClose()}>
        <DialogContent className={big ? 'flex h-[90vh] w-[95vw] max-w-none flex-col sm:max-w-none' : 'sm:max-w-3xl'}>
          <DialogHeader>
            <div className="flex items-center gap-3 pr-8">
              <DialogTitle>Edit data set</DialogTitle>
              {/* "Shrink" stays when the last parameter is deleted in the large window. */}
              {(big || params.length > 0) && (
                <div className="ml-auto">
                  <ExpandButton open={big} onClick={() => setBig((b) => !b)} />
                </div>
              )}
            </div>
            <DialogDescription>
              {others > 0
                ? `${others} other ${others === 1 ? 'case uses' : 'cases use'} this data set. They change too. An open run keeps the rows that it started with.`
                : 'Only this case uses the data set now.'}
            </DialogDescription>
          </DialogHeader>
          <Field id="data-set-name" label="Name of the data set">
            <Input id="data-set-name" value={name} onChange={(e) => setName(e.target.value)} />
          </Field>
          <DataEditor
            params={params}
            rows={rows}
            usedInSteps={params.map((p) => p.key)}
            readOnly={false}
            onChange={(p, r) => {
              setParams(p)
              setRows(r)
            }}
            addRequest={null}
            onAddRequestDone={() => {}}
            large={big}
          />
          {save.isError && (
            <p role="alert" className="text-[13px] text-red">
              {errorText(save.error)}
            </p>
          )}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={props.onClose}>
              Cancel
            </Button>
            <Button
              type="button"
              disabled={name.trim() === '' || params.length === 0}
              loading={save.isPending}
              onClick={() =>
                save.mutate(
                  { id: props.start.id, name, params, rows },
                  {
                    onSuccess: (d) => {
                      toast.success(`Saved the data set ${d.name}`)
                      props.onSaved(d)
                      props.onClose()
                    },
                  },
                )
              }
            >
              Save data set
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </MentionProvider>
  )
}

/** The last result of one data row, with a link to its run. */
function LastRun(props: { last?: { status: string; run: number }; loading: boolean; projectKey: string; row: number }) {
  if (!props.last && props.loading)
    return (
      <Late>
        <span aria-busy="true" aria-label={`Row ${props.row} last run: loading`} className="flex h-5 items-center">
          <Bar className="w-14" />
        </span>
      </Late>
    )
  if (!props.last) return <span className="text-muted-foreground">Not run</span>
  return (
    <Link to={`/p/${props.projectKey}/runs/${props.last.run}`} aria-label={`Row ${props.row} last run: ${resultName[props.last.status]} in RUN-${props.last.run}`} className="flex items-center gap-1.5 hover:underline">
      <span className={cn('size-2 rounded-full', resultColor[props.last.status])} />
      {resultName[props.last.status]}
    </Link>
  )
}

/** The dialog for a new parameter. With "edit" it changes a parameter that exists. */
function AddParam(props: { taken: string[]; initial: string; edit?: Param; onAdd: (p: Param) => void; onClose: () => void }) {
  const [name, setName] = useState(props.initial)
  const [type, setType] = useState<ParamType>(props.edit?.type ?? 'text')
  const [options, setOptions] = useState(props.edit?.options.join(', ') ?? '')

  const key = paramKey(name)
  const opts = options.split(',').map((o) => o.trim()).filter(Boolean)
  const error = props.taken.includes(key) ? `The parameter "${key}" exists already.` : undefined
  const ok = key !== '' && !error && (type !== 'list' || opts.length > 0)

  function submit(e: FormEvent) {
    e.preventDefault()
    e.stopPropagation() // this form is inside the form of the case
    props.onAdd({ key, type, options: type === 'list' ? opts : [] })
    props.onClose()
  }

  return (
    <Dialog open onOpenChange={(open) => !open && props.onClose()}>
      <DialogContent className="sm:max-w-md">
        <form onSubmit={submit} className="flex flex-col gap-4">
          <DialogHeader>
            <DialogTitle>{props.edit ? `Change the parameter ${props.edit.key}` : 'Add parameter'}</DialogTitle>
            <DialogDescription>
              {props.edit
                ? 'A new name also changes the steps of this case that use the parameter.'
                : 'A parameter is one column of test data. The case runs once for each row.'}
            </DialogDescription>
          </DialogHeader>
          <Field
            id="param-name"
            label="Parameter name"
            error={error}
            hint={key && <>Use it in a step as <span className="font-mono">{`{${key}}`}</span>.</>}
          >
            <Input id="param-name" value={name} onChange={(e) => setName(e.target.value)} placeholder="card type" autoFocus />
          </Field>
          <Field id="param-type" label="Type" hint={typeHelp[type]}>
            <Select value={type} onValueChange={(v) => setType(v as ParamType)}>
              <SelectTrigger id="param-type" className="w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="text">Text</SelectItem>
                <SelectItem value="list">List</SelectItem>
                <SelectItem value="secret">Secret</SelectItem>
              </SelectContent>
            </Select>
          </Field>
          {props.edit?.type === 'secret' && type !== 'secret' && (
            <p role="status" className="rounded-lg bg-amber-soft px-3 py-2 text-[13px] text-amber">
              The secret values of this parameter are removed. Type the values again after the change.
            </p>
          )}
          {props.edit && props.edit.type !== 'list' && type === 'list' && (
            <p role="status" className="rounded-lg bg-amber-soft px-3 py-2 text-[13px] text-amber">A value that is not one of the options is removed.</p>
          )}
          {type === 'list' && (
            <Field id="param-options" label="Options" hint="Put a comma between the options.">
              <Input id="param-options" value={options} onChange={(e) => setOptions(e.target.value)} placeholder="Chromium, Firefox, WebKit" />
            </Field>
          )}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={props.onClose}>
              Cancel
            </Button>
            <Button type="submit" disabled={!ok}>
              {props.edit ? 'Change parameter' : 'Add parameter'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
