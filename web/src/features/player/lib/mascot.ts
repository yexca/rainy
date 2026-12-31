import type { ClipRect } from './dock.ts'

const MAX_COVERED = 0.5

export function coversControl(box: ClipRect, controls: Iterable<ClipRect>): boolean {
  for (const c of controls) {
    const area = (c.right - c.left) * (c.bottom - c.top)
    if (!(area > 0)) continue
    const width = Math.min(box.right, c.right) - Math.max(box.left, c.left)
    const height = Math.min(box.bottom, c.bottom) - Math.max(box.top, c.top)
    if (width > 0 && height > 0 && width * height >= area * MAX_COVERED) return true
  }
  return false
}
