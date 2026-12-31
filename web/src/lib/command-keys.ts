import type { KeyboardEvent } from 'react'

// Enter and Space would otherwise reach cmdk, which picks the highlighted row and blocks the button's click.
export function keepButtonKeys(event: KeyboardEvent<HTMLElement>): void {
  if (event.key === 'Enter' || event.key === ' ') event.stopPropagation()
}
