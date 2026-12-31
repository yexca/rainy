import { api, type SaveQueueInput } from '@/lib/api/endpoints'
import { isDemo } from '@/lib/demo'

import { usePlayback, usePlayer } from '../store'
import { fileTime } from '../types'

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

  scheduleSeek(): void {
    if (!this.enabled) return
    this.seeked = true
    this.schedule()
  }

  tick(): void {
    if (!this.enabled || this.timer !== undefined) return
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
    if (!this.enabled || !this.dirty || isDemo()) return
    const body = this.payload()
    if (!body) return
    const serialized = this.serialize(body)
    const seeked = this.seeked
    this.seeked = false
    this.dirty = false
    this.lastSaveAt = Date.now()
    if (serialized === this.lastSent && (!seeked || body.positionMs === this.lastPositionMs)) return
    try {
      await api.queue.save(body, { keepalive: keepalive && serialized.length < 60_000 })
      this.lastSent = serialized
      this.lastPositionMs = body.positionMs
    } catch {
      // A lost response can leave the server ahead of the last acknowledged save.
      this.lastSent = ''
      this.dirty = true
      this.seeked ||= seeked
    }
  }

  dispose(): void {
    clearTimeout(this.timer)
    this.timer = undefined
    this.pendingFlush = undefined
    this.enabled = false
  }

  private payload(): SaveQueueInput | null {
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

  private serialize(body: SaveQueueInput | null): string {
    if (!body) return ''
    return JSON.stringify({ ...body, positionMs: Math.round(body.positionMs / 5000) })
  }
}
