interface GainFields {
  rgTrackGain: number | null
  rgTrackPeak: number | null
  rgAlbumGain: number | null
  rgAlbumPeak: number | null
}

interface MeasuredGain {
  gain: number
  peak: number
}

type Mode = 'off' | 'track' | 'album'

function finite(n: number | null | undefined): n is number {
  return typeof n === 'number' && Number.isFinite(n)
}

export function hasReplayGain(track: GainFields): boolean {
  return finite(track.rgTrackGain) || finite(track.rgAlbumGain)
}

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

export function sliderToGain(v: number): number {
  const x = Math.min(1, Math.max(0, v))
  return x * x
}
