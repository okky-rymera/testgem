import { MoreHorizontal, Trash2 } from 'lucide-react'
import { type FormEvent, useRef, useState } from 'react'
import { Link } from 'react-router'
import { toast } from 'sonner'

import type { DataRow, Param, ParamType } from '@/api/types'
import { Field } from '@/components/Field'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { cn } from '@/lib/utils'
import { paramKey, parseCSV, resultColor, resultName } from '@/lib/helpers'

import { IconButton } from './Steps'

const typeHelp: Record<string, string> = {
  text: 'Any value.',
  list: 'Each row picks one of the options, so values stay consistent.',
  secret: 'Masked for viewers and in the history. Never sent to the AI model.',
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
  projectKey?: string
}) {
  const { params, rows, readOnly, onChange } = props
  const [adding, setAdding] = useState(false)
  const [editing, setEditing] = useState<Param | null>(null)
  const fileInput = useRef<HTMLInputElement>(null)
  const showLast = props.lastRun !== undefined && rows.some((r) => r.row_key !== '')

  const moveParam = (i: number, by: number) => {
    const next = [...params]
    ;[next[i], next[i + by]] = [next[i + by], next[i]]
    onChange(next, rows)
  }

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
      toast.error('The file needs one line with the parameter names, and one line or more with values.')
      return
    }
    if (new Set(names.filter(Boolean)).size !== names.filter(Boolean).length) {
      toast.error('The first line has the same parameter name two times.')
      return
    }
    const added: Param[] = names.filter((n) => n !== '' && !params.some((p) => p.key === n)).map((key) => ({ key, type: 'text', options: [] }))
    const all = [...params, ...added]
    let dropped = 0
    const newRows: DataRow[] = lines.slice(1).map((cells) => {
      const values: Record<string, string> = {}
      names.forEach((name, i) => {
        const p = all.find((x) => x.key === name)
        const v = (cells[i] ?? '').trim()
        if (!p || v === '') return
        if (p.type === 'list' && !p.options.includes(v)) dropped++
        else values[name] = v
      })
      return { row_key: '', values }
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
    <div className="flex flex-col gap-3">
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
        <div className="overflow-x-auto rounded-xl border">
          <table className="w-full min-w-max border-collapse text-sm">
            <thead>
              <tr className="border-b bg-[#FAFAF8] text-left text-xs text-muted-foreground">
                <th className="w-11 px-3 py-2.5 font-semibold">#</th>
                {params.map((p, i) => (
                  <th key={p.key} className="px-3 py-2 font-semibold">
                    <span className="flex items-center gap-1.5">
                      <span className="font-mono text-foreground">{p.key}</span>
                      {p.type !== 'text' && <span className="rounded bg-[#EEEDE8] px-1.5 py-px text-[10px] font-medium">{p.type}</span>}
                      {!props.usedInSteps.includes(p.key) && (
                        <span title="No step uses this parameter yet." className="rounded bg-amber-soft px-1.5 py-px text-[10px] font-medium text-amber">
                          not used
                        </span>
                      )}
                      {!readOnly && (
                        <DropdownMenu>
                          <DropdownMenuTrigger asChild>
                            <button
                              type="button"
                              aria-label={`Options for ${p.key}`}
                              title={`Options for ${p.key}: rename, change type, move, delete`}
                              className="flex size-7 items-center justify-center rounded-md hover:bg-accent hover:text-foreground [&_svg]:size-3.5"
                            >
                              <MoreHorizontal aria-hidden />
                            </button>
                          </DropdownMenuTrigger>
                          <DropdownMenuContent align="start">
                            <DropdownMenuItem onSelect={() => setEditing(p)}>Rename or change type</DropdownMenuItem>
                            <DropdownMenuItem disabled={i === 0} onSelect={() => moveParam(i, -1)}>
                              Move left
                            </DropdownMenuItem>
                            <DropdownMenuItem disabled={i === params.length - 1} onSelect={() => moveParam(i, 1)}>
                              Move right
                            </DropdownMenuItem>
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
                {showLast && <th className="px-3 py-2.5 font-semibold">Last run</th>}
                <th className="w-10" />
              </tr>
            </thead>
            <tbody>
              {rows.length === 0 && (
                <tr>
                  <td colSpan={params.length + (showLast ? 3 : 2)} className="px-3 py-5 text-center text-muted-foreground">
                    No rows yet. Add a row to give the parameters values.
                  </td>
                </tr>
              )}
              {rows.map((row, r) => (
                <tr key={r} className="border-b border-[#F0EFEA] last:border-b-0">
                  <td className="px-3 text-[13px] text-muted-foreground">{r + 1}</td>
                  {params.map((p) => (
                    <td key={p.key} className="p-1.5">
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
                      ) : (
                        <Input
                          aria-label={`Row ${r + 1} ${p.key}`}
                          type={p.type === 'secret' ? 'password' : 'text'}
                          autoComplete="off"
                          placeholder="Add value"
                          className="h-8 min-w-32 border-transparent shadow-none hover:border-border"
                          value={row.values[p.key] ?? ''}
                          disabled={readOnly}
                          onChange={(e) => setCell(r, p.key, e.target.value)}
                        />
                      )}
                    </td>
                  ))}
                  {showLast && (
                    <td className="px-3 text-[13px] whitespace-nowrap">
                      <LastRun last={props.lastRun?.[row.row_key]} projectKey={props.projectKey ?? ''} row={r + 1} />
                    </td>
                  )}
                  <td className="pr-2 text-muted-foreground">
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
        </div>
      )}

      {params.length > 0 && !readOnly && (
        <div>
          <Button type="button" variant="outline" size="sm" onClick={() => onChange(params, [...rows, { row_key: '', values: {} }])}>
            + Add row
          </Button>
        </div>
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

/** The last result of one data row, with a link to its run. */
function LastRun(props: { last?: { status: string; run: number }; projectKey: string; row: number }) {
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
