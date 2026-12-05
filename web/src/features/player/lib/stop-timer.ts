/**
 * Auto-stop timer (docs/architecture/contract.md §9.4). Pure helpers so they can be unit tested
 * without a DOM; the store lives in `../stop-timer.ts` and `engine/stop-timer.ts` runs it.
 *
 * Two independent parts, either or both on; whichever is due first stops playback:
 * - `sleep`: a one-shot timer, either a time (`endsAt`) or the end of the song that is playing.
 * - `idle` ("When you're away"): stops playback when the app saw no activity for `minutes`. Every
 *   activity restarts the count; it stays on (and is remembered) until it is turned off.
 */

/** Sleep times offered in the panel (minutes). */
export const SLEEP_MINUTES = [15, 30, 45, 60] as const

/** Idle times offered in the panel and in Settings → Playback (minutes). */
export const IDLE_MINUTES = [15, 30, 45, 60, 90, 120] as const

/** Longest time (minutes): a day. */
export const TIMER_MAX_MINUTES = 1440

/** Shortest custom sleep time (minutes), and the custom stepper's first value. */
export const CUSTOM_MIN_MINUTES = 5
export const CUSTOM_DEFAULT_MINUTES = 20

/** What "+10 min" adds to a running sleep timer (minutes). */
export const EXTEND_MINUTES = 10

/** Playback fades out over the last this many seconds before the timer stops it. */
export const FADE_SECONDS = 10

/** Toast shown when the timer stopped playback (sonner id). */
export const STOP_TOAST_ID = 'stop-timer'

/** Activity closer together than this keeps the deadline (ms): pointer moves arrive in bursts. */
const TOUCH_INTERVAL = 5000

export type SleepTimer = { kind: 'time'; minutes: number; endsAt: number } | { kind: 'track' }

export interface IdleTimer {
  on: boolean
  minutes: number
  /** When playback stops (epoch ms). `null`: off, or waiting for the next activity. */
  endsAt: number | null
}

export interface StopTimer {
  sleep: SleepTimer | null
  idle: IdleTimer
}

export const IDLE_OFF: IdleTimer = { on: false, minutes: 30, endsAt: null }
export const TIMER_OFF: StopTimer = { sleep: null, idle: IDLE_OFF }

/** Whole minutes from 1 to {@link TIMER_MAX_MINUTES}; `null` otherwise. */
export function validMinutes(value: unknown): number | null {
  return typeof value === 'number' && Number.isInteger(value) && value >= 1 && value <= TIMER_MAX_MINUTES ? value : null
}

/** A sleep timer that stops `minutes` from `now`. */
export function sleepFor(minutes: number, now: number): SleepTimer {
  return { kind: 'time', minutes, endsAt: now + minutes * 60_000 }
}

/** "+10 min": moves a time sleep timer's deadline later (counting from now once it is past). */
export function extendSleep(sleep: SleepTimer | null, minutes: number, now: number): SleepTimer | null {
  if (sleep?.kind !== 'time') return sleep
  const endsAt = Math.max(sleep.endsAt, now) + minutes * 60_000
  return { kind: 'time', minutes: Math.round((endsAt - now) / 60_000), endsAt }
}

/** Turns "When you're away" on (counting from `now`) or off, keeping its time. */
export function setIdle(idle: IdleTimer, on: boolean, now: number): IdleTimer {
  return { on, minutes: idle.minutes, endsAt: on ? now + idle.minutes * 60_000 : null }
}

/** A new idle time; a running count starts again from `now`. */
export function setIdleMinutes(idle: IdleTimer, minutes: number, now: number): IdleTimer {
  return { on: idle.on, minutes, endsAt: idle.on ? now + minutes * 60_000 : null }
}

/** Activity at `now`: the idle count starts again. Returns `idle` itself when nothing changes. */
export function touchIdle(idle: IdleTimer, now: number): IdleTimer {
  if (!idle.on) return idle
  const endsAt = now + idle.minutes * 60_000
  if (idle.endsAt !== null && Math.abs(endsAt - idle.endsAt) < TOUCH_INTERVAL) return idle
  return { ...idle, endsAt }
}

/** Which deadline has passed at `now`: the sleep timer's first, then the idle one. */
export function dueTimer(timer: StopTimer, now: number): 'sleep' | 'idle' | null {
  if (timer.sleep?.kind === 'time' && now >= timer.sleep.endsAt) return 'sleep'
  if (timer.idle.on && timer.idle.endsAt !== null && now >= timer.idle.endsAt) return 'idle'
  return null
}

/**
 * The timer after it stopped playback: a sleep timer is done; "When you're away" stays on and
 * waits for the next activity. A part that was not due is left as it is.
 */
export function expireTimer(timer: StopTimer, part: 'sleep' | 'idle'): StopTimer {
  if (part === 'sleep') return { ...timer, sleep: null }
  return { ...timer, idle: { ...timer.idle, endsAt: null } }
}

/** The earliest time-based deadline (epoch ms), or `null`. */
export function nextDeadline(timer: StopTimer): number | null {
  const deadlines = [timer.sleep?.kind === 'time' ? timer.sleep.endsAt : null, timer.idle.on ? timer.idle.endsAt : null]
  const set = deadlines.filter((d) => d !== null)
  return set.length > 0 ? Math.min(...set) : null
}

/**
 * Volume factor for the fade-out before a stop: 1 until {@link FADE_SECONDS} before it, then down
 * to 0. `secondsLeft` is `null` when nothing is due.
 */
export function fadeFactor(secondsLeft: number | null): number {
  if (secondsLeft === null || secondsLeft >= FADE_SECONDS) return 1
  return Math.max(0, secondsLeft / FADE_SECONDS)
}

/**
 * The persisted part: "When you're away" on/off and its time. A sleep timer never survives a
 * reload (playback restores paused). Version 1 stored `{mode: 'sleep' | 'idle', minutes}`.
 */
export function sanitizeTimer(input: unknown): StopTimer {
  const p = (input ?? {}) as { idle?: Partial<IdleTimer>; mode?: unknown; minutes?: unknown }
  if (p.idle && typeof p.idle === 'object') {
    const minutes = validMinutes(p.idle.minutes)
    if (minutes === null) return TIMER_OFF
    return { sleep: null, idle: { on: p.idle.on === true, minutes, endsAt: null } }
  }
  const minutes = validMinutes(p.minutes)
  if (p.mode !== 'idle' || minutes === null) return TIMER_OFF
  return { sleep: null, idle: { on: true, minutes, endsAt: null } }
}

/** The custom stepper: 5 minutes at a time up to an hour, then 15, within its range. */
export function stepMinutes(minutes: number, direction: 1 | -1): number {
  const step = minutes > 60 || (minutes === 60 && direction === 1) ? 15 : 5
  const next = minutes + direction * step
  return Math.min(TIMER_MAX_MINUTES, Math.max(CUSTOM_MIN_MINUTES, next))
}

/** The idle times to offer, with a saved time that is not one of them. */
export function idleOptions(minutes: number): number[] {
  const list: number[] = [...IDLE_MINUTES]
  if (!list.includes(minutes)) list.push(minutes)
  return list.sort((a, b) => a - b)
}

/** Whether "At the end of this song" can stop on this entry: something is loaded and it ends (not a live stream). */
export function endsOnItsOwn(track: { isRadio?: boolean } | null | undefined): boolean {
  return !!track && !track.isRadio
}

/**
 * Seconds left in the song for "At the end of this song", `null` without a known duration. While
 * playing, the position runs on from when it last arrived (`positionAt`), but not from before
 * playback started (`playingSince`): time spent paused is not played time.
 */
export function songSecondsLeft(song: {
  currentTime: number
  duration: number
  playing: boolean
  positionAt: number
  playingSince: number
  now: number
}): number | null {
  if (!Number.isFinite(song.duration) || song.duration <= 0) return null
  const running = song.playing ? Math.max(0, song.now - Math.max(song.positionAt, song.playingSince)) / 1000 : 0
  return song.duration - song.currentTime - running
}

/** Whole seconds left until `endsAt`, rounded up. */
export function remainingSeconds(endsAt: number, now: number): number {
  return Math.max(0, Math.ceil((endsAt - now) / 1000))
}
