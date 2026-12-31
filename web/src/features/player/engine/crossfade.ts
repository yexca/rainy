/**
 * The song that ends in a smart crossfade (`lib/transition.ts`): its element plays on, quieter and
 * quieter, while the engine's primary element already plays the next one. Gapless playback
 * (`gapless.ts`) lets it play on at its own level for its last moments.
 */
import type { SoundSpan } from '@/lib/api/types'

import { canControlVolume } from '../lib/audio-support'
import { fadeOutGain, planTransition, type Transition } from '../lib/transition'
import { usePlaybackPrefs } from '../prefs'
import { usePlayback, usePlayer } from '../store'
import { useStopTimer } from '../stop-timer'
import type { PlayableTrack } from '../types'
import { playsOnAirPlay } from './airplay'
import { nextOf } from './engine-state'

/** How often the volume steps down (ms). Browsers slow timers down in hidden tabs, so the engine also calls `update`. */
const STEP_MS = 40
/** The shortest fade (seconds): stopping an element at once can click. */
const MIN_SECONDS = 0.15

/** How an entry starts when the one before it is over. */
export interface Entrance {
  /** After the silence it opens with (seconds). */
  start: number
  /** While the entry before fades out for this long (seconds); absent: that one is done. */
  fade?: number
  /** It does not get quieter meanwhile. */
  level?: boolean
}

/**
 * Whether the song on `el` has to end before the next one starts: "At the end of this song" lets it end,
 * and AirPlay plays one element at a time.
 */
export function endsAlone(el: HTMLAudioElement): boolean {
  return useStopTimer.getState().sleep?.kind === 'track' || playsOnAirPlay(el)
}

/**
 * How `entry`, playing on `el`, passes into the next entry; `null`: the next one starts when its file
 * ends. `sound` returns what the server measured of a file.
 */
export function transitionFrom(
  entry: PlayableTrack | undefined,
  el: HTMLAudioElement,
  sound: (id: string) => SoundSpan | undefined,
): Transition | null {
  const next = nextOf(usePlayer.getState())
  if (!entry || !next || !usePlaybackPrefs.getState().smartCrossfade || !canControlVolume()) return null
  if (endsAlone(el)) return null
  return planTransition(entry, sound(entry.id), next, sound(next.id), usePlayback.getState().duration)
}

interface Tail {
  el: HTMLAudioElement
  /** Volume normalization of its song. */
  normalization: number
  startedAt: number
  seconds: number
  level: boolean
  timer: ReturnType<typeof setInterval>
}

export class Crossfade {
  private tail: Tail | null = null
  private readonly gain: (normalization: number) => number
  private readonly unload: (el: HTMLAudioElement) => void

  /** `gain` is the element volume of a song with the given normalization; `unload` stops and frees an element. */
  constructor(gain: (normalization: number) => number, unload: (el: HTMLAudioElement) => void) {
    this.gain = gain
    this.unload = unload
  }

  /** Whether a song still fades out; its element is not free then. */
  get active(): boolean {
    return this.tail !== null
  }

  /** Let `el` play on for `seconds`, fading out unless it keeps its `level`. */
  start(el: HTMLAudioElement, seconds: number, normalization: number, level = false): void {
    this.stop()
    this.tail = {
      el,
      normalization,
      startedAt: performance.now(),
      seconds: Math.max(seconds, MIN_SECONDS),
      level,
      timer: setInterval(() => this.update(), STEP_MS),
    }
    usePlayback.getState().update({ overlap: true })
    this.update()
  }

  update(): void {
    const tail = this.tail
    if (!tail) return
    const progress = (performance.now() - tail.startedAt) / 1000 / tail.seconds
    if (progress >= 1 || tail.el.ended) this.stop()
    else tail.el.volume = this.gain(tail.normalization) * (tail.level ? 1 : fadeOutGain(progress))
  }

  /** End the fade now. */
  stop(): void {
    const el = this.release()
    if (el) this.unload(el)
  }

  /** Give up the element without stopping it, for the caller to use. */
  release(): HTMLAudioElement | undefined {
    const tail = this.tail
    if (!tail) return undefined
    clearInterval(tail.timer)
    this.tail = null
    usePlayback.getState().update({ overlap: false })
    return tail.el
  }
}
