import { useEffect } from 'react'

import { CoverPrefetch } from '../engine/cover-prefetch'
import { PlayerEngine } from '../engine/engine'
import { InfiniteRefill } from '../engine/infinite'
import { StopTimerEngine } from '../engine/stop-timer'
import { closePipLyrics } from '../pip/pip-lyrics'
import { PipLyricsHost } from '../pip/pip-lyrics-window'
import { PwaPrompt } from './pwa-prompt'

export function AudioEngine() {
  useEffect(() => {
    const engine = new PlayerEngine()
    const infinite = new InfiniteRefill()
    const stopTimer = new StopTimerEngine()
    const covers = new CoverPrefetch()
    engine.start()
    infinite.start()
    stopTimer.start()
    covers.start()
    return () => {
      closePipLyrics()
      covers.dispose()
      stopTimer.dispose()
      infinite.dispose()
      engine.dispose()
    }
  }, [])

  return (
    <>
      <PwaPrompt />
      <PipLyricsHost />
    </>
  )
}
