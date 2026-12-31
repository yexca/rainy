import { toast } from 'sonner'

import { announceStop } from '../components/stop-toast'
import { dueTimer, endsOnItsOwn, FADE_SECONDS, fadeFactor, nextDeadline, songSecondsLeft, STOP_TOAST_ID } from '../lib/stop-timer'
import { usePipLyrics } from '../pip/pip-lyrics'
import { usePlayback, usePlayer } from '../store'
import { useStopTimer } from '../stop-timer'

const ACTIVITY_EVENTS = ['pointerdown', 'pointermove', 'keydown', 'wheel', 'touchstart'] as const

const FADE_STEP_MS = 100

function touch(): void {
  useStopTimer.getState().touch()
}

export function stopsAtTrackEnd(): boolean {
  const timer = useStopTimer.getState()
  if (timer.sleep?.kind !== 'track') return false
  timer.expire('sleep')
  return true
}

export class StopTimerEngine {
  private timeout: number | undefined
  private unwatch: (() => void) | null = null
  private readonly cleanups: (() => void)[] = []
  private positionAt = Date.now()
  private playingSince = Date.now()

  start(): void {
    this.cleanups.push(
      useStopTimer.subscribe((state, prev) => {
        if (state.sleep !== prev.sleep || state.idle.endsAt !== prev.idle.endsAt) this.schedule()
        if (state.idle.on !== prev.idle.on) this.watch()
      }),
      usePipLyrics.subscribe((state, prev) => {
        if (state.window !== prev.window) this.watch()
      }),
      usePlayer.subscribe((state, prev) => {
        const track = state.queue[state.index]
        if (track !== prev.queue[prev.index] && !endsOnItsOwn(track)) {
          const timer = useStopTimer.getState()
          if (timer.sleep?.kind === 'track') timer.cancelSleep()
        }
        if (state.isPlaying === prev.isPlaying) return
        this.playingSince = Date.now()
        if (state.isPlaying) {
          toast.dismiss(STOP_TOAST_ID)
          touch()
        }
        this.schedule()
      }),
      usePlayback.subscribe((state, prev) => {
        if (state.currentTime !== prev.currentTime) this.positionAt = Date.now()
        if (state.buffering !== prev.buffering) this.playingSince = Date.now()
        if (!this.check()) this.schedule()
      }),
    )
    this.schedule()
    this.watch()
  }

  dispose(): void {
    for (const fn of this.cleanups.splice(0)) fn()
    window.clearTimeout(this.timeout)
    this.unwatch?.()
    this.unwatch = null
    useStopTimer.getState().setFade(1)
  }

  private schedule(): void {
    window.clearTimeout(this.timeout)
    const now = Date.now()
    const deadline = nextDeadline(useStopTimer.getState())
    const left = this.fade(now)
    let wait = deadline === null ? Infinity : Math.max(0, deadline - now)
    if (left !== null && usePlayer.getState().isPlaying) {
      wait = Math.min(wait, left > FADE_SECONDS ? (left - FADE_SECONDS) * 1000 : FADE_STEP_MS)
    }
    if (!Number.isFinite(wait)) return
    this.timeout = window.setTimeout(() => {
      this.check()
      this.schedule()
    }, wait)
  }

  private secondsLeft(now: number): number | null {
    const timer = useStopTimer.getState()
    const lefts: number[] = []
    const deadline = nextDeadline(timer)
    if (deadline !== null) lefts.push((deadline - now) / 1000)
    if (timer.sleep?.kind === 'track') {
      const { currentTime, duration, buffering } = usePlayback.getState()
      const song = songSecondsLeft({
        currentTime,
        duration,
        playing: usePlayer.getState().isPlaying && !buffering,
        positionAt: this.positionAt,
        playingSince: this.playingSince,
        now,
      })
      if (song !== null) lefts.push(song)
    }
    return lefts.length > 0 ? Math.min(...lefts) : null
  }

  private fade(now = Date.now()): number | null {
    const left = this.secondsLeft(now)
    useStopTimer.getState().setFade(usePlayer.getState().isPlaying ? fadeFactor(left) : 1)
    return left
  }

  private check(): boolean {
    const timer = useStopTimer.getState()
    const part = dueTimer(timer, Date.now())
    if (part === null) return false
    // Pause first: expiring ends the fade, and the volume must not come back up on a playing element.
    const player = usePlayer.getState()
    const playing = player.isPlaying
    if (playing) player.pause()
    timer.expire(part)
    if (playing) announceStop(part)
    return true
  }

  private watch(): void {
    this.unwatch?.()
    this.unwatch = null
    if (!useStopTimer.getState().idle.on) return
    const abort = new AbortController()
    for (const target of [window, usePipLyrics.getState().window]) {
      for (const type of ACTIVITY_EVENTS) {
        target?.addEventListener(type, touch, { capture: true, passive: true, signal: abort.signal })
      }
    }
    this.unwatch = () => abort.abort()
  }
}
