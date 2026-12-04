/**
 * Global keyboard shortcuts (docs/architecture/contract.md §9.4):
 * Space play/pause · ←/→ seek 5 s · Shift+←/→ previous/next · M mute · Esc leaves the focused
 * element. Ignored while typing, while a modifier (other than Shift) is held, and when a control
 * with keyboard focus handles the key itself; a control focused by a click gives them up
 * (`lib/shortcut-keys.ts`).
 */
import { isImeKeyEvent } from '@/lib/ime'

import { type FocusKind, type ShortcutAction, type ShortcutContext, shortcutFor } from '../lib/shortcut-keys'
import { usePlayback, usePlayer } from '../store'

const SEEK_STEP = 5

const TEXT_SELECTOR = [
  'textarea',
  'input:not([type="button"],[type="submit"],[type="reset"],[type="checkbox"],[type="radio"],[type="range"],[type="color"],[type="file"],[type="image"])',
  '[contenteditable=""]',
  '[contenteditable="true"]',
  '[role="textbox"]',
  '[role="searchbox"]',
].join(',')

const WIDGET_SELECTOR = [
  'select',
  'input[type="radio"]',
  'input[type="range"]',
  '[role="slider"]',
  '[role="menuitem"]',
  '[role="menuitemradio"]',
  '[role="menuitemcheckbox"]',
  '[role="option"]',
  '[role="tab"]',
  '[role="radio"]',
  '[role="combobox"]',
  '[role="listbox"]',
].join(',')

const TOGGLE_SELECTOR = ['input[type="checkbox"]', '[role="switch"]', '[role="checkbox"]'].join(',')

const BUTTON_SELECTOR = ['button', 'input', 'a[href]', 'summary', '[role="button"]', '[role="link"]'].join(',')

const CONTROL_SELECTOR = [WIDGET_SELECTOR, TOGGLE_SELECTOR, BUTTON_SELECTOR].join(',')

function focusKind(target: EventTarget | null): FocusKind {
  if (!(target instanceof Element) || target === document.body || target === document.documentElement) return 'none'
  if ((target instanceof HTMLElement && target.isContentEditable) || target.closest(TEXT_SELECTOR)) return 'text'
  const control = target.closest(CONTROL_SELECTOR)
  if (!control) return 'other'
  if (control.matches(WIDGET_SELECTOR)) return 'widget'
  if (control.matches(TOGGLE_SELECTOR)) return 'toggle'
  return 'button'
}

/** A modal (dialog, sheet, menu) is open: its own keyboard handling wins. */
function modalOpen(): boolean {
  return document.querySelector('[role="dialog"][data-state="open"], [role="alertdialog"], [role="menu"]') !== null
}

/** Something Escape closes is open, Now Playing included. */
function overlayOpen(): boolean {
  return document.querySelector('[role="dialog"], [role="alertdialog"], [role="menu"]') !== null
}

/**
 * Keys that move focus on purpose. Escape or Enter closing a menu or dialog also moves focus,
 * back to what opened it, which keeps the origin of the press that opened it.
 */
const NAVIGATION_KEYS = new Set(['Tab', 'ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight', 'Home', 'End', 'PageUp', 'PageDown'])

/** Whether the last input that moved focus was a pointer press (vs. a navigation key). */
let lastInputPointer = false
/** Elements that got focus from a pointer press. */
const pointerFocused = new WeakSet<Element>()

/** The window lost focus: the element focused again when it comes back keeps its origin. */
let windowLeft = false

function onPointerDown(): void {
  lastInputPointer = true
  windowLeft = false
}

function onWindowBlur(event: FocusEvent): void {
  if (event.target === window) windowLeft = true
}

function onFocusIn(event: FocusEvent): void {
  if (!(event.target instanceof Element)) return
  const returning = windowLeft
  windowLeft = false
  if (returning) return
  if (lastInputPointer) pointerFocused.add(event.target)
  else pointerFocused.delete(event.target)
}

function context(target: EventTarget | null): ShortcutContext {
  const player = usePlayer.getState()
  return {
    focus: focusKind(target),
    pointerFocus: target instanceof Element && pointerFocused.has(target),
    modal: modalOpen(),
    overlay: overlayOpen(),
    hasTrack: player.index >= 0,
    radio: player.queue[player.index]?.isRadio === true,
  }
}

function run(action: ShortcutAction, target: EventTarget | null): void {
  const player = usePlayer.getState()
  switch (action) {
    case 'togglePlay':
      player.togglePlay()
      return
    case 'next':
      player.next()
      return
    case 'prev':
      player.prev()
      return
    case 'seekForward':
    case 'seekBack': {
      const playback = usePlayback.getState()
      playback.seek(playback.currentTime + (action === 'seekForward' ? SEEK_STEP : -SEEK_STEP))
      return
    }
    case 'mute':
      player.toggleMute()
      return
    case 'release':
      if (target instanceof HTMLElement) target.blur()
  }
}

function ignored(event: KeyboardEvent): boolean {
  return event.ctrlKey || event.metaKey || event.altKey || isImeKeyEvent(event)
}

/** Capture phase: note keyboard navigation, and give keys a pointer-focused control would take to the player. */
function onKeyDownCapture(event: KeyboardEvent): void {
  if (NAVIGATION_KEYS.has(event.key)) lastInputPointer = false
  windowLeft = false
  if (ignored(event)) return
  const shortcut = shortcutFor(event, context(event.target))
  if (!shortcut?.intercept) return
  // The control never sees the key, so it neither presses itself nor moves its value. It also
  // gives up focus: a key press would otherwise show its focus ring (`:focus-visible`).
  event.preventDefault()
  event.stopPropagation()
  if (event.target instanceof HTMLElement) event.target.blur()
  run(shortcut.action, event.target)
}

/** Bubble phase: everything else, after the focused element had its chance. */
function onKeyDown(event: KeyboardEvent): void {
  if (event.defaultPrevented || ignored(event)) return
  const shortcut = shortcutFor(event, context(event.target))
  if (!shortcut) return
  if (shortcut.action !== 'release') event.preventDefault()
  run(shortcut.action, event.target)
}

/** Install the shortcuts; returns the uninstaller. */
export function installKeyboardShortcuts(): () => void {
  window.addEventListener('pointerdown', onPointerDown, true)
  window.addEventListener('blur', onWindowBlur)
  window.addEventListener('focusin', onFocusIn, true)
  window.addEventListener('keydown', onKeyDownCapture, true)
  window.addEventListener('keydown', onKeyDown)
  return () => {
    window.removeEventListener('pointerdown', onPointerDown, true)
    window.removeEventListener('blur', onWindowBlur)
    window.removeEventListener('focusin', onFocusIn, true)
    window.removeEventListener('keydown', onKeyDownCapture, true)
    window.removeEventListener('keydown', onKeyDown)
  }
}
