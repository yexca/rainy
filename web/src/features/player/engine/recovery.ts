/**
 * What happens after an entry failed to play (docs/architecture/contract.md §9.4 *Playback failures*; decisions in
 * `lib/connection-loss.ts`). It asks the server whether it is there: an entry that cannot be
 * played is skipped (playback stops after {@link MAX_FAILURES} in a row), while an unreachable
 * server keeps the entry and its position, and playback goes on there once the server answers.
 * The engine cancels a recovery on a pause (also the stop timer's) and when the entry changes.
 */
import { toast } from 'sonner'

import { isApiError } from '@/lib/api/client'
import { api } from '@/lib/api/endpoints'
import i18n from '@/lib/i18n'

import { probeDelay, recoveryStep, serverStateOf, type PlaybackFailure, type Reload, type ServerState } from '../lib/connection-loss'
import { usePlayer } from '../store'
import { currentOf } from './engine-state'

/** Stop skipping after this many consecutive failures. */
const MAX_FAILURES = 3
/** An answer that takes longer than this counts as none (ms). */
const PROBE_TIMEOUT_MS = 8000
const TOAST_ID = 'player-error'

/**
 * Asks for the signed-in user: cheap, and an expired session answers 401, which the API client
 * turns into the usual way to the sign-in page.
 */
async function askServer(signal: AbortSignal): Promise<ServerState> {
  try {
    const user: unknown = await api.me.get({ signal })
    // Anything but our JSON (a proxy's or a captive portal's page) is not the server.
    return typeof user === 'object' && user !== null ? 'ready' : 'unreachable'
  } catch (error) {
    return serverStateOf(isApiError(error) ? error.status : undefined)
  }
}

interface Run {
  failure: PlaybackFailure
  /** Unanswered questions so far; above 0 it is waiting for the connection. */
  attempts: number
  /** The question on its way, if any: there is never more than one. */
  request: AbortController | null
  timer: ReturnType<typeof setTimeout> | undefined
}

export class PlaybackRecovery {
  private run: Run | null = null
  private last: Reload | null = null
  private failures = 0
  /** The "can't reach the server" toast is up. */
  private notice = false
  private readonly reload: () => void

  /** `reload` loads and plays the current entry at its position. */
  constructor(reload: () => void) {
    this.reload = reload
  }

  /** The current entry is unloaded while the server is asked or waited for. */
  get active(): boolean {
    return this.run !== null
  }

  /** The current entry failed while playback was wanted. */
  start(failure: PlaybackFailure): void {
    this.cancel()
    const run: Run = { failure, attempts: 0, request: null, timer: undefined }
    this.run = run
    // Back online or back on screen, where timers may have been held back: ask right away.
    window.addEventListener('online', this.wake)
    document.addEventListener('visibilitychange', this.wake)
    void this.ask(run)
  }

  /** Give up recovering; an answer still on its way is ignored. Returns whether one was active. */
  cancel(): boolean {
    const run = this.run
    if (!run) return false
    this.run = null
    clearTimeout(run.timer)
    run.request?.abort()
    window.removeEventListener('online', this.wake)
    document.removeEventListener('visibilitychange', this.wake)
    return true
  }

  /** Playback is under way. */
  played(): void {
    this.failures = 0
    this.dismissNotice()
  }

  /** Take the "can't reach the server" toast down: nothing waits for the connection any more. */
  dismissNotice(): void {
    if (!this.notice) return
    this.notice = false
    toast.dismiss(TOAST_ID)
  }

  /**
   * The current entry can't be played: toast, then skip (or stop after repeated failures). Either
   * way the store changes, which makes the engine cancel the recovery.
   */
  fail(): void {
    this.notice = false
    this.failures += 1
    const player = usePlayer.getState()
    if (this.failures >= MAX_FAILURES) {
      this.failures = 0
      player.pause()
      this.showError(i18n.t('player:errors.stopped'))
      return
    }
    const hasNext = player.index < player.queue.length - 1 || (player.repeat === 'all' && player.queue.length > 1)
    const skip = player.isPlaying && hasNext
    this.showError(
      i18n.t('player:errors.playback', { title: currentOf(player)?.title ?? '' }),
      skip ? i18n.t('player:errors.skipping') : undefined,
    )
    if (skip) player.onTrackFailed()
    else player.pause()
  }

  private readonly wake = (): void => {
    const run = this.run
    if (!run || run.request || document.visibilityState === 'hidden') return
    void this.ask(run)
  }

  private async ask(run: Run): Promise<void> {
    clearTimeout(run.timer)
    const request = new AbortController()
    run.request = request
    const timeout = setTimeout(() => request.abort(), PROBE_TIMEOUT_MS)
    const server = await askServer(request.signal)
    clearTimeout(timeout)
    if (this.run !== run) return // paused, another entry, or disposed meanwhile
    run.request = null

    const waited = run.attempts > 0
    const step = recoveryStep(server, run.failure, waited, this.last)
    if (step === 'wait') {
      if (!waited) this.showNotice()
      run.timer = setTimeout(() => void this.ask(run), probeDelay(run.attempts))
      run.attempts += 1
      return
    }
    if (step === 'reload') {
      this.cancel()
      this.last = waited ? null : run.failure
      this.reload()
    } else if (step === 'skip') {
      this.fail()
    } else {
      usePlayer.getState().pause()
    }
  }

  private showNotice(): void {
    this.notice = true
    toast.error(i18n.t('player:errors.unreachable'), {
      id: TOAST_ID,
      description: i18n.t('player:errors.reconnecting'),
      duration: Infinity,
      closeButton: true,
    })
  }

  /** Replaces the notice, whose options sonner would otherwise keep. */
  private showError(message: string, description?: string): void {
    toast.error(message, { id: TOAST_ID, description, duration: undefined, closeButton: undefined })
  }
}
