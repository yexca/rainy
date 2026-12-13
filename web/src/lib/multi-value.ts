/**
 * Value list edits of `MultiValueInput` (`@/components/multi-value-input`): the tag editor's
 * artists and genres and a group's members as chips. The order of the values is kept, since the first artist is the main one.
 */
// Relative `.ts` imports only, so node --test (tests/multi-value.test.ts) can load it.
import { isImeKeyEvent } from './ime.ts'

/** What a key pressed in a chip field's text box does. */
export type ChipFieldKey = 'commit' | 'remove-last' | null

/**
 * The action of a key in a chip field's text box (`MultiValueInput`, the cover file patterns):
 * Enter and `commitKeys` turn the text into chips, and Backspace in an empty field takes back the
 * last chip. A key that belongs to an input method does nothing, so confirming a reading never
 * commits half a word. That includes Safari's confirming Enter, which arrives after
 * `compositionend` with only keyCode 229 left (see `isImeKeyEvent`).
 */
export function chipFieldKey(
  event: { key: string; isComposing?: boolean; keyCode?: number },
  field: { text: string; hasValues: boolean; composing?: boolean; commitKeys?: readonly string[] },
): ChipFieldKey {
  if (field.composing || isImeKeyEvent(event)) return null
  if (event.key === 'Enter' || field.commitKeys?.includes(event.key)) return 'commit'
  if (event.key === 'Backspace' && field.text === '' && field.hasValues) return 'remove-last'
  return null
}

/** Typed text as values: `;` (and `；`) separate them; with `splitComma` also `,`, `，` and `、`. */
export function parseValues(raw: string, splitComma: boolean): string[] {
  const normalized = (splitComma ? raw.replace(/[,，、]/g, ';') : raw).replace(/；/g, ';')
  return normalized
    .split(';')
    .map((v) => v.trim())
    .filter(Boolean)
}

/**
 * `values` with `added` inserted at `at` (the end when `null`). Values already present
 * (case-insensitive) are not added twice.
 */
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

/**
 * `values` after committing the text field's `raw` text at `at` (the end when `null`). Commas
 * split only new text: a value taken out of a chip for editing (`at` set) keeps its commas, so
 * a name such as `Artist, With Comma` stays one value; a trailing comma just ends it.
 */
export function commitText(values: readonly string[], raw: string, splitComma: boolean, at: number | null): string[] {
  const editing = at !== null
  const text = splitComma && editing ? raw.replace(/[\s,，、]+$/, '') : raw
  const added = parseValues(text, splitComma && !editing)
  return added.length > 0 ? insertValues(values, added, at) : [...values]
}

export interface ValueEdit {
  /** The values without the one being edited. */
  values: string[]
  /** The value being edited, for the text field. */
  text: string
  /** Where the edited text goes back when it is committed. */
  at: number
}

/**
 * Takes `values[index]` out for editing. Text still being typed (`pending`, which belongs at
 * `pendingAt`) becomes a value first, so it is not lost.
 */
export function startEdit(values: readonly string[], index: number, pending: readonly string[], pendingAt: number | null): ValueEdit {
  const pos = pendingAt === null ? values.length : Math.min(Math.max(pendingAt, 0), values.length)
  const merged = insertValues(values, pending, pos)
  const target = index + (pos <= index ? merged.length - values.length : 0)
  return { values: merged.filter((_, i) => i !== target), text: merged[target] ?? '', at: target }
}
