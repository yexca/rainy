export type FocusKind =
  | 'none'
  | 'other'
  | 'text'
  | 'button'
  | 'toggle'
  | 'widget'

export type ShortcutAction = 'togglePlay' | 'seekBack' | 'seekForward' | 'prev' | 'next' | 'mute' | 'release'

export interface ShortcutKey {
  key: string
  shiftKey: boolean
  repeat: boolean
}

const OPEN_SELECT = '[role="listbox"][data-state="open"]'

/** Now Playing is a dialog without `data-state`, so it is an overlay but not a modal. */
export const MODAL_SELECTOR = ['[role="dialog"][data-state="open"]', '[role="alertdialog"]', '[role="menu"]', OPEN_SELECT].join(', ')

export const OVERLAY_SELECTOR = ['[role="dialog"]', '[role="alertdialog"]', '[role="menu"]', OPEN_SELECT].join(', ')

export interface ShortcutContext {
  focus: FocusKind
  pointerFocus: boolean
  modal: boolean
  overlay: boolean
  hasTrack: boolean
  radio: boolean
}

export interface Shortcut {
  action: ShortcutAction
  intercept: boolean
}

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
