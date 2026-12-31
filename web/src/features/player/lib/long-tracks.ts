export interface LongTrackItem {
  duration: number
  isRadio?: boolean
  program?: boolean
}

export const DEFAULT_LONG_TRACK_MINUTES = 10
export const MIN_LONG_TRACK_MINUTES = 1
export const MAX_LONG_TRACK_MINUTES = 600

export function isLongTrack(track: LongTrackItem, limitSeconds: number): boolean {
  return !track.isRadio && !track.program && limitSeconds > 0 && track.duration >= limitSeconds
}

export function clampLongTrackMinutes(value: unknown, fallback = DEFAULT_LONG_TRACK_MINUTES): number {
  if (typeof value !== 'number' || !Number.isFinite(value)) return fallback
  return Math.min(MAX_LONG_TRACK_MINUTES, Math.max(MIN_LONG_TRACK_MINUTES, Math.round(value)))
}
