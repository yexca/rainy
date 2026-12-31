import { useEffect, useState } from 'react'

import { usePlayback, usePlayer } from '../store'
import { activeLineIndex } from './use-lyrics'

const STALLED_MS = 1000
const JITTER_MS = 200

export function useActiveIndex(items: readonly { start: number }[]): number {
  const [active, setActive] = useState(() => activeLineIndex(items, usePlayback.getState().currentTime * 1000))

  useEffect(() => {
    let timer: ReturnType<typeof setTimeout> | undefined
    let index = -1
    let position = 0
    let publishedAt = 0

    const follow = () => {
      clearTimeout(timer)
      const running = usePlayer.getState().isPlaying && !usePlayback.getState().buffering
      const elapsed = running ? performance.now() - publishedAt : 0
      const now = position + elapsed
      const found = activeLineIndex(items, now)
      // Reached by the timer just before the position was published: not a seek back.
      if (found > index || activeLineIndex(items, now + JITTER_MS) < index) index = found
      setActive(index)
      if (running && elapsed < STALLED_MS && index + 1 < items.length) {
        timer = setTimeout(follow, Math.max(0, items[index + 1].start - now))
      }
    }
    const restart = () => {
      position = usePlayback.getState().currentTime * 1000
      publishedAt = performance.now()
      follow()
    }

    restart()
    const offPlayback = usePlayback.subscribe((s, prev) => {
      if (s.currentTime !== prev.currentTime || s.buffering !== prev.buffering) restart()
    })
    const offPlayer = usePlayer.subscribe((s, prev) => {
      if (s.isPlaying !== prev.isPlaying) restart()
    })
    return () => {
      clearTimeout(timer)
      offPlayback()
      offPlayer()
    }
  }, [items])

  return active
}
