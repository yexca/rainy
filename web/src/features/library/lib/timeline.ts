type Dated = { date: string; year: number }

export interface TrackDate {
  year: number
  month: number
  day: number
}

// The forms `util.NormalizeDate` takes in Go.
const SEP = /^(\d{4})(?:([-./])(\d{1,2})(?:([-./])(\d{1,2})(?:[T ]\d{1,2}:\d{2}(?::\d{2}(?:\.\d+)?)?(?:Z|[+-]\d{2}(?::?\d{2})?)?)?)?)?$/
const COMPACT = /^(\d{4})(\d{2})(\d{2})$/
const KANJI = /^(\d{4})年(?:(\d{1,2})月(?:(\d{1,2})日)?)?$/

export function parseTrackDate(raw: string): TrackDate | null {
  const s = raw.trim()
  let parts: (string | undefined)[]
  const sep = SEP.exec(s)
  if (sep) {
    if (sep[4] && sep[4] !== sep[2]) return null
    parts = [sep[1], sep[3], sep[5]]
  } else {
    const other = COMPACT.exec(s) ?? KANJI.exec(s)
    if (!other) return null
    parts = [other[1], other[2], other[3]]
  }
  const [year, month, day] = parts.map((p) => (p ? Number(p) : 0))
  if (year < 1000 || year > 2999) return null
  if (parts[1] === undefined) return { year, month: 0, day: 0 }
  if (month < 1 || month > 12) return null
  if (parts[2] === undefined) return { year, month, day: 0 }
  if (day < 1 || new Date(Date.UTC(year, month - 1, day)).getUTCDate() !== day) return null
  return { year, month, day }
}

export function dateKey(date: TrackDate): string {
  const pad = (n: number) => String(n).padStart(2, '0')
  return [String(date.year), date.month ? pad(date.month) : '', date.day ? pad(date.day) : ''].filter(Boolean).join('-')
}

export function trackDate(track: Dated): TrackDate | null {
  return parseTrackDate(track.date) ?? (track.year > 0 ? { year: track.year, month: 0, day: 0 } : null)
}

export function offersTimeline(tracks: readonly Dated[]): boolean {
  if (tracks.length < 2) return false
  const days = tracks.map(trackDate).filter((d): d is TrackDate => !!d && d.day > 0)
  if (days.length * 5 < tracks.length * 4) return false
  return new Set(days.map(dateKey)).size * 2 > days.length
}

export function hasEpisodeDates(tracks: readonly Dated[]): boolean {
  return tracks.some((t) => (trackDate(t)?.month ?? 0) > 0)
}

function compareKnown(a: TrackDate, b: TrackDate): number {
  if (a.year !== b.year || !a.month || !b.month) return a.year - b.year
  if (a.month !== b.month || !a.day || !b.day) return a.month - b.month
  return a.day - b.day
}

const precision = (date: TrackDate) => (date.day ? 3 : date.month ? 2 : 1)

export function dateSpan(tracks: readonly Dated[]): { first: TrackDate; last: TrackDate } | null {
  let first: TrackDate | null = null
  let last: TrackDate | null = null
  for (const track of tracks) {
    const date = trackDate(track)
    if (!date) continue
    const toFirst = first ? compareKnown(date, first) : -1
    if (toFirst < 0 || (toFirst === 0 && first && precision(date) > precision(first))) first = date
    const toLast = last ? compareKnown(date, last) : 1
    if (toLast > 0 || (toLast === 0 && last && precision(date) > precision(last))) last = date
  }
  return first && last ? { first, last } : null
}

export function timelineOrder<T extends Dated>(tracks: readonly T[]): T[] {
  const keyed = tracks.map((track, index) => ({ track, index, date: trackDate(track) }))
  keyed.sort((a, b) => {
    if (!a.date || !b.date) return a.date ? -1 : b.date ? 1 : a.index - b.index
    return a.date.year - b.date.year || a.date.month - b.date.month || a.date.day - b.date.day || a.index - b.index
  })
  return keyed.map((k) => k.track)
}
