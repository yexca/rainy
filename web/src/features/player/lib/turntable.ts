/**
 * Geometry of the stage's turntable (docs/architecture/contract.md §9.4), in the units of its
 * 112 × 100 box: the record on the left, the tonearm's pivot in the top-right corner; and the
 * timing of the cover turning into the record. No imports, so `node --test` can run it
 * (web/tests/turntable.test.ts).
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
/** The tonearm's base around its pivot. */
export const TONEARM_BASE_RADIUS = 7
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

/** The record's own square, in turntable units: the stage sizes the record and the rest follows. */
const RECORD_SIZE = 2 * RECORD_RADIUS

/** How far the turntable reaches around the record, as fractions of the record's size. */
export const TURNTABLE_AROUND = {
  width: TURNTABLE_WIDTH / RECORD_SIZE,
  height: TURNTABLE_HEIGHT / RECORD_SIZE,
  above: (RECORD_CENTER.y - RECORD_RADIUS) / RECORD_SIZE,
  below: (TURNTABLE_HEIGHT - RECORD_CENTER.y - RECORD_RADIUS) / RECORD_SIZE,
  /** The record's centre left of the turntable's, so the whole turntable is centred. */
  shift: (RECORD_CENTER.x - TURNTABLE_WIDTH / 2) / RECORD_SIZE,
} as const

/**
 * How far the turntable reaches right of the record's centre (the tonearm's base), as a fraction
 * of the record's size. The phone sheet centres the record, so the arm needs this much room.
 */
export const TURNTABLE_REACH = (TONEARM_PIVOT.x + TONEARM_BASE_RADIUS - RECORD_CENTER.x) / RECORD_SIZE

/**
 * The record's size on the phone sheet, centred in its artwork area: as wide as the area's content
 * at most, with the tonearm inside `reach` (px right of the area's centre) and the turntable
 * inside `height` (px).
 */
export function sheetRecordSize(area: { width: number; height: number; reach: number }): number {
  return Math.max(0, Math.min(area.width, area.reach / TURNTABLE_REACH, area.height / TURNTABLE_AROUND.height))
}

/** The stage's open / close curve, shared by the cover turning into the record and back. */
export const TURNTABLE_EASE = [0.32, 0.72, 0, 1] as const
/** How long the cover takes to become the record, and back (s). */
export const MORPH_S = 0.5
/** Going back, the arm swings clear first (s). */
export const MORPH_BACK_DELAY_S = 0.08
