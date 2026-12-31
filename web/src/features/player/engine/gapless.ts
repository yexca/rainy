import { canTransition } from '../lib/transition'
import { usePlaybackPrefs } from '../prefs'
import type { PlayableTrack } from '../types'
import { endsAlone, type Entrance } from './crossfade'

const DEFAULT_DELAY = 0.08
const MAX_DELAY = 0.5
const MARGIN = 0.01
const STARTS = 5
const MEASURE_FROM = 0.5
const MEASURE_TO = 2.5
const READINGS = 8
const MIN_READINGS = 4
/** Readings further apart (s) had a pause, a seek or a stall between them. */
const MAX_SPREAD = 0.05
const OVERRUN = 0.5
const MAX_DIFFERENCE = 1

function median(values: readonly number[]): number {
  return [...values].sort((a, b) => a - b)[values.length >> 1]
}

export class Gapless {
  private delays: number[] = []
  /** Per reading, when the start of the file was heard (`performance.now`, s). */
  private origins: number[] = []
  private src = ''
  private startedAt: number | null = null

  get lead(): number {
    return (this.delays.length > 0 ? median(this.delays) : DEFAULT_DELAY) + MARGIN
  }

  remaining(entry: PlayableTrack, next: PlayableTrack, el: HTMLAudioElement, offset: number): number | null {
    if (!usePlaybackPrefs.getState().preloadNext || !canTransition(entry) || !canTransition(next) || endsAlone(el)) return null
    if (!(Math.abs(offset + el.duration - entry.duration) <= MAX_DIFFERENCE)) return null // nor while it is unknown
    const steady = this.src === el.src && this.origins.length >= MIN_READINGS
    const position = steady ? performance.now() / 1000 - median(this.origins) : el.currentTime
    return el.duration - position - this.lead
  }

  entrance(start: number): Entrance {
    return { start, fade: this.lead + OVERRUN, level: true }
  }

  starts(el: HTMLAudioElement): void {
    this.src = el.src
    this.origins = []
    this.startedAt = performance.now() / 1000
  }

  observe(el: HTMLAudioElement): void {
    const position = el.currentTime
    const origin = performance.now() / 1000 - position
    if (this.src !== el.src || this.origins.some((o) => Math.abs(o - origin) > MAX_SPREAD)) {
      this.src = el.src
      this.origins = []
      this.startedAt = null
    }
    if (position < MEASURE_FROM) return
    this.origins = [...this.origins.slice(1 - READINGS), origin]
    if (this.startedAt === null || position < MEASURE_TO) return
    const delay = median(this.origins) - this.startedAt
    if (this.origins.length >= MIN_READINGS && delay >= 0 && delay <= MAX_DELAY) {
      this.delays = [...this.delays.slice(1 - STARTS), delay]
    }
    this.startedAt = null
  }
}
