import { useCallback, useLayoutEffect, useRef } from 'react'

import { usePlayer } from '../store'

/** The box a `fixed inset-0` layer gets: the viewport less a classic scrollbar's reserved gutter. */
function fixedLayerBox(): DOMRect {
  const probe = document.createElement('div')
  probe.style.cssText = 'position:fixed;inset:0;visibility:hidden;pointer-events:none'
  document.body.append(probe)
  const box = probe.getBoundingClientRect()
  probe.remove()
  return box
}

/** The whole window, scrollbar gutter included: the box of the stage, open or animating. */
export function windowBox(): { top: number; right: number; bottom: number; left: number } {
  const { top, right, bottom, left } = fixedLayerBox()
  return { top, right: Math.max(right, window.innerWidth), bottom, left }
}

/**
 * Lets the stage fill the window over the scrollbar's reserved gutter (`scrollbar-gutter: stable`
 * on <html>), where the browser paints nothing but the page colour. The stage is laid out over the
 * gutter from the start (`--stage-gutter`), so its content never moves; the gutter itself goes
 * once the stage covers the page (call the returned function then) and is back before it starts to
 * close, so neither the page nor the docked player is seen shifting, and the dock is measured
 * where it belongs. `<body>` is padded meanwhile, which keeps the page behind from reflowing.
 */
export function useGutterCover(): () => void {
  const gutter = useRef(0)
  useLayoutEffect(() => {
    const root = document.documentElement
    gutter.current = Math.max(0, window.innerWidth - fixedLayerBox().right)
    const reserve = () => {
      root.style.scrollbarGutter = ''
      document.body.style.paddingRight = ''
      root.style.setProperty('--stage-gutter', `${gutter.current}px`)
    }
    reserve()
    // The store tells before React renders the exit, which measures the dock.
    const unsubscribe = usePlayer.subscribe((state, previous) => {
      if (previous.nowPlayingOpen && !state.nowPlayingOpen) reserve()
    })
    return () => {
      unsubscribe()
      reserve()
      root.style.removeProperty('--stage-gutter')
    }
  }, [])

  return useCallback(() => {
    if (gutter.current === 0 || !usePlayer.getState().nowPlayingOpen) return
    const root = document.documentElement
    root.style.scrollbarGutter = 'auto'
    document.body.style.paddingRight = `${gutter.current}px`
    root.style.setProperty('--stage-gutter', '0px')
  }, [])
}
