/**
 * What to do when an entry fails to play (docs/architecture/contract.md §9.4 *Playback failures*). A media error
 * does not say whether the file or the connection is at fault, so the engine asks the server
 * first. Pure helpers so they can be unit tested without a DOM; `engine/recovery.ts` runs them.
 */

/** `ready`: the server answers; `unreachable`: it does not; `signedOut`: the session is gone. */
export type ServerState = 'ready' | 'unreachable' | 'signedOut'

export interface PlaybackFailure {
  /** The queue entry (`entryKey`) that failed. */
  key: string
  /** Position in the entry when it failed (seconds). */
  time: number
  /** The file's data arrived but could not be decoded (`MEDIA_ERR_DECODE`). */
  undecodable: boolean
  /** A radio stream, which comes from the station instead of this server. */
  live: boolean
}

/** The last time an entry was loaded again because of a failure while the server answered. */
export type Reload = Pick<PlaybackFailure, 'key' | 'time'>

/** `wait` for the connection, `reload` the entry where it was, `skip` it, or `stop` playback. */
export type RecoveryStep = 'wait' | 'reload' | 'skip' | 'stop'

/** A second failure this close to where an entry was reloaded (s) is the file's fault. */
const SAME_SPOT = 10

const FIRST_DELAY_MS = 1000
const MAX_DELAY_MS = 15_000

/**
 * The server's state from the HTTP status of a request that failed; undefined or 0 when there was
 * no answer. A 5xx (also a proxy's, for a server that is down) says nothing about the file.
 */
export function serverStateOf(status: number | undefined): ServerState {
  if (status === 401) return 'signedOut'
  return status !== undefined && status >= 400 && status < 500 ? 'ready' : 'unreachable'
}

/**
 * The next step once the server's state is known. `waited`: it was unreachable since the failure.
 * A short interruption can be over by the time the server is asked, so an entry gets one more try
 * where it stopped before it is skipped.
 */
export function recoveryStep(server: ServerState, failure: PlaybackFailure, waited: boolean, last: Reload | null): RecoveryStep {
  if (server === 'signedOut') return 'stop'
  if (server === 'unreachable') return 'wait'
  if (waited) return 'reload'
  if (failure.undecodable || failure.live) return 'skip'
  const tried = last !== null && last.key === failure.key && Math.abs(failure.time - last.time) < SAME_SPOT
  return tried ? 'skip' : 'reload'
}

/** Wait before asking an unreachable server again: 1 s doubling to 15 s, less up to half at random. */
export function probeDelay(attempt: number, random = Math.random()): number {
  const base = Math.min(MAX_DELAY_MS, FIRST_DELAY_MS * 2 ** attempt)
  return base / 2 + random * (base / 2)
}
