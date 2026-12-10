import { useMutationState } from '@tanstack/react-query'
import { ChevronLeft, ChevronRight, CircleAlert, ExternalLink, Image as ImageIcon, ImagePlus, Loader2, RotateCw, Trash2 } from 'lucide-react'
import { type ReactNode, useEffect, useState } from 'react'

import type { Attachment, StepImage } from '@/api/types'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { cn } from '@/lib/utils'
import { ago, formatDateTime, formatSize } from '@/lib/helpers'

// Step screenshots. A step of a case has one screenshot: the picture of what
// the tester must see. In a run, a tester adds screenshots of what they saw
// to one step of one data row. The design is the canvas board "Step
// screenshots — states" (version 108).

const toolClass =
  'flex size-7 shrink-0 items-center justify-center rounded-md focus-visible:outline-2 focus-visible:outline-ring/60 [&_svg]:size-3.5'

/**
 * The first tool of a step in the editor: a gray icon with a plus adds a
 * screenshot, a green icon opens it, a spinner shows while it uploads. All
 * three take the same place, so nothing moves.
 */
export function StepImageTool(props: { n: number; image: StepImage | null | undefined; uploading: boolean; onAdd: () => void; onOpen: () => void }) {
  if (props.uploading)
    return (
      <span role="status" aria-label={`Uploading the screenshot of step ${props.n}`} className={cn(toolClass, 'text-blue')}>
        <Loader2 className="animate-spin" aria-hidden />
      </span>
    )
  if (props.image) return <OpenImageButton label={`Open the screenshot of step ${props.n}`} onClick={props.onOpen} />
  return (
    <button
      type="button"
      aria-label={`Add a screenshot to step ${props.n}`}
      title={`Add a screenshot to step ${props.n}`}
      onClick={props.onAdd}
      className={cn(toolClass, 'hover:bg-accent hover:text-foreground')}
    >
      <ImagePlus aria-hidden />
    </button>
  )
}

/** The line below a step: the text of a drop, or the error of an upload. */
export function StepNote(props: { n: number; drop: boolean; replace: boolean; problem?: string }) {
  if (!props.drop && !props.problem) return null
  return (
    <div className="col-span-full px-3 pb-3 sm:col-start-2">
      {props.drop ? (
        <span className="inline-flex items-center gap-1.5 text-[13px] font-medium text-blue-dark">
          <ImagePlus className="size-3.5" aria-hidden />
          {props.replace ? `Drop to replace the screenshot of step ${props.n}` : `Drop to add the screenshot to step ${props.n}`}
        </span>
      ) : (
        <span role="alert" className="flex items-start gap-1.5 text-[13px] leading-normal text-red">
          <CircleAlert className="mt-0.5 size-3.5 shrink-0" aria-hidden />
          {props.problem}
        </span>
      )}
    </div>
  )
}

/** The green icon of a step that has a screenshot. small: 24 px, inline at the end of a text. */
export function OpenImageButton(props: { label: string; onClick: () => void; small?: boolean }) {
  return (
    <button
      type="button"
      aria-label={props.label}
      title={props.label}
      onClick={props.onClick}
      className={cn(
        'text-green hover:bg-green-soft focus-visible:outline-2 focus-visible:outline-ring/60',
        props.small
          ? '-my-[3px] ml-1 inline-flex size-6 items-center justify-center rounded-md align-middle [&_svg]:size-[13px]'
          : cn(toolClass),
      )}
    >
      <ImageIcon aria-hidden />
    </button>
  )
}

/** A picture that fits its box and keeps its shape. */
function Picture(props: { src: string; alt: string; className?: string }) {
  return <img src={props.src} alt={props.alt} className={cn('mx-auto max-h-[60vh] w-auto max-w-full rounded-lg border object-contain', props.className)} />
}

function NewTab(props: { href: string }) {
  return (
    <a href={props.href} target="_blank" rel="noreferrer" className="inline-flex items-center gap-1.5 text-[13px] font-medium text-blue hover:underline">
      <ExternalLink className="size-3.5" aria-hidden />
      Open in a new tab
    </a>
  )
}

/** The text of a step above its picture, so the tester knows what to look for. */
function StepText(props: { action: ReactNode; expected?: ReactNode }) {
  return (
    <p className="text-sm">
      {props.action}
      {props.expected && <span className="text-muted-foreground"> → {props.expected}</span>}
    </p>
  )
}

/**
 * The screenshot of a step of a case at full size. While the case is in
 * edit, Replace and Remove are at the bottom.
 */
export function StepImageDialog(props: {
  title: string
  action: ReactNode
  expected?: ReactNode
  image: StepImage
  src: string
  onClose: () => void
  onReplace?: () => void
  onRemove?: () => void
}) {
  return (
    <Dialog open onOpenChange={(open) => !open && props.onClose()}>
      <DialogContent className="sm:max-w-3xl">
        <DialogHeader>
          <DialogTitle>{props.title}</DialogTitle>
          <DialogDescription asChild>
            <div className="text-foreground">
              <StepText action={props.action} expected={props.expected} />
            </div>
          </DialogDescription>
        </DialogHeader>
        <Picture src={props.src} alt={`Screenshot ${props.image.name}`} />
        <DialogFooter className="flex-wrap items-center gap-3 sm:justify-between">
          <span className="text-xs text-muted-foreground">
            {props.image.name} · {formatSize(props.image.size)}
          </span>
          <span className="flex flex-wrap items-center gap-2">
            <NewTab href={props.src} />
            {props.onReplace && (
              <Button type="button" variant="outline" size="sm" onClick={props.onReplace}>
                <RotateCw aria-hidden /> Replace
              </Button>
            )}
            {props.onRemove && (
              <Button type="button" variant="outline" size="sm" onClick={props.onRemove}>
                <Trash2 aria-hidden /> Remove
              </Button>
            )}
          </span>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

/** The old and the new screenshot of a step side by side, for the history. */
export function CompareImagesDialog(props: { title: string; old: StepImage | null; cur: StepImage | null; srcOf: (img: StepImage) => string; onClose: () => void }) {
  const figs = [
    { label: 'Before', img: props.old },
    { label: 'After', img: props.cur },
  ].filter((f) => f.img !== null) as { label: string; img: StepImage }[]
  return (
    <Dialog open onOpenChange={(open) => !open && props.onClose()}>
      <DialogContent className={figs.length > 1 ? 'sm:max-w-4xl' : 'sm:max-w-3xl'}>
        <DialogHeader>
          <DialogTitle>{props.title}</DialogTitle>
          <DialogDescription className="sr-only">The screenshot of the step in this version.</DialogDescription>
        </DialogHeader>
        <div className={cn('grid gap-4', figs.length > 1 && 'sm:grid-cols-2')}>
          {figs.map((f) => (
            <figure key={f.label} className="flex min-w-0 flex-col gap-2">
              <Picture src={props.srcOf(f.img)} alt={`${f.label}: ${f.img.name}`} className="max-h-[50vh]" />
              <figcaption className="flex flex-wrap items-center justify-between gap-2 text-xs text-muted-foreground">
                <span>
                  {f.label} · {f.img.name}
                </span>
                <NewTab href={props.srcOf(f.img)} />
              </figcaption>
            </figure>
          ))}
        </div>
      </DialogContent>
    </Dialog>
  )
}

/** True while the page of the run removes this file (DELETE /attachments/{id}): the variable of that request is the id of the file. */
function useRemoving(id: string | undefined) {
  return useMutationState({ filters: { status: 'pending', mutationKey: ['attachment-remove'] }, select: (m) => m.state.variables }).some((v) => id !== undefined && v === id)
}

/**
 * A thumbnail of a screenshot that a tester added in a run, with Remove on hover, on focus and on a touch screen.
 * While its remove runs, the thumbnail is lighter and its Remove button shows a spinner.
 */
function Thumb(props: { file: Attachment; label: string; onOpen: () => void; onRemove?: () => void }) {
  const removing = useRemoving(props.file.id)
  return (
    <span className="group relative block h-[60px] w-24 shrink-0" aria-busy={removing || undefined}>
      <button
        type="button"
        aria-label={`Open the screenshot ${props.label} at full size`}
        onClick={props.onOpen}
        className={cn(
          'block size-full cursor-zoom-in overflow-hidden rounded-lg border bg-card focus-visible:outline-2 focus-visible:outline-ring/60',
          removing && 'opacity-55',
        )}
      >
        <img src={`/api/attachments/${props.file.id}`} alt="" loading="lazy" className="size-full object-cover" />
      </button>
      {props.onRemove && (
        <button
          type="button"
          aria-label={`Remove the screenshot ${props.label}`}
          title="Remove"
          onClick={() => {
            if (!removing) props.onRemove?.()
          }}
          className={cn(
            'absolute top-1 right-1 flex size-6 items-center justify-center rounded-md border bg-card text-muted-foreground opacity-0 shadow-sm group-hover:opacity-100 group-focus-within:opacity-100 hover:text-red focus-visible:opacity-100 [@media(hover:none)]:opacity-100 [&_svg]:size-[13px]',
            removing && 'opacity-100',
          )}
        >
          {removing ? <Loader2 className="animate-spin motion-reduce:animate-none" aria-hidden /> : <Trash2 aria-hidden />}
        </button>
      )}
    </span>
  )
}

/**
 * The screenshots that the tester added to one step of one data row, as
 * thumbnails, with a box for each file that uploads and a dashed box that
 * adds more.
 */
export function RunStepShots(props: {
  n: number
  row: number | null
  files: Attachment[]
  uploading: number
  onOpen: (index: number) => void
  onAdd?: () => void
  onRemove?: (file: Attachment) => void
}) {
  if (props.files.length === 0 && props.uploading === 0) return null
  const rowText = props.row === null ? '' : `, row ${props.row}`
  return (
    <span className="mt-1.5 flex flex-col gap-1">
      <span className="text-xs text-muted-foreground">
        Actual{props.row !== null && ` · row ${props.row}`} · {props.files.length}
      </span>
      <span className="flex flex-wrap gap-3">
        {props.files.map((f, i) => (
          <Thumb
            key={f.id}
            file={f}
            label={`${i + 1} of step ${props.n}${rowText}`}
            onOpen={() => props.onOpen(i)}
            onRemove={props.onRemove && (() => props.onRemove?.(f))}
          />
        ))}
        {Array.from({ length: props.uploading }, (_, i) => (
          <span key={`up-${i}`} role="status" className="flex h-[60px] w-24 shrink-0 flex-col items-center justify-center gap-1 rounded-lg border bg-surface-soft text-xs text-muted-foreground">
            <Loader2 className="size-3.5 animate-spin text-blue" aria-hidden />
            Uploading…
          </span>
        ))}
        {props.onAdd && props.files.length > 0 && (
          <button
            type="button"
            aria-label={`Add more screenshots to step ${props.n}`}
            title="Add more screenshots"
            onClick={props.onAdd}
            className="flex h-[60px] w-24 shrink-0 items-center justify-center rounded-lg border border-dashed border-line-strong bg-surface-soft text-muted-foreground hover:bg-accent hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring/60 [&_svg]:size-4"
          >
            <ImagePlus aria-hidden />
          </button>
        )}
      </span>
    </span>
  )
}

/** The gray icon next to Pass and Fail that adds screenshots to a step that has none yet. */
export function AddShotsButton(props: { n: number; onClick: () => void }) {
  return (
    <button
      type="button"
      aria-label={`Add screenshots of what you saw at step ${props.n}`}
      title={`Add screenshots of what you saw at step ${props.n}`}
      onClick={props.onClick}
      className="flex size-8 shrink-0 items-center justify-center rounded-md text-muted-foreground hover:bg-accent hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring/60 [&_svg]:size-4"
    >
      <ImagePlus aria-hidden />
    </button>
  )
}

/**
 * A step of a run at full size: the expected screenshot of the case on the
 * left, the screenshots of the tester on the right with arrows (and the arrow
 * keys) to go through them.
 */
export function RunShotDialog(props: {
  title: string
  action: ReactNode
  expected?: ReactNode
  expectedImage: { image: StepImage; src: string } | null
  files: Attachment[]
  start: number
  onClose: () => void
  /** Asks the person, then removes. Gives false when the person said no. */
  onRemove?: (file: Attachment) => boolean
}) {
  const [at, setAt] = useState(Math.min(props.start, Math.max(0, props.files.length - 1)))
  const count = props.files.length
  const file = count > 0 ? props.files[Math.min(at, count - 1)] : null
  useEffect(() => {
    function key(e: KeyboardEvent) {
      if (e.key === 'ArrowLeft') setAt((i) => Math.max(0, i - 1))
      if (e.key === 'ArrowRight') setAt((i) => Math.min(count - 1, i + 1))
    }
    window.addEventListener('keydown', key)
    return () => window.removeEventListener('keydown', key)
  }, [count])
  const both = props.expectedImage !== null && file !== null
  const removing = useRemoving(file?.id)
  return (
    <Dialog open onOpenChange={(open) => !open && props.onClose()}>
      <DialogContent className={both ? 'sm:max-w-5xl' : 'sm:max-w-3xl'}>
        <DialogHeader>
          <DialogTitle>{props.title}</DialogTitle>
          <DialogDescription asChild>
            <div className="text-foreground">
              <StepText action={props.action} expected={props.expected} />
            </div>
          </DialogDescription>
        </DialogHeader>
        <div className={cn('grid gap-4', both && 'md:grid-cols-2')}>
          {props.expectedImage && (
            <figure className="flex min-w-0 flex-col gap-2">
              <Picture src={props.expectedImage.src} alt={`Expected: ${props.expectedImage.image.name}`} className="max-h-[50vh]" />
              <figcaption className="text-xs text-muted-foreground">Expected</figcaption>
            </figure>
          )}
          {file && (
            <figure className="flex min-w-0 flex-col gap-2">
              <Picture src={`/api/attachments/${file.id}`} alt={`Actual: ${file.name}`} className="max-h-[50vh]" />
              <figcaption className="flex items-center justify-center gap-2 text-xs text-muted-foreground">
                <button
                  type="button"
                  aria-label="Previous screenshot"
                  disabled={at === 0}
                  onClick={() => setAt(at - 1)}
                  className="flex size-7 items-center justify-center rounded-md hover:bg-accent disabled:opacity-30 disabled:hover:bg-transparent"
                >
                  <ChevronLeft className="size-4" aria-hidden />
                </button>
                <span>
                  Actual {at + 1} of {count}
                  {file.created_by && ` · ${file.created_by.name}`}
                  {file.created_at && (
                    <>
                      , <time dateTime={file.created_at} title={formatDateTime(file.created_at)}>{ago(file.created_at)}</time>
                    </>
                  )}
                </span>
                <button
                  type="button"
                  aria-label="Next screenshot"
                  disabled={at >= count - 1}
                  onClick={() => setAt(at + 1)}
                  className="flex size-7 items-center justify-center rounded-md hover:bg-accent disabled:opacity-30 disabled:hover:bg-transparent"
                >
                  <ChevronRight className="size-4" aria-hidden />
                </button>
              </figcaption>
            </figure>
          )}
        </div>
        <DialogFooter className="flex-wrap items-center gap-3 sm:justify-between">
          <NewTab href={file ? `/api/attachments/${file.id}` : (props.expectedImage?.src ?? '')} />
          {file && props.onRemove && (
            <Button
              type="button"
              variant="outline"
              size="sm"
              loading={removing}
              onClick={() => {
                if (!props.onRemove?.(file)) return
                if (count <= 1) props.onClose()
                else setAt(Math.max(0, Math.min(at, count - 2)))
              }}
            >
              <Trash2 aria-hidden /> Remove this screenshot
            </Button>
          )}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
