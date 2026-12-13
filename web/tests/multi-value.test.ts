// Run with `pnpm test` (node --test). Synthetic values only.
import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import { chipFieldKey, commitText, insertValues, parseValues, startEdit } from '../src/lib/multi-value.ts'

describe('multi-value edits', () => {
  it('splits typed text on semicolons, and on commas when asked', () => {
    assert.deepEqual(parseValues(' Artist A ；Artist B; ', false), ['Artist A', 'Artist B'])
    assert.deepEqual(parseValues('Artist, With Comma', false), ['Artist, With Comma'])
    assert.deepEqual(parseValues('Rock，Pop, Jazz、Soul', true), ['Rock', 'Pop', 'Jazz', 'Soul'])
    assert.deepEqual(parseValues('Member A、Member B', false), ['Member A、Member B'])
  })

  it('adds new values at the end and skips ones already there', () => {
    assert.deepEqual(insertValues(['Main', 'Guest'], ['guest', 'Other', 'other'], null), ['Main', 'Guest', 'Other'])
  })

  it('puts an edited chip back in its place, so the main artist stays first', () => {
    const edit = startEdit(['Main', 'Guest'], 0, [], null)
    assert.deepEqual(edit, { values: ['Guest'], text: 'Main', at: 0 })
    // Committing the unchanged text restores the original order.
    assert.deepEqual(insertValues(edit.values, ['Main'], edit.at), ['Main', 'Guest'])
    // A corrected value keeps the position too.
    assert.deepEqual(insertValues(edit.values, ['Main Artist'], edit.at), ['Main Artist', 'Guest'])
  })

  it('keeps the commas of a value edited from its chip, and splits new text on them', () => {
    const edit = startEdit(['Artist, With Comma', 'Other'], 0, [], null)
    assert.deepEqual(commitText(edit.values, edit.text, true, edit.at), ['Artist, With Comma', 'Other'])
    // A comma typed at the end of the edited value only ends it.
    assert.deepEqual(commitText(edit.values, `${edit.text}、`, true, edit.at), ['Artist, With Comma', 'Other'])
    assert.deepEqual(commitText(['Other'], 'Member A, Member B', true, null), ['Other', 'Member A', 'Member B'])
  })

  it('keeps text still being typed before taking a chip out', () => {
    // "New" belongs at the end; editing "Guest" (index 1) is unaffected.
    assert.deepEqual(startEdit(['Main', 'Guest'], 1, ['New'], null), { values: ['Main', 'New'], text: 'Guest', at: 1 })
    // "New" was an edited first chip: the chip clicked after it moves one place down.
    assert.deepEqual(startEdit(['Main', 'Guest'], 1, ['New'], 0), { values: ['New', 'Main'], text: 'Guest', at: 2 })
  })
})

describe('chip field keys', () => {
  const typed = { text: 'Artist A', hasValues: true }

  it('commits on Enter, and on the extra keys a field asks for', () => {
    assert.equal(chipFieldKey({ key: 'Enter', keyCode: 13 }, typed), 'commit')
    assert.equal(chipFieldKey({ key: ',', keyCode: 188 }, { ...typed, commitKeys: [','] }), 'commit')
    assert.equal(chipFieldKey({ key: ',', keyCode: 188 }, typed), null)
  })

  it('leaves the Enter that confirms an IME reading to the input method', () => {
    const reading = { text: 'にほん', hasValues: true }
    // Chromium and Firefox: the confirming keydown still reports composition.
    assert.equal(chipFieldKey({ key: 'Enter', isComposing: true, keyCode: 229 }, reading), null)
    // Safari: `compositionend` came first, so the field no longer composes; only keyCode 229 tells.
    assert.equal(chipFieldKey({ key: 'Enter', isComposing: false, keyCode: 229 }, { ...reading, composing: false }), null)
    assert.equal(chipFieldKey({ key: ',', isComposing: false, keyCode: 229 }, { ...reading, commitKeys: [','] }), null)
    // The field's own composition flag also holds keys back.
    assert.equal(chipFieldKey({ key: 'Enter', keyCode: 13 }, { ...reading, composing: true }), null)
  })

  it('takes the last chip back on Backspace in an empty field only', () => {
    assert.equal(chipFieldKey({ key: 'Backspace', keyCode: 8 }, { text: '', hasValues: true }), 'remove-last')
    assert.equal(chipFieldKey({ key: 'Backspace', keyCode: 8 }, { text: 'A', hasValues: true }), null)
    assert.equal(chipFieldKey({ key: 'Backspace', keyCode: 8 }, { text: '', hasValues: false }), null)
    // Deleting the last kana of a reading belongs to the input method, not to the chips.
    assert.equal(chipFieldKey({ key: 'Backspace', keyCode: 229 }, { text: '', hasValues: true }), null)
  })
})
