import { isImeKeyEvent } from '@/lib/ime'

import {
  type FocusKind,
  MODAL_SELECTOR,
  OVERLAY_SELECTOR,
  type ShortcutAction,
  type ShortcutContext,
  shortcutFor,
} from '../lib/shortcut-keys'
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

function modalOpen(): boolean {
  return document.querySelector(MODAL_SELECTOR) !== null
}

function overlayOpen(): boolean {
  return document.querySelector(OVERLAY_SELECTOR) !== null
}

const NAVIGATION_KEYS = new Set(['Tab', 'ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight', 'Home', 'End', 'PageUp', 'PageDown'])

let lastInputPointer = false
const pointerFocused = new WeakSet<Element>()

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

function onKeyDownCapture(event: KeyboardEvent): void {
  if (NAVIGATION_KEYS.has(event.key)) lastInputPointer = false
  windowLeft = false
  if (ignored(event)) return
  const shortcut = shortcutFor(event, context(event.target))
  if (!shortcut?.intercept) return
  // Also gives up focus: a key press would otherwise show its focus ring (`:focus-visible`).
  event.preventDefault()
  event.stopPropagation()
  if (event.target instanceof HTMLElement) event.target.blur()
  run(shortcut.action, event.target)
}

function onKeyDown(event: KeyboardEvent): void {
  if (event.defaultPrevented || ignored(event)) return
  const shortcut = shortcutFor(event, context(event.target))
  if (!shortcut) return
  if (shortcut.action !== 'release') event.preventDefault()
  run(shortcut.action, event.target)
}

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
