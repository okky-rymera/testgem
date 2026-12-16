import { ChevronRight, MoreHorizontal } from 'lucide-react'
import { Popover } from 'radix-ui'
import { Fragment, useLayoutEffect, useState } from 'react'
import { Link } from 'react-router'

import type { Folder } from '@/api/types'
import { Bar } from '@/components/Loading'
import { Button } from '@/components/ui/button'
import { folderChain } from '@/lib/helpers'
import { cn } from '@/lib/utils'

/**
 * The folders of a case or a shared step, as the breadcrumb of its editor (the collapsed breadcrumb of
 * GitHub, Jira and Google Drive). Each folder is a link to the list opened at it, with a chevron between
 * two. The bar shows the last folders that fit, the folder of the page first; when folders above them
 * do not fit, an "…" button at the start opens the whole path. A name keeps 8 rem (a shorter name stays
 * whole); a longer one ends with "…", the full name is its title.
 * With no folder: "All test cases" or "All shared steps". `folders` undefined (still loading): a gray bar.
 */
export function FolderPath(props: { projectKey: string; folders: Folder[] | undefined; folderId: number | null; kind: 'case' | 'shared' }) {
  const [el, setEl] = useState<HTMLSpanElement | null>(null)
  const room = useRoom(el)
  const list = `/p/${props.projectKey}/${props.kind === 'case' ? 'cases' : 'shared'}`
  // The folder is not known until the folders came: a gray bar, never "All test cases".
  if (props.folderId !== null && props.folders === undefined) return <Bar className="w-40" />
  const path = folderChain(props.folders, props.folderId)
  if (path.length === 0)
    return (
      <Link to={list} className="truncate hover:text-foreground">
        {props.kind === 'case' ? 'All test cases' : 'All shared steps'}
      </Link>
    )

  // From the folder of the page up: each folder that fits with the ones below it (and "…" for the rest).
  let keep = path.length
  while (keep > 0 && room !== null && need(room, path.slice(path.length - keep), keep < path.length) > room.width) keep--
  const shown = path.slice(path.length - keep)
  const hidden = path.length - keep
  const more = `Show ${hidden} more ${hidden === 1 ? 'folder' : 'folders'}`
  return (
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
                        <Link to={`${list}?folder=${f.id}`} className={cn(segment, 'box-decoration-clone', i === path.length - 1 ? 'font-medium text-foreground' : 'text-muted-foreground')}>
                          {f.name}
                        </Link>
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
          {shown.length > 0 && <Chevron />}
        </>
      )}
      {shown.map((f, i) => {
        const last = i === shown.length - 1
        // A long name gives up its width first, by its length, down to 8 rem; a name that fits in 8 rem
        // never shrinks. The wrapper is the flex item: its size is the name at most its maximum width (a
        // max-width on the flex item itself does not limit the size the shrink starts from).
        const whole = room !== null && room.text(f.name) + pad * room.rem <= least * room.rem
        return (
          <Fragment key={f.id}>
            {i > 0 && <Chevron />}
            <span className="flex" style={whole ? { flexShrink: 0 } : { flexShrink: f.name.length, minWidth: `${least}rem` }}>
              <Link to={`${list}?folder=${f.id}`} title={f.name} className={cn(segment, 'min-w-0 truncate', last ? 'max-w-64 font-medium' : 'max-w-48 text-muted-foreground')}>
                {f.name}
              </Link>
            </span>
          </Fragment>
        )
      })}
    </span>
  )
}

// A folder of the path: a link with a gray background on hover, as the segments of a breadcrumb.
const segment = 'rounded-sm px-1 py-0.5 hover:bg-accent hover:text-foreground'

function Chevron() {
  return <ChevronRight aria-hidden className="size-3.5 shrink-0 text-muted-foreground" />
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

/** The room of the path in the breadcrumb: the width of the bar less the other crumbs and its own "/",
 *  and the width of a text in the font of the bar. The bar has a width of its own (it grows from 0), so
 *  the room does not depend on the path. */
function useRoom(el: HTMLElement | null) {
  const [room, setRoom] = useState<Room | null>(null)
  useLayoutEffect(() => {
    const nav = el?.closest('nav')
    const inner = el?.parentElement
    if (!el || !nav || !inner) return
    const measure = () => {
      const gap = parseFloat(getComputedStyle(nav).columnGap) || 0
      let width = nav.clientWidth
      for (const c of Array.from(nav.children))
        width -= c.contains(el) ? c.getBoundingClientRect().width - inner.getBoundingClientRect().width : c.getBoundingClientRect().width + gap
      // From the longhands: the shorthand `font` of the computed style can be empty.
      const style = getComputedStyle(el)
      const font = `${style.fontStyle} ${style.fontWeight} ${style.fontSize} ${style.fontFamily}`
      const em = parseFloat(style.fontSize) || 14
      const text = (s: string) => {
        if (!canvas) return s.length * 0.6 * em
        canvas.font = font
        // A little more: the folder of the page is in medium weight.
        return canvas.measureText(s).width * 1.05
      }
      setRoom({ width, rem: parseFloat(getComputedStyle(document.documentElement).fontSize) || 16, text })
    }
    measure()
    const watch = new ResizeObserver(measure)
    watch.observe(nav)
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
