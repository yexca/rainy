const HAN = /\p{Script=Han}/u
const KANA = /[\p{Script=Hiragana}\p{Script=Katakana}ー]/u
const HANGUL = /\p{Script=Hangul}/u
const OTHER_LETTER = /(?![\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Hangul}])\p{L}/u

const LEADING_STAMPS = /^(?:\s*\[\s*\d{1,4}:\d{1,2}(?:[.:]\d{1,3})?\s*\])+/
const META_LINE = /^\s*\[\s*[A-Za-z#]+\s*:[^\]]*\]\s*$/
const MIN_SPLIT_LINES = 2
const MIN_SPLIT_RATIO = 0.6

const HAN_G = /\p{Script=Han}/gu
const OTHER_LETTER_G = /(?![\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Hangul}])\p{L}/gu
const TRANSLATION_OPEN = /[\p{Script=Han}「『（【《〈]/u
const TRANSLATION_BRACKETS: Readonly<Record<string, string>> = {
  '」': '「',
  '』': '『',
  '）': '（',
  ')': '(',
  '】': '【',
}
const CREDIT_LINE = /^\p{Script=Han}{1,4}\s*[：:]/u

type WordKind = 'zh' | 'neutral' | 'foreign'

function tokenKind(token: string): WordKind {
  if (KANA.test(token) || HANGUL.test(token)) return 'foreign'
  const { han, other } = letterCounts(token)
  // Chinese with a few Latin letters ("T恤", "卡拉OK") is still Chinese.
  if (han > 0 && other < han) return 'zh'
  if (other > 0) return 'foreign'
  return 'neutral'
}

function canBeOriginal(text: string): boolean {
  return KANA.test(text) || HANGUL.test(text) || (!HAN.test(text) && OTHER_LETTER.test(text))
}

function isChineseRun(tokens: readonly string[]): boolean {
  return tokens.every((t) => tokenKind(t) !== 'foreign') && tokens.some((t) => tokenKind(t) === 'zh')
}

function letterCounts(text: string): { han: number; other: number } {
  return { han: text.match(HAN_G)?.length ?? 0, other: text.match(OTHER_LETTER_G)?.length ?? 0 }
}

export function hasForeignText(text: string): boolean {
  if (KANA.test(text) || HANGUL.test(text)) return true
  const { han, other } = letterCounts(text)
  return other > 0 && other >= han
}

export function guessLang(text: string): 'ja' | 'ko' | 'zh' | undefined {
  if (KANA.test(text)) return 'ja'
  if (HANGUL.test(text)) return 'ko'
  const { han, other } = letterCounts(text)
  if (han > 0 && other < han) return 'zh'
  return undefined
}

export interface BilingualSplit {
  original: string
  translation: string
}

function isCandidate(text: string): boolean {
  return hasForeignText(text) && !CREDIT_LINE.test(text)
}

function splitBracketed(text: string): BilingualSplit | null {
  const open = TRANSLATION_BRACKETS[text.at(-1) ?? '']
  if (!open) return null
  const at = text.lastIndexOf(open)
  if (at <= 0) return null
  const original = text.slice(0, at).trim()
  const translation = text.slice(at + 1, -1).trim()
  if (!translation || !canBeOriginal(original) || !isChineseRun(translation.split(/\s+/u))) return null
  return { original, translation }
}

export function splitBilingualLine(text: string): BilingualSplit | null {
  const bracketed = splitBracketed(text.trim())
  if (bracketed) return bracketed
  const tokens = text.trim().split(/\s+/u).filter(Boolean)
  let start = tokens.length
  while (start > 0 && tokenKind(tokens[start - 1]) !== 'foreign') start--
  // Leading punctuation (`♪`, `—`) of the Chinese run stays with the original.
  while (start < tokens.length && tokenKind(tokens[start]) === 'neutral') start++
  if (start > 0 && start < tokens.length) {
    const original = tokens.slice(0, start).join(' ')
    const after = tokens.slice(start)
    // A translation never starts with a Latin letter ("once「…」" is the end of the original).
    const gluedToOriginal = OTHER_LETTER.test(after[0].charAt(0))
    if (!gluedToOriginal && canBeOriginal(original) && isChineseRun(after)) {
      return { original, translation: after.join(' ') }
    }
  }
  // No space: only for originals without Han or kana, where the script change is unambiguous.
  const at = text.search(TRANSLATION_OPEN)
  if (at <= 0) return null
  const original = text.slice(0, at).trim()
  const translation = text.slice(at).trim()
  if (KANA.test(original) || HAN.test(original) || !canBeOriginal(original)) return null
  if (!isChineseRun(translation.split(/\s+/u))) return null
  return { original, translation }
}

export interface LrcLineParts {
  stamps: string
  body: string
  meta: boolean
}

export function lrcLineParts(line: string): LrcLineParts {
  if (META_LINE.test(line)) return { stamps: '', body: line.trim(), meta: true }
  const m = LEADING_STAMPS.exec(line)
  const stamps = m ? m[0].trim() : ''
  return { stamps, body: (m ? line.slice(m[0].length) : line).trim(), meta: false }
}

export interface BilingualLine extends BilingualSplit {
  line: number
  timed: boolean
}

export interface BilingualAnalysis {
  detected: boolean
  lines: BilingualLine[]
  candidates: number
  timed: number
  paired: number
}

export function analyzeBilingual(text: string): BilingualAnalysis {
  const lines: BilingualLine[] = []
  let candidates = 0
  const stampCounts = new Map<string, number>()
  text.split(/\r\n|\r|\n/).forEach((raw, index) => {
    const { stamps, body, meta } = lrcLineParts(raw)
    if (meta || !body) return
    if (stamps) {
      for (const stamp of stamps.match(/\[[^\]]*\]/g) ?? []) {
        const key = stamp.replace(/\s+/g, '')
        stampCounts.set(key, (stampCounts.get(key) ?? 0) + 1)
      }
    }
    if (!isCandidate(body)) return
    candidates++
    const split = splitBilingualLine(body)
    if (split) lines.push({ ...split, line: index, timed: stamps !== '' })
  })
  let paired = 0
  for (const count of stampCounts.values()) if (count > 1) paired++
  const detected = lines.length >= MIN_SPLIT_LINES && lines.length / candidates >= MIN_SPLIT_RATIO
  return { detected, lines, candidates, timed: lines.filter((l) => l.timed).length, paired }
}

export function toPairedLrc(text: string, analysis: BilingualAnalysis = analyzeBilingual(text)): string {
  const byLine = new Map(analysis.lines.filter((l) => l.timed).map((l) => [l.line, l]))
  if (byLine.size === 0) return text
  const newline = text.includes('\r\n') ? '\r\n' : '\n'
  return text
    .split(/\r\n|\r|\n/)
    .map((raw, index) => {
      const split = byLine.get(index)
      if (!split) return raw
      const { stamps } = lrcLineParts(raw)
      return `${stamps}${split.original}${newline}${stamps}${split.translation}`
    })
    .join(newline)
}

export interface TimedWord {
  start: number
  end: number
  text: string
}

export interface DisplayLine {
  start: number
  text: string
  translations: string[]
  words?: TimedWord[]
}

function wordsOf(text: string, words: readonly TimedWord[] | undefined): TimedWord[] | undefined {
  if (!words) return undefined
  const out: TimedWord[] = []
  let rest = text
  for (const word of words) {
    if (rest === '') break
    const part = word.text.slice(0, rest.length)
    if (!rest.startsWith(part)) return undefined
    out.push(part === word.text ? word : { ...word, text: part })
    rest = rest.slice(part.length)
  }
  return rest === '' && out.length > 0 ? out : undefined
}

export function groupBilingual(
  lines: readonly { start: number; text: string; words?: readonly TimedWord[] }[],
  synced: boolean,
): DisplayLine[] {
  const out: DisplayLine[] = []
  for (const line of lines) {
    const text = line.text.trim()
    const prev = out.at(-1)
    if (synced && prev && prev.start === line.start && prev.text !== '') {
      if (text && text !== prev.text && !prev.translations.includes(text)) prev.translations.push(text)
      continue
    }
    const words = wordsOf(text, line.words)
    out.push({ start: line.start, text, translations: [], ...(words ? { words } : {}) })
  }
  const candidates = out.filter((l) => l.translations.length === 0 && isCandidate(l.text))
  const splits = candidates.map((l) => splitBilingualLine(l.text))
  const splitCount = splits.filter(Boolean).length
  if (splitCount >= MIN_SPLIT_LINES && splitCount / candidates.length >= MIN_SPLIT_RATIO) {
    candidates.forEach((l, i) => {
      const split = splits[i]
      if (!split) return
      l.text = split.original
      l.translations = [split.translation]
      const words = wordsOf(split.original, l.words)
      if (words) l.words = words
      else delete l.words
    })
  }
  return out
}
