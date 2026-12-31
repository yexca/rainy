import { useEffect, useState, type RefObject } from 'react'

import { coversControl } from '../lib/mascot'

const SETTLE_MS = 180
const CONTROLS =
  'a[href], button, input, select, textarea, [role="button"], [role="checkbox"], [role="combobox"], [role="slider"], [role="switch"], [role="tab"]'

/** Compares boxes: an open dialog switches hit testing off. */
export function useMascotDuck(ref: RefObject<HTMLElement | null>): boolean {
  const [ducked, setDucked] = useState(true)

  useEffect(() => {
    const place = ref.current
    const main = document.getElementById('main')
    if (!place || !main) return
    let timer: number | undefined
    const look = () => {
      const box = place.getBoundingClientRect()
      const controls = Array.from(main.querySelectorAll<HTMLElement>(CONTROLS), (el) => el.getBoundingClientRect())
      setDucked(coversControl(box, controls))
    }
    const settle = () => {
      window.clearTimeout(timer)
      timer = window.setTimeout(look, SETTLE_MS)
    }
    const onMoved = (event: TransitionEvent) => {
      if (event.target === place) settle()
    }
    settle()
    // Captured, so scrollers inside the page count too.
    window.addEventListener('scroll', settle, { capture: true, passive: true })
    window.addEventListener('resize', settle)
    place.addEventListener('transitionend', onMoved)
    const mutations = new MutationObserver(settle)
    mutations.observe(main, { childList: true, subtree: true })
    const sizes = new ResizeObserver(settle)
    sizes.observe(main)
    return () => {
      window.clearTimeout(timer)
      window.removeEventListener('scroll', settle, { capture: true })
      window.removeEventListener('resize', settle)
      place.removeEventListener('transitionend', onMoved)
      mutations.disconnect()
      sizes.disconnect()
    }
  }, [ref])

  return ducked
}
