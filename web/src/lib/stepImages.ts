import { useRef, useState } from 'react'
import { toast } from 'sonner'

import { errorText } from '@/api/client'
import { useStepImageUpload } from '@/api/hooks'
import type { StepImage } from '@/api/types'
import { afterColon, type ListChange, pictureFiles, pictureProblem, pictureTypes } from '@/lib/helpers'

/** A line that can have a screenshot: a step of a case, a line of a shared step. */
type WithImage = { action: string; expected: string; image: StepImage | null }

/** The step whose screenshot shows at full size. step: its place, when the person can replace or remove it. */
export type Viewing = { title: string; action: string; expected: string; image: StepImage; step?: number }

function withoutImage<T extends WithImage>(s: T): T {
  const copy: Partial<T> = { ...s }
  delete copy.image
  return copy as T
}

/**
 * The screenshot edits of a list of steps: upload by the picker, a paste or a
 * drop, the error line of each step, remove with Undo. The steps editor of a
 * case and the editor of a shared step use it.
 */
export function useStepImageEditing<T extends WithImage>(opts: { projectKey: string; items: T[]; readOnly: boolean; onChange: (next: ListChange<T>) => void }) {
  const { items, readOnly, onChange } = opts
  const upload = useStepImageUpload(opts.projectKey)
  const input = useRef<HTMLInputElement>(null)
  const pickFor = useRef<number | null>(null)
  const [uploading, setUploading] = useState<Record<number, boolean>>({})
  // The same as uploading, at once: a change that ends after a wait reads it.
  const busy = useRef<Record<number, boolean>>({})
  const [problems, setProblems] = useState<Record<number, string>>({})
  const [dropAt, setDropAt] = useState<number | null>(null)
  const [viewing, setViewing] = useState<Viewing | null>(null)
  // While a picture uploads, the steps keep their places: the upload puts the picture on the step with that number.
  const anyUploading = Object.values(uploading).some(Boolean)

  /** Changes the steps from the newest list. An upload ends after more typing, or at the same time as another change. */
  const change = (fn: (s: T, j: number) => T) => onChange((cur) => cur.map(fn))
  const setBusy = (i: number, on: boolean) => {
    busy.current = { ...busy.current, [i]: on }
    setUploading((u) => ({ ...u, [i]: on }))
  }

  const setProblem = (i: number, text: string | null) =>
    setProblems((p) => {
      const next = { ...p }
      if (text === null) delete next[i]
      else next[i] = text
      return next
    })

  /** Uploads a picture as the screenshot of step i. It replaces a screenshot that the step has. */
  function attach(i: number, file: File) {
    const problem = pictureProblem(file)
    if (problem) {
      setProblem(i, `Step ${i + 1}: ${problem}`)
      return
    }
    setProblem(i, null)
    setBusy(i, true)
    upload
      .mutateAsync(file)
      .then((image) => change((s, j) => (j === i ? { ...s, image } : s)))
      .catch((err) => setProblem(i, `Step ${i + 1}: ${afterColon(errorText(err))}`))
      .finally(() => setBusy(i, false))
  }

  function pick(i: number) {
    pickFor.current = i
    input.current?.click()
  }

  function remove(i: number) {
    const old = items[i]?.image
    if (!old) return
    // The key goes away, as in a step that the server sends with no screenshot: the editor sees no change after an Undo.
    change((s, j) => (j === i ? withoutImage(s) : s))
    setViewing(null)
    toast(`Screenshot removed from step ${i + 1}.`, {
      action: { label: 'Undo', onClick: () => change((s, j) => (j === i && !s.image ? { ...s, image: old } : s)) },
    })
  }

  /** A paste of a picture in the text of a step adds its screenshot. */
  const onPaste = (i: number) => (e: React.ClipboardEvent) => {
    const files = pictureFiles(e.clipboardData)
    if (files.length === 0 || readOnly) return
    e.preventDefault()
    attach(i, files[0])
  }

  /** The drop of a picture on the row of a step adds its screenshot. */
  const dropProps = (i: number) =>
    readOnly
      ? {}
      : {
          onDragOver: (e: React.DragEvent) => {
            if (!e.dataTransfer.types.includes('Files')) return
            e.preventDefault()
            e.dataTransfer.dropEffect = 'copy'
            if (dropAt !== i) setDropAt(i)
          },
          onDragLeave: (e: React.DragEvent) => {
            if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setDropAt((d) => (d === i ? null : d))
          },
          onDrop: (e: React.DragEvent) => {
            setDropAt(null)
            if (e.dataTransfer.files.length === 0) return
            e.preventDefault()
            const files = pictureFiles(e.dataTransfer)
            if (files.length === 0) setProblem(i, `Step ${i + 1}: use a PNG, JPEG, GIF or WebP picture.`)
            else attach(i, files[0])
          },
        }

  /** The hidden file input of the picker. */
  const inputProps = {
    ref: input,
    type: 'file',
    accept: pictureTypes.join(','),
    className: 'sr-only',
    tabIndex: -1,
    'aria-label': 'Choose a screenshot',
    onChange: (e: React.ChangeEvent<HTMLInputElement>) => {
      const file = e.target.files?.[0]
      e.target.value = ''
      if (file && pickFor.current !== null) attach(pickFor.current, file)
    },
  }

  return {
    uploading,
    /**
     * The steps with a picture that uploads now. Read it when the change
     * starts, not inside the function of the change: React runs that function
     * later, and the upload can be over by then.
     */
    uploadingNow: () => new Set(Object.keys(busy.current).filter((k) => busy.current[Number(k)]).map(Number)),
    anyUploading,
    problems,
    setProblem,
    clearProblems: () => setProblems({}),
    dropAt,
    viewing,
    setViewing,
    attach,
    pick,
    remove,
    onPaste,
    dropProps,
    inputProps,
  }
}
