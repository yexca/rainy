/**
 * Smart crossfade (docs/architecture/contract.md §9.4): when the next song starts, given where the sound
 * of both files starts, fades and ends. The song that ends is never cut: the next one starts
 * under its fade-out, or right after its last sound when it stops at full level.
 */
import type { SoundSpan, Track } from '../../../lib/api/types.ts'

/** The songs play together for at most this long (seconds), and at most this part of either. */
const MAX_OVERLAP = 8
const MAX_OVERLAP_PART = 0.25
/** How much of the next song's fade-in may lie under the end of the song before (seconds). */
const MAX_LEAD = 3
/** The next song starts this long before its first measured sound (seconds). */
const LEAD_IN = 0.1

export type TransitionSong = Pick<Track, 'duration' | 'albumId' | 'discNumber' | 'trackNumber' | 'program'> & {
  isRadio?: boolean
  segment?: unknown
}

/** Times are seconds into the files. */
export interface Transition {
  /** Where the next song starts: after the silence it opens with. */
  start: number
  /** Where in the song that ends that happens, and where its sound stops; `null`: when its file ends. */
  cue: { at: number; end: number } | null
}

/** A song of its own, which the server measures for a transition: no radio, program episode or part of a file. */
export function canTransition(song: TransitionSong): boolean {
  return !song.isRadio && !song.program && !song.segment
}

/**
 * Whether `next` follows `song` on their album, where the pause or the passage between them
 * belongs to the album. Songs without numbers count as following.
 */
export function followsOnAlbum(song: TransitionSong, next: TransitionSong): boolean {
  if (!song.albumId || song.albumId !== next.albumId) return false
  if (!song.trackNumber || !next.trackNumber) return true
  if (song.discNumber === next.discNumber) return next.trackNumber === song.trackNumber + 1
  return next.discNumber === song.discNumber + 1 && next.trackNumber === 1
}

function valid(sound: SoundSpan | undefined): SoundSpan | undefined {
  return sound && sound.end > sound.start ? sound : undefined // a silent file has none
}

/**
 * How `song` passes into `next`; `null`: one starts when the other's file ends, as without the
 * feature. `sound` and `nextSound` are what the server measured, if it did; `duration` is the
 * song's as the player knows it.
 */
export function planTransition(
  song: TransitionSong,
  sound: SoundSpan | undefined,
  next: TransitionSong,
  nextSound: SoundSpan | undefined,
  duration = song.duration,
): Transition | null {
  if (!canTransition(song) || !canTransition(next) || followsOnAlbum(song, next)) return null
  const a = valid(sound)
  const b = valid(nextSound)
  if (!a && !b) return null
  const start = b ? Math.max(0, b.start - LEAD_IN) : 0
  if (!a || !(duration > 0)) return { start, cue: null }
  const end = Math.min(a.end, duration)
  const tail = Math.max(0, end - a.fall)
  // A fade-in goes under a fade-out as long; a song that stops at once is not talked over.
  const lead = b ? Math.min(b.rise - b.start, tail, MAX_LEAD) : 0
  const longest = Math.min(MAX_OVERLAP, end * MAX_OVERLAP_PART, next.duration > 0 ? next.duration * MAX_OVERLAP_PART : Infinity)
  return { start, cue: { at: end - Math.min(tail + lead, longest), end } }
}

/** Volume factor of the song that ends, `progress` (0–1) through the overlap. */
export function fadeOutGain(progress: number): number {
  return Math.cos((Math.min(1, Math.max(0, progress)) * Math.PI) / 2)
}
