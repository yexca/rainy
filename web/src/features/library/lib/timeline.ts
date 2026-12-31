type Dated = { releaseDate: string }

export interface DateSpan {
  first: string
  last: string
}

const compare = (a: string, b: string) => (a < b ? -1 : a > b ? 1 : 0)

export function offersTimeline(tracks: readonly Dated[]): boolean {
  if (tracks.length < 2) return false
  const days = tracks.map((t) => t.releaseDate).filter((d) => d.length === 'YYYY-MM-DD'.length)
  if (days.length * 5 < tracks.length * 4) return false
  return new Set(days).size * 2 > days.length
}

function compareKnown(a: string, b: string): number {
  const known = Math.min(a.length, b.length)
  return compare(a.slice(0, known), b.slice(0, known))
}

export function dateSpan(tracks: readonly Dated[]): DateSpan | null {
  let first = ''
  let last = ''
  for (const { releaseDate: date } of tracks) {
    if (!date) continue
    const toFirst = first ? compareKnown(date, first) : -1
    if (toFirst < 0 || (toFirst === 0 && date.length > first.length)) first = date
    const toLast = last ? compareKnown(date, last) : 1
    if (toLast > 0 || (toLast === 0 && date.length > last.length)) last = date
  }
  return first ? { first, last } : null
}

export function timelineOrder<T extends Dated>(tracks: readonly T[]): T[] {
  return [...tracks].sort((a, b) =>
    a.releaseDate && b.releaseDate ? compare(a.releaseDate, b.releaseDate) : Number(!a.releaseDate) - Number(!b.releaseDate),
  )
}
