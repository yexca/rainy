export interface PipLine {
  start: number
  text: string
  translations: string[]
}

export interface PipLyricWindow<T extends PipLine> {
  current: T | null
  next: T | null
  index: number
}

export function pipLyricWindow<T extends PipLine>(lines: readonly T[], active: number): PipLyricWindow<T> {
  const current = active >= 0 && active < lines.length ? lines[active] : null
  let next: T | null = null
  for (let i = Math.max(active + 1, 0); i < lines.length; i++) {
    if (lines[i].text !== '') {
      next = lines[i]
      break
    }
  }
  return { current, next, index: current ? active : -1 }
}

const SPACE = /\s/
const BREAK_ANYWHERE = /[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Hangul}\u3000-\u303f\uff00-\uffef]/u

export function wrapText(text: string, maxWidth: number, measure: (s: string) => number, maxLines = 2): string[] {
  const chars = [...text.trim()]
  const lines: string[] = []
  let line = ''
  let breakAt = -1
  for (let i = 0; i < chars.length; i++) {
    const ch = chars[i]
    const candidate = line + ch
    if (line !== '' && !SPACE.test(ch) && measure(candidate) > maxWidth) {
      const cut = breakAt > 0 ? breakAt : [...line].length
      const lineChars = [...line]
      lines.push(lineChars.slice(0, cut).join('').trimEnd())
      line = lineChars.slice(cut).join('').trimStart() + ch
      breakAt = -1
      if (lines.length === maxLines) {
        return ellipsize(lines, chars.slice(i + 1).join('') !== '' || line !== '', maxWidth, measure)
      }
    } else {
      line = candidate
    }
    const n = [...line].length
    if (SPACE.test(ch)) breakAt = n
    else if (BREAK_ANYWHERE.test(ch)) breakAt = n
  }
  if (line.trim() !== '') lines.push(line.trim())
  return lines
}

function ellipsize(lines: string[], cut: boolean, maxWidth: number, measure: (s: string) => number): string[] {
  if (!cut) return lines
  const last = [...lines[lines.length - 1]]
  while (last.length > 0 && measure(last.join('') + '…') > maxWidth) last.pop()
  lines[lines.length - 1] = last.join('').trimEnd() + '…'
  return lines
}
