/**
 * Client-side rendering of a rename pattern (docs/architecture/contract.md §7.6), for the live
 * preview beside Admin › Settings › Default rename pattern. It follows `internal/manage/pattern.go`
 * for the tokens, `{track:N}` widths, optional `[...]` segments, illegal characters and empty
 * folder levels; the server stays the authority (byte limits and reserved device names are left
 * to it).
 */

export interface RenameValues {
  title: string
  artist: string
  album: string
  albumartist: string
  genre: string
  composer: string
  track: number
  disc: number
  year: number
  /** `{disc}` renders only for albums with more than one disc. */
  multiDisc: boolean
}

type TokenName = Exclude<keyof RenameValues, 'multiDisc'>
type PatNode = { lit: string } | { field: TokenName; width: number } | { optional: PatNode[] }

const TOKENS: ReadonlySet<string> = new Set<TokenName>(['title', 'artist', 'album', 'albumartist', 'track', 'disc', 'year', 'genre', 'composer'])

/** Parses until the end or, inside a group, the closing "]". Null when the pattern is invalid. */
function parseNodes(src: string, at: number, inGroup: boolean): { nodes: PatNode[]; at: number } | null {
  const nodes: PatNode[] = []
  let lit = ''
  const flush = () => {
    if (lit) nodes.push({ lit })
    lit = ''
  }
  while (at < src.length) {
    const c = src[at]
    if (c === '{') {
      const end = src.indexOf('}', at)
      if (end < 0) return null
      const body = src.slice(at + 1, end).trim()
      const colon = body.indexOf(':')
      const name = (colon < 0 ? body : body.slice(0, colon)).trim().toLowerCase()
      if (!TOKENS.has(name)) return null
      let width = 0
      if (colon >= 0) {
        const arg = body.slice(colon + 1).trim()
        if (name !== 'track' && name !== 'disc') return null
        width = Number(arg)
        if (!/^\d+$/.test(arg) || width < 1 || width > 9) return null
      }
      flush()
      nodes.push({ field: name as TokenName, width })
      at = end + 1
    } else if (c === '}') {
      return null
    } else if (c === '[') {
      if (inGroup) return null
      flush()
      const inner = parseNodes(src, at + 1, true)
      if (!inner || src[inner.at] !== ']') return null
      nodes.push({ optional: inner.nodes })
      at = inner.at + 1
    } else if (c === ']') {
      if (!inGroup) return null
      flush()
      return { nodes, at }
    } else {
      lit += c
      at++
    }
  }
  if (inGroup) return null
  flush()
  return { nodes, at }
}

function hasToken(nodes: PatNode[]): boolean {
  return nodes.some((n) => 'field' in n || ('optional' in n && hasToken(n.optional)))
}

function tokenValue(v: RenameValues, name: TokenName, width: number): string {
  const num = (n: number) => (n > 0 ? String(n).padStart(width, '0') : '')
  switch (name) {
    case 'track':
      return num(v.track)
    case 'disc':
      return v.multiDisc ? num(v.disc) : ''
    case 'year':
      return num(v.year)
    default:
      return v[name]
  }
}

// Characters that are invalid in file names on common file systems, and control characters.
// eslint-disable-next-line no-control-regex -- control characters are exactly what is replaced
const ILLEGAL = /[<>:"/\\|?*\u0000-\u001f\u007f-\u009f\ufffd]/g

function renderNodes(nodes: PatNode[], v: RenameValues): string {
  let out = ''
  for (const n of nodes) {
    if ('optional' in n) {
      const tokens = n.optional.filter((c): c is Extract<PatNode, { field: unknown }> => 'field' in c)
      if (tokens.length > 0 && tokens.every((c) => tokenValue(v, c.field, c.width) === '')) continue
      out += renderNodes(n.optional, v)
    } else if ('field' in n) {
      // Values never create folders: "EX/AMPLE" → "EX_AMPLE".
      out += tokenValue(v, n.field, n.width).replace(ILLEGAL, '_')
    } else {
      out += n.lit
    }
  }
  return out
}

function sanitizeComponent(c: string): string {
  c = c.replace(ILLEGAL, '_').replace(/^ +/, '').replace(/[. ]+$/, '')
  // The scanner skips hidden names, so the server prefixes them.
  return c.startsWith('.') ? `_${c}` : c
}

/**
 * The library-relative path `pattern` gives a track with `values`, with `ext` appended. Null when
 * the pattern is invalid (as the server would reject it) or gives an empty file name.
 */
export function renderRenamePattern(pattern: string, values: RenameValues, ext: string): string | null {
  if (!pattern.trim() || pattern.length > 1024) return null
  const parsed = parseNodes(pattern, 0, false)
  if (!parsed || !hasToken(parsed.nodes)) return null
  const raw = renderNodes(parsed.nodes, values).split('/')
  const parts: string[] = []
  for (const [i, part] of raw.entries()) {
    const c = sanitizeComponent(part)
    if (!c) {
      if (i === raw.length - 1) return null
      continue // an empty folder level, such as an empty {genre}/
    }
    parts.push(c)
  }
  return parts.join('/') + (ext ? `.${ext}` : '')
}
