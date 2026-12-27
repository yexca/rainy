/**
 * Scrobbling (docs/architecture/contract.md §9.4): "now playing" once playback of an entry starts, a
 * submission after the user actually listened to 50 % of the track or 4 minutes (whichever
 * comes first), with how the song got into the queue. Only real listening time counts — seeking
 * forward does not. A song that was heard and skipped early (`lib/play-outcome.ts`) is reported as
 * a skip instead, which is no play. Segment entries (songs inside a longer file) and radio are not
 * reported, only timed, and neither are skips of program episodes.
 */
import { api, type ScrobbleInput } from '@/lib/api/endpoints'
import { isDemo } from '@/lib/demo'

import { playOrigin } from '../lib/play-source'
import type { PlayableTrack } from '../types'

/** Longest gap between two progress ticks still counted as continuous listening (s). */
const MAX_TICK = 2
const MAX_THRESHOLD = 240

export class Scrobbler {
  private track: PlayableTrack | undefined
  private startedAt = 0
  private listened = 0
  private lastTime = -1
  private nowPlayingSent = false
  private submitted = false

  /** Start tracking a new play of `track` (a new entry, or a repeat of the same one). */
  reset(track: PlayableTrack | undefined): void {
    this.track = track
    this.startedAt = 0
    this.listened = 0
    this.lastTime = -1
    this.nowPlayingSent = false
    this.submitted = false
  }

  /** Real listening time of this play so far (seconds). */
  get listenedSeconds(): number {
    return this.listened
  }

  /** Playback actually started (the `playing` event). */
  onPlaying(time: number): void {
    this.lastTime = time
    const track = this.track
    if (!track || track.isRadio || track.segment) return
    if (!this.startedAt) this.startedAt = Date.now()
    if (!this.nowPlayingSent) {
      this.nowPlayingSent = true
      send({ trackId: track.id, submission: false })
    }
  }

  /** Progress tick (`timeupdate`), `time` in seconds into the track. */
  onTime(time: number, playing: boolean): void {
    if (playing && this.lastTime >= 0) {
      const delta = time - this.lastTime
      if (delta > 0 && delta <= MAX_TICK) this.listened += delta
    }
    this.lastTime = time
    const track = this.track
    if (!track || track.isRadio || track.segment || this.submitted) return
    const threshold = track.duration > 0 ? Math.min(track.duration / 2, MAX_THRESHOLD) : MAX_THRESHOLD
    if (this.listened >= threshold) {
      this.submitted = true
      send({ trackId: track.id, submission: true, time: this.startedAt || Date.now(), origin: playOrigin(track) })
    }
  }

  /** The listener skipped the current entry. One that never started to play says nothing about the song. */
  onSkipped(): void {
    const track = this.track
    if (!track || !this.startedAt || track.program || isDemo()) return
    api.skip({ trackId: track.id }).catch(ignore)
  }

  /** Position jumped (seek): don't count the jump as listening time. */
  onSeek(time: number): void {
    this.lastTime = time
  }
}

function send(body: ScrobbleInput): void {
  if (!isDemo()) api.scrobble(body).catch(ignore)
}

/** Best effort: reports are not worth bothering the listener about. */
function ignore(): void {}
