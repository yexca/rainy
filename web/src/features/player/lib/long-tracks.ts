/**
 * Long songs (docs/architecture/contract.md §9.2): with the playback pref `skipLongTracks` on,
 * songs of `longTrackMinutes` or more are left out when songs are queued (`queue-filter.ts`).
 * Pure functions without imports so they can be unit-tested (web/tests/long-tracks.test.ts).
 */

/** The fields of a queue entry these helpers read. */
export interface LongTrackItem {
  /** Seconds; 0 = unknown. */
  duration: number
  isRadio?: boolean
  /** Program episode (`Track.program`): long by nature, never skipped. */
  program?: boolean
}

/** Default limit in minutes. */
export const DEFAULT_LONG_TRACK_MINUTES = 10
/** Range of the limit in minutes. */
export const MIN_LONG_TRACK_MINUTES = 1
export const MAX_LONG_TRACK_MINUTES = 600

/**
 * True for a song at least `limitSeconds` long (live radio, program episodes and unknown
 * durations never are).
 */
export function isLongTrack(track: LongTrackItem, limitSeconds: number): boolean {
  return !track.isRadio && !track.program && limitSeconds > 0 && track.duration >= limitSeconds
}

/** Clamps a limit in minutes to the allowed whole-minute range (`fallback` when not a number). */
export function clampLongTrackMinutes(value: unknown, fallback = DEFAULT_LONG_TRACK_MINUTES): number {
  if (typeof value !== 'number' || !Number.isFinite(value)) return fallback
  return Math.min(MAX_LONG_TRACK_MINUTES, Math.max(MIN_LONG_TRACK_MINUTES, Math.round(value)))
}
