export const TURNTABLE_WIDTH = 112
export const TURNTABLE_HEIGHT = 100

export const RECORD_CENTER = { x: 48, y: 50 } as const
export const RECORD_RADIUS = 46
export const RIM_RADIUS = 48.5
export const LABEL_RADIUS = 16.5
export const SPINDLE_RADIUS = 1.4

export const TONEARM_PIVOT = { x: 104, y: 12 } as const
export const TONEARM_BASE_RADIUS = 7
/** At 0° the arm hangs straight down from its pivot, clear of the record; angles turn it clockwise. */
export const TONEARM_LENGTH = 72
export const TONEARM_REST = -3

const OUTER_GROOVE = 43
const INNER_GROOVE = 21

const RAD = Math.PI / 180
const PIVOT_TO_CENTER = Math.hypot(TONEARM_PIVOT.x - RECORD_CENTER.x, TONEARM_PIVOT.y - RECORD_CENTER.y)
const PIVOT_BEARING = Math.atan2(RECORD_CENTER.y - TONEARM_PIVOT.y, TONEARM_PIVOT.x - RECORD_CENTER.x)

export function stylusAt(degrees: number): { x: number; y: number } {
  const a = degrees * RAD
  return { x: TONEARM_PIVOT.x - TONEARM_LENGTH * Math.sin(a), y: TONEARM_PIVOT.y + TONEARM_LENGTH * Math.cos(a) }
}

function angleForRadius(radius: number): number {
  const reach = (PIVOT_TO_CENTER ** 2 + TONEARM_LENGTH ** 2 - radius ** 2) / (2 * TONEARM_LENGTH)
  return (Math.asin(reach / PIVOT_TO_CENTER) - PIVOT_BEARING) / RAD
}

export function tonearmAngle(progress: number): number {
  const p = Number.isFinite(progress) ? Math.min(1, Math.max(0, progress)) : 0
  return angleForRadius(OUTER_GROOVE - (OUTER_GROOVE - INNER_GROOVE) * p)
}

const RECORD_SIZE = 2 * RECORD_RADIUS

export const TURNTABLE_AROUND = {
  width: TURNTABLE_WIDTH / RECORD_SIZE,
  height: TURNTABLE_HEIGHT / RECORD_SIZE,
  above: (RECORD_CENTER.y - RECORD_RADIUS) / RECORD_SIZE,
  below: (TURNTABLE_HEIGHT - RECORD_CENTER.y - RECORD_RADIUS) / RECORD_SIZE,
  shift: (RECORD_CENTER.x - TURNTABLE_WIDTH / 2) / RECORD_SIZE,
} as const

export const TURNTABLE_REACH = (TONEARM_PIVOT.x + TONEARM_BASE_RADIUS - RECORD_CENTER.x) / RECORD_SIZE

export function sheetRecordSize(area: { width: number; height: number; reach: number }): number {
  return Math.max(0, Math.min(area.width, area.reach / TURNTABLE_REACH, area.height / TURNTABLE_AROUND.height))
}

export const TURNTABLE_EASE = [0.32, 0.72, 0, 1] as const
export const MORPH_S = 0.5
export const MORPH_BACK_DELAY_S = 0.08
