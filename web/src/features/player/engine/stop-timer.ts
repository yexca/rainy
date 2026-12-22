/**
 * Auto-stop timer (docs/architecture/contract.md §9.4): pauses playback when a part of
 * `useStopTimer` is due, fading the volume out over the last {@link FADE_SECONDS} first. "At the
 * end of this song" is handled by the audio engine when the song ends (`stopsAtTrackEnd`). While
 * "When you're away" is on it also reports activity, which restarts its count: pointer, keyboard,
 * wheel and touch input in the app and in the picture-in-picture lyrics window, and playback
 * starting. (Media Session actions report theirs from the audio engine.)
 */
import { toast } from 'sonner'

import { announceStop } from '../components/stop-toast'
import { dueTimer, endsOnItsOwn, FADE_SECONDS, fadeFactor, nextDeadline, songSecondsLeft, STOP_TOAST_ID } from '../lib/stop-timer'
import { usePipLyrics } from '../pip/pip-lyrics'
import { usePlayback, usePlayer } from '../store'
import { useStopTimer } from '../stop-timer'

const ACTIVITY_EVENTS = ['pointerdown', 'pointermove', 'keydown', 'wheel', 'touchstart'] as const

/** How often the volume steps down during a fade (ms). */
const FADE_STEP_MS = 100

function touch(): void {
  useStopTimer.getState().touch()
}

/** Called by the audio engine when a song ends: whether the sleep timer stops playback there. */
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
  /** When the playback position last arrived (epoch ms), to run the song's clock in between. */
  private positionAt = Date.now()
  /** When playback last started, stopped or ran dry (epoch ms): a pause or a wait for data is not played time. */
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
        // "At the end of this song" cannot stop a live stream or an empty queue: it turns off.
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
      // Browsers hold timers back in background tabs; playback progress keeps arriving. It also
      // moves the song's end (a seek, another song), so the next wake-up is set again.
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

  /** Sets the fade and the next wake-up: the fade window, a fade step, or the deadline. */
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

  /** Seconds until playback stops, the sooner of the deadline and the song's end; `null`: none. */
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

  /** Applies the fade for `now` (none while paused); returns the seconds left. */
  private fade(now = Date.now()): number | null {
    const left = this.secondsLeft(now)
    useStopTimer.getState().setFade(usePlayer.getState().isPlaying ? fadeFactor(left) : 1)
    return left
  }

  /** Stops playback when a deadline has passed; says whether one had. */
  private check(): boolean {
    const timer = useStopTimer.getState()
    const part = dueTimer(timer, Date.now())
    if (part === null) return false
    // Pause first: once the part is over the fade ends, and the volume must not come back up
    // on a playing element. (The audio engine subscribed first, so it pauses before that.)
    const player = usePlayer.getState()
    const playing = player.isPlaying
    if (playing) player.pause()
    timer.expire(part)
    if (playing) announceStop(part)
    return true
  }

  /** Listens for activity while "When you're away" is on. */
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
