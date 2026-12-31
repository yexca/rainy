import type { StagedItem, TagMap } from '../../../lib/api/types.ts'

export interface ReviewForm {
  title: string
  artist: string
  album: string
  albumArtist: string
  track: string
  disc: string
  date: string
  genre: string
}

export const REVIEW_FIELDS: readonly (keyof ReviewForm)[] = ['title', 'artist', 'album', 'albumArtist', 'track', 'disc', 'date', 'genre']

const SEPARATOR = '; '

const MULTI: ReadonlySet<keyof ReviewForm> = new Set(['artist', 'genre'])

const KEYS: Record<keyof ReviewForm, string> = {
  title: 'TITLE',
  artist: 'ARTIST',
  album: 'ALBUM',
  albumArtist: 'ALBUMARTIST',
  track: 'TRACKNUMBER',
  disc: 'DISCNUMBER',
  date: 'DATE',
  genre: 'GENRE',
}

const NUMBERED: ReadonlySet<keyof ReviewForm> = new Set(['track', 'disc'])

function firstValue(tags: TagMap, key: string): string {
  return tags[key]?.[0] ?? ''
}

function splitNumber(raw: string): [string, string] {
  const [n = '', total = ''] = raw.split('/', 2)
  return [n.trim(), total.trim()]
}

export function formFromTags(tags: TagMap): ReviewForm {
  const form = {} as ReviewForm
  for (const field of REVIEW_FIELDS) {
    const key = KEYS[field]
    if (NUMBERED.has(field)) form[field] = splitNumber(firstValue(tags, key))[0]
    else if (MULTI.has(field)) form[field] = (tags[key] ?? []).join(SEPARATOR)
    else form[field] = firstValue(tags, key)
  }
  if (!form.date) form.date = firstValue(tags, 'YEAR')
  return form
}

function values(field: keyof ReviewForm, value: string, tags: TagMap): string[] {
  const trimmed = value.trim()
  if (MULTI.has(field)) {
    return trimmed
      .split(';')
      .map((v) => v.trim())
      .filter(Boolean)
  }
  if (NUMBERED.has(field)) {
    const [typedNumber, typedTotal] = splitNumber(trimmed).map((part) => part.replace(/[^\d]/g, ''))
    if (!typedNumber) return []
    const n = String(Number.parseInt(typedNumber, 10))
    const total = typedTotal ? String(Number.parseInt(typedTotal, 10)) : splitNumber(firstValue(tags, KEYS[field]))[1]
    return [total ? `${n}/${total}` : n]
  }
  return trimmed ? [trimmed] : []
}

function sameValues(a: readonly string[] | undefined, b: readonly string[]): boolean {
  const left = a ?? []
  return left.length === b.length && left.every((v, i) => v === b[i])
}

function datePatch(next: string[], tags: TagMap): TagMap {
  const hasDate = (tags.DATE?.length ?? 0) > 0
  const hasYear = (tags.YEAR?.length ?? 0) > 0
  if (next.length === 0) {
    const cleared: TagMap = {}
    if (hasDate) cleared.DATE = []
    if (hasYear) cleared.YEAR = []
    return cleared
  }
  const patch: TagMap = {}
  if (hasDate || !hasYear) patch.DATE = next
  if (hasYear) patch.YEAR = [next[0].match(/\d{4}/)?.[0] ?? next[0]]
  return patch
}

export function tagPatch(form: ReviewForm, tags: TagMap): TagMap {
  const original = formFromTags(tags)
  const patch: TagMap = {}
  for (const field of REVIEW_FIELDS) {
    const next = values(field, form[field], tags)
    if (sameValues(values(field, original[field], tags), next)) continue
    if (field === 'date') Object.assign(patch, datePatch(next, tags))
    else patch[KEYS[field]] = next
  }
  return patch
}

export function conflictCount(item: Pick<StagedItem, 'conflict'>): number {
  const c = item.conflict
  return (c.exists ? 1 : 0) + (c.sameSource.length > 0 ? 1 : 0) + (c.similar.length > 0 ? 1 : 0)
}

export function stagedName(item: Pick<StagedItem, 'tags' | 'title' | 'name'>): string {
  const title = firstValue(item.tags, 'TITLE') || item.title || item.name.split('/').pop() || ''
  const artists = (item.tags.ARTIST ?? []).join(' / ')
  return artists ? `${title} — ${artists}` : title
}
