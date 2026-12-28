/**
 * Small helpers of the audio engine: store lookups, buffered ranges, its audio elements, local saves,
 * and the Media Session handlers.
 */
import type { AuthStatus } from '@/lib/api/types'
import { authQueryKey, queryClient } from '@/lib/query-client'

import { savePosition, saveQueue } from '../lib/queue-storage'
import { usePlayback, usePlayer, type PlayerState } from '../store'
import { useStopTimer } from '../stop-timer'
import type { StreamPlan } from '../lib/stream'
import type { PlayableTrack } from '../types'
import type { MediaSessionHandlers } from './media-session'

/** A song of the playing file that starts this close to the playing position needs no seek (seconds). */
const RUN_ON = 0.3

/** An entry in an audio element, and the stream it plays from. */
export interface Loaded {
  entry: PlayableTrack
  key: string
  plan: StreamPlan
}

export function currentOf(state: PlayerState): PlayableTrack | undefined {
  return state.index >= 0 ? state.queue[state.index] : undefined
}

/** The entry that follows the current one by itself. */
export function nextOf({ queue, index, repeat }: PlayerState): PlayableTrack | undefined {
  if (index < 0 || repeat === 'one') return undefined
  if (index + 1 < queue.length) return queue[index + 1]
  return repeat === 'all' && queue.length > 1 ? queue[0] : undefined
}

export function currentUserId(): string {
  return queryClient.getQueryData<AuthStatus>(authQueryKey)?.user?.id ?? ''
}

export function inRanges(ranges: TimeRanges, t: number): boolean {
  for (let i = 0; i < ranges.length; i++) {
    if (ranges.start(i) <= t && t <= ranges.end(i)) return true
  }
  return false
}

export function bufferedEnd(el: HTMLAudioElement): number {
  const { buffered, currentTime } = el
  for (let i = 0; i < buffered.length; i++) {
    if (buffered.start(i) <= currentTime && currentTime <= buffered.end(i)) return buffered.end(i)
  }
  return buffered.length > 0 ? buffered.end(buffered.length - 1) : 0
}

/** A hidden audio element that plays inline and offers AirPlay. */
export function newAudioElement(): HTMLAudioElement {
  const el = document.createElement('audio')
  el.preload = 'auto'
  el.hidden = true
  el.setAttribute('playsinline', '')
  el.setAttribute('webkit-playsinline', '')
  el.setAttribute('x-webkit-airplay', 'allow')
  el.crossOrigin = null
  return el
}

/** Stop an element and give up its source. */
export function unloadElement(el: HTMLAudioElement): void {
  el.pause()
  if (!el.hasAttribute('src')) return
  el.removeAttribute('src')
  el.load()
}

/** Whether `entry`, planned as `plan`, is a song of the file `loaded` plays, in the same quality, that starts right at its `position`. */
export function runsOn(loaded: Loaded, position: number, entry: PlayableTrack, plan: StreamPlan): boolean {
  if (!entry.segment || loaded.entry.id !== entry.id) return false
  const same = loaded.plan.format === plan.format && loaded.plan.bitrate === plan.bitrate
  return same && Math.abs(position - entry.segment.start) < RUN_ON
}

/** The length of an entry (seconds, 0 = live): of its part of the file, else as its element or the library knows it. */
export function entryDuration(entry: PlayableTrack, plan: StreamPlan, el: HTMLAudioElement): number {
  if (plan.live) return 0
  if (entry.segment) return entry.duration
  const known = Number.isFinite(el.duration) && el.duration > 0
  // A transcoded stream does not tell its length.
  if (plan.transcoded) return entry.duration > 0 ? entry.duration : plan.offset + (known ? el.duration : 0)
  return known ? el.duration : entry.duration
}

/** Calls `leave` when the page is hidden or closed. Returns the unsubscribe. */
export function onLeavePage(leave: () => void): () => void {
  const onVisibility = () => {
    if (document.visibilityState === 'hidden') leave()
  }
  window.addEventListener('pagehide', leave)
  document.addEventListener('visibilitychange', onVisibility)
  return () => {
    window.removeEventListener('pagehide', leave)
    document.removeEventListener('visibilitychange', onVisibility)
  }
}

/** Whether what {@link saveQueueNow} saves changed. */
export function queueChanged(state: PlayerState, prev: PlayerState): boolean {
  return (
    state.queue !== prev.queue ||
    state.index !== prev.index ||
    state.shuffle !== prev.shuffle ||
    state.originalQueue !== prev.originalQueue ||
    state.similarTo !== prev.similarTo
  )
}

/** Save the queue in this browser for the signed-in user. */
export function saveQueueNow(): void {
  const { queue, index, shuffle, originalQueue, similarTo } = usePlayer.getState()
  saveQueue({ queue, index, shuffle, originalQueue, similarTo }, currentUserId())
}

/** Save the current entry's position in this browser. */
export function savePositionNow(): void {
  const { queue, index } = usePlayer.getState()
  savePosition(index >= 0 ? queue[index] : undefined, index, usePlayback.getState().currentTime)
}

/** Lock screen and media key presses count as activity for the auto-stop timer. */
function touch(): void {
  useStopTimer.getState().touch()
}

/** Lock screen and media key controls, acting on the player store. */
export const mediaSessionHandlers: MediaSessionHandlers = {
  play: () => usePlayer.getState().play(),
  pause: () => usePlayer.getState().pause(),
  stop: () => {
    usePlayer.getState().pause()
    usePlayback.getState().seek(0)
  },
  previous: () => {
    touch()
    usePlayer.getState().prev()
  },
  next: () => {
    touch()
    usePlayer.getState().next()
  },
  seekTo: (time) => {
    touch()
    usePlayback.getState().seek(time)
  },
}
