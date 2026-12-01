import type { KeyboardEvent } from 'react'

/**
 * `onKeyDown` of a button inside a cmdk item or group: Enter and Space press the focused button.
 * Without it the key reaches cmdk, which picks the highlighted row and blocks the button's click.
 */
export function keepButtonKeys(event: KeyboardEvent<HTMLElement>): void {
  if (event.key === 'Enter' || event.key === ' ') event.stopPropagation()
}
