/**
 * Which lyric line the bottom bar shows (docs/architecture/contract.md §9.4). No imports, so
 * `node --test` can run it (web/tests/bar-lyrics.test.ts).
 */

/** A gap between lines up to this long (ms) keeps the line before it; a longer one shows the song. */
const SHORT_GAP_MS = 5000
/** How long the last line stays (ms): lyrics do not say when it ends. */
const LAST_LINE_MS = 8000

/**
 * Index of the line to show at `ms`, -1 to show the song: before the first line, in a long gap,
 * and once the last line is over. `lines` are synced lines by start; an empty text starts a gap.
 */
export function barLyricIndex(lines: readonly { start: number; text: string }[], ms: number): number {
  let sung = -1
  let gapStart = -1
  let nextStart = Number.POSITIVE_INFINITY
  for (let i = 0; i < lines.length; i++) {
    const { start, text } = lines[i]
    if (start > ms) {
      if (text === '') continue
      nextStart = start
      break
    }
    if (text !== '') {
      sung = i
      gapStart = -1
    } else if (gapStart < 0) {
      gapStart = start
    }
  }
  if (sung < 0) return -1
  if (gapStart >= 0) return nextStart - gapStart <= SHORT_GAP_MS ? sung : -1
  if (nextStart === Number.POSITIVE_INFINITY && ms - lines[sung].start > LAST_LINE_MS) {
    return -1
  }
  return sung
}
