import { api, type SaveQueueInput } from '@/lib/api/endpoints'
import { isDemo } from '@/lib/demo'
import { isOutdated } from '@/lib/errors'

import { changeAge } from '../lib/change-age'
import { usePlayback, usePlayer, type PlayerState } from '../store'
import { fileTime } from '../types'
import { entriesChanged } from './engine-state'
import { PLAYER_NAME } from './play-outbox'

type QueuePayload = Omit<SaveQueueInput, 'ageMs' | 'player'>

const DEBOUNCE_MS = 10_000
const PLAYING_INTERVAL_MS = 30_000

export class QueueSync {
  private timer: ReturnType<typeof setTimeout> | undefined
  private flushing: Promise<void> | undefined
  /** The keepalive of the waiting flush; undefined: none waits. */
  private pendingFlush: boolean | undefined
  private lastSent = ''
  private lastPositionMs = 0
  private dirty = false
  private seeked = false
  private enabled = false
  private lastSaveAt = 0
  /** When this tab last played or its user changed the queue; 0: not since it opened. */
  private changedAt = 0

  /** Only after the startup restore, so the server's queue is not overwritten. */
  enable(): void {
    this.enabled = true
    const body = this.payload()
    this.lastSent = this.serialize(body)
    this.lastPositionMs = body?.positionMs ?? 0
  }

  schedule(delay = DEBOUNCE_MS): void {
    if (!this.enabled) return
    this.dirty = true
    clearTimeout(this.timer)
    this.timer = setTimeout(() => void this.flush(), delay)
  }

  queueChanged(state: PlayerState, prev: PlayerState): void {
    if (!this.enabled) return
    if (entriesChanged(state, prev)) this.changedAt = Date.now()
    this.schedule()
  }

  scheduleSeek(): void {
    if (!this.enabled) return
    this.seeked = true
    this.changedAt = Date.now()
    this.schedule()
  }

  tick(): void {
    if (!this.enabled) return
    this.changedAt = Date.now()
    if (this.timer !== undefined) return
    if (Date.now() - this.lastSaveAt >= PLAYING_INTERVAL_MS) this.schedule(0)
  }

  flush(keepalive = false): Promise<void> {
    clearTimeout(this.timer)
    this.timer = undefined
    if (!this.dirty) return this.flushing ?? Promise.resolve()
    this.pendingFlush = keepalive || (this.pendingFlush ?? false)
    this.flushing ??= this.flushPending()
    return this.flushing
  }

  private async flushPending(): Promise<void> {
    try {
      while (this.pendingFlush !== undefined) {
        const keepalive = this.pendingFlush
        this.pendingFlush = undefined
        await this.save(keepalive)
      }
    } finally {
      this.flushing = undefined
    }
  }

  private async save(keepalive: boolean): Promise<void> {
    if (!this.enabled || !this.dirty || this.changedAt === 0 || isDemo()) return
    const body = this.payload()
    if (!body) return
    const serialized = this.serialize(body)
    const seeked = this.seeked
    this.seeked = false
    this.dirty = false
    const sentAt = Date.now()
    this.lastSaveAt = sentAt
    if (serialized === this.lastSent && (!seeked || body.positionMs === this.lastPositionMs)) return
    const ageMs = changeAge(this.changedAt, usePlayer.getState().isPlaying, sentAt)
    try {
      await api.queue.save({ ...body, ageMs, player: PLAYER_NAME }, { keepalive: keepalive && serialized.length < 60_000 })
      this.lastSent = serialized
      this.lastPositionMs = body.positionMs
    } catch (error) {
      // A lost response can leave the server ahead of the last acknowledged save.
      this.lastSent = ''
      // Another device is ahead: this queue is sent again once it plays or changes.
      if (isOutdated(error)) return
      this.dirty = true
      this.seeked ||= seeked
    } finally {
      // The server dates this request by its arrival, which must not make a change since then older.
      if (this.changedAt > sentAt) this.changedAt = Date.now()
    }
  }

  dispose(): void {
    clearTimeout(this.timer)
    this.timer = undefined
    this.pendingFlush = undefined
    this.enabled = false
  }

  private payload(): QueuePayload | null {
    const { queue, index } = usePlayer.getState()
    const current = index >= 0 ? queue[index] : undefined
    if (current?.isRadio) return null
    const tracks = queue.filter((t) => !t.isRadio)
    return {
      trackIds: tracks.map((t) => t.id),
      segments: tracks.map((t) => t.segment?.position ?? 0),
      currentId: current?.id ?? '',
      currentIndex: current ? tracks.indexOf(current) : undefined,
      positionMs: current ? Math.max(0, Math.round(fileTime(current, usePlayback.getState().currentTime) * 1000)) : 0,
    }
  }

  private serialize(body: QueuePayload | null): string {
    if (!body) return ''
    return JSON.stringify({ ...body, positionMs: Math.round(body.positionMs / 5000) })
  }
}
