import { useEffect, useMemo } from 'react'
import { create } from 'zustand'

import { useTheme } from '@/hooks/use-theme'

/** The page paints its own background and text colour, down to the bottom. */
const PAGE_CLASS = 'grow bg-background text-foreground'
/** In immersive mode the page stays see-through over the app's backdrop. */
const IMMERSIVE_PAGE_CLASS = 'grow text-foreground'

/** The cover of the album / playlist / artist page on screen, for immersive mode. */
export const usePageCover = create<{ coverArt: string | null }>()(() => ({ coverArt: null }))

/** A page let go of its cover: it is cleared unless the next page takes over in the same commit. */
let release: ReturnType<typeof setTimeout> | undefined

/** Keep the page cover on screen, or replace it (`undefined` keeps the current one). */
function keepPageCover(coverArt?: string | null): void {
  clearTimeout(release)
  if (coverArt !== undefined) usePageCover.setState({ coverArt })
}

function releasePageCover(): void {
  clearTimeout(release)
  release = setTimeout(() => usePageCover.setState({ coverArt: null }), 0)
}

interface CoverGlowState {
  /** The cover glowing behind the phone chrome and the page, or null. */
  coverArt: string | null
  /** How far below the app header the glow reaches (a CSS length). */
  height: string
  /** The cover whose glow image has loaded, so both copies fade in together. */
  loaded: string | null
}

/** A cover page's artwork glow on phones (`ArtworkBackdrop`), drawn by `<CoverGlow/>`. */
export const useCoverGlow = create<CoverGlowState>()(() => ({ coverArt: null, height: '0px', loaded: null }))

let releaseGlow: ReturnType<typeof setTimeout> | undefined

/**
 * Show `coverArt`'s glow `height` below the app header while the caller is mounted (null: none).
 * Like the page cover, a page that unmounts lets go of it after the commit, so the next cover
 * page takes over without the glow blinking out.
 */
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
}

/** Immersive mode is on: the whole app follows the cover on screen or playing. */
export function useImmersive(): boolean {
  return useTheme().immersive
}

export interface CoverThemeScope {
  /** Spread on the page element (`<Page {...scope}>`). */
  className: string
}

/**
 * For a page that leads with a cover (album, playlist and artist pages). In immersive mode the
 * page publishes its cover (`usePageCover`), `<ImmersiveTheme/>` colours the whole app with it,
 * and the page paints no background of its own. While the page is `loading`, the colours on
 * screen stay (the previous cover page's, or the playing song's), so going from one cover page
 * to the next changes them once. With the mode off nothing is taken from the cover: the page
 * keeps the user's theme like every other page.
 *
 *   <Page {...useCoverTheme(album?.coverArt, query.isPending)}>
 */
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
