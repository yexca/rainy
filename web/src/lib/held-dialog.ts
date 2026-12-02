import type { MouseEvent, PointerEvent } from 'react'

/**
 * Shows that a dialog stays open. A centred panel grows by at most 10px and settles; a bottom sheet
 * fills the screen's width, so its outline lights up instead, as every panel's does under reduced
 * motion. The stylesheet's reduced-motion rule does not reach script animations.
 */
function pulseHeldDialog(panel: HTMLElement | null, kind: 'panel' | 'sheet' = 'panel') {
  if (!panel) return
  if (kind === 'sheet' || window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
    const lit = { outline: '2px solid var(--ring)', outlineOffset: '-2px' }
    panel.animate([lit, { ...lit, offset: 0.6 }, { outline: '2px solid transparent', outlineOffset: '-2px' }], 600)
    return
  }
  const growth = 1 + Math.min(0.02, 10 / Math.max(1, panel.offsetWidth, panel.offsetHeight))
  panel.animate([{ scale: '1' }, { scale: String(growth), offset: 0.4 }, { scale: '1' }], {
    duration: 180,
    easing: 'ease-in-out',
  })
}

/** An overlay press that does not close its dialog: pulses. */
export function holdPress(event: PointerEvent, panel: HTMLElement | null, kind?: 'panel' | 'sheet') {
  if (event.button === 0) pulseHeldDialog(panel, kind)
}

/** Keeps the focused field focused while an overlay press changes nothing. */
export function keepFocus(event: MouseEvent) {
  event.preventDefault()
}

/** Escape on a held dialog: pulses instead of closing. */
export function holdEscape(event: KeyboardEvent, panel: HTMLElement | null, kind?: 'panel' | 'sheet') {
  event.preventDefault()
  if (!event.repeat) pulseHeldDialog(panel, kind)
}
