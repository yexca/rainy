import { useEffect, useMemo } from 'react'
import { create } from 'zustand'

import { useTheme } from '@/hooks/use-theme'

const PAGE_CLASS = 'grow bg-background text-foreground'
const IMMERSIVE_PAGE_CLASS = 'grow text-foreground'

export const usePageCover = create<{ coverArt: string | null }>()(() => ({ coverArt: null }))

// Cleared after a timeout, so that a next page mounting in the same commit takes over without a gap.
let release: ReturnType<typeof setTimeout> | undefined

function keepPageCover(coverArt?: string | null): void {
  clearTimeout(release)
  if (coverArt !== undefined) usePageCover.setState({ coverArt })
}

function releasePageCover(): void {
  clearTimeout(release)
  release = setTimeout(() => usePageCover.setState({ coverArt: null }), 0)
}

interface CoverGlowState {
  coverArt: string | null
  height: string
  loaded: string | null
}

export const useCoverGlow = create<CoverGlowState>()(() => ({ coverArt: null, height: '0px', loaded: null }))

let releaseGlow: ReturnType<typeof setTimeout> | undefined

export function usePhoneCoverGlow(coverArt: string | null, height: string): void {
  useEffect(() => {
    if (!coverArt) return
    clearTimeout(releaseGlow)
    useCoverGlow.setState({ coverArt, height })
    return () => {
      clearTimeout(releaseGlow)
      releaseGlow = setTimeout(() => useCoverGlow.setState({ coverArt: null }), 0)
    }
  }, [coverArt, height])

  useEffect(() => {
    if (!coverArt || supportsScrollTimeline()) return
    return fadeGlowOnScroll(height)
  }, [coverArt, height])
}

function supportsScrollTimeline(): boolean {
  return typeof CSS !== 'undefined' && CSS.supports('animation-timeline: scroll()')
}

function lengthInPx(length: string): number {
  const probe = document.createElement('div')
  probe.style.cssText = `position:absolute;visibility:hidden;pointer-events:none;height:${length}`
  document.body.append(probe)
  const px = probe.getBoundingClientRect().height
  probe.remove()
  return px
}

function fadeGlowOnScroll(height: string): () => void {
  const root = document.documentElement
  let range = lengthInPx(height)
  let frame = 0
  const update = () => {
    frame = 0
    const fade = range > 0 ? Math.min(1, Math.max(0, 1 - window.scrollY / range)) : 0
    root.style.setProperty('--cover-glow-fade', String(fade))
  }
  const onScroll = () => {
    if (!frame) frame = requestAnimationFrame(update)
  }
  const onResize = () => {
    range = lengthInPx(height)
    onScroll()
  }
  update()
  window.addEventListener('scroll', onScroll, { passive: true })
  window.addEventListener('resize', onResize)
  return () => {
    cancelAnimationFrame(frame)
    window.removeEventListener('scroll', onScroll)
    window.removeEventListener('resize', onResize)
  }
}

export function useImmersive(): boolean {
  return useTheme().immersive
}

export interface CoverThemeScope {
  className: string
}

export function useCoverTheme(coverArt: string | undefined, loading = false): CoverThemeScope {
  const immersive = useImmersive()

  useEffect(() => {
    if (!immersive) return
    if (!coverArt && !loading) {
      keepPageCover(null)
      return
    }
    keepPageCover(coverArt)
    return releasePageCover
  }, [immersive, coverArt, loading])

  return useMemo(() => ({ className: immersive ? IMMERSIVE_PAGE_CLASS : PAGE_CLASS }), [immersive])
}
