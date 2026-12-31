import { api } from '@/lib/api/endpoints'

import type { PlaybackPrefs } from '../prefs'
import type { PlayableTrack, TranscodeFormat } from '../types'
import { canPlayNatively, playableFormat } from './audio-support'

export interface StreamPlan {
  url: string
  transcoded: boolean
  live: boolean
  offset: number
  format?: TranscodeFormat
  bitrate?: number
}

const LOSSLESS_SUFFIXES = new Set(['flac', 'wav', 'aif', 'aiff', 'ape', 'wv', 'alac', 'dsf', 'dff', 'tta'])
const LOSSLESS_CODECS = ['flac', 'alac', 'pcm', 'wav', 'aiff', 'ape', 'monkey', 'wavpack', 'tta', 'dsd']
const LOSSY_CODECS = ['aac', 'mp3', 'mpeg', 'vorbis', 'opus', 'speex', 'musepack', 'mpc']

/** The same lists and order as the server's `transcode.IsLossless`. */
export function isLossless(track: Pick<PlayableTrack, 'suffix' | 'codec' | 'bitDepth'>): boolean {
  if (LOSSLESS_SUFFIXES.has(track.suffix.toLowerCase())) return true
  const codec = track.codec.toLowerCase()
  if (LOSSLESS_CODECS.some((c) => codec.includes(c))) return true
  if (LOSSY_CODECS.some((c) => codec.includes(c))) return false
  return track.bitDepth > 0
}

const FALLBACK_BITRATE = 320
const MIN_OFFSET = 0.1

export function planStream(track: PlayableTrack, prefs: Pick<PlaybackPrefs, 'quality' | 'format'>, startAt = 0): StreamPlan {
  if (track.isRadio) {
    return { url: track.streamUrlOverride ?? '', transcoded: false, live: true, offset: 0 }
  }
  const cap = prefs.quality === 'original' ? 0 : Number(prefs.quality)
  let bitrate = 0
  if (!canPlayNatively(track)) {
    bitrate = cap || FALLBACK_BITRATE
  } else if (cap > 0 && (isLossless(track) || track.bitrate <= 0 || track.bitrate > cap)) {
    bitrate = cap
  }
  if (bitrate === 0) {
    return { url: api.streamUrl(track.id, { format: 'raw' }), transcoded: false, live: false, offset: 0 }
  }
  const format = playableFormat(prefs.format)
  const offset = startAt >= MIN_OFFSET ? startAt : 0
  return {
    url: api.streamUrl(track.id, { format, bitrate, offset }),
    transcoded: true,
    live: false,
    offset,
    format,
    bitrate,
  }
}
