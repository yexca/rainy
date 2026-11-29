/**
 * Row layout of the virtualized artists page. Rows come from section sizes alone (the A–Z
 * index of `GET /api/artists/index`, or the loaded list), so letter headers, the rail and
 * scroll positions exist before the artists they hold are loaded.
 */
import type { ArtistLetter } from '../../../lib/api/types.ts'

/** A run of artists `[start, start + count)` of the list, under a letter header unless `letter` is null. */
export interface ArtistSection {
  letter: string | null
  start: number
  count: number
}

export type ArtistRow =
  | { type: 'header'; letter: string }
  /** A grid row of the artists `[start, end)`. */
  | { type: 'cards'; start: number; end: number }
  /** A list row of one artist; `last` ends its section. */
  | { type: 'item'; index: number; last: boolean }

/** Sections from the index (one per letter), or a single unheaded one when not grouped. */
export function indexSections(letters: readonly ArtistLetter[], grouped: boolean): ArtistSection[] {
  if (!grouped) {
    const count = letters.reduce((n, l) => n + l.count, 0)
    return count > 0 ? [{ letter: null, start: 0, count }] : []
  }
  return letters.filter((l) => l.count > 0).map((l) => ({ letter: l.key, start: l.offset, count: l.count }))
}

export interface ArtistRows {
  rows: ArtistRow[]
  /** Row index of each letter's header. */
  letterRows: Map<string, number>
}

/** Rows of `sections`: `columns` cards per grid row, or one artist per row in the phone list. */
export function buildArtistRows(sections: readonly ArtistSection[], columns: number, list: boolean): ArtistRows {
  const rows: ArtistRow[] = []
  const letterRows = new Map<string, number>()
  const perRow = Math.max(1, columns)
  for (const { letter, start, count } of sections) {
    if (letter !== null) {
      letterRows.set(letter, rows.length)
      rows.push({ type: 'header', letter })
    }
    const end = start + count
    if (list) {
      for (let i = start; i < end; i++) rows.push({ type: 'item', index: i, last: i === end - 1 })
    } else {
      for (let i = start; i < end; i += perRow) rows.push({ type: 'cards', start: i, end: Math.min(i + perRow, end) })
    }
  }
  return { rows, letterRows }
}

/** The artists `[from, to]` (inclusive) that rows `[first, last]` show, or null when they show none. */
export function artistRange(rows: readonly ArtistRow[], first: number, last: number): [number, number] | null {
  let from = Number.POSITIVE_INFINITY
  let to = -1
  for (let i = Math.max(0, first); i <= last && i < rows.length; i++) {
    const row = rows[i]
    if (row.type === 'cards') {
      from = Math.min(from, row.start)
      to = Math.max(to, row.end - 1)
    } else if (row.type === 'item') {
      from = Math.min(from, row.index)
      to = Math.max(to, row.index)
    }
  }
  return to < 0 ? null : [from, to]
}

/**
 * Page numbers to load for the artists `[from, to]` of `total`: the pages they fall on, plus
 * the next or previous page once they come within half a page of it. Page 0 while nothing is
 * known yet, so the first page loads together with the index.
 */
export function pagesForRange(from: number, to: number, pageSize: number, total: number): number[] {
  const lastPage = Math.max(0, Math.ceil(total / pageSize) - 1)
  const lead = Math.floor(pageSize / 2)
  const first = Math.max(0, Math.floor(Math.max(0, from - lead) / pageSize))
  const last = Math.min(lastPage, Math.floor((Math.max(from, to) + lead) / pageSize))
  const pages: number[] = []
  for (let p = Math.min(first, last); p <= last; p++) pages.push(p)
  return pages
}
