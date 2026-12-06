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
