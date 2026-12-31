import { MOBILE_QUERY } from '@/hooks/use-media-query'
import { coverSrcSet, coverUrlForPixels, preloadImage } from '@/lib/cover'
import { queryClient } from '@/lib/query-client'

import { usePlayerDock } from '../dock'
import { coverColorQuery } from '../hooks/use-cover-color'
import { nextCoverArt } from '../lib/cover-prefetch'
import { usePlayer } from '../store'

const PREFETCH_DELAY_MS = 1000

/** The sizes the player's artwork asks for, to hit the same cache entries. */
const SMALL_COVER = 40
const LARGE_COVER = 512
/** As in `NowPlayingBackground`. */
const BACKDROP_PX = 128

export class CoverPrefetch {
  private lastKey = ''
  private timer = 0
  private unsubscribe: (() => void)[] = []

  start(): void {
    this.unsubscribe = [usePlayer.subscribe(() => this.check()), usePlayerDock.subscribe(() => this.check())]
    this.check()
  }

  dispose(): void {
    for (const off of this.unsubscribe) off()
    window.clearTimeout(this.timer)
  }

  private check(): void {
    const state = usePlayer.getState()
    const cover = nextCoverArt(state)
    const large = state.nowPlayingOpen || (usePlayerDock.getState().mode === 'window' && !window.matchMedia(MOBILE_QUERY).matches)
    const key = cover ? `${cover}|${large}` : ''
    if (key === this.lastKey) return
    this.lastKey = key
    window.clearTimeout(this.timer)
    if (!cover) return
    this.timer = window.setTimeout(() => prefetch(cover, large), PREFETCH_DELAY_MS)
  }
}

function prefetch(cover: string, large: boolean): void {
  void preloadImage(coverUrlForPixels(cover, SMALL_COVER), coverSrcSet(cover, SMALL_COVER))
  void queryClient.prefetchQuery(coverColorQuery(cover))
  if (!large) return
  void preloadImage(coverUrlForPixels(cover, LARGE_COVER), coverSrcSet(cover, LARGE_COVER))
  void preloadImage(coverUrlForPixels(cover, BACKDROP_PX))
}
