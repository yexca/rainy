import { useIsPresent } from 'motion/react'
import { useState } from 'react'

/**
 * `value` while mounted; once leaving (inside `<AnimatePresence>`), the last value it had, so
 * store changes made by the switch itself (opening or closing Now Playing hands `panel` over)
 * do not re-lay out the exit animation.
 */
export function useHeldWhileExiting<T>(value: T): T {
  const isPresent = useIsPresent()
  const [held, setHeld] = useState(value)
  if (isPresent && !Object.is(held, value)) setHeld(value)
  return isPresent ? value : held
}
