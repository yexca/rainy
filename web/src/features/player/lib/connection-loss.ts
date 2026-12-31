export type ServerState = 'ready' | 'unreachable' | 'signedOut'

export interface PlaybackFailure {
  key: string
  time: number
  undecodable: boolean
  live: boolean
}

export type Reload = Pick<PlaybackFailure, 'key' | 'time'>

export type RecoveryStep = 'wait' | 'reload' | 'skip' | 'stop'

const SAME_SPOT = 10

const FIRST_DELAY_MS = 1000
const MAX_DELAY_MS = 15_000

export function serverStateOf(status: number | undefined): ServerState {
  if (status === 401) return 'signedOut'
  return status !== undefined && status >= 400 && status < 500 ? 'ready' : 'unreachable'
}

export function recoveryStep(server: ServerState, failure: PlaybackFailure, waited: boolean, last: Reload | null): RecoveryStep {
  if (server === 'signedOut') return 'stop'
  if (server === 'unreachable') return 'wait'
  if (waited) return 'reload'
  if (failure.undecodable || failure.live) return 'skip'
  const tried = last !== null && last.key === failure.key && Math.abs(failure.time - last.time) < SAME_SPOT
  return tried ? 'skip' : 'reload'
}

export function probeDelay(attempt: number, random = Math.random()): number {
  const base = Math.min(MAX_DELAY_MS, FIRST_DELAY_MS * 2 ** attempt)
  return base / 2 + random * (base / 2)
}
