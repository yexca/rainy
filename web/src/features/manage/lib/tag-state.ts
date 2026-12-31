import type { TagEdit, TagMap, TrackTags } from '../../../lib/api/types.ts'

import { FIELD_BY_ID, FIELDS, MULTI_SEPARATOR, type FieldContext, type FieldDef, type FieldId } from './tag-fields.ts'

export type Edits = Readonly<Record<string, TagMap>>

export function sameValues(a: readonly string[] | undefined, b: readonly string[] | undefined): boolean {
  const x = a ?? []
  const y = b ?? []
  if (x.length !== y.length) return false
  for (let i = 0; i < x.length; i++) if (x[i] !== y[i]) return false
  return true
}

export function fieldContext(item: TrackTags): FieldContext {
  return { suffix: item.track.suffix || item.file.format || '' }
}

export function effectiveTags(item: TrackTags, edits: Edits): TagMap {
  const patch = edits[item.track.id]
  if (!patch) return item.tags
  const out: TagMap = { ...item.tags }
  for (const [key, values] of Object.entries(patch)) {
    if (values.length === 0) delete out[key]
    else out[key] = values
  }
  return out
}

function mergePatch(item: TrackTags, current: TagMap | undefined, patch: TagMap): TagMap | undefined {
  const next: TagMap = { ...(current ?? {}) }
  for (const [key, values] of Object.entries(patch)) {
    const original = item.tags[key] ?? []
    if (sameValues(original, values)) delete next[key]
    else next[key] = values
  }
  return Object.keys(next).length > 0 ? next : undefined
}

export function applyPatches(items: readonly TrackTags[], edits: Edits, patches: Readonly<Record<string, TagMap>>): Edits {
  const next: Record<string, TagMap> = { ...edits }
  for (const item of items) {
    const patch = patches[item.track.id]
    if (!patch) continue
    const merged = mergePatch(item, next[item.track.id], patch)
    if (merged) next[item.track.id] = merged
    else delete next[item.track.id]
  }
  return next
}

export function setField(items: readonly TrackTags[], edits: Edits, field: FieldDef, value: string): Edits {
  const patches: Record<string, TagMap> = {}
  for (const item of items) {
    patches[item.track.id] = field.set(value, effectiveTags(item, edits), fieldContext(item))
  }
  return applyPatches(items, edits, patches)
}

export function changeField(items: readonly TrackTags[], edits: Edits, def: FieldDef, value: string): Edits {
  if (value.trim() === '' && def.kind !== 'bool' && summarizeField(items, {}, def).mixed) {
    return revertKeys(edits, def.keys)
  }
  return setField(items, edits, def, value)
}

export function setFieldValues(
  items: readonly TrackTags[],
  edits: Edits,
  values: Readonly<Record<string, Partial<Record<FieldId, string>>>>,
): Edits {
  let next = edits
  for (const item of items) {
    const perField = values[item.track.id]
    if (!perField) continue
    for (const [fieldId, value] of Object.entries(perField) as [FieldId, string][]) {
      const field = FIELD_BY_ID[fieldId]
      const patch = field.set(value, effectiveTags(item, next), fieldContext(item))
      next = applyPatches([item], next, { [item.track.id]: patch })
    }
  }
  return next
}

export function revertKeys(edits: Edits, keys: readonly string[]): Edits {
  const next: Record<string, TagMap> = {}
  for (const [id, patch] of Object.entries(edits)) {
    const rest: TagMap = { ...patch }
    for (const key of keys) delete rest[key]
    if (Object.keys(rest).length > 0) next[id] = rest
  }
  return next
}

export interface FieldSummary {
  value: string
  mixed: boolean
  dirty: boolean
}

export function summarizeField(items: readonly TrackTags[], edits: Edits, field: FieldDef): FieldSummary {
  let value: string | undefined
  let mixed = false
  let dirty = false
  for (const item of items) {
    const v = field.get(effectiveTags(item, edits))
    if (value === undefined) value = v
    else if (v !== value) mixed = true
    const patch = edits[item.track.id]
    if (patch && field.keys.some((k) => k in patch)) dirty = true
  }
  return { value: mixed ? '' : (value ?? ''), mixed, dirty }
}

export interface RawKeySummary {
  key: string
  values: string[]
  mixed: boolean
  partial: boolean
  dirty: boolean
  added: boolean
}

export function summarizeRawKeys(items: readonly TrackTags[], edits: Edits, hidden: ReadonlySet<string>): RawKeySummary[] {
  const effective = items.map((item) => effectiveTags(item, edits))
  const keys = new Set<string>()
  for (const tags of effective) for (const key of Object.keys(tags)) if (!hidden.has(key)) keys.add(key)
  for (const patch of Object.values(edits)) for (const key of Object.keys(patch)) if (!hidden.has(key)) keys.add(key)

  const originalKeys = new Set<string>()
  for (const item of items) for (const key of Object.keys(item.tags)) originalKeys.add(key)

  return [...keys].sort().map((key) => {
    let values: string[] | undefined
    let mixed = false
    let present = 0
    for (const tags of effective) {
      const v = tags[key] ?? []
      if (v.length) present++
      if (values === undefined) values = v
      else if (!sameValues(values, v)) mixed = true
    }
    const dirty = Object.values(edits).some((patch) => key in patch)
    return {
      key,
      values: mixed ? [] : (values ?? []),
      mixed,
      partial: present > 0 && present < effective.length,
      dirty,
      added: !originalKeys.has(key),
    }
  })
}

export function setRawKey(items: readonly TrackTags[], edits: Edits, key: string, values: string[]): Edits {
  const patches: Record<string, TagMap> = {}
  for (const item of items) patches[item.track.id] = { [key]: values }
  return applyPatches(items, edits, patches)
}

export function buildTagEdits(items: readonly TrackTags[], edits: Edits): TagEdit[] {
  const out: TagEdit[] = []
  for (const item of items) {
    const patch = edits[item.track.id]
    if (!patch) continue
    const tags: TagMap = {}
    for (const [key, values] of Object.entries(patch)) {
      // Empty inputs exist only while typing in the raw editor.
      const clean = values.filter((v) => v !== '')
      if (!sameValues(clean, item.tags[key])) tags[key] = clean
    }
    if (Object.keys(tags).length > 0) out.push({ trackId: item.track.id, tags })
  }
  return out
}

export function changedTrackCount(items: readonly TrackTags[], edits: Edits): number {
  return buildTagEdits(items, edits).length
}

export interface FieldChoice {
  value: string
  count: number
}

export function fieldChoices(items: readonly TrackTags[], edits: Edits, field: FieldDef, limit = 5): FieldChoice[] | null {
  const counts = new Map<string, number>()
  for (const item of items) {
    const value = field.get(effectiveTags(item, edits))
    counts.set(value, (counts.get(value) ?? 0) + 1)
    if (counts.size > limit) return null
  }
  return [...counts].map(([value, count]) => ({ value, count })).sort((a, b) => b.count - a.count)
}

export function trackField(item: TrackTags, edits: Edits, field: FieldDef): { value: string; dirty: boolean } {
  const value = field.get(effectiveTags(item, edits))
  return { value, dirty: value !== field.get(item.tags) }
}

export function revertTrackKeys(edits: Edits, trackId: string, keys: readonly string[]): Edits {
  const patch = edits[trackId]
  if (!patch) return edits
  const rest: TagMap = { ...patch }
  for (const key of keys) delete rest[key]
  const next: Record<string, TagMap> = { ...edits }
  if (Object.keys(rest).length > 0) next[trackId] = rest
  else delete next[trackId]
  return next
}

export interface CommonValue {
  value: string
  mixed: boolean
}

export interface TagChange {
  field?: FieldId
  key?: string
  from: CommonValue
  to: CommonValue
  tracks: number
}

function common(values: readonly string[]): CommonValue {
  const first = values[0] ?? ''
  return values.every((v) => v === first) ? { value: first, mixed: false } : { value: '', mixed: true }
}

function cleanValues(values: readonly string[] | undefined): string[] {
  return (values ?? []).filter((v) => v !== '')
}

export function reviewTagChanges(items: readonly TrackTags[], edits: Edits, hidden: ReadonlySet<string>): TagChange[] {
  const out: TagChange[] = []
  const listed = new Set<string>()
  const effective = items.map((item) => effectiveTags(item, edits))
  for (const def of FIELDS) {
    const before = items.map((item) => def.get(item.tags))
    const after = effective.map((tags) => def.get(tags))
    const tracks = before.filter((v, i) => v !== after[i]).length
    if (tracks === 0) continue
    out.push({ field: def.id, from: common(before), to: common(after), tracks })
    for (const key of def.keys) listed.add(key)
  }
  const keys = new Set<string>()
  for (const patch of Object.values(edits)) for (const key of Object.keys(patch)) keys.add(key)
  for (const key of [...keys].sort()) {
    if (listed.has(key) || hidden.has(key)) continue
    const tracks = items.filter((item) => {
      const values = edits[item.track.id]?.[key]
      return values !== undefined && !sameValues(cleanValues(values), item.tags[key])
    }).length
    if (tracks === 0) continue
    const before = items.map((item) => cleanValues(item.tags[key]))
    const after = effective.map((tags) => cleanValues(tags[key]))
    const join = (v: string[]) => v.join(MULTI_SEPARATOR)
    out.push({ key, from: common(before.map(join)), to: common(after.map(join)), tracks })
  }
  return out
}

export function keepEdits(edits: Edits, ids: ReadonlySet<string>): Edits {
  const next: Record<string, TagMap> = {}
  for (const [id, patch] of Object.entries(edits)) if (ids.has(id)) next[id] = patch
  return next
}
