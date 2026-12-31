import { useCallback, useEffect, useState } from 'react'

export interface ElementGeometry {
  top: number
  width: number
}

const INITIAL: ElementGeometry = { top: 0, width: 0 }

function measure(node: HTMLElement): ElementGeometry {
  const rect = node.getBoundingClientRect()
  return { top: Math.round(rect.top + window.scrollY), width: Math.round(node.clientWidth) }
}

export function useElementGeometry<T extends HTMLElement>(): [(node: T | null) => void, ElementGeometry] {
  const [node, setNode] = useState<T | null>(null)
  const [geometry, setGeometry] = useState<ElementGeometry>(INITIAL)

  useEffect(() => {
    if (!node) return
    let frame = 0
    const schedule = () => {
      cancelAnimationFrame(frame)
      frame = requestAnimationFrame(() => {
        const next = measure(node)
        setGeometry((prev) => (prev.top === next.top && prev.width === next.width ? prev : next))
      })
    }
    // ResizeObserver reports once right after observing, which is the initial measurement.
    const observer = new ResizeObserver(schedule)
    observer.observe(node)
    observer.observe(document.body)
    window.addEventListener('resize', schedule)
    return () => {
      cancelAnimationFrame(frame)
      observer.disconnect()
      window.removeEventListener('resize', schedule)
    }
  }, [node])

  // In the commit phase, so the first paint already has the real width.
  const ref = useCallback((el: T | null) => {
    setNode(el)
    if (el) setGeometry(measure(el))
  }, [])

  return [ref, geometry]
}
