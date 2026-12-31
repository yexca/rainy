export const SLEEP_MINUTES = [15, 30, 45, 60] as const

export const IDLE_MINUTES = [15, 30, 45, 60, 90, 120] as const

export const TIMER_MAX_MINUTES = 1440

export const CUSTOM_MIN_MINUTES = 5
export const CUSTOM_DEFAULT_MINUTES = 20

export const EXTEND_MINUTES = 10

export const FADE_SECONDS = 10

export const STOP_TOAST_ID = 'stop-timer'

const TOUCH_INTERVAL = 5000

export type SleepTimer = { kind: 'time'; minutes: number; endsAt: number } | { kind: 'track' }

export interface IdleTimer {
  on: boolean
  minutes: number
  endsAt: number | null
}

export interface StopTimer {
  sleep: SleepTimer | null
  idle: IdleTimer
}

export const IDLE_OFF: IdleTimer = { on: false, minutes: 30, endsAt: null }
export const TIMER_OFF: StopTimer = { sleep: null, idle: IDLE_OFF }

export function validMinutes(value: unknown): number | null {
  return typeof value === 'number' && Number.isInteger(value) && value >= 1 && value <= TIMER_MAX_MINUTES ? value : null
}

export function sleepFor(minutes: number, now: number): SleepTimer {
  return { kind: 'time', minutes, endsAt: now + minutes * 60_000 }
}

export function extendSleep(sleep: SleepTimer | null, minutes: number, now: number): SleepTimer | null {
  if (sleep?.kind !== 'time') return sleep
  const endsAt = Math.max(sleep.endsAt, now) + minutes * 60_000
  return { kind: 'time', minutes: Math.round((endsAt - now) / 60_000), endsAt }
}

export function setIdle(idle: IdleTimer, on: boolean, now: number): IdleTimer {
  return { on, minutes: idle.minutes, endsAt: on ? now + idle.minutes * 60_000 : null }
}

export function setIdleMinutes(idle: IdleTimer, minutes: number, now: number): IdleTimer {
  return { on: idle.on, minutes, endsAt: idle.on ? now + minutes * 60_000 : null }
}

export function touchIdle(idle: IdleTimer, now: number): IdleTimer {
  if (!idle.on) return idle
  const endsAt = now + idle.minutes * 60_000
  if (idle.endsAt !== null && Math.abs(endsAt - idle.endsAt) < TOUCH_INTERVAL) return idle
  return { ...idle, endsAt }
}

export function dueTimer(timer: StopTimer, now: number): 'sleep' | 'idle' | null {
  if (timer.sleep?.kind === 'time' && now >= timer.sleep.endsAt) return 'sleep'
  if (timer.idle.on && timer.idle.endsAt !== null && now >= timer.idle.endsAt) return 'idle'
  return null
}

export function expireTimer(timer: StopTimer, part: 'sleep' | 'idle'): StopTimer {
  if (part === 'sleep') return { ...timer, sleep: null }
  return { ...timer, idle: { ...timer.idle, endsAt: null } }
}

export function nextDeadline(timer: StopTimer): number | null {
  const deadlines = [timer.sleep?.kind === 'time' ? timer.sleep.endsAt : null, timer.idle.on ? timer.idle.endsAt : null]
  const set = deadlines.filter((d) => d !== null)
  return set.length > 0 ? Math.min(...set) : null
}

export function fadeFactor(secondsLeft: number | null): number {
  if (secondsLeft === null || secondsLeft >= FADE_SECONDS) return 1
  return Math.max(0, secondsLeft / FADE_SECONDS)
}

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

export function stepMinutes(minutes: number, direction: 1 | -1): number {
  const step = minutes > 60 || (minutes === 60 && direction === 1) ? 15 : 5
  const next = minutes + direction * step
  return Math.min(TIMER_MAX_MINUTES, Math.max(CUSTOM_MIN_MINUTES, next))
}

export function idleOptions(minutes: number): number[] {
  const list: number[] = [...IDLE_MINUTES]
  if (!list.includes(minutes)) list.push(minutes)
  return list.sort((a, b) => a - b)
}

export function endsOnItsOwn(track: { isRadio?: boolean } | null | undefined): boolean {
  return !!track && !track.isRadio
}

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

export function remainingSeconds(endsAt: number, now: number): number {
  return Math.max(0, Math.ceil((endsAt - now) / 1000))
}
