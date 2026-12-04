// Run with `pnpm test` (node --test).
import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import {
  MODAL_SELECTOR,
  OVERLAY_SELECTOR,
  type ShortcutContext,
  type ShortcutKey,
  shortcutFor,
} from '../src/features/player/lib/shortcut-keys.ts'

const base: ShortcutContext = {
  focus: 'none',
  pointerFocus: false,
  modal: false,
  overlay: false,
  hasTrack: true,
  radio: false,
}

const press = (key: string, more: Partial<ShortcutKey> = {}): ShortcutKey => ({ key, shiftKey: false, repeat: false, ...more })
const ctx = (more: Partial<ShortcutContext>): ShortcutContext => ({ ...base, ...more })

describe('shortcutFor', () => {
  it('plays, seeks, skips and mutes with nothing focused', () => {
    assert.deepEqual(shortcutFor(press(' '), base), { action: 'togglePlay', intercept: false })
    assert.deepEqual(shortcutFor(press('ArrowLeft'), base), { action: 'seekBack', intercept: false })
    assert.deepEqual(shortcutFor(press('ArrowRight', { shiftKey: true }), base), { action: 'next', intercept: false })
    assert.deepEqual(shortcutFor(press('m'), base), { action: 'mute', intercept: false })
  })

  it('takes Space from a button the mouse left focused', () => {
    assert.deepEqual(shortcutFor(press(' '), ctx({ focus: 'button', pointerFocus: true })), { action: 'togglePlay', intercept: true })
  })

  it('leaves Space to a button reached with the keyboard', () => {
    assert.equal(shortcutFor(press(' '), ctx({ focus: 'button' })), null)
    assert.equal(shortcutFor(press(' '), ctx({ focus: 'toggle' })), null)
  })

  it('seeks from a keyboard-focused button, which has no use for the arrows', () => {
    assert.deepEqual(shortcutFor(press('ArrowRight'), ctx({ focus: 'button' })), { action: 'seekForward', intercept: false })
  })

  it('leaves the arrows to a keyboard-focused slider and takes them from a clicked one', () => {
    assert.equal(shortcutFor(press('ArrowLeft'), ctx({ focus: 'widget' })), null)
    assert.deepEqual(shortcutFor(press('ArrowLeft'), ctx({ focus: 'widget', pointerFocus: true })), { action: 'seekBack', intercept: true })
  })

  it('never takes keys from a text field, whatever focused it', () => {
    for (const key of [' ', 'ArrowLeft', 'm']) {
      assert.equal(shortcutFor(press(key), ctx({ focus: 'text', pointerFocus: true })), null)
    }
  })

  it('leaves Space and the arrows to an open dialog or menu', () => {
    assert.equal(shortcutFor(press(' '), ctx({ focus: 'button', pointerFocus: true, modal: true })), null)
    assert.equal(shortcutFor(press('ArrowRight'), ctx({ modal: true })), null)
  })

  it('counts the open options of a select as modal, so Space picks one even when a click opened it', () => {
    const parts = (selector: string) => selector.split(',').map((s) => s.trim())
    // Radix Select content: role="listbox" with data-state="open" while it shows.
    assert.ok(parts(MODAL_SELECTOR).includes('[role="listbox"][data-state="open"]'))
    assert.ok(parts(OVERLAY_SELECTOR).includes('[role="listbox"][data-state="open"]'))
    // A click focuses the highlighted option: pointer focus on a widget, which the player would otherwise take.
    const open = ctx({ focus: 'widget', pointerFocus: true, modal: true, overlay: true })
    assert.equal(shortcutFor(press(' '), open), null)
    assert.equal(shortcutFor(press('ArrowLeft'), open), null)
    assert.equal(shortcutFor(press('Escape'), open), null)
  })

  it('does nothing without a track and does not seek a radio station', () => {
    assert.equal(shortcutFor(press(' '), ctx({ hasTrack: false })), null)
    assert.equal(shortcutFor(press('ArrowRight'), ctx({ radio: true })), null)
    assert.deepEqual(shortcutFor(press('ArrowRight', { shiftKey: true }), ctx({ radio: true })), { action: 'next', intercept: false })
  })

  it('ignores held-down Space and Shift+arrows but repeats seeking', () => {
    assert.equal(shortcutFor(press(' ', { repeat: true }), base), null)
    assert.equal(shortcutFor(press('ArrowLeft', { shiftKey: true, repeat: true }), base), null)
    assert.deepEqual(shortcutFor(press('ArrowLeft', { repeat: true }), base), { action: 'seekBack', intercept: false })
  })

  it('leaves the focused element on Escape, text fields included, unless Escape closes something', () => {
    assert.deepEqual(shortcutFor(press('Escape'), ctx({ focus: 'button' })), { action: 'release', intercept: false })
    assert.deepEqual(shortcutFor(press('Escape'), ctx({ focus: 'text' })), { action: 'release', intercept: false })
    assert.equal(shortcutFor(press('Escape'), ctx({ focus: 'button', overlay: true })), null)
    assert.equal(shortcutFor(press('Escape'), base), null)
  })
})
