import { animate, type MotionValue } from 'motion/react'
import { useEffect, useRef } from 'react'

import { MORPH_BACK_DELAY_S, MORPH_S, TURNTABLE_EASE } from '../lib/turntable'

const SPEED = 100
const SPIN_UP_S = 0.45
const SPIN_DOWN_S = 0.6
const SPIN_DELAY_MS = 550

export function useRecordSpin(rotate: MotionValue<number>, on: boolean, spinning: boolean, reduce: boolean) {
  const speed = useRef(0)
  useEffect(() => {
    if (reduce) {
      speed.current = 0
      rotate.set(0)
      return
    }
    if (!on) {
      speed.current = 0
      const from = ((rotate.get() % 360) + 360) % 360
      if (from === 0) return
      rotate.set(from)
      const controls = animate(rotate, from > 180 ? 360 : 0, {
        duration: MORPH_S,
        delay: MORPH_BACK_DELAY_S,
        ease: TURNTABLE_EASE,
        onComplete: () => rotate.set(0),
      })
      return () => controls.stop()
    }
    const startAt = performance.now() + (spinning ? SPIN_DELAY_MS : 0)
    let last = performance.now()
    let frame = 0
    const step = (now: number) => {
      const dt = Math.min(0.05, Math.max(0, (now - last) / 1000))
      last = now
      const target = spinning && now >= startAt ? SPEED : 0
      speed.current += (target - speed.current) * (1 - Math.exp(-dt / (target > speed.current ? SPIN_UP_S : SPIN_DOWN_S)))
      rotate.set((rotate.get() + speed.current * dt) % 360)
      if (spinning || speed.current > 0.5) frame = requestAnimationFrame(step)
      else speed.current = 0
    }
    frame = requestAnimationFrame(step)
    return () => cancelAnimationFrame(frame)
  }, [on, spinning, reduce, rotate])
}
