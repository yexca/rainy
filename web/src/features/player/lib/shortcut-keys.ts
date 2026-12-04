/**
 * Which global player shortcut a key press means (docs/architecture/contract.md §9.4), given what
 * has focus. `engine/keyboard.ts` reads the DOM into a `ShortcutContext` and runs the action.
 *
 * A control keeps its own keys only while it has keyboard focus. Focus a mouse or finger left on a
 * control (no focus ring) is not a reason to give up Space and ←/→: they go to the player, so a
 * click on any button never turns Space into "press that button again". Text fields always keep
 * their keys.
 */

/** What the focused element is. */
export type FocusKind =
  /** Nothing has focus (the page body). */
  | 'none'
  /** A focusable element that is not a control: a row, a region, a chart. */
  | 'other'
  /** A text field: every key types. */
  | 'text'
  /** A button or link: Space presses it. */
  | 'button'
  /** A checkbox or switch: Space toggles it. */
  | 'toggle'
  /** A slider, tab, radio, option, select or menu item: Space and the arrow keys. */
  | 'widget'

export type ShortcutAction = 'togglePlay' | 'seekBack' | 'seekForward' | 'prev' | 'next' | 'mute' | 'release'

export interface ShortcutKey {
  key: string
  shiftKey: boolean
  repeat: boolean
}

/** An open select's list of options (Radix Select content), opened by a click or a key: Space picks the option. */
const OPEN_SELECT = '[role="listbox"][data-state="open"]'

/** What makes `ShortcutContext.modal`: an open modal dialog or sheet, a menu, or a select's options. */
export const MODAL_SELECTOR = ['[role="dialog"][data-state="open"]', '[role="alertdialog"]', '[role="menu"]', OPEN_SELECT].join(', ')

/** What makes `ShortcutContext.overlay`: any dialog (Now Playing included), a menu, or a select's options. */
export const OVERLAY_SELECTOR = ['[role="dialog"]', '[role="alertdialog"]', '[role="menu"]', OPEN_SELECT].join(', ')

export interface ShortcutContext {
  focus: FocusKind
  /** The focused element got focus from a pointer (mouse, touch, pen), not from the keyboard. */
  pointerFocus: boolean
  /** A modal dialog, sheet, menu or select's options are open (`MODAL_SELECTOR`): its keys win. */
  modal: boolean
  /** Something Escape closes is open (`OVERLAY_SELECTOR`: any dialog, menu or select's options, Now Playing included). */
  overlay: boolean
  hasTrack: boolean
  /** The current entry is a radio station (no seeking). */
  radio: boolean
}

export interface Shortcut {
  action: ShortcutAction
  /**
   * Take the key before the focused control sees it, and take focus from the control: it has
   * pointer focus and would otherwise handle the key itself.
   */
  intercept: boolean
}

/** The keys each kind of control handles while it has keyboard focus. */
function controlKeeps(focus: FocusKind, key: 'space' | 'arrow'): boolean {
  switch (focus) {
    case 'button':
    case 'toggle':
      return key === 'space'
    case 'widget':
      return true
    default:
      return false
  }
}

function isControl(focus: FocusKind): boolean {
  return focus === 'button' || focus === 'toggle' || focus === 'widget'
}

/** The shortcut for a key press without Ctrl, Alt or ⌘, or `null` when the key is not one. */
export function shortcutFor(event: ShortcutKey, ctx: ShortcutContext): Shortcut | null {
  if (ctx.focus === 'text') {
    return event.key === 'Escape' && !ctx.overlay ? { action: 'release', intercept: false } : null
  }

  const kind = event.key === ' ' || event.key === 'Spacebar' ? 'space' : event.key === 'ArrowLeft' || event.key === 'ArrowRight' ? 'arrow' : null
  if (kind) {
    if (ctx.modal || !ctx.hasTrack) return null
    const kept = controlKeeps(ctx.focus, kind)
    if (kept && !ctx.pointerFocus) return null
    const intercept = isControl(ctx.focus) && ctx.pointerFocus
    if (kind === 'space') return event.repeat ? null : { action: 'togglePlay', intercept }
    const forward = event.key === 'ArrowRight'
    if (event.shiftKey) return event.repeat ? null : { action: forward ? 'next' : 'prev', intercept }
    if (ctx.radio) return null
    return { action: forward ? 'seekForward' : 'seekBack', intercept }
  }

  switch (event.key) {
    case 'm':
    case 'M':
      return event.repeat || ctx.modal ? null : { action: 'mute', intercept: false }
    case 'Escape':
      return ctx.focus === 'none' || ctx.overlay ? null : { action: 'release', intercept: false }
    default:
      return null
  }
}
