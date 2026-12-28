/**
 * Gapless playback (docs/architecture/contract.md §9.4): when a song plays to the end of its file, the
 * next one, buffered in the spare element, is started so much earlier as an element takes from `play()`
 * to its first sound. The engine learns that delay, which depends on the browser and the audio device,
 * from the songs it starts.
 */
import { canTransition } from '../lib/transition'
import { usePlaybackPrefs } from '../prefs'
import type { PlayableTrack } from '../types'
import { endsAlone, type Entrance } from './crossfade'

/** The delay assumed until one was measured (seconds). */
const DEFAULT_DELAY = 0.08
const MAX_DELAY = 0.5
/** The delay varies by about 20 ms with the audio device's buffer: rather a few ms of both songs than a hole. */
const MARGIN = 0.01
/** The delay is the median of this many starts. */
const STARTS = 5
/** A start is measured over this part of the song (seconds): its position is steady by then. */
const MEASURE_FROM = 0.5
const MEASURE_TO = 2.5
/** An element tells its position to about 10 ms: where it is follows from this many readings, at least the latter number. */
const READINGS = 8
const MIN_READINGS = 4
/** Readings further apart (seconds) had a pause, a seek or a stall between them. */
const MAX_SPREAD = 0.05
/** A song that turns out longer than its file said may play on for this long (seconds). */
const OVERRUN = 0.5
/** A length further from the one in the library (seconds) is an estimate, which could cut the song off. */
const MAX_DIFFERENCE = 1

function median(values: readonly number[]): number {
  return [...values].sort((a, b) => a - b)[values.length >> 1]
}

export class Gapless {
  private delays: number[] = []
  /** When the start of the file that plays was heard, by each of the last readings (seconds, `performance.now`). */
  private origins: number[] = []
  private src = ''
  /** When the element was told to play that file, until the delay is measured. */
  private startedAt: number | null = null

  /** How long before the end of a file the next song starts (seconds). */
  get lead(): number {
    return (this.delays.length > 0 ? median(this.delays) : DEFAULT_DELAY) + MARGIN
  }

  /**
   * Seconds until `next` has to start after `entry`, whose stream from `offset` on plays on `el`;
   * `null`: when `el` ends. A converted stream tells its length only once all of it arrived.
   */
  remaining(entry: PlayableTrack, next: PlayableTrack, el: HTMLAudioElement, offset: number): number | null {
    if (!usePlaybackPrefs.getState().preloadNext || !canTransition(entry) || !canTransition(next) || endsAlone(el)) return null
    if (!(Math.abs(offset + el.duration - entry.duration) <= MAX_DIFFERENCE)) return null // nor while it is unknown
    const steady = this.src === el.src && this.origins.length >= MIN_READINGS
    const position = steady ? performance.now() / 1000 - median(this.origins) : el.currentTime
    return el.duration - position - this.lead
  }

  /** The next song starts now, and the one before plays to its end. */
  entrance(start: number): Entrance {
    return { start, fade: this.lead + OVERRUN, level: true }
  }

  /** `play()` is about to be called on `el`, which is buffered and at the start of its file. */
  starts(el: HTMLAudioElement): void {
    this.src = el.src
    this.origins = []
    this.startedAt = performance.now() / 1000
  }

  /** Called every so often while `el` plays. */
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
