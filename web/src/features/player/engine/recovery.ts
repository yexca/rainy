import { toast } from 'sonner'

import { isApiError } from '@/lib/api/client'
import { api } from '@/lib/api/endpoints'
import i18n from '@/lib/i18n'

import { probeDelay, recoveryStep, serverStateOf, type PlaybackFailure, type Reload, type ServerState } from '../lib/connection-loss'
import { usePlayer } from '../store'
import { currentOf } from './engine-state'

const MAX_FAILURES = 3
const PROBE_TIMEOUT_MS = 8000
const TOAST_ID = 'player-error'

async function askServer(signal: AbortSignal): Promise<ServerState> {
  try {
    const user: unknown = await api.me.get({ signal })
    // A proxy or a captive portal answers with its own page.
    return typeof user === 'object' && user !== null ? 'ready' : 'unreachable'
  } catch (error) {
    return serverStateOf(isApiError(error) ? error.status : undefined)
  }
}

interface Run {
  failure: PlaybackFailure
  attempts: number
  request: AbortController | null
  timer: ReturnType<typeof setTimeout> | undefined
}

export class PlaybackRecovery {
  private run: Run | null = null
  private last: Reload | null = null
  private failures = 0
  private notice = false
  private readonly reload: () => void

  constructor(reload: () => void) {
    this.reload = reload
  }

  get active(): boolean {
    return this.run !== null
  }

  start(failure: PlaybackFailure): void {
    this.cancel()
    const run: Run = { failure, attempts: 0, request: null, timer: undefined }
    this.run = run
    window.addEventListener('online', this.wake)
    document.addEventListener('visibilitychange', this.wake)
    void this.ask(run)
  }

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

  played(): void {
    this.failures = 0
    this.dismissNotice()
  }

  dismissNotice(): void {
    if (!this.notice) return
    this.notice = false
    toast.dismiss(TOAST_ID)
  }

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
    if (this.run !== run) return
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

  /** Sonner keeps the notice's options unless they are given again. */
  private showError(message: string, description?: string): void {
    toast.error(message, { id: TOAST_ID, description, duration: undefined, closeButton: undefined })
  }
}
