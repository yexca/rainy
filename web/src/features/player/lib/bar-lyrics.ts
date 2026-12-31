const SHORT_GAP_MS = 5000
const LAST_LINE_MS = 8000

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
