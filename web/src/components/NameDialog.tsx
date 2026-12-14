import { type FormEvent, useState } from 'react'

import { errorText } from '@/api/client'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'

/** A small dialog that asks for one name. */
export function NameDialog(props: {
  title: string
  label: string
  initial?: string
  action: string
  onSubmit: (name: string) => Promise<unknown>
  onClose: () => void
}) {
  const [name, setName] = useState(props.initial ?? '')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function submit(e: FormEvent) {
    e.preventDefault()
    e.stopPropagation() // the dialog can be inside the form of a case: React sends the submit up to it, and that saves the case
    setBusy(true)
    try {
      await props.onSubmit(name.trim())
      props.onClose()
    } catch (err) {
      setError(errorText(err))
      setBusy(false)
    }
  }

  return (
    <Dialog open onOpenChange={(open) => !open && props.onClose()}>
      <DialogContent className="sm:max-w-sm">
        <form onSubmit={submit} className="flex flex-col gap-4">
          <DialogHeader>
            <DialogTitle>{props.title}</DialogTitle>
          </DialogHeader>
          <Input aria-label={props.label} placeholder={props.label} value={name} onChange={(e) => setName(e.target.value)} autoFocus />
          {error && <p className="text-[13px] text-red">{error}</p>}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={props.onClose}>
              Cancel
            </Button>
            <Button type="submit" loading={busy} disabled={name.trim() === ''}>
              {props.action}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
