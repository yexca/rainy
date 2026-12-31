import { api } from '@/lib/api/endpoints'

import { keepsGoing, needsRefill, nextInput, refillKey, type SimilarTo } from '../lib/infinite'
import { usePlaybackPrefs } from '../prefs'
import { entryKey, usePlayer, type PlayerState } from '../store'

export class InfiniteRefill {
  private lastKey = ''
  private inFlight: AbortController | null = null
  private similarTo: SimilarTo | null = null
  private unsubscribe: (() => void) | null = null

  start(): void {
    this.unsubscribe = usePlayer.subscribe((state) => this.check(state))
    this.check(usePlayer.getState())
  }

  dispose(): void {
    this.unsubscribe?.()
    this.reset()
  }

  private reset(): void {
    const request = this.inFlight
    this.inFlight = null
    this.lastKey = ''
    request?.abort()
  }

  private check(state: PlayerState): void {
    if (state.similarTo !== this.similarTo || !keepsGoing(state)) this.reset()
    this.similarTo = state.similarTo
    if (!needsRefill(state)) return
    const key = refillKey(state.queue, state.index)
    if (this.inFlight || key === this.lastKey) return
    this.lastKey = key
    void this.refill(state)
  }

  private async refill(state: PlayerState): Promise<void> {
    const ctrl = new AbortController()
    this.inFlight = ctrl
    try {
      const { skipInstrumentals, skipLongTracks, longTrackMinutes } = usePlaybackPrefs.getState()
      const filter = { instrumentals: skipInstrumentals, minutes: skipLongTracks ? longTrackMinutes : undefined }
      const { tracks } = await api.recommend.next(nextInput(state, filter), { signal: ctrl.signal })
      const now = usePlayer.getState()
      const same = now.queue.length > 0 && entryKey(now.queue[0]) === entryKey(state.queue[0])
      if (!ctrl.signal.aborted && same) now.appendAuto(tracks)
    } catch {
      if (!ctrl.signal.aborted && usePlayer.getState().awaitingMore) usePlayer.setState({ awaitingMore: false })
    } finally {
      if (this.inFlight === ctrl) this.inFlight = null
    }
    // The queue may have run low again while the request was out.
    if (!ctrl.signal.aborted) this.check(usePlayer.getState())
  }
}
