import type { PlayOrigin, Track, TrackSegment } from '../../lib/api/types.ts'

export interface EntrySegment {
  position: number
  start: number
  end: number
  track: Track
}

export type PlayableTrack = Track & {
  streamUrlOverride?: string
  isRadio?: boolean
  autoAdded?: boolean
  segment?: EntrySegment
  from?: string
  fromName?: string
  origin?: PlayOrigin
}

export function segmentEntry(track: Track, segment: TrackSegment, fallbackTitle: string): PlayableTrack {
  const start = segment.startMs / 1000
  const end = segment.endMs / 1000
  return {
    ...track,
    title: segment.title || fallbackTitle,
    artist: segment.artist || track.artist,
    duration: Math.max(0, end - start),
    instrumental: segment.instrumental,
    program: false,
    segmentCount: 0,
    segment: { position: segment.position, start, end, track },
  }
}

export function fileTime(entry: PlayableTrack | undefined, time: number): number {
  return entry?.segment ? entry.segment.start + time : time
}

export function entryTime(entry: Pick<PlayableTrack, 'segment'> | undefined, fileSeconds: number): number {
  const segment = entry?.segment
  if (!segment) return fileSeconds
  return fileSeconds >= segment.start && fileSeconds < segment.end ? fileSeconds - segment.start : 0
}

export type RepeatMode = 'off' | 'all' | 'one'
export type PlayerPanel = 'none' | 'queue' | 'lyrics'

export const STREAM_QUALITIES = ['original', '320', '192', '128'] as const
export type StreamQuality = (typeof STREAM_QUALITIES)[number]

export const TRANSCODE_FORMATS = ['mp3', 'opus', 'aac'] as const
export type TranscodeFormat = (typeof TRANSCODE_FORMATS)[number]

export const REPLAY_GAIN_MODES = ['off', 'track', 'album'] as const
export type ReplayGainMode = (typeof REPLAY_GAIN_MODES)[number]

export function isLive(track: PlayableTrack | undefined | null): boolean {
  return !!track?.isRadio
}
