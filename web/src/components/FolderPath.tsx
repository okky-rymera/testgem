import { MoreHorizontal } from 'lucide-react'
import { Popover } from 'radix-ui'
import { Fragment, type ReactNode, useLayoutEffect, useState } from 'react'

import type { Folder } from '@/api/types'
import { CrumbChevron, CrumbLink } from '@/components/Crumb'
import { Bar } from '@/components/Loading'
import { Button } from '@/components/ui/button'
import { folderChain } from '@/lib/helpers'

/**
 * The row above the title of a case, a folder of cases and a shared step: the folders that it is in, then its ID
 * (`children`). It is the collapsed breadcrumb of GitHub, Jira and Google Drive. Each folder is a link to the list
 * opened at it, with a chevron between two. The row shows the last folders that fit, the nearest one first; when
 * folders above them do not fit, an "…" button before them opens the whole path. A name shows whole while the row has
 * room; when it has none, the longest names shrink first, down to 8 rem (a name of 8 rem or less stays whole), and
 * end with "…"; the full name is its title.
 * In no folder: the ID alone. `folderId` or `folders` undefined (still loading): a gray bar before the ID.
 */
export function FolderPath(props: {
  projectKey: string
  folders: Folder[] | undefined
  folderId: number | null | undefined
  kind: 'case' | 'shared'
  children: ReactNode
}) {
  const [el, setEl] = useState<HTMLSpanElement | null>(null)
  const room = useRoom(el)
  const list = `/p/${props.projectKey}/${props.kind === 'case' ? 'cases' : 'shared'}`
  // The folder is not known until the folders came: a gray bar, never a path with no folder.
  const loading = props.folderId === undefined || (props.folderId !== null && props.folders === undefined)
  const path = loading ? [] : folderChain(props.folders, props.folderId ?? null)
  if (!loading && path.length === 0) return <div className="-ml-2 flex min-h-6 min-w-0 flex-1 items-center">{props.children}</div>

  // From the folder of the page up: each folder that fits with the ones below it (and "…" for the rest).
  let keep = path.length
  while (keep > 0 && room !== null && need(room, path.slice(path.length - keep), keep < path.length) > room.width) keep--
  const shown = path.slice(path.length - keep)
  const hidden = path.length - keep
  const more = `Show ${hidden} more ${hidden === 1 ? 'folder' : 'folders'}`
  return (
    // -ml-1 puts the text of the first link at the edge of the column. The nav grows from 0: useRoom measures it. 18 rem
    // hold "…", a short folder name and the ID; with less room, the arrows next to it go to the next line.
    <nav aria-label="Breadcrumb" className="-ml-1 flex min-h-6 min-w-[min(18rem,100%)] flex-1 basis-0 items-center gap-1 text-[13px]">
      {/* The folders mount after the gray bar went away, so useRoom does not count it. */}
      {loading ? (
        <Bar className="ml-1 w-40" />
      ) : (
        <span ref={setEl} className="flex min-w-0 items-center gap-1">
          {hidden > 0 && (
            <>
              <Popover.Root>
                <Popover.Trigger asChild>
                  <Button type="button" variant="ghost" size="icon-xs" className="shrink-0 text-muted-foreground focus-visible:ring-inset" aria-label={more} title={more}>
                    <MoreHorizontal aria-hidden />
                  </Button>
                </Popover.Trigger>
                <Popover.Portal>
                  <Popover.Content
                    align="start"
                    sideOffset={6}
                    collisionPadding={8}
                    aria-label="Folder path"
                    className="z-50 w-max max-w-[min(40rem,calc(100vw-16px))] rounded-md border bg-popover p-2 text-sm text-popover-foreground shadow-md outline-none data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:animate-in data-[state=open]:fade-in-0"
                  >
                    {/* The whole path as one breadcrumb in running text: it fills each line and wraps between words.
                        The chevron sticks to the name before it, so no line starts with a chevron. */}
                    <p className="leading-6 break-words">
                      {path.map((f, i) => (
                        <Fragment key={f.id}>
                          <Popover.Close asChild>
                            <CrumbLink to={`${list}?folder=${f.id}`} className="box-decoration-clone">
                              {f.name}
                            </CrumbLink>
                          </Popover.Close>
                          {i < path.length - 1 && (
                            <>
                              {/* A text chevron: a line cannot break before it (it can before an icon). */}
                              <span aria-hidden="true" className="mx-0.5 text-base leading-none text-muted-foreground">
                                ›
                              </span>{' '}
                            </>
                          )}
                        </Fragment>
                      ))}
                    </p>
                  </Popover.Content>
                </Popover.Portal>
              </Popover.Root>
              {shown.length > 0 && <CrumbChevron />}
            </>
          )}
          {shown.map((f, i) => {
            // The wrapper is the flex item, its size is the whole name. When the folders do not fit, a long name
            // gives up its width first, by its length, down to 8 rem; a name that fits in 8 rem never shrinks.
            const whole = room !== null && room.text(f.name) + pad * room.rem <= least * room.rem
            return (
              <Fragment key={f.id}>
                {i > 0 && <CrumbChevron />}
                <span className="flex" style={whole ? { flexShrink: 0 } : { flexShrink: f.name.length, minWidth: `${least}rem` }}>
                  <CrumbLink to={`${list}?folder=${f.id}`} title={f.name} className="min-w-0 truncate">
                    {f.name}
                  </CrumbLink>
                </span>
              </Fragment>
            )
          })}
        </span>
      )}
      <CrumbChevron />
      <span className="-ml-1 flex shrink-0">{props.children}</span>
    </nav>
  )
}

// The width (rem) that a folder name keeps before it ends with "…", and the padding of a segment (rem).
const least = 8
const pad = 0.5

type Room = { width: number; rem: number; text: (s: string) => number }

/** The width (px) that a form of the path needs at least: each name whole or at 8 rem, the "…" button
 *  (1.5 rem), and each chevron (0.875 rem) with its gaps of 0.25 rem. */
function need(room: Room, shown: Folder[], menu: boolean) {
  const items = shown.length + (menu ? 1 : 0)
  return shown.reduce((w, f) => w + Math.min(Math.ceil(room.text(f.name)) + pad * room.rem, least * room.rem), 0) + (menu ? 1.5 * room.rem : 0) + Math.max(items - 1, 0) * 1.375 * room.rem
}

const canvas = document.createElement('canvas').getContext('2d')

/** The room of the folders in the row: the width of the row less the ID and the chevron before it, and the width of a
 *  text in the font of the row. The row has a width of its own (it grows from 0), so the room does not depend on the
 *  path. */
function useRoom(el: HTMLElement | null) {
  const [room, setRoom] = useState<Room | null>(null)
  useLayoutEffect(() => {
    const nav = el?.closest('nav')
    if (!el || !nav) return
    const measure = () => {
      const gap = parseFloat(getComputedStyle(nav).columnGap) || 0
      let width = nav.clientWidth
      for (const c of Array.from(nav.children)) if (c !== el) width -= c.getBoundingClientRect().width + (parseFloat(getComputedStyle(c).marginLeft) || 0) + gap
      // From the longhands: the shorthand `font` of the computed style can be empty.
      const style = getComputedStyle(el)
      const font = `${style.fontStyle} ${style.fontWeight} ${style.fontSize} ${style.fontFamily}`
      const em = parseFloat(style.fontSize) || 13
      const text = (s: string) => {
        if (!canvas) return s.length * 0.6 * em
        canvas.font = font
        // A little more: the canvas and the page can round a width in another way.
        return canvas.measureText(s).width * 1.02
      }
      setRoom({ width, rem: parseFloat(getComputedStyle(document.documentElement).fontSize) || 16, text })
    }
    measure()
    const watch = new ResizeObserver(measure)
    watch.observe(nav)
    // The ID next to the path can change its width, for example from F9 to F120.
    for (const c of Array.from(nav.children)) if (c !== el) watch.observe(c)
    // The widths of the names change when the web font comes after the first measure.
    let live = true
    void document.fonts.ready.then(() => live && measure())
    document.fonts.addEventListener('loadingdone', measure)
    return () => {
      live = false
      watch.disconnect()
      document.fonts.removeEventListener('loadingdone', measure)
    }
  }, [el])
  return room
}
