import { useCallback, useLayoutEffect, useRef } from 'react'

import { usePlayer } from '../store'

function fixedLayerBox(): DOMRect {
  const probe = document.createElement('div')
  probe.style.cssText = 'position:fixed;inset:0;visibility:hidden;pointer-events:none'
  document.body.append(probe)
  const box = probe.getBoundingClientRect()
  probe.remove()
  return box
}

export function windowBox(): { top: number; right: number; bottom: number; left: number } {
  const { top, right, bottom, left } = fixedLayerBox()
  return { top, right: Math.max(right, window.innerWidth), bottom, left }
}

/** `--stage-gutter` and the padding on <body> stand in for the gutter, so neither layer moves. */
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
