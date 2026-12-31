import { isIOS } from '@/lib/platform'

import { announceStop } from '../components/stop-toast'
import { canControlVolume, supportsAirPlay } from '../lib/audio-support'
import { noteListening, onSkipped } from '../lib/play-outcome'
import { RESUME_MIN_SECONDS } from '../lib/program-resume'
import { planStream } from '../lib/stream'
import type { Transition } from '../lib/transition'
import { usePlaybackPrefs, type PlaybackPrefsState } from '../prefs'
import { entryKey, usePlayback, usePlayer, type PlayerState } from '../store'
import { useStopTimer } from '../stop-timer'
import { fileTime, type PlayableTrack } from '../types'
import { setAirPlayPicker, useAirPlay, watchAirPlay, type WebKitAudioElement } from './airplay'
import { Crossfade, transitionFrom, type Entrance } from './crossfade'
import { Cue } from './cue'
import {
  bufferedEnd,
  currentOf,
  entryDuration,
  inRanges,
  mediaSessionHandlers,
  newAudioElement,
  nextOf,
  onLeavePage,
  queueChanged,
  runsOn,
  savePositionNow,
  saveQueueNow,
  unloadElement,
  type Loaded,
} from './engine-state'
import { Gapless } from './gapless'
import { installKeyboardShortcuts } from './keyboard'
import {
  setMediaSessionHandlers,
  setMediaSessionMetadata,
  setMediaSessionPlaybackState,
  setMediaSessionPosition,
} from './media-session'
import { Preload } from './preload'
import { ProgramResume } from './program-resume'
import { QueueSync } from './queue-sync'
import { PlaybackRecovery } from './recovery'
import { restorePlayerQueue } from './restore'
import { Scrobbler } from './scrobbler'
import { stopsAtTrackEnd } from './stop-timer'
import { EngineVolume } from './volume'

const PRELOAD_BEFORE_END = 20
const POSITION_SAVE_INTERVAL = 1000

export class PlayerEngine {
  private readonly els: [HTMLAudioElement, HTMLAudioElement]
  private primary = 0
  private loaded: Loaded | null = null
  private readonly preload = new Preload()
  private swappedFrom: HTMLAudioElement | null = null
  private readonly dual = !isIOS
  private currentKey: string | null = null
  private programStart: { key: string; at: number } | null = null
  private readonly recovery = new PlaybackRecovery(() => this.playFromPosition())
  private pendingSeek: number | null = null
  private readonly cue = new Cue()
  private readonly volume = new EngineVolume(
    () => this.el,
    (id) => {
      if (this.loaded?.entry.id === id) this.applyVolume(true)
    },
  )
  private readonly crossfade = new Crossfade(
    (normalization) => this.volume.gain(normalization),
    (el) => this.unload(el),
  )
  private readonly gapless = new Gapless()
  /** Set only while `onEnded` moves on, for the next entry to read. */
  private entrance: Entrance | null = null
  private lastPositionSave = 0
  private saveQueued = false
  private disposed = false
  private readonly scrobbler = new Scrobbler()
  private readonly sync = new QueueSync()
  private readonly programs = new ProgramResume()
  private readonly abort = new AbortController()
  private readonly cleanups: (() => void)[] = []

  constructor() {
    this.els = [this.createElement(), this.createElement()]
  }

  private get el(): HTMLAudioElement {
    return this.els[this.primary]
  }

  private get spare(): HTMLAudioElement {
    return this.els[1 - this.primary]
  }

  start(): void {
    setAirPlayPicker(this.showPlaybackTargetPicker, true)
    for (const el of this.els) document.body.appendChild(el)

    if (usePlayer.getState().isPlaying) usePlayer.setState({ isPlaying: false })

    this.cleanups.push(
      // Runs synchronously, so play() stays inside the user's click, as iOS and autoplay policies demand.
      usePlayer.subscribe((state, prev) => this.onPlayerChange(state, prev)),
      usePlaybackPrefs.subscribe((prefs, prev) => this.onPrefsChange(prefs, prev)),
      onSkipped(() => this.scrobbler.onSkipped()), // only the current entry is ever skipped
      useStopTimer.subscribe((state, prev) => {
        if (state.fade !== prev.fade && canControlVolume()) this.volume.update()
        this.crossfade.update()
      }),
      usePlayback.getState().registerSeekHandler((time) => this.onSeek(time)),
      installKeyboardShortcuts(),
      onLeavePage(() => {
        savePositionNow()
        this.programs.flush(true)
        void this.sync.flush(true)
      }),
    )

    setMediaSessionHandlers(mediaSessionHandlers)
    useAirPlay.setState({ available: supportsAirPlay() })

    const current = currentOf(usePlayer.getState())
    this.currentKey = current ? entryKey(current) : null
    if (current) this.announce(current)
    this.applyVolume()
    void this.restore()
  }

  dispose(): void {
    if (this.disposed) return
    this.disposed = true
    this.abort.abort()
    this.recovery.cancel()
    this.recovery.dismissNotice()
    this.volume.dispose()
    this.crossfade.stop()
    savePositionNow()
    this.programs.flush()
    for (const fn of this.cleanups.splice(0)) fn()
    this.sync.dispose()
    for (const el of this.els) {
      this.unload(el)
      el.remove()
    }
    this.loaded = null
    this.preload.take()
    if (usePlayer.getState().isPlaying) usePlayer.setState({ isPlaying: false })
    usePlayback.getState().update({ buffering: false })
    setMediaSessionHandlers(null)
    setMediaSessionMetadata(undefined)
    setMediaSessionPlaybackState('none')
    setAirPlayPicker(this.showPlaybackTargetPicker, false)
  }

  readonly showPlaybackTargetPicker = (): void => {
    ;(this.el as WebKitAudioElement).webkitShowPlaybackTargetPicker?.()
  }

  private async restore(): Promise<void> {
    try {
      await restorePlayerQueue(this.abort.signal, () => this.disposed)
    } catch {
      // Nothing to restore: start empty.
    } finally {
      if (!this.disposed) this.sync.enable()
    }
  }

  private onPlayerChange(state: PlayerState, prev: PlayerState): void {
    if (queueChanged(state, prev)) {
      this.scheduleLocalSave()
      this.sync.schedule()
    }

    const current = currentOf(state)
    const key = current ? entryKey(current) : null
    if (key !== this.currentKey) {
      this.currentKey = key
      this.onEntryChange(current, state.isPlaying)
    } else {
      if (current && this.loaded && this.loaded.key === key && this.loaded.entry !== current) {
        this.loaded.entry = current
        this.announce(current)
      }
      if (state.isPlaying !== prev.isPlaying) {
        if (state.isPlaying) this.resume()
        else this.suspend()
      }
    }

    if (state.isPlaying !== prev.isPlaying) this.sync.schedule()
    if (state.volume !== prev.volume || state.muted !== prev.muted) this.applyVolume(true)
    this.requestLoudness()
  }

  private onPrefsChange(prefs: PlaybackPrefsState, prev: PlaybackPrefsState): void {
    if (prefs.replayGain !== prev.replayGain) this.applyVolume(true)
    if (prefs.replayGain !== prev.replayGain || prefs.smartCrossfade !== prev.smartCrossfade) this.requestLoudness()
    if (!prefs.preloadNext && !prefs.smartCrossfade) this.dropPreload()
  }

  private onEntryChange(current: PlayableTrack | undefined, playing: boolean): void {
    this.recovery.cancel()
    if (!playing) this.recovery.dismissNotice()
    this.pendingSeek = null
    if (this.entrance?.fade === undefined) this.crossfade.stop()
    this.scrobbler.reset(current)
    const resumeAt = this.programs.enter(current)
    if (!current) {
      for (const el of this.els) this.unload(el)
      this.loaded = null
      this.preload.take()
      usePlayback.getState().update({ currentTime: 0, duration: 0, buffered: 0, buffering: false })
      setMediaSessionMetadata(undefined)
      setMediaSessionPlaybackState('none')
      return
    }
    usePlayback
      .getState()
      .update({ currentTime: 0, duration: current.isRadio ? 0 : current.duration, buffered: 0, buffering: false })
    this.announce(current)
    if (playing) {
      // iOS wants play() inside the user's gesture, so this does not wait for the episode's bookmark.
      const start = current.program ? (this.programs.startHint(current) ?? 0) : (this.entrance?.start ?? 0)
      this.programStart = current.program ? { key: entryKey(current), at: start } : null
      if (start > 0) usePlayback.getState().update({ currentTime: start })
      this.load(current, start, true)
    } else {
      this.programStart = null
      if (this.loaded) {
        this.unload(this.el)
        this.loaded = null
      }
      setMediaSessionPlaybackState('paused')
      setMediaSessionPosition(0, current.isRadio ? 0 : current.duration)
    }
    if (current.program) void resumeAt.then((at) => this.resumeProgram(entryKey(current), at))
  }

  private resumeProgram(key: string, at: number): void {
    const current = currentOf(usePlayer.getState())
    if (this.disposed || !current || key !== this.currentKey) return
    const playback = usePlayback.getState()
    const started = this.programStart?.key === key ? this.programStart.at : 0
    const move = at > 0 && Math.abs(at - started) >= 1 && playback.currentTime < started + RESUME_MIN_SECONDS
    if (this.recovery.active) {
      if (move) playback.update({ currentTime: at })
    } else if (this.loaded?.key === key) {
      if (move) playback.seek(at)
    } else if (usePlayer.getState().isPlaying) {
      const start = at > 0 ? at : playback.currentTime
      playback.update({ currentTime: start })
      this.load(current, start, true)
    } else {
      playback.update({ buffering: false, ...(at > 0 ? { currentTime: at } : {}) })
      if (at > 0) setMediaSessionPosition(at, current.duration)
    }
  }

  private announce(entry: PlayableTrack): void {
    setMediaSessionMetadata(entry)
    setMediaSessionHandlers(mediaSessionHandlers, !!entry.isRadio)
  }

  private resume(): void {
    if (!currentOf(usePlayer.getState())) return
    const loaded = this.loaded
    if (loaded && loaded.key === this.currentKey && !loaded.plan.live) {
      if (this.el.ended) usePlayback.getState().seek(0)
      this.playElement()
      return
    }
    this.playFromPosition()
  }

  private playFromPosition(): void {
    const current = currentOf(usePlayer.getState())
    if (!current) return
    const at = current.isRadio ? 0 : usePlayback.getState().currentTime
    const key = entryKey(current)
    const unread = this.programs.unread
    if (unread) this.programStart = { key, at }
    this.load(current, at, true)
    if (unread) void this.programs.enter(current).then((resumeAt) => this.resumeProgram(key, resumeAt))
  }

  private suspend(): void {
    const loaded = this.loaded
    this.cue.clear()
    this.crossfade.stop()
    this.recovery.dismissNotice()
    if (this.recovery.cancel()) {
      usePlayback.getState().update({ buffering: false })
      savePositionNow()
      this.programs.flush()
      setMediaSessionPlaybackState('paused')
      return
    }
    if (!loaded) return
    if (loaded.plan.live) {
      this.unload(this.el)
      this.loaded = null
    } else {
      this.el.pause()
    }
    usePlayback.getState().update({ buffering: false })
    savePositionNow()
    this.programs.stopped(usePlayback.getState().currentTime)
    setMediaSessionPlaybackState('paused')
  }

  private load(entry: PlayableTrack, startAt: number, autoplay: boolean): void {
    this.cue.clear()
    const entrance = this.entrance
    if (entrance?.fade === undefined) this.crossfade.stop()
    const fileStart = fileTime(entry, startAt)
    const plan = planStream(entry, usePlaybackPrefs.getState(), fileStart)
    const key = entryKey(entry)
    if (!plan.url) {
      this.unload(this.el)
      this.loaded = null
      usePlayback.getState().update({ buffering: false })
      this.recovery.fail()
      return
    }

    const seekTo = plan.transcoded || plan.live ? 0 : fileStart
    const pre = this.preload.take()
    this.swappedFrom = null
    this.pendingSeek = null
    const current = this.el
    if (autoplay && startAt === 0 && this.loaded && !current.paused && runsOn(this.loaded, this.filePosition(), entry, plan)) {
      if (pre) this.unload(this.spare)
      this.loaded = { ...this.loaded, entry, key }
      this.publishTimes()
      this.onPlaying()
      return
    }
    if (
      entry.segment &&
      !plan.transcoded &&
      !plan.live &&
      current.getAttribute('src') === plan.url &&
      current.readyState >= HTMLMediaElement.HAVE_METADATA
    ) {
      if (pre) this.unload(this.spare)
      current.currentTime = fileStart
    } else if (this.dual && pre && pre.key === key && pre.plan.url === plan.url && !entry.segment) {
      const old = this.el
      this.primary = 1 - this.primary
      if (entrance?.fade !== undefined) this.crossfade.start(old, entrance.fade, this.volume.normalization, entrance.level)
      else this.unload(old)
      this.swappedFrom = old
      if (seekTo > 0 && this.el.readyState >= HTMLMediaElement.HAVE_METADATA) this.el.currentTime = seekTo
      else if (seekTo > 0) this.pendingSeek = seekTo
      else if (autoplay) this.gapless.starts(this.el)
    } else {
      if (pre) this.unload(this.spare)
      current.preload = 'auto'
      current.src = plan.url
      if (seekTo > 0.5) this.pendingSeek = seekTo
    }

    this.loaded = { entry, key, plan }
    this.applyVolume()
    this.publishTimes()
    usePlayback.getState().update({ buffering: autoplay })
    if (autoplay) this.playElement()
  }

  private playElement(): void {
    const el = this.el
    const key = this.loaded?.key
    // Safari only lets an element start without a click once it was loaded during one.
    if (this.dual && !this.spare.hasAttribute('src')) this.spare.load()
    const promise = el.play()
    promise.catch((error: unknown) => {
      if (this.disposed || el !== this.el || this.loaded?.key !== key) return
      const name = error instanceof DOMException ? error.name : ''
      if (name === 'AbortError' || name === 'NotSupportedError') return // src changed / reported via `error`
      if (name === 'NotAllowedError') {
        const fallback = this.swappedFrom
        if (fallback && this.loaded) {
          // The swapped-in element may not start without a gesture: reuse the one that could.
          this.swappedFrom = null
          this.crossfade.release()
          const { entry, plan } = this.loaded
          this.unload(el)
          this.primary = this.els.indexOf(fallback)
          fallback.src = plan.url
          if (!plan.transcoded && !plan.live) this.pendingSeek = fileTime(entry, usePlayback.getState().currentTime)
          this.applyVolume()
          this.playElement()
          return
        }
        usePlayer.getState().pause()
        usePlayback.getState().update({ buffering: false })
        return
      }
      this.recover()
    })
  }

  private unload(el: HTMLAudioElement): void {
    if (el === this.el) this.cue.clear()
    unloadElement(el)
  }

  private dropPreload(): void {
    if (this.preload.take()) this.unload(this.spare)
  }

  private maybePreload(time: number): void {
    const prefs = usePlaybackPrefs.getState()
    const loaded = this.loaded
    if (!this.dual || this.crossfade.active || !loaded || loaded.plan.live) return
    if (!prefs.preloadNext && !prefs.smartCrossfade) return
    const transition = this.transition()
    const end = transition?.cue?.at ?? usePlayback.getState().duration
    if (!(end > 0) || end - time > PRELOAD_BEFORE_END) return
    const next = nextOf(usePlayer.getState())
    if (!next || next.isRadio || next.segment) return
    if (entryKey(next) !== loaded.key) this.preload.start(next, this.spare, transition?.start)
  }

  private transition(): Transition | null {
    return this.dual ? transitionFrom(this.loaded?.entry, this.el, (id) => this.volume.sound(id)) : null
  }

  private applyVolume(ramp = false): void {
    this.volume.apply(this.els, this.loaded?.entry ?? currentOf(usePlayer.getState()), ramp)
  }

  private requestLoudness(): void {
    const state = usePlayer.getState()
    this.volume.request([currentOf(state), nextOf(state)], state.isPlaying)
  }

  private onSeek(time: number): void {
    this.cue.clear()
    this.crossfade.stop()
    this.scrobbler.onSeek(time)
    this.programs.stopped(time)
    this.sync.scheduleSeek()
    const loaded = this.loaded
    const duration = usePlayback.getState().duration
    if (!loaded || loaded.key !== this.currentKey) {
      setMediaSessionPosition(time, duration)
      return
    }
    if (loaded.plan.live) return
    const el = this.el
    const at = fileTime(loaded.entry, time)
    if (!loaded.plan.transcoded) {
      if (el.readyState >= HTMLMediaElement.HAVE_METADATA) el.currentTime = at
      else this.pendingSeek = at
    } else {
      // Only what is buffered: browsers report chunked streams as seekable to Infinity and would
      // re-request them with a Range header the transcoder ignores.
      const rel = at - loaded.plan.offset
      if (rel >= 0 && el.readyState >= HTMLMediaElement.HAVE_METADATA && inRanges(el.buffered, rel)) {
        el.currentTime = rel
      } else if (usePlayer.getState().isPlaying) {
        this.load(loaded.entry, time, true)
      } else {
        this.unload(el)
        this.loaded = null
      }
    }
    setMediaSessionPosition(time, duration)
  }

  private createElement(): HTMLAudioElement {
    const el = newAudioElement()

    const on = <K extends keyof HTMLMediaElementEventMap>(type: K, handler: (event: HTMLMediaElementEventMap[K]) => void) => {
      el.addEventListener(type, handler as EventListener)
    }
    const primary = () => !this.disposed && el === this.el && this.loaded !== null

    on('timeupdate', () => primary() && this.onTimeUpdate())
    on('durationchange', () => primary() && this.publishTimes())
    on('loadedmetadata', () => {
      if (!primary()) return
      if (this.pendingSeek !== null) {
        el.currentTime = this.pendingSeek
        this.pendingSeek = null
      }
      this.publishTimes()
    })
    const update = usePlayback.getState().update
    on('progress', () => primary() && update({ buffered: this.bufferedTime() }))
    on('waiting', () => primary() && usePlayer.getState().isPlaying && update({ buffering: true }))
    on('canplay', () => primary() && update({ buffering: false }))
    on('playing', () => primary() && this.onPlaying())
    on('pause', () => primary() && this.onPause())
    on('seeked', () => {
      if (!primary()) return
      const time = this.position()
      usePlayback.getState().update({ currentTime: time })
      setMediaSessionPosition(time, usePlayback.getState().duration)
    })
    on('ended', () => primary() && this.onEnded())
    on('error', () => {
      if (this.disposed) return
      if (el !== this.el) {
        if (this.crossfade.active) this.crossfade.stop()
        else this.preload.fail()
        return
      }
      this.onError(el)
    })
    watchAirPlay(el)
    return el
  }

  private filePosition(): number {
    return (this.loaded?.plan.offset ?? 0) + this.el.currentTime
  }

  private position(): number {
    return Math.max(0, this.filePosition() - (this.loaded?.entry.segment?.start ?? 0))
  }

  private bufferedTime(): number {
    const loaded = this.loaded
    if (!loaded) return 0
    return Math.max(0, loaded.plan.offset + bufferedEnd(this.el) - (loaded.entry.segment?.start ?? 0))
  }

  private publishTimes(): void {
    const loaded = this.loaded
    if (!loaded) return
    const el = this.el
    const duration = entryDuration(loaded.entry, loaded.plan, el)
    usePlayback.getState().update({ duration, buffered: this.bufferedTime() })
    if (!el.paused) setMediaSessionPosition(this.position(), duration)
  }

  private checkSegmentEnd(): boolean {
    const loaded = this.loaded
    const segment = loaded?.entry.segment
    if (!loaded || !segment || this.el.paused) return false
    if (!this.cue.due(segment.end - this.filePosition(), this.el.playbackRate, () => this.checkSegmentEnd())) return false
    this.onEnded()
    return true
  }

  private checkTransition(): boolean {
    const loaded = this.loaded
    const next = nextOf(usePlayer.getState())
    if (!this.dual || !loaded || !next || this.el.paused || this.crossfade.active) return false
    const transition = this.transition()
    const cue = transition?.cue
    const start = transition?.start ?? 0
    const remaining = cue ? cue.at - this.filePosition() : this.gapless.remaining(loaded.entry, next, this.el, loaded.plan.offset)
    if (remaining === null) return false
    if (!this.cue.due(remaining, this.el.playbackRate, () => this.checkTransition(), !cue)) return false
    if (!this.preload.ready(next, this.spare, start)) return false
    this.onEnded(cue ? { start, fade: Math.max(0, cue.end - this.filePosition()) } : this.gapless.entrance(start))
    return true
  }

  private onTimeUpdate(): void {
    // A new source reports 0 until its pending seek is applied.
    if (this.pendingSeek !== null) return
    if (this.checkSegmentEnd()) return
    const time = this.position()
    const playing = !this.el.paused
    usePlayback.getState().update({ currentTime: time })
    this.scrobbler.onTime(time, playing)
    noteListening(this.loaded?.entry, this.scrobbler.listenedSeconds)
    this.programs.tick(time, playing)
    this.crossfade.update()
    if (playing) this.gapless.observe(this.el)
    if (!playing || this.checkTransition()) return
    this.maybePreload(time)
    this.sync.tick()
    const now = Date.now()
    if (now - this.lastPositionSave >= POSITION_SAVE_INTERVAL) {
      this.lastPositionSave = now
      savePositionNow()
    }
  }

  private onPlaying(): void {
    if (!usePlayer.getState().isPlaying) {
      // Paused while play() was pending.
      this.el.pause()
      return
    }
    this.recovery.played()
    this.swappedFrom = null
    const time = this.position()
    usePlayback.getState().update({ buffering: false })
    this.scrobbler.onPlaying(time)
    setMediaSessionPlaybackState('playing')
    setMediaSessionPosition(time, usePlayback.getState().duration)
  }

  private onPause(): void {
    const el = this.el
    // The pause before `ended`, or a stale event after play() or a change of source.
    if (!el.paused || el.ended || el.readyState === HTMLMediaElement.HAVE_NOTHING) return
    setMediaSessionPlaybackState('paused')
    savePositionNow()
    this.programs.stopped(this.position())
    if (usePlayer.getState().isPlaying) usePlayer.getState().pause()
  }

  private onEnded(entrance?: Entrance): void {
    this.cue.clear()
    const before = this.currentKey
    const start = this.transition()?.start ?? 0
    this.programs.finished()
    const stop = stopsAtTrackEnd()
    this.entrance = entrance ?? { start }
    try {
      usePlayer.getState().onTrackEnded(stop)
    } finally {
      this.entrance = null
    }
    if (stop) announceStop('sleep')
    if (this.disposed || this.currentKey !== before) return
    const loaded = this.loaded
    if (!loaded || !usePlayer.getState().isPlaying) return
    this.scrobbler.reset(loaded.entry)
    if (this.el.ended || loaded.entry.segment) usePlayback.getState().seek(0)
    if (this.el.paused && this.loaded) this.playElement()
  }

  private onError(el: HTMLAudioElement): void {
    if (!this.loaded || !el.hasAttribute('src')) return
    const code = el.error?.code
    if (code !== MediaError.MEDIA_ERR_ABORTED) this.recover(code === MediaError.MEDIA_ERR_DECODE)
  }

  private recover(undecodable = false): void {
    const loaded = this.loaded
    if (!loaded) return
    this.unload(this.el)
    this.loaded = null
    this.pendingSeek = null
    const { isPlaying } = usePlayer.getState()
    usePlayback.getState().update({ buffering: isPlaying })
    savePositionNow()
    if (!isPlaying) return
    this.recovery.start({ key: loaded.key, time: usePlayback.getState().currentTime, undecodable, live: loaded.plan.live })
  }

  private scheduleLocalSave(): void {
    if (this.saveQueued) return
    this.saveQueued = true
    queueMicrotask(() => {
      this.saveQueued = false
      if (!this.disposed) saveQueueNow()
    })
  }
}
