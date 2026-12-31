import { useLayoutEffect, useState } from 'react'

const SHEET_EDGE = 12

export interface SheetArea {
  width: number
  height: number
  reach: number
  instant: boolean
}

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
      // Rounded once: whole pixels of a growing slot and a shrinking area need not add up.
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
