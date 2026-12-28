/** The next entry, which the engine's spare element buffers before its turn comes. */
import { planStream, type StreamPlan } from '../lib/stream'
import { usePlaybackPrefs } from '../prefs'
import { entryKey } from '../store'
import type { PlayableTrack } from '../types'

interface Preloaded {
  key: string
  plan: StreamPlan
}

export class Preload {
  private entry: Preloaded | null = null
  /** The entry whose preload failed: it is not preloaded again, only loaded when its turn comes. */
  private failed: string | null = null

  /** Start over, returning what was preloaded; its element is the caller's to use or unload. */
  take(): Preloaded | null {
    const entry = this.entry
    this.entry = null
    this.failed = null
    return entry
  }

  fail(): void {
    this.failed = this.entry?.key ?? null
    this.entry = null
  }

  /** Buffer `next`, which will start at `startAt`, in `el`, unless it is there already or failed before. */
  start(next: PlayableTrack, el: HTMLAudioElement, startAt = 0): void {
    const key = entryKey(next)
    if (key === this.failed) return
    const plan = planStream(next, usePlaybackPrefs.getState(), startAt)
    if (!plan.url || this.holds(key, plan)) return
    el.preload = 'auto'
    el.src = plan.url
    el.load()
    this.entry = { key, plan }
  }

  /** Whether `el` can play `next` from `startAt` right away, in the quality the settings ask for. */
  ready(next: PlayableTrack, el: HTMLAudioElement, startAt: number): boolean {
    const plan = planStream(next, usePlaybackPrefs.getState(), startAt)
    return this.holds(entryKey(next), plan) && el.readyState >= HTMLMediaElement.HAVE_FUTURE_DATA
  }

  private holds(key: string, plan: StreamPlan): boolean {
    return this.entry?.key === key && this.entry.plan.url === plan.url
  }
}
