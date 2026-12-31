import { api } from '@/lib/api/endpoints'
import type { AuthStatus } from '@/lib/api/types'
import { authQueryKey, queryClient } from '@/lib/query-client'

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

const FALLBACK_BITRATE = 320
const MIN_OFFSET = 0.1

function serverConverts(format: TranscodeFormat): boolean {
  return queryClient.getQueryData<AuthStatus>(authQueryKey)?.transcodeFormats.includes(format) ?? true
}

export function planStream(track: PlayableTrack, prefs: Pick<PlaybackPrefs, 'quality' | 'format'>, startAt = 0): StreamPlan {
  if (track.isRadio) {
    return { url: track.streamUrlOverride ?? '', transcoded: false, live: true, offset: 0 }
  }
  const cap = prefs.quality === 'original' ? 0 : Number(prefs.quality)
  let bitrate = 0
  if (!canPlayNatively(track)) {
    bitrate = cap || FALLBACK_BITRATE
  } else if (cap > 0 && (track.lossless || track.bitrate <= 0 || track.bitrate > cap)) {
    bitrate = cap
  }
  const format = playableFormat(prefs.format)
  if (bitrate === 0 || !serverConverts(format)) {
    return { url: api.streamUrl(track.id, { format: 'raw' }), transcoded: false, live: false, offset: 0 }
  }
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
