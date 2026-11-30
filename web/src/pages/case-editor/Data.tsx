import { Trash2 } from 'lucide-react'
import { type FormEvent, useState } from 'react'

import type { DataRow, Param, ParamType } from '@/api/types'
import { Field } from '@/components/Field'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { paramKey } from '@/lib/helpers'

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
}) {
  const { params, rows, readOnly, onChange } = props
  const [adding, setAdding] = useState(false)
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
          <Button type="button" variant="outline" size="sm" onClick={() => setAdding(true)}>
            Add parameter
          </Button>
        )}
      </div>

      {params.length > 0 && (
        <div className="overflow-x-auto rounded-xl border">
          <table className="w-full min-w-max border-collapse text-sm">
            <thead>
              <tr className="border-b bg-[#FAFAF8] text-left text-xs text-muted-foreground">
                <th className="w-11 px-3 py-2.5 font-semibold">#</th>
                {params.map((p) => (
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
                        <IconButton
                          label={`Delete parameter ${p.key}`}
                          onClick={() => {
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
                          <Trash2 />
                        </IconButton>
                      )}
                    </span>
                  </th>
                ))}
                <th className="w-10" />
              </tr>
            </thead>
            <tbody>
              {rows.length === 0 && (
                <tr>
                  <td colSpan={params.length + 2} className="px-3 py-5 text-center text-muted-foreground">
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
    </div>
  )
}

function AddParam(props: { taken: string[]; initial: string; onAdd: (p: Param) => void; onClose: () => void }) {
  const [name, setName] = useState(props.initial)
  const [type, setType] = useState<ParamType>('text')
  const [options, setOptions] = useState('')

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
            <DialogTitle>Add parameter</DialogTitle>
            <DialogDescription>A parameter is one column of test data. The case runs once for each row.</DialogDescription>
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
              Add parameter
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
