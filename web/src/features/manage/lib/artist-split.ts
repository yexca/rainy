/**
 * Client-side artist splitting for the live preview of Maintenance › Groups › Splitting rules. It
 * follows `util.SplitArtists` in `internal/util/artists.go`, which the scanner uses: separators
 * match case-insensitively, one with a letter or digit ("feat.") only as a word, names kept whole
 * are never split, a bracket a split leaves open is dropped, and duplicates are removed.
 */

const OPEN_BRACKETS = '([{（［｛【「『'
const CLOSING_BRACKETS: Record<string, string> = { ')': '(', ']': '[', '}': '{', '）': '（', '］': '［', '｝': '｛', '】': '【', '」': '「', '』': '『' }

const isSpace = (c: string | undefined) => c !== undefined && /\s/u.test(c)
const isWord = (sep: string) => /[\p{L}\p{N}]/u.test(sep)
const sameText = (s: string, at: number, text: string) => s.slice(at, at + text.length).toLowerCase() === text.toLowerCase()

/** The length of the longest separator matching `s` at `i`, else 0. */
function matchSeparator(s: string, i: number, seps: readonly string[]): number {
  let best = 0
  for (const sep of seps) {
    const end = i + sep.length
    if (!sep || sep.length <= best || end > s.length || !sameText(s, i, sep)) continue
    if (isWord(sep)) {
      const before = s[i - 1]
      const after = s[end]
      if ((i > 0 && !isSpace(before) && !OPEN_BRACKETS.includes(before)) || (end < s.length && !isSpace(after))) continue
    }
    best = sep.length
  }
  return best
}

/**
 * The length of the longest name of `keep` matching `s` at `i`, where the part that begins at
 * `start` begins and when the name ends the value or comes before a separator or closing bracket.
 */
function matchKept(s: string, start: number, i: number, seps: readonly string[], keep: readonly string[]): number {
  if (keep.length === 0 || [...s.slice(start, i)].some((c) => !isSpace(c) && !OPEN_BRACKETS.includes(c))) return 0
  let best = 0
  for (const name of keep) {
    const end = i + name.length
    if (!name || name.length <= best || end > s.length || !sameText(s, i, name)) continue
    let j = end
    while (j < s.length && isSpace(s[j])) j++
    if (j === s.length || s[j] in CLOSING_BRACKETS || matchSeparator(s, j, seps) > 0) best = name.length
  }
  return best
}

function trimSplitBrackets(part: string): string {
  let p = part.trim()
  for (;;) {
    const last = p.at(-1)
    if (last === undefined) return p
    const open = CLOSING_BRACKETS[last]
    if (OPEN_BRACKETS.includes(last) || (open !== undefined && !p.slice(0, -1).includes(open))) p = p.slice(0, -1).trim()
    else return p
  }
}

/**
 * The artists one tag value names under the splitting rules: `separators` and `keptWhole` as the
 * settings store them (space-separated texts, one name per line).
 */
export function splitArtists(value: string, separators: string, keptWhole: string): string[] {
  const seps = separators.split(/\s+/).filter(Boolean)
  const keep = keptWhole
    .split('\n')
    .map((name) => name.trim())
    .filter(Boolean)
  const parts: string[] = []
  if (seps.length === 0) {
    parts.push(value)
  } else {
    let start = 0
    for (let i = 0; i < value.length; ) {
      const kept = matchKept(value, start, i, seps, keep)
      if (kept > 0) {
        i += kept
        continue
      }
      const sep = matchSeparator(value, i, seps)
      if (sep > 0) {
        parts.push(value.slice(start, i))
        i += sep
        start = i
        continue
      }
      i++
    }
    parts.push(value.slice(start))
  }
  const out: string[] = []
  const seen = new Set<string>()
  for (const raw of parts) {
    const p = parts.length === 1 ? raw.trim() : trimSplitBrackets(raw)
    if (!p || seen.has(p.toLowerCase())) continue
    seen.add(p.toLowerCase())
    out.push(p)
  }
  return out
}

const SAMPLE_NAMES = ['Artist A', 'Artist B', 'Artist C', 'Artist D']

/**
 * A synthetic artist tag for the preview: sample names joined by the first separators (so every
 * configured kind shows), the last name replaced by the first name kept whole. With no separators
 * it is a typical one-value tag that names several artists.
 */
export function splitSample(separators: string, keptWhole: string): string {
  const seps = separators.split(/\s+/).filter(Boolean).slice(0, 3)
  const kept = keptWhole
    .split('\n')
    .map((name) => name.trim())
    .find(Boolean)
  if (seps.length === 0) return 'Artist A、Artist B feat. Artist C'
  const names = SAMPLE_NAMES.slice(0, seps.length + 1)
  if (kept) names[names.length - 1] = kept
  // CJK punctuation sits between names without spaces; other separators get them.
  const join = (sep: string) => (/^[\u3000-\u303f\uff00-\uffef]+$/u.test(sep) ? sep : ` ${sep} `)
  return names.reduce((sample, name, i) => (i === 0 ? name : sample + join(seps[i - 1]) + name), '')
}
