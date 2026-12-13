/**
 * Geometry of the stage's turntable (docs/architecture/contract.md §9.4), in the units of its
 * 112 × 100 box: the record on the left, the tonearm's pivot in the top-right corner. No
 * imports, so `node --test` can run it (web/tests/turntable.test.ts).
 */

export const TURNTABLE_WIDTH = 112
export const TURNTABLE_HEIGHT = 100

export const RECORD_CENTER = { x: 48, y: 50 } as const
export const RECORD_RADIUS = 46
/** The platter's rim around the record. */
export const RIM_RADIUS = 48.5
export const LABEL_RADIUS = 16.5
export const SPINDLE_RADIUS = 1.4

export const TONEARM_PIVOT = { x: 104, y: 12 } as const
/** Pivot to stylus. At 0° the arm hangs straight down, clear of the record. */
export const TONEARM_LENGTH = 72
/** Where the arm rests while the record stops (degrees, clockwise). */
export const TONEARM_REST = -3

/** The stylus starts a song on the outer groove and ends it just outside the label. */
const OUTER_GROOVE = 43
const INNER_GROOVE = 21

const RAD = Math.PI / 180
const PIVOT_TO_CENTER = Math.hypot(TONEARM_PIVOT.x - RECORD_CENTER.x, TONEARM_PIVOT.y - RECORD_CENTER.y)
const PIVOT_BEARING = Math.atan2(RECORD_CENTER.y - TONEARM_PIVOT.y, TONEARM_PIVOT.x - RECORD_CENTER.x)

/** Where the stylus is with the arm turned `degrees` clockwise. */
export function stylusAt(degrees: number): { x: number; y: number } {
  const a = degrees * RAD
  return { x: TONEARM_PIVOT.x - TONEARM_LENGTH * Math.sin(a), y: TONEARM_PIVOT.y + TONEARM_LENGTH * Math.cos(a) }
}

/** The arm's angle that puts the stylus `radius` from the record's centre (the first one it reaches). */
function angleForRadius(radius: number): number {
  const reach = (PIVOT_TO_CENTER ** 2 + TONEARM_LENGTH ** 2 - radius ** 2) / (2 * TONEARM_LENGTH)
  return (Math.asin(reach / PIVOT_TO_CENTER) - PIVOT_BEARING) / RAD
}

/**
 * The arm's angle `progress` (0–1) into a song: the groove runs in at an even pace, so the
 * stylus moves from the outer groove to the inner one in step with the song.
 */
export function tonearmAngle(progress: number): number {
  const p = Number.isFinite(progress) ? Math.min(1, Math.max(0, progress)) : 0
  return angleForRadius(OUTER_GROOVE - (OUTER_GROOVE - INNER_GROOVE) * p)
}
