import { isImeKeyEvent } from './ime.ts'

export type ChipFieldKey = 'commit' | 'remove-last' | null

export function chipFieldKey(
  event: { key: string; isComposing?: boolean; keyCode?: number },
  field: { text: string; hasValues: boolean; composing?: boolean; commitKeys?: readonly string[] },
): ChipFieldKey {
  if (field.composing || isImeKeyEvent(event)) return null
  if (event.key === 'Enter' || field.commitKeys?.includes(event.key)) return 'commit'
  if (event.key === 'Backspace' && field.text === '' && field.hasValues) return 'remove-last'
  return null
}

export function parseValues(raw: string, splitComma: boolean): string[] {
  const normalized = (splitComma ? raw.replace(/[,，、]/g, ';') : raw).replace(/；/g, ';')
  return normalized
    .split(';')
    .map((v) => v.trim())
    .filter(Boolean)
}

export function insertValues(values: readonly string[], added: readonly string[], at: number | null): string[] {
  const seen = new Set(values.map((v) => v.toLowerCase()))
  const fresh: string[] = []
  for (const v of added) {
    const key = v.toLowerCase()
    if (seen.has(key)) continue
    seen.add(key)
    fresh.push(v)
  }
  const pos = at === null ? values.length : Math.min(Math.max(at, 0), values.length)
  return [...values.slice(0, pos), ...fresh, ...values.slice(pos)]
}

export function commitText(values: readonly string[], raw: string, splitComma: boolean, at: number | null): string[] {
  const editing = at !== null
  const text = splitComma && editing ? raw.replace(/[\s,，、]+$/, '') : raw
  const added = parseValues(text, splitComma && !editing)
  return added.length > 0 ? insertValues(values, added, at) : [...values]
}

export interface ValueEdit {
  values: string[]
  text: string
  at: number
}

export function startEdit(values: readonly string[], index: number, pending: readonly string[], pendingAt: number | null): ValueEdit {
  const pos = pendingAt === null ? values.length : Math.min(Math.max(pendingAt, 0), values.length)
  const merged = insertValues(values, pending, pos)
  const target = index + (pos <= index ? merged.length - values.length : 0)
  return { values: merged.filter((_, i) => i !== target), text: merged[target] ?? '', at: target }
}
