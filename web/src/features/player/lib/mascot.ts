/** When the mascot companion steps aside (docs/development/design.md#mascot). Pure, for the tests. */
import type { ClipRect } from './dock.ts'

/** Share of a control's area she may cover while it still counts as in reach. */
const MAX_COVERED = 0.5

/** Whether her box, standing, would cover half or more of any of the controls (viewport boxes). */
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
