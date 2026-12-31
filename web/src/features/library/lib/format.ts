import type { Track } from '@/lib/api/types'
import { formatSampleRate } from '@/lib/format'
import { currentLocale } from '@/lib/i18n'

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
  const c = codec.toLowerCase()
  if (c.includes('flac')) return 'FLAC'
  if (['m4a', 'm4b', 'mp4'].includes(lower)) {
    if (c.includes('alac')) return 'ALAC'
    if (c.includes('aac') || !c) return 'AAC'
    return c.slice(c.lastIndexOf('/') + 1).toUpperCase()
  }
  return lower.toUpperCase()
}

export function formatQuality(tracks: readonly Track[]): string {
  const known = tracks.filter((t) => t.suffix)
  const label = mostCommon(known.map((t) => formatLabel(t.suffix, t.codec)))
  if (!label) return ''
  const same = known.filter((t) => formatLabel(t.suffix, t.codec) === label)
  if (same.every((t) => t.lossless)) {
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
  if (!track.suffix) return ''
  const label = formatLabel(track.suffix, track.codec)
  if (track.lossless) {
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
