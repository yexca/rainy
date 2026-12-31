import type { Track } from '@/lib/api/types'
import { formatSampleRate } from '@/lib/format'
import { currentLocale } from '@/lib/i18n'

const LOSSLESS = new Set(['flac', 'alac', 'wav', 'aif', 'aiff', 'ape', 'wv', 'tta', 'dsf', 'dff'])

function mostCommon<T>(values: readonly T[]): T | undefined {
  const counts = new Map<T, number>()
  let best: T | undefined
  let bestCount = 0
  for (const value of values) {
    const n = (counts.get(value) ?? 0) + 1
    counts.set(value, n)
    if (n > bestCount) {
      best = value
      bestCount = n
    }
  }
  return best
}

export function formatLabel(suffix: string, codec: string): string {
  const lower = suffix.toLowerCase()
  if (['m4a', 'm4b', 'mp4'].includes(lower)) {
    const c = codec.toLowerCase()
    if (c.includes('alac')) return 'ALAC'
    if (c.includes('aac') || !c) return 'AAC'
    return codec.toUpperCase()
  }
  return lower.toUpperCase()
}

export function formatQuality(tracks: readonly Track[]): string {
  if (tracks.length === 0) return ''
  const suffix = mostCommon(tracks.map((t) => t.suffix.toLowerCase()).filter(Boolean))
  if (!suffix) return ''
  const same = tracks.filter((t) => t.suffix.toLowerCase() === suffix)
  const label = formatLabel(suffix, same[0]?.codec ?? '')
  if (LOSSLESS.has(suffix) || label === 'ALAC') {
    const depth = mostCommon(same.map((t) => t.bitDepth).filter((n) => n > 0))
    const rate = mostCommon(same.map((t) => t.sampleRate).filter((n) => n > 0))
    const parts = [depth ? `${depth}-bit` : '', rate ? formatSampleRate(rate) : ''].filter(Boolean)
    return parts.length > 0 ? `${label} · ${parts.join(' / ')}` : label
  }
  const bitrates = same.map((t) => t.bitrate).filter((n) => n > 0)
  if (bitrates.length === 0) return label
  const avg = Math.round(bitrates.reduce((a, b) => a + b, 0) / bitrates.length)
  return `${label} · ${avg} kbps`
}

export function trackQuality(track: Track): string {
  const suffix = track.suffix.toLowerCase()
  if (!suffix) return ''
  const label = formatLabel(suffix, track.codec)
  if (LOSSLESS.has(suffix) || label === 'ALAC') {
    const khz =
      track.sampleRate > 0
        ? new Intl.NumberFormat(currentLocale(), { maximumFractionDigits: 1 }).format(track.sampleRate / 1000)
        : ''
    if (track.bitDepth > 0 && khz) return `${label} ${track.bitDepth}/${khz}`
    if (khz) return `${label} ${khz} kHz`
    if (track.bitDepth > 0) return `${label} ${track.bitDepth}-bit`
    return label
  }
  return track.bitrate > 0 ? `${label} ${track.bitrate} kbps` : label
}

export function totalDuration(tracks: readonly Track[]): number {
  return tracks.reduce((sum, t) => sum + (Number.isFinite(t.duration) ? t.duration : 0), 0)
}

export function formatReleaseDate(date: string, locale: string): string {
  const match = /^(\d{4})-(\d{2})(?:-(\d{2}))?$/.exec(date)
  if (!match) return date
  const [, y, m, d] = match
  const value = new Date(Date.UTC(Number(y), Number(m) - 1, d ? Number(d) : 1))
  const options: Intl.DateTimeFormatOptions = d
    ? { year: 'numeric', month: 'long', day: 'numeric', timeZone: 'UTC' }
    : { year: 'numeric', month: 'long', timeZone: 'UTC' }
  return new Intl.DateTimeFormat(locale, options).format(value)
}

export function formatGenres(genre: string): string {
  return genre
    .split(/\s*;\s*/)
    .filter(Boolean)
    .join(', ')
}
