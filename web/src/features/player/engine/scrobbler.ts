import { api, type ScrobbleInput } from '@/lib/api/endpoints'
import { isDemo } from '@/lib/demo'

import { playOrigin } from '../lib/play-source'
import type { PlayableTrack } from '../types'

const MAX_TICK = 2
const MAX_THRESHOLD = 240

export class Scrobbler {
  private track: PlayableTrack | undefined
  private startedAt = 0
  private listened = 0
  private lastTime = -1
  private nowPlayingSent = false
  private submitted = false

  reset(track: PlayableTrack | undefined): void {
    this.track = track
    this.startedAt = 0
    this.listened = 0
    this.lastTime = -1
    this.nowPlayingSent = false
    this.submitted = false
  }

  get listenedSeconds(): number {
    return this.listened
  }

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

  onSkipped(): void {
    const track = this.track
    if (!track || !this.startedAt || track.program || isDemo()) return
    api.skip({ trackId: track.id }).catch(ignore)
  }

  onSeek(time: number): void {
    this.lastTime = time
  }
}

function send(body: ScrobbleInput): void {
  if (!isDemo()) api.scrobble(body).catch(ignore)
}

function ignore(): void {}
