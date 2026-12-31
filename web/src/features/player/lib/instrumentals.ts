export interface InstrumentalItem {
  title: string
  isRadio?: boolean
  program?: boolean
}

const AFTER_LATIN = String.raw`(?:\s*(?:ver(?:sion|\.)?|mix|remix|edit|tv|size|short|full|remaster(?:ed)?|\d+)(?!\p{L}))*\s*(?:$|[,;/&+:・-])`

const MARKER = new RegExp(
  [
    String.raw`(?:\b(?:instrumentals?|inst\.?|off[\s-]?vocals?|vocals?[\s-]?off|karaoke|backing[\s-]?tracks?|minus[\s-]?one)|\b(?:no|without)[\s-]vocals?)(?![\p{L}\p{N}])(?=${AFTER_LATIN})`,
    String.raw`(?<![无無])(?:纯|純)?伴奏`,
    String.raw`[无無]人[声聲]`,
    String.raw`卡拉\s?ok`,
    String.raw`カラオケ|オフ[・\s]?ボーカル|インスト`,
    '반주',
  ].join('|'),
  'u',
)

const MR = /^mr(?:\s*ver(?:sion|\.)?)?$/

const CREDIT = /^(?:feat\.?|ft\.?|featuring|with|prod\.?|produced by|cv[.:]?|vo[.:]?)(?!\p{L})/u

const JA_VERSION = String.raw`\s*(?:版|ver(?:sion|\.)?|バージョン)`

const TAIL = new RegExp(
  '(?:' +
    [
      String.raw`(?<![无無])(?:纯|純)?伴奏(?:版|ver\.?)?`,
      String.raw`[无無]人[声聲]版?`,
      String.raw`オフ[・\s]?ボーカル(?:${JA_VERSION})?`,
      String.raw`(?:カラオケ|インスト(?:ゥルメンタル)?)${JA_VERSION}`,
      String.raw`\s(?:off[\s-]?vocals?|(?:instrumental|inst\.?|karaoke)\s*ver(?:sion|\.)?)`,
    ].join('|') +
    String.raw`)\s*$`,
  'u',
)

const BRACKETS = /[([{【〔〈]([^()[\]{}【】〔〕〈〉]*)[)\]}】〕〉]/gu
const WRAPPED = /(?:^|\s)[-~〜–—]\s*([^-~〜–—]+?)\s*[-~〜–—](?=\s|$)/gu
const SEPARATED = /\s[-~〜–—/]\s(.+)$/u

export function isInstrumentalTitle(title: string): boolean {
  let rest = title.normalize('NFKC').toLowerCase().trim()
  const notes: string[] = []
  const take = (re: RegExp) => {
    rest = rest.replace(re, (_, note: string) => {
      notes.push(note.trim())
      return ' '
    })
  }
  // From the innermost brackets out: `(Inst. [TV Size])`.
  for (let before = ''; before !== rest; ) {
    before = rest
    take(BRACKETS)
  }
  take(WRAPPED)
  const separated = SEPARATED.exec(rest)
  if (separated) {
    notes.push(separated[1].trim())
    rest = rest.slice(0, separated.index)
  }
  rest = rest.trim()
  if (!/[\p{L}\p{N}]/u.test(rest)) return false
  if (notes.some((note) => !CREDIT.test(note) && (MARKER.test(note) || MR.test(note)))) return true
  const tail = TAIL.exec(rest)
  return tail !== null && /[\p{L}\p{N}]/u.test(rest.slice(0, tail.index))
}

export function isInstrumental(track: InstrumentalItem): boolean {
  return !track.isRadio && !track.program && isInstrumentalTitle(track.title)
}
