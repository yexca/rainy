import type { SoundSpan } from '@/lib/api/types'

import { canControlVolume } from '../lib/audio-support'
import { fadeOutGain, planTransition, type Transition } from '../lib/transition'
import { usePlaybackPrefs } from '../prefs'
import { usePlayback, usePlayer } from '../store'
import { useStopTimer } from '../stop-timer'
import type { PlayableTrack } from '../types'
import { playsOnAirPlay } from './airplay'
import { nextOf } from './engine-state'

/** Browsers slow timers down in hidden tabs, so the engine also calls `update`. */
const STEP_MS = 40
/** Stopping an element at once can click. */
const MIN_SECONDS = 0.15

export interface Entrance {
  start: number
  fade?: number
  level?: boolean
}

export function endsAlone(el: HTMLAudioElement): boolean {
  return useStopTimer.getState().sleep?.kind === 'track' || playsOnAirPlay(el)
}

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

  constructor(gain: (normalization: number) => number, unload: (el: HTMLAudioElement) => void) {
    this.gain = gain
    this.unload = unload
  }

  get active(): boolean {
    return this.tail !== null
  }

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

  stop(): void {
    const el = this.release()
    if (el) this.unload(el)
  }

  release(): HTMLAudioElement | undefined {
    const tail = this.tail
    if (!tail) return undefined
    clearInterval(tail.timer)
    this.tail = null
    usePlayback.getState().update({ overlap: false })
    return tail.el
  }
}
