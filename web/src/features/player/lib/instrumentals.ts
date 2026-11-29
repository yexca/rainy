/**
 * Instrumental-version filter (docs/architecture/contract.md §9.2): with the playback pref
 * `skipInstrumentals` on, songs whose title marks them as the instrumental, off-vocal or karaoke
 * version of a song are left out when songs are queued. Only a version marker in the title counts,
 * never the genre: instrumental music itself is not skipped. Pure functions without imports so
 * they can be unit-tested (web/tests/instrumentals.test.ts).
 */

/** The fields of a queue entry these helpers read. */
export interface InstrumentalItem {
  title: string
  isRadio?: boolean
  /** Program episode (`Track.program`): never skipped. */
  program?: boolean
}

/** Version markers inside an annotation: `(Instrumental)`, `-off vocal-`, `- Karaoke`. */
const MARKER = new RegExp(
  [
    String.raw`\b(?:instrumentals?|inst\.?|off[\s-]?vocals?|vocals?[\s-]?off|karaoke|backing[\s-]?tracks?|minus[\s-]?one)(?![\p{L}\p{N}])`,
    String.raw`\b(?:no|without)[\s-]vocals?\b`,
    String.raw`(?<![无無])(?:纯|純)?伴奏`,
    String.raw`[无無]人[声聲]`,
    String.raw`卡拉\s?ok`,
    String.raw`カラオケ|オフ[・\s]?ボーカル|インスト`,
    '반주',
  ].join('|'),
  'u',
)

/** `MR` (Korean releases) only as the whole annotation: `(MR)`, `[MR ver.]`. */
const MR = /^mr(?:\s*ver(?:sion|\.)?)?$/

/** A version marker ending the title without brackets: `歌名伴奏`, `Song Off Vocal Ver.`. */
const TAIL = new RegExp(
  '(?:' +
    [
      String.raw`(?<![无無])(?:纯|純)?伴奏(?:版|ver\.?)?`,
      String.raw`[无無]人[声聲]版?`,
      String.raw`カラオケ|オフ[・\s]?ボーカル|インスト(?:ゥルメンタル)?`,
      String.raw`\s(?:off[\s-]?vocals?|(?:instrumental|inst\.?|karaoke)\s*ver(?:sion|\.)?)`,
    ].join('|') +
    String.raw`)\s*$`,
  'u',
)

/** Bracketed annotations: `(…)`, `[…]`, `{…}`, `【…】`, `〔…〕`, `〈…〉`. */
const BRACKETS = /[([{【〔〈]([^()[\]{}【】〔〕〈〉]*)[)\]}】〕〉]/gu
/** Annotations between dashes or tildes: `-Instrumental-`, `~off vocal~`. */
const WRAPPED = /(?:^|\s)[-~〜–—]\s*([^-~〜–—]+?)\s*[-~〜–—](?=\s|$)/gu
/** What follows a spaced separator: `Song - Instrumental`, `Song / off vocal`. */
const SEPARATED = /\s[-~〜–—/]\s(.+)$/u

/**
 * True when the title marks an instrumental version: a marker in brackets, between dashes or
 * tildes, after a spaced separator, or (for an unambiguous marker) at the end of the title. A title
 * that is nothing but the marker (an album's "Instrumental" track) never counts.
 */
export function isInstrumentalTitle(title: string): boolean {
  // NFKC folds full-width brackets, tildes and letters: （ｉｎｓｔ．） → (inst.).
  let rest = title.normalize('NFKC').toLowerCase().trim()
  const notes: string[] = []
  const take = (re: RegExp) => {
    rest = rest.replace(re, (_, note: string) => {
      notes.push(note.trim())
      return ' '
    })
  }
  take(BRACKETS)
  take(WRAPPED)
  const separated = SEPARATED.exec(rest)
  if (separated) {
    notes.push(separated[1].trim())
    rest = rest.slice(0, separated.index)
  }
  rest = rest.trim()
  if (!/[\p{L}\p{N}]/u.test(rest)) return false
  if (notes.some((note) => MARKER.test(note) || MR.test(note))) return true
  const tail = TAIL.exec(rest)
  return tail !== null && /[\p{L}\p{N}]/u.test(rest.slice(0, tail.index))
}

/** True for a song whose title marks an instrumental version (never radio or program episodes). */
export function isInstrumental(track: InstrumentalItem): boolean {
  return !track.isRadio && !track.program && isInstrumentalTitle(track.title)
}
