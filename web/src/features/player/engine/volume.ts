/**
 * Volume of the audio engine: the slider, normalization (ReplayGain tags, else loudness the server
 * measures) and the auto-stop fade, applied to the playing element. It also keeps what the server
 * measured of the songs for the smart crossfade.
 */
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

/** The normalization factor moves to a new value over this long while playing (ms). */
const GAIN_RAMP_MS = 400
const GAIN_RAMP_STEP_MS = 20

/**
 * A loudness request the server could not take because another file is being measured (`503`
 * with `Retry-After`, contract §7.5) is asked again after the given delay, kept within 1–60 s.
 */
function loudnessRetryDelay(error: unknown): number | undefined {
  if (!isApiError(error) || error.status !== 503 || error.retryAfter === undefined) return undefined
  return Math.min(60, Math.max(1, error.retryAfter)) * 1000
}

export class EngineVolume {
  /** Normalization factor in effect. */
  normalization = 1
  /** The timer moving it to a new one. */
  private gainRamp: ReturnType<typeof setInterval> | undefined
  private readonly element: () => HTMLAudioElement
  private readonly loudness: LoudnessLookup<Loudness>

  /**
   * `element` returns the playing element (it changes when the engine swaps them); `onMeasured`
   * hears of each file whose loudness arrived.
   */
  constructor(element: () => HTMLAudioElement, onMeasured: (id: string) => void) {
    this.element = element
    this.loudness = new LoudnessLookup(
      (id, signal, sound) => api.loudness(id, { sound: sound || undefined }, { signal }),
      onMeasured,
      loudnessRetryDelay,
    )
  }

  /** Mute every element, then set the volume of `entry`; with `ramp`, a playing element moves to a new factor smoothly. */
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

  /** Set the playing element's volume from the slider, the normalization in effect and the fade. */
  update(): void {
    this.element().volume = this.gain(this.normalization)
  }

  /** The element volume of a song with this normalization factor, from the slider and the fade. */
  gain(normalization: number): number {
    const gain = sliderToGain(usePlayer.getState().volume) * normalization * useStopTimer.getState().fade
    return Math.min(1, Math.max(0, gain))
  }

  /** Where the sound of a song's file starts and ends, once it is measured. */
  sound(id: string): SoundSpan | undefined {
    return this.loudness.get(id)?.sound
  }

  /**
   * While playing, learn the loudness of `entries` (the current and the next file): with
   * normalization of those without tags, with the smart crossfade of every song, and its sound
   * span. While paused nothing new is asked for, and a request for a file that left them stops.
   */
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
