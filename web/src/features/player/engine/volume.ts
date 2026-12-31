import { isApiError } from '@/lib/api/client'
import { api } from '@/lib/api/endpoints'
import type { Loudness, SoundSpan } from '@/lib/api/types'
import { isDemo } from '@/lib/demo'

import { canControlVolume } from '../lib/audio-support'
import { LoudnessLookup } from '../lib/loudness'
import { hasReplayGain, replayGainFactor, sliderToGain } from '../lib/replay-gain'
import { canTransition } from '../lib/transition'
import { usePlaybackPrefs } from '../prefs'
import { usePlayer } from '../store'
import { useStopTimer } from '../stop-timer'
import type { PlayableTrack } from '../types'

const GAIN_RAMP_MS = 400
const GAIN_RAMP_STEP_MS = 20

function loudnessRetryDelay(error: unknown): number | undefined {
  if (!isApiError(error) || error.status !== 503 || error.retryAfter === undefined) return undefined
  return Math.min(60, Math.max(1, error.retryAfter)) * 1000
}

export class EngineVolume {
  normalization = 1
  private gainRamp: ReturnType<typeof setInterval> | undefined
  private readonly element: () => HTMLAudioElement
  private readonly loudness: LoudnessLookup<Loudness>

  constructor(element: () => HTMLAudioElement, onMeasured: (id: string) => void) {
    this.element = element
    this.loudness = new LoudnessLookup(
      (id, signal, sound) => api.loudness(id, { sound: sound || undefined }, { signal }),
      onMeasured,
      loudnessRetryDelay,
    )
  }

  apply(elements: readonly HTMLAudioElement[], entry: PlayableTrack | undefined, ramp = false): void {
    clearInterval(this.gainRamp)
    const state = usePlayer.getState()
    for (const el of elements) el.muted = state.muted
    if (!canControlVolume()) return
    const measured = entry && this.loudness.get(entry.id)
    const target = replayGainFactor(entry, usePlaybackPrefs.getState().replayGain, measured)
    const from = this.normalization
    if (!ramp || this.element().paused || from === target) {
      this.normalization = target
      this.update()
      return
    }
    this.update()
    const started = performance.now()
    this.gainRamp = setInterval(() => {
      const progress = Math.min(1, (performance.now() - started) / GAIN_RAMP_MS)
      this.normalization = from + (target - from) * progress
      this.update()
      if (progress >= 1) clearInterval(this.gainRamp)
    }, GAIN_RAMP_STEP_MS)
  }

  update(): void {
    this.element().volume = this.gain(this.normalization)
  }

  gain(normalization: number): number {
    const gain = sliderToGain(usePlayer.getState().volume) * normalization * useStopTimer.getState().fade
    return Math.min(1, Math.max(0, gain))
  }

  sound(id: string): SoundSpan | undefined {
    return this.loudness.get(id)?.sound
  }

  request(entries: readonly (PlayableTrack | undefined)[], playing: boolean): void {
    const { replayGain, smartCrossfade } = usePlaybackPrefs.getState()
    if (!canControlVolume() || isDemo()) {
      this.loudness.want([])
      return
    }
    const ids: string[] = []
    const spans: string[] = []
    for (const e of entries) {
      if (!e || e.isRadio) continue
      const crossfades = smartCrossfade && canTransition(e)
      if (crossfades) spans.push(e.id)
      if (crossfades || (replayGain !== 'off' && !hasReplayGain(e))) ids.push(e.id)
    }
    if (playing) this.loudness.want(ids, spans)
    else this.loudness.keep(ids)
  }

  dispose(): void {
    this.loudness.want([])
    clearInterval(this.gainRamp)
  }
}
