import { useLayoutEffect, useState } from 'react'

/** The tonearm stays this far inside the artwork area's padding box (px). */
const SHEET_EDGE = 12

/** The phone sheet's artwork area, measured by {@link useSheetArea}. */
export interface SheetArea {
  /** Its content box's width (px). */
  width: number
  /** Its content box's height plus the lyric line's slot under the title, which takes its room from the area (px). */
  height: number
  /** How far right of its centre the tonearm may reach: into its side padding, short of the edge (px). */
  reach: number
  /** The last change came from resizing the window: follow it at once. */
  instant: boolean
}

/**
 * The phone sheet's artwork area (`area`, docs/architecture/contract.md §9.4) and the lyric
 * line's slot under the title (`slot`, while the sheet has one). The slot takes its room from the
 * area as it opens, so their sum stays put and the record's size does not chase the slot.
 * `instant` marks a change from resizing the window, as the stage artwork's `useColumnBox` does;
 * it clears when `mode` changes.
 */
export function useSheetArea(area: HTMLElement | null, slot: HTMLElement | null, mode: string): SheetArea {
  const [box, setBox] = useState<SheetArea>({ width: 0, height: 0, reach: 0, instant: true })
  const [seenMode, setSeenMode] = useState(mode)
  if (seenMode !== mode) {
    setSeenMode(mode)
    if (box.instant) setBox({ ...box, instant: false })
  }
  useLayoutEffect(() => {
    if (!area) return
    let viewport = ''
    const update = () => {
      const now = `${window.innerWidth}x${window.innerHeight}`
      const instant = now !== viewport
      viewport = now
      const style = getComputedStyle(area)
      const pad = (value: string) => Number.parseFloat(value) || 0
      const rect = area.getBoundingClientRect()
      const right = pad(style.paddingRight)
      // Fractional sizes, rounded once: whole-pixel parts of a growing slot and a shrinking area
      // need not add up to the same total.
      const width = Math.round(rect.width - pad(style.paddingLeft) - right)
      const height = Math.round(
        rect.height - pad(style.paddingTop) - pad(style.paddingBottom) + (slot?.getBoundingClientRect().height ?? 0),
      )
      const reach = width / 2 + right - SHEET_EDGE
      setBox((b) => (b.width === width && b.height === height && b.reach === reach ? b : { width, height, reach, instant }))
    }
    update()
    const observer = new ResizeObserver(update)
    observer.observe(area)
    if (slot) observer.observe(slot)
    window.addEventListener('resize', update)
    return () => {
      observer.disconnect()
      window.removeEventListener('resize', update)
    }
  }, [area, slot])
  return box
}
