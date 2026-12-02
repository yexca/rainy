/** ReplayGain tags of a track (gains in dB, peaks with 1 = full scale). */
interface GainFields {
  rgTrackGain: number | null
  rgTrackPeak: number | null
  rgAlbumGain: number | null
  rgAlbumPeak: number | null
}

/** What the server measured for a track's file, in the same terms. */
interface MeasuredGain {
  gain: number
  peak: number
}

type Mode = 'off' | 'track' | 'album'

function finite(n: number | null | undefined): n is number {
  return typeof n === 'number' && Number.isFinite(n)
}

/** Whether a track has a ReplayGain tag; others use the loudness the server measures. */
export function hasReplayGain(track: GainFields): boolean {
  return finite(track.rgTrackGain) || finite(track.rgAlbumGain)
}

/**
 * Linear volume factor (0..1] for ReplayGain. Album mode falls back to the track gain (and vice
 * versa), and tracks without ReplayGain tags to their measured loudness, or unity while it is
 * unknown; peaks prevent clipping. HTMLMediaElement volume can't exceed 1, so positive gains are
 * capped at unity.
 */
export function replayGainFactor(track: GainFields | undefined, mode: Mode, measured?: MeasuredGain): number {
  if (!track || mode === 'off') return 1
  const album = mode === 'album'
  const tagged = hasReplayGain(track)
  const gain = !tagged
    ? measured?.gain
    : album
      ? (track.rgAlbumGain ?? track.rgTrackGain)
      : (track.rgTrackGain ?? track.rgAlbumGain)
  if (!finite(gain)) return 1
  const peak = !tagged
    ? measured?.peak
    : album
      ? (track.rgAlbumPeak ?? track.rgTrackPeak)
      : (track.rgTrackPeak ?? track.rgAlbumPeak)
  let factor = 10 ** (gain / 20)
  if (finite(peak) && peak > 0) factor = Math.min(factor, 1 / peak)
  return Math.min(1, Math.max(0, factor))
}

/** Perceptual volume curve: slider position (0..1) → element gain. */
export function sliderToGain(v: number): number {
  const x = Math.min(1, Math.max(0, v))
  return x * x
}
