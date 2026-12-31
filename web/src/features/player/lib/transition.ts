import type { SoundSpan, Track } from '../../../lib/api/types.ts'

const MAX_OVERLAP = 8
const MAX_OVERLAP_PART = 0.25
const MAX_LEAD = 3
const LEAD_IN = 0.1

export type TransitionSong = Pick<Track, 'duration' | 'albumId' | 'discNumber' | 'trackNumber' | 'program'> & {
  isRadio?: boolean
  segment?: unknown
}

export interface Transition {
  start: number
  cue: { at: number; end: number } | null
}

export function canTransition(song: TransitionSong): boolean {
  return !song.isRadio && !song.program && !song.segment
}

export function followsOnAlbum(song: TransitionSong, next: TransitionSong): boolean {
  if (!song.albumId || song.albumId !== next.albumId) return false
  if (!song.trackNumber || !next.trackNumber) return true
  if (song.discNumber === next.discNumber) return next.trackNumber === song.trackNumber + 1
  return next.discNumber === song.discNumber + 1 && next.trackNumber === 1
}

function valid(sound: SoundSpan | undefined): SoundSpan | undefined {
  return sound && sound.end > sound.start ? sound : undefined // a silent file has none
}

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
  const lead = b ? Math.min(b.rise - b.start, tail, MAX_LEAD) : 0
  const longest = Math.min(MAX_OVERLAP, end * MAX_OVERLAP_PART, next.duration > 0 ? next.duration * MAX_OVERLAP_PART : Infinity)
  return { start, cue: { at: end - Math.min(tail + lead, longest), end } }
}

export function fadeOutGain(progress: number): number {
  return Math.cos((Math.min(1, Math.max(0, progress)) * Math.PI) / 2)
}
