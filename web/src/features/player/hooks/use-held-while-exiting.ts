import { useIsPresent } from 'motion/react'
import { useState } from 'react'

export function useHeldWhileExiting<T>(value: T): T {
  const isPresent = useIsPresent()
  const [held, setHeld] = useState(value)
  if (isPresent && !Object.is(held, value)) setHeld(value)
  return isPresent ? value : held
}
