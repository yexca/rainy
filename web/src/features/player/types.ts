/**
 * Types shared by the player and the features that feed it (library, radio).
 *
 * Radio contract (library ↔ player): a radio station is queued as a `PlayableTrack` with
 * `isRadio: true` and `streamUrlOverride` set to the station's stream URL. For such items the
 * engine plays `streamUrlOverride` as-is, disables seeking, scrobbling, preloading and the
 * server-side queue sync, and the UI shows a "Live" badge instead of a scrubber.
 */
import type { PlayOrigin, Track, TrackSegment } from '../../lib/api/types.ts'

/**
 * The song of a segment entry: where it lies in the file (seconds) and the track it comes from.
 * The entry itself carries the song's title, artist and duration.
 */
export interface EntrySegment {
  position: number
  /** Seconds from the start of the file. */
  start: number
  end: number
  /** The whole track, as the library knows it. */
  track: Track
}

export type PlayableTrack = Track & {
  /** Play this URL instead of `/api/stream/{id}` (internet radio). */
  streamUrlOverride?: string
  /** Live stream: no duration, no seeking, no scrobbling. */
  isRadio?: boolean
  /** Added by infinite mode or "Play similar songs" (shown as a suggestion; "Add to queue" goes before these). */
  autoAdded?: boolean
  /**
   * A song inside the track's file (segment contract): the engine plays only `start`–`end` of
   * the file and reports times relative to `start`.
   */
  segment?: EntrySegment
  /**
   * The in-app path the entry was played from: the page that was open, or the collection a card
   * played. Double-clicking the Now Playing artwork goes back there (`lib/play-source.ts`).
   */
  from?: string
  /** The name of that page when the entry was queued (its title, or the collection's name). */
  fromName?: string
  /** How the entry got into the queue, kept with its plays; read it with `playOrigin` (`lib/play-source.ts`). */
  origin?: PlayOrigin
}

/**
 * A queue entry that plays one segment of a track: titled after the song (artist: the song's,
 * else the track's), as long as the song, and never a program episode (no bookmarks).
 */
export function segmentEntry(track: Track, segment: TrackSegment, fallbackTitle: string): PlayableTrack {
  const start = segment.startMs / 1000
  const end = segment.endMs / 1000
  return {
    ...track,
    title: segment.title || fallbackTitle,
    artist: segment.artist || track.artist,
    duration: Math.max(0, end - start),
    program: false,
    segmentCount: 0,
    segment: { position: segment.position, start, end, track },
  }
}

/** The file time (seconds) of a time within an entry. */
export function fileTime(entry: PlayableTrack | undefined, time: number): number {
  return entry?.segment ? entry.segment.start + time : time
}

/**
 * The time within an entry (seconds) of a file time, the inverse of {@link fileTime}: 0 when it
 * lies outside the entry's segment (the server queue keeps file positions, §7.4).
 */
export function entryTime(entry: Pick<PlayableTrack, 'segment'> | undefined, fileSeconds: number): number {
  const segment = entry?.segment
  if (!segment) return fileSeconds
  return fileSeconds >= segment.start && fileSeconds < segment.end ? fileSeconds - segment.start : 0
}

export type RepeatMode = 'off' | 'all' | 'one'
export type PlayerPanel = 'none' | 'queue' | 'lyrics'

/** Streaming quality: `original` = the file as stored (transcoded only if the browser can't play it). */
export const STREAM_QUALITIES = ['original', '320', '192', '128'] as const
export type StreamQuality = (typeof STREAM_QUALITIES)[number]

export const TRANSCODE_FORMATS = ['mp3', 'opus', 'aac'] as const
export type TranscodeFormat = (typeof TRANSCODE_FORMATS)[number]

export const REPLAY_GAIN_MODES = ['off', 'track', 'album'] as const
export type ReplayGainMode = (typeof REPLAY_GAIN_MODES)[number]

/** True for live radio entries. */
export function isLive(track: PlayableTrack | undefined | null): boolean {
  return !!track?.isRadio
}
