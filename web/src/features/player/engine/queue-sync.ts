/**
 * Server-side queue sync (`PUT /api/queue`, debounced) so Subsonic clients (and other browsers)
 * can resume where the web player left off. Radio entries are never synced, and nothing is
 * sent while a radio station is the current entry.
 */
import { api, type SaveQueueInput } from '@/lib/api/endpoints'
import { isDemo } from '@/lib/demo'

import { usePlayback, usePlayer } from '../store'
import { fileTime } from '../types'

const DEBOUNCE_MS = 10_000
/** While playing, re-save the position at most this often. */
const PLAYING_INTERVAL_MS = 30_000

export class QueueSync {
  private timer: ReturnType<typeof setTimeout> | undefined
  private flushing: Promise<void> | undefined
  // Undefined means no flush is waiting. The value carries the keepalive request.
  private pendingFlush: boolean | undefined
  private lastSent = ''
  private lastPositionMs = 0
  private dirty = false
  private seeked = false
  private enabled = false
  private lastSaveAt = 0

  /** Start syncing (after the startup restore finished, so we never overwrite it). */
  enable(): void {
    this.enabled = true
    // Remember what the server already has, so an untouched restore isn't sent back.
    const body = this.payload()
    this.lastSent = this.serialize(body)
    this.lastPositionMs = body?.positionMs ?? 0
  }

  /** Something changed: save within the debounce window. */
  schedule(delay = DEBOUNCE_MS): void {
    if (!this.enabled) return
    this.dirty = true
    clearTimeout(this.timer)
    this.timer = setTimeout(() => void this.flush(), delay)
  }

  /** Explicit seeks are saved even within the same position bucket. */
  scheduleSeek(): void {
    if (!this.enabled) return
    this.seeked = true
    this.schedule()
  }

  /** Progress tick while playing: keep the server position reasonably fresh. */
  tick(): void {
    if (!this.enabled || this.timer !== undefined) return
    if (Date.now() - this.lastSaveAt >= PLAYING_INTERVAL_MS) this.schedule(0)
  }

  /** Save now if needed. `keepalive` lets the request outlive the page (pagehide). */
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
    // Compare with the last acknowledged save after any earlier write finishes.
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

  /** Stop without flushing (logout / unmount): pending changes are dropped. */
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
      // A position in the file, also for a segment entry: Subsonic clients play the whole track.
      positionMs: current ? Math.max(0, Math.round(fileTime(current, usePlayback.getState().currentTime) * 1000)) : 0,
    }
  }

  private serialize(body: SaveQueueInput | null): string {
    if (!body) return ''
    // Position is rounded to 5 s so tiny drifts alone don't cause a request.
    return JSON.stringify({ ...body, positionMs: Math.round(body.positionMs / 5000) })
  }
}
