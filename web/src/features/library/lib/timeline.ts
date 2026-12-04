/**
 * The timeline layout of an album page: episodes or uploads that each carry their own date are
 * shown by date (grouped by year) instead of by track number. Program shows always use it; other
 * albums offer it when their songs' dates differ (the choice is remembered by `album-layout.ts`).
 */

/** The fields of a track the timeline reads. */
type Dated = { date: string; year: number }

/** A tag date's known parts (`month`/`day` 0 when the tag lacks them). */
export interface TrackDate {
  year: number
  month: number
  day: number
}

// The forms util.NormalizeDate accepts (docs/user/library.md): 2023, 2023-05, 2023.5.4, 2023/05/04
// (one separator kind), an ISO time after a day, 20230504 and 2023年5月4日.
const SEP = /^(\d{4})(?:([-./])(\d{1,2})(?:([-./])(\d{1,2})(?:[T ]\d{1,2}:\d{2}(?::\d{2}(?:\.\d+)?)?(?:Z|[+-]\d{2}(?::?\d{2})?)?)?)?)?$/
const COMPACT = /^(\d{4})(\d{2})(\d{2})$/
const KANJI = /^(\d{4})年(?:(\d{1,2})月(?:(\d{1,2})日)?)?$/

/** Parses a raw DATE tag like the server does; `null` when it is not a valid date. */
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

/** `YYYY`, `YYYY-MM` or `YYYY-MM-DD`, which sorts in time order. */
export function dateKey(date: TrackDate): string {
  const pad = (n: number) => String(n).padStart(2, '0')
  return [String(date.year), date.month ? pad(date.month) : '', date.day ? pad(date.day) : ''].filter(Boolean).join('-')
}

/** A track's date: its DATE tag, else its year alone. */
export function trackDate(track: Dated): TrackDate | null {
  return parseTrackDate(track.date) ?? (track.year > 0 ? { year: track.year, month: 0, day: 0 } : null)
}

/**
 * Whether an album's songs each carry their own day, such as uploads or episodes collected into
 * one album: at least four in five songs have a full date, and more than half of those dates differ.
 * An album whose songs share one release date, or only carry a year, does not qualify.
 */
export function offersTimeline(tracks: readonly Dated[]): boolean {
  if (tracks.length < 2) return false
  const days = tracks.map(trackDate).filter((d): d is TrackDate => !!d && d.day > 0)
  if (days.length * 5 < tracks.length * 4) return false
  return new Set(days.map(dateKey)).size * 2 > days.length
}

/** Whether a program show has a date to show: any episode with a month or day. */
export function hasEpisodeDates(tracks: readonly Dated[]): boolean {
  return tracks.some((t) => (trackDate(t)?.month ?? 0) > 0)
}

/** Compares only the parts both dates know, so `2021` and `2021-03-01` compare equal. */
function compareKnown(a: TrackDate, b: TrackDate): number {
  if (a.year !== b.year || !a.month || !b.month) return a.year - b.year
  if (a.month !== b.month || !a.day || !b.day) return a.month - b.month
  return a.day - b.day
}

const precision = (date: TrackDate) => (date.day ? 3 : date.month ? 2 : 1)

/**
 * The earliest and latest dates of the songs, or `null` without any. A year or month alone gives
 * way to a fuller date within it at the same end (`2021-03-01` over `2021`).
 */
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

/**
 * The songs in timeline order: by date, a year or month alone before the days within it, songs
 * without a date last, and songs of one date in album order. Each year then heads one section,
 * and the list plays in the order it shows.
 */
export function timelineOrder<T extends Dated>(tracks: readonly T[]): T[] {
  const keyed = tracks.map((track, index) => ({ track, index, date: trackDate(track) }))
  keyed.sort((a, b) => {
    if (!a.date || !b.date) return a.date ? -1 : b.date ? 1 : a.index - b.index
    return a.date.year - b.date.year || a.date.month - b.date.month || a.date.day - b.date.day || a.index - b.index
  })
  return keyed.map((k) => k.track)
}
