import type { TrackSegment } from '../../../lib/api/types.ts'

type SegmentInput = Omit<TrackSegment, 'position' | 'instrumental'>

export interface SegmentRow {
  key: string
  start: string
  end: string
  title: string
  artist: string
  startMs?: number
  endMs?: number
}

export function rowTime(text: string, exact: number | undefined): number | null {
  if (exact !== undefined && text.trim() === formatClock(exact)) return exact
  return parseClock(text)
}

// As minSegmentMs (internal/manage) and cue.MaxTracks.
export const MIN_SEGMENT_MS = 1000
export const MAX_SEGMENTS = 99

let nextKey = 0
export function rowKey(): string {
  nextKey += 1
  return `segment-${nextKey}`
}

const CLOCK = String.raw`\d{1,3}(?:[:：]\d{1,2}){1,2}(?:[.,]\d{1,3})?`
const CLOCK_RE = new RegExp(`^${CLOCK}$`)

export function parseClock(text: string): number | null {
  const s = text.trim().replace(/：/g, ':').replace(',', '.')
  if (s === '') return null
  if (/^\d+(?:\.\d{1,3})?$/.test(s)) return Math.round(Number(s) * 1000)
  if (!CLOCK_RE.test(s)) return null
  const [main, frac = ''] = s.split('.')
  const parts = main.split(':').map(Number)
  if (parts.slice(1).some((n) => n >= 60)) return null
  const seconds = parts.reduce((total, n) => total * 60 + n, 0)
  return seconds * 1000 + Math.round(Number(`0.${frac || '0'}`) * 1000)
}

export function formatClock(ms: number): string {
  const total = Math.max(0, Math.round(ms / 100))
  const tenths = total % 10
  const seconds = Math.floor(total / 10)
  const h = Math.floor(seconds / 3600)
  const m = Math.floor((seconds % 3600) / 60)
  const sec = seconds % 60
  const pad = (n: number) => String(n).padStart(2, '0')
  const clock = h > 0 ? `${h}:${pad(m)}:${pad(sec)}` : `${m}:${pad(sec)}`
  return tenths ? `${clock}.${tenths}` : clock
}

export function rowsOf(segments: readonly TrackSegment[]): SegmentRow[] {
  return segments.map((s) => ({
    key: rowKey(),
    start: formatClock(s.startMs),
    end: formatClock(s.endMs),
    title: s.title,
    artist: s.artist,
    startMs: s.startMs,
    endMs: s.endMs,
  }))
}

const LIST_MARKER = /^\s*(?:[-*•·▶►]|\d{1,3}[.)、]|[(（]\d{1,3}[)）])\s*/
const TIMELINE_RE = new RegExp(`^(${CLOCK})(?:\\s*[-~～–—至到]\\s*(${CLOCK}))?\\s*(.*)$`)
const ARTIST_SEPARATORS = [' / ', '／', ' - ', ' – ', ' — ', ' by ']

export function parseTimeline(text: string, durationMs: number): SegmentRow[] {
  const found: { start: number; end: number | null; title: string; artist: string }[] = []
  for (const raw of text.split(/\r?\n/)) {
    const line = raw.replace(LIST_MARKER, '').trim()
    const m = TIMELINE_RE.exec(line)
    if (!m) continue
    const start = parseClock(m[1])
    if (start === null) continue
    const end = m[2] ? parseClock(m[2]) : null
    let rest = m[3].replace(/^[\s\-–—:|·.、]+/, '').trim()
    let artist = ''
    for (const sep of ARTIST_SEPARATORS) {
      const at = rest.indexOf(sep)
      if (at > 0) {
        artist = rest.slice(at + sep.length).trim()
        rest = rest.slice(0, at).trim()
        break
      }
    }
    found.push({ start, end, title: rest, artist })
  }
  found.sort((a, b) => a.start - b.start)
  const unique = found.filter((s, i) => i === 0 || s.start !== found[i - 1].start)
  return unique.slice(0, MAX_SEGMENTS).map((s, i) => {
    const next = unique[i + 1]?.start ?? durationMs
    const end = s.end !== null && s.end > s.start && s.end <= next ? s.end : next
    return { key: rowKey(), start: formatClock(s.start), end: formatClock(end), title: s.title, artist: s.artist }
  })
}

export type RowProblem = 'start' | 'end' | 'short' | 'overlap' | 'outside' | 'tooMany'

export function checkRows(
  rows: readonly SegmentRow[],
  durationMs: number,
): { segments: SegmentInput[]; problems: Map<number, RowProblem> } {
  const problems = new Map<number, RowProblem>()
  const segments: SegmentInput[] = []
  let prevEnd = 0
  rows.forEach((row, i) => {
    const start = rowTime(row.start, row.startMs)
    const end = rowTime(row.end, row.endMs)
    if (i >= MAX_SEGMENTS) problems.set(i, 'tooMany')
    else if (start === null) problems.set(i, 'start')
    else if (end === null) problems.set(i, 'end')
    else if (end - start < MIN_SEGMENT_MS) problems.set(i, 'short')
    else if (durationMs > 0 && end > durationMs + MIN_SEGMENT_MS) problems.set(i, 'outside')
    else if (i > 0 && start < prevEnd) problems.set(i, 'overlap')
    if (start !== null && end !== null) prevEnd = end
    if (!problems.has(i) && start !== null && end !== null) {
      segments.push({ startMs: start, endMs: durationMs > 0 ? Math.min(end, durationMs) : end, title: row.title.trim(), artist: row.artist.trim() })
    }
  })
  return { segments, problems }
}

export function sameSegments(rows: readonly SegmentRow[], segments: readonly TrackSegment[]): boolean {
  if (rows.length !== segments.length) return false
  return rows.every((row, i) => {
    const s = segments[i]
    return (
      rowTime(row.start, row.startMs) === s.startMs &&
      rowTime(row.end, row.endMs) === s.endMs &&
      row.title.trim() === s.title &&
      row.artist.trim() === s.artist
    )
  })
}
