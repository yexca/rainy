/**
 * Player state (docs/architecture/contract.md §9.2) — queue, transport, shuffle/repeat/infinite, volume and the
 * now-playing UI flags. Playback position lives in the separate high-frequency
 * {@link usePlayback} store so track lists don't re-render on every `timeupdate`.
 *
 * Owner: player feature. The audio engine (`components/audio-engine.tsx` → `engine/engine.ts`)
 * subscribes to this store; it also persists the queue (localStorage + `/api/queue`) and
 * restores it on startup (paused).
 *
 * Queue entries are shallow copies of the given tracks, so every entry has its own identity
 * even when the same track is queued twice (shuffle/unshuffle, removals and drag-and-drop rely
 * on it; see {@link entryKey}).
 */
import { create, type StoreApi, type UseBoundStore } from 'zustand'
import { createJSONStorage, persist } from 'zustand/middleware'

import { MOBILE_QUERY } from '@/hooks/use-media-query'
import type { PlayOrigin, Track } from '@/lib/api/types'
import i18n from '@/lib/i18n'

import { toastSkipped } from './components/skipped-toast'
import { autoEntries, keepsGoing, manualInsertAt, type SimilarTo } from './lib/infinite'
import { isInstrumental } from './lib/instrumentals'
import { isLongTrack } from './lib/long-tracks'
import {
  DEFAULT_NOW_PLAYING_LYRICS,
  LANDSCAPE_PHONE_QUERY,
  openingPanel,
  rememberLyrics,
  sanitizeNowPlayingLyrics,
  type NowPlayingLyrics,
  type NowPlayingSurface,
} from './lib/now-playing-lyrics'
import { inheritOutcome, markListened, markSkipped } from './lib/play-outcome'
import { withoutSkipped, withSkippedBack, type QueueFilter, type SkipRule } from './lib/queue-filter'
import { longTrackLimit, usePlaybackPrefs, type PlaybackPrefs } from './prefs'
import type { PlayableTrack, PlayerPanel, RepeatMode } from './types'

export type { PlayableTrack, PlayerPanel, RepeatMode } from './types'

/** Queue contents as restored from storage / the server. */
export interface QueueSnapshot {
  queue: PlayableTrack[]
  index: number
  shuffle: boolean
  /** Unshuffled order (same entry objects as `queue`) while shuffled. */
  originalQueue: PlayableTrack[] | null
  similarTo?: SimilarTo | null
}

/** Options of the calls that queue songs. */
export interface QueueOptions {
  /**
   * The in-app path the songs are played from, kept as each new entry's `from`. Omitted: the page
   * open now (and its title as `fromName`). `null`: none (Now Playing then goes to the song's album).
   */
  from?: string | null
  /** The name of the page `from` points at, kept as each new entry's `fromName`. */
  fromName?: string
  /** Who chose the songs, kept as each new entry's `origin`. Omitted: the user. */
  origin?: PlayOrigin
}

export interface PlayerState {
  queue: PlayableTrack[]
  /** Index of the current track in `queue`; -1 = nothing loaded. */
  index: number
  isPlaying: boolean
  shuffle: boolean
  repeat: RepeatMode
  /** Infinite mode: with repeat off, songs like the ones playing are added when the queue runs low. */
  infinite: boolean
  /** "Play similar songs" was chosen for this song: songs like it are added as in infinite mode, until this queue is replaced or cleared. */
  similarTo: SimilarTo | null
  /** The queue ended while more songs are to follow; the next added songs start playing. */
  awaitingMore: boolean
  /** 0..1 (slider position; the engine applies a perceptual curve). */
  volume: number
  muted: boolean
  nowPlayingOpen: boolean
  panel: PlayerPanel
  /** Whether Now Playing opens on the lyrics, per surface (`lib/now-playing-lyrics.ts`). */
  nowPlayingLyrics: NowPlayingLyrics
  /** Full-screen Now Playing (stage and phone sheet) shows the song on a turntable instead of its cover (persisted, default off). */
  stageTurntable: boolean
  /** Unshuffled order while `shuffle` is on (same entry objects as `queue`), else null. */
  originalQueue: PlayableTrack[] | null

  /**
   * Replace the queue and start playing. `opts.shuffle` overrides the current shuffle mode.
   * Long songs are left out (playback pref), unless the song at an explicit `startIndex` is long.
   */
  playTracks(tracks: readonly PlayableTrack[], startIndex?: number, opts?: QueueOptions & { shuffle?: boolean }): void
  /** Play `track`, then songs like it (`similarTo`), in place of the queue; the current song just plays on, and only what follows it is replaced. Turns repeat off. */
  playSimilar(track: PlayableTrack): void
  /** Insert right after the current track (starts playback when nothing is loaded). Returns how many were queued. */
  playNext(tracks: readonly PlayableTrack[], opts?: QueueOptions): number
  /** Append to the queue, before songs infinite mode added (starts playback when nothing is loaded). Returns how many were queued. */
  addToQueue(tracks: readonly PlayableTrack[], opts?: QueueOptions): number
  /** Append songs picked for infinite mode or `similarTo` (marked `autoAdded`, long songs left out; continues playback when the queue had ended). */
  appendAuto(tracks: readonly PlayableTrack[]): void
  /** Remove the upcoming songs that were added by themselves. */
  clearAuto(): void
  play(): void
  pause(): void
  togglePlay(): void
  /**
   * The user skips forward (ignores repeat-one). At the end: wraps with repeat-all, otherwise stops
   * (infinite mode then waits for more). A song left early counts as skipped (`lib/play-outcome.ts`).
   */
  next(): void
  /** Restart the track when > 3 s in, otherwise go to the previous one (wraps with repeat-all). */
  prev(): void
  /** Play the entry at `index`. Going forward, a song left early counts as skipped. */
  jumpTo(index: number): void
  removeAt(index: number): void
  move(from: number, to: number): void
  /** Empty the queue and stop. */
  clearQueue(): void
  /** Remove everything after the current track. */
  clearUpcoming(): void
  /**
   * Called by the audio engine when a track finishes (handles repeat-one). With `stop` (the
   * auto-stop timer ends here) it moves on to the next entry without playing it.
   */
  onTrackEnded(stop?: boolean): void
  /** Called by the audio engine when a track can't be played: moves on like `next`, without counting as a skip. */
  onTrackFailed(): void
  setVolume(v: number): void
  toggleMute(): void
  toggleShuffle(): void
  cycleRepeat(): void
  /** Turning it off also ends `similarTo`. */
  toggleInfinite(): void
  /** No more songs like `similarTo`: drops those that haven't played yet. */
  stopSimilar(): void
  /** Opening shows the lyrics when the surface remembers them; closing restores the previous panel while it is still lyrics. */
  setNowPlayingOpen(open: boolean): void
  /** Inside Now Playing this also remembers whether the surface shows the lyrics. */
  setPanel(p: PlayerPanel): void
  setStageTurntable(on: boolean): void
  /** Replace the queue without starting playback (startup restore). */
  restoreQueue(snapshot: QueueSnapshot): void
  /** Update fields of every queue entry of a track (e.g. after starring it). */
  patchTrack(trackId: string, patch: Partial<Track>): void
}

/** Seconds into a track after which "previous" restarts it instead. */
const RESTART_THRESHOLD = 3

/** Suffix of every page's `document.title` (`components/page-header.tsx`). */
const TITLE_SUFFIX = ' · Rainy'

/** The page open now: its in-app path and the title it shows. */
function currentPage(): { from?: string; fromName?: string } {
  if (typeof window === 'undefined') return {}
  const title = typeof document === 'undefined' ? '' : document.title
  return {
    from: window.location.pathname + window.location.search,
    fromName: title.endsWith(TITLE_SUFFIX) ? title.slice(0, -TITLE_SUFFIX.length) || undefined : undefined,
  }
}

/** New queue entries for `tracks`, played from `opts.from` (default: the page open now). */
function entries(tracks: readonly PlayableTrack[], opts?: QueueOptions): PlayableTrack[] {
  const { from, fromName } =
    opts?.from === undefined ? currentPage() : { from: opts.from ?? undefined, fromName: opts.from ? opts.fromName : undefined }
  const origin = opts?.origin ?? 'user'
  return tracks.map((t) => ({ ...t, from, fromName, origin }))
}

/** Fisher–Yates on a copy. */
function shuffled<T>(items: readonly T[]): T[] {
  const out = items.slice()
  for (let i = out.length - 1; i > 0; i--) {
    const j = Math.floor(Math.random() * (i + 1))
    ;[out[i], out[j]] = [out[j], out[i]]
  }
  return out
}

/** Current entry first, the rest shuffled. */
function shuffleAround(queue: readonly PlayableTrack[], current: PlayableTrack | undefined): PlayableTrack[] {
  if (!current) return shuffled(queue)
  return [current, ...shuffled(queue.filter((t) => t !== current))]
}

/** Which Now Playing surface this viewport gets (the same queries as `NowPlayingSheet`). */
function nowPlayingSurface(): NowPlayingSurface {
  if (typeof window === 'undefined' || !window.matchMedia) return 'stage'
  return window.matchMedia(MOBILE_QUERY).matches || window.matchMedia(LANDSCAPE_PHONE_QUERY).matches ? 'sheet' : 'stage'
}

/** The panel shown before Now Playing opened, restored when it closes. */
let panelBeforeNowPlaying: PlayerPanel = 'none'

function clampIndex(index: number, length: number): number {
  if (length === 0) return -1
  return Math.min(Math.max(index, 0), length - 1)
}

/** The songs the playback prefs leave out of the queue: long ones, then instrumental versions. */
function skipRules(prefs: PlaybackPrefs): SkipRule<PlayableTrack>[] {
  const rules: SkipRule<PlayableTrack>[] = []
  const limit = longTrackLimit(prefs)
  if (limit > 0) rules.push({ kind: 'long', matches: (t) => isLongTrack(t, limit) })
  if (prefs.skipInstrumentals) rules.push({ kind: 'instrumental', matches: isInstrumental })
  return rules
}

/**
 * Leaves skipped songs out of new queue entries per the playback prefs (`lib/queue-filter.ts`) and
 * says how many, with an undo that puts them back next to the entries they followed.
 */
function withoutSkippedSongs(all: PlayableTrack[], keep?: number): QueueFilter<PlayableTrack> {
  const prefs = usePlaybackPrefs.getState()
  const result = withoutSkipped(all, skipRules(prefs), keep)
  const { long, instrumental } = result.skipped
  const message =
    long > 0 && instrumental > 0
      ? i18n.t('player:skipped.both', { count: long + instrumental })
      : long > 0
        ? i18n.t('player:skipped.long', { count: long, minutes: prefs.longTrackMinutes })
        : instrumental > 0
          ? i18n.t('player:skipped.instrumental', { count: instrumental })
          : null
  if (message) {
    const kept = new Set(result.tracks)
    const skipped = new Set(all.filter((t) => !kept.has(t)))
    toastSkipped(message, () => restoreSkipped(all, skipped))
  }
  return result
}

/**
 * The skip toast's undo: puts the `skipped` entries of `all` back into the queue, none before the
 * current entry (they would never play), in the unshuffled order too.
 */
function restoreSkipped(all: readonly PlayableTrack[], skipped: ReadonlySet<PlayableTrack>): void {
  const { queue, index, originalQueue } = usePlayer.getState()
  const current = queue[index] as PlayableTrack | undefined
  const nextQueue = withSkippedBack(queue, all, skipped, current)
  if (nextQueue.length === queue.length) return
  usePlayer.setState({
    queue: nextQueue,
    index: current ? nextQueue.indexOf(current) : index,
    originalQueue: originalQueue ? withSkippedBack(originalQueue, all, skipped, current) : null,
  })
}

function markLeft(entry: PlayableTrack | undefined): void {
  if (!usePlayback.getState().overlap) markSkipped(entry)
}

/** Move to the next entry and play it (`play`), or load it paused (the auto-stop timer ended). */
function advance(play: boolean): void {
  const state = usePlayer.getState()
  const { queue, index, repeat } = state
  if (queue.length === 0) return
  if (index < queue.length - 1) {
    usePlayer.setState({ index: index + 1, isPlaying: play })
  } else if (repeat === 'all') {
    usePlayer.setState({ index: 0, isPlaying: play })
  } else {
    // End of the queue: stop on the last track, rewound. Infinite mode and similar songs continue as
    // soon as more songs arrive, unless the auto-stop timer stopped playback here.
    usePlayer.setState({ isPlaying: false, awaitingMore: play && keepsGoing(state) && !queue[index]?.isRadio })
    usePlayback.getState().seek(0)
  }
}

export const usePlayer: UseBoundStore<StoreApi<PlayerState>> = create<PlayerState>()(
  persist(
    (set, get) => ({
      queue: [],
      index: -1,
      isPlaying: false,
      shuffle: false,
      repeat: 'off',
      infinite: false,
      similarTo: null,
      awaitingMore: false,
      volume: 1,
      muted: false,
      nowPlayingOpen: false,
      panel: 'none',
      nowPlayingLyrics: DEFAULT_NOW_PLAYING_LYRICS,
      stageTurntable: false,
      originalQueue: null,

      playTracks: (tracks, startIndex, opts) => {
        if (tracks.length === 0) return
        // The song at an explicit start index was picked by the user: it always stays, and when
        // it is long the list's other long songs stay too.
        const kept = withoutSkippedSongs(
          entries(tracks, opts),
          startIndex === undefined ? undefined : clampIndex(startIndex, tracks.length),
        )
        const list = kept.tracks
        const picked = startIndex === undefined ? undefined : kept.index
        const doShuffle = opts?.shuffle ?? get().shuffle
        if (doShuffle) {
          const start = picked === undefined ? Math.floor(Math.random() * list.length) : picked
          set({
            queue: shuffleAround(list, list[start]),
            originalQueue: list,
            index: 0,
            shuffle: true,
            isPlaying: true,
            similarTo: null,
            awaitingMore: false,
          })
          return
        }
        set({
          queue: list,
          originalQueue: null,
          index: picked ?? 0,
          shuffle: false,
          isPlaying: true,
          similarTo: null,
          awaitingMore: false,
        })
      },

      playSimilar: (track) => {
        const { queue, index } = get()
        const current = queue[index] as PlayableTrack | undefined
        const playsAlready = current?.id === track.id && !current.segment
        set({
          queue: playsAlready ? queue.slice(0, index + 1) : entries([track]),
          originalQueue: null,
          index: playsAlready ? index : 0,
          shuffle: false,
          repeat: 'off',
          isPlaying: true,
          similarTo: { id: track.id, title: track.title },
          awaitingMore: false,
        })
      },

      playNext: (tracks, opts) => {
        if (tracks.length === 0) return 0
        const added = withoutSkippedSongs(entries(tracks, opts)).tracks
        const { queue, index, originalQueue } = get()
        if (index < 0 || queue.length === 0) {
          set({ queue: added, originalQueue: null, index: 0, isPlaying: true, similarTo: null })
          return added.length
        }
        const nextQueue = [...queue.slice(0, index + 1), ...added, ...queue.slice(index + 1)]
        let nextOriginal = originalQueue
        if (originalQueue) {
          const at = originalQueue.indexOf(queue[index])
          nextOriginal = [...originalQueue.slice(0, at + 1), ...added, ...originalQueue.slice(at + 1)]
        }
        set({ queue: nextQueue, originalQueue: nextOriginal })
        return added.length
      },

      addToQueue: (tracks, opts) => {
        if (tracks.length === 0) return 0
        const { queue, index, originalQueue } = get()
        const added = withoutSkippedSongs(entries(tracks, opts)).tracks
        if (index < 0 || queue.length === 0) {
          set({ queue: added, originalQueue: null, index: 0, isPlaying: true, similarTo: null })
          return added.length
        }
        const at = manualInsertAt(queue, index)
        let nextOriginal = originalQueue
        if (originalQueue) {
          // Before the same auto entry in the unshuffled order, else at its end.
          const auto = queue[at]
          const atOriginal = auto ? originalQueue.indexOf(auto) : -1
          nextOriginal =
            atOriginal >= 0
              ? [...originalQueue.slice(0, atOriginal), ...added, ...originalQueue.slice(atOriginal)]
              : [...originalQueue, ...added]
        }
        set({ queue: [...queue.slice(0, at), ...added, ...queue.slice(at)], originalQueue: nextOriginal })
        return added.length
      },

      appendAuto: (tracks) => {
        const { queue, index, originalQueue, awaitingMore, isPlaying } = get()
        if (!keepsGoing(get()) || queue.length === 0) return
        const rules = skipRules(usePlaybackPrefs.getState())
        const added = autoEntries(
          tracks.filter((t) => !rules.some((rule) => rule.matches(t))),
          queue,
        )
        if (added.length === 0) {
          if (awaitingMore) set({ awaitingMore: false })
          return
        }
        // Continue only while still stopped at the end (not after the user pressed play again).
        const resume = awaitingMore && !isPlaying && index === queue.length - 1
        set({
          queue: [...queue, ...added],
          originalQueue: originalQueue ? [...originalQueue, ...added] : null,
          awaitingMore: false,
          ...(resume ? { index: index + 1, isPlaying: true } : {}),
        })
      },

      clearAuto: () => {
        const { queue, index, originalQueue } = get()
        const drop = new Set(queue.filter((t, i) => i > index && t.autoAdded))
        if (drop.size === 0) return
        set({
          queue: queue.filter((t) => !drop.has(t)),
          originalQueue: originalQueue ? originalQueue.filter((t) => !drop.has(t)) : null,
        })
      },

      play: () => {
        const { queue, index } = get()
        if (queue.length === 0) return
        set({ isPlaying: true, index: index < 0 ? 0 : index })
      },
      pause: () => set({ isPlaying: false }),
      togglePlay: () => (get().isPlaying ? get().pause() : get().play()),

      next: () => {
        const { queue, index } = get()
        markLeft(queue[index])
        advance(true)
      },

      prev: () => {
        const { queue, index, repeat } = get()
        if (queue.length === 0) return
        const playback = usePlayback.getState()
        if (playback.currentTime > RESTART_THRESHOLD) {
          playback.seek(0)
          return
        }
        if (index > 0) set({ index: index - 1, isPlaying: true })
        else if (repeat === 'all') set({ index: queue.length - 1, isPlaying: true })
        else playback.seek(0)
      },

      jumpTo: (target) => {
        const { queue, index } = get()
        if (target < 0 || target >= queue.length) return
        // Going back leaves the song ahead in the queue, where it plays again.
        if (target > index) markLeft(queue[index])
        set({ index: target, isPlaying: true, awaitingMore: false })
      },

      removeAt: (at) => {
        const { queue, index, originalQueue } = get()
        if (at < 0 || at >= queue.length) return
        const entry = queue[at]
        const nextQueue = queue.filter((_, i) => i !== at)
        const nextOriginal = originalQueue ? originalQueue.filter((t) => t !== entry) : null
        if (nextQueue.length === 0) {
          get().clearQueue()
          return
        }
        let nextIndex = index
        if (at < index) nextIndex = index - 1
        else if (at === index) nextIndex = Math.min(index, nextQueue.length - 1)
        set({ queue: nextQueue, originalQueue: nextOriginal, index: nextIndex })
      },

      move: (from, to) => {
        const { queue, index } = get()
        if (from === to || from < 0 || to < 0 || from >= queue.length || to >= queue.length) return
        const nextQueue = queue.slice()
        const [entry] = nextQueue.splice(from, 1)
        nextQueue.splice(to, 0, entry)
        let nextIndex = index
        if (from === index) nextIndex = to
        else if (from < index && to >= index) nextIndex = index - 1
        else if (from > index && to <= index) nextIndex = index + 1
        set({ queue: nextQueue, index: nextIndex })
      },

      clearQueue: () =>
        set({ queue: [], originalQueue: null, index: -1, isPlaying: false, similarTo: null, awaitingMore: false }),

      clearUpcoming: () => {
        const { queue, index, originalQueue } = get()
        if (index < 0) return
        const kept = queue.slice(0, index + 1)
        set({
          queue: kept,
          originalQueue: originalQueue ? originalQueue.filter((t) => kept.includes(t)) : null,
          similarTo: null,
        })
      },

      onTrackEnded: (stop = false) => {
        const { queue, index, repeat } = get()
        markListened(queue[index])
        if (repeat === 'one') {
          usePlayback.getState().seek(0)
          set({ isPlaying: !stop })
          return
        }
        advance(!stop)
      },
      onTrackFailed: () => advance(true),

      setVolume: (v) => {
        const volume = Math.min(1, Math.max(0, Number.isFinite(v) ? v : 1))
        set({ volume, muted: volume === 0 ? get().muted : false })
      },
      toggleMute: () => set({ muted: !get().muted }),

      toggleShuffle: () => {
        const { shuffle, queue, index, originalQueue } = get()
        const current = index >= 0 ? queue[index] : undefined
        if (shuffle) {
          const restored = originalQueue ?? queue
          const restoredIndex = current ? restored.indexOf(current) : -1
          set({
            shuffle: false,
            queue: restored,
            originalQueue: null,
            index: restoredIndex >= 0 ? restoredIndex : clampIndex(index, restored.length),
          })
          return
        }
        if (queue.length === 0) {
          set({ shuffle: true })
          return
        }
        set({
          shuffle: true,
          originalQueue: queue,
          queue: shuffleAround(queue, current),
          index: current ? 0 : -1,
        })
      },

      cycleRepeat: () => {
        const order: RepeatMode[] = ['off', 'all', 'one']
        const nextMode = order[(order.indexOf(get().repeat) + 1) % order.length]
        set({ repeat: nextMode })
      },

      toggleInfinite: () => {
        const infinite = !get().infinite
        set({ infinite, awaitingMore: false })
        // Turning it off drops the suggestions that haven't played yet.
        if (!infinite) get().stopSimilar()
      },
      stopSimilar: () => {
        set({ similarTo: null, awaitingMore: false })
        get().clearAuto()
      },

      setNowPlayingOpen: (open) => {
        const { nowPlayingOpen, panel, queue, index, nowPlayingLyrics } = get()
        if (open === nowPlayingOpen) return
        if (open) {
          panelBeforeNowPlaying = panel
          const showLyrics = nowPlayingLyrics[nowPlayingSurface()]
          set({ nowPlayingOpen: true, panel: openingPanel(panel, showLyrics, !!queue[index]?.isRadio) })
          return
        }
        // The side panel / floating window gets its view back unless another one was picked.
        set({ nowPlayingOpen: false, panel: panel === 'lyrics' ? panelBeforeNowPlaying : panel })
      },
      setPanel: (panel) => {
        const { nowPlayingOpen, nowPlayingLyrics } = get()
        if (!nowPlayingOpen) {
          set({ panel })
          return
        }
        set({ panel, nowPlayingLyrics: rememberLyrics(nowPlayingLyrics, nowPlayingSurface(), panel) })
      },
      setStageTurntable: (stageTurntable) => set({ stageTurntable }),

      restoreQueue: ({ queue, index, shuffle, originalQueue, similarTo = null }) => {
        if (queue.length === 0) {
          get().clearQueue()
          return
        }
        // What was skipped before the page loaded is not known: of the entries before the current one,
        // the user's own songs count as listened to and suggestions don't.
        for (const entry of queue.slice(0, Math.max(index, 0))) if (!entry.autoAdded) markListened(entry)
        set({
          queue,
          index: clampIndex(index, queue.length),
          shuffle,
          originalQueue: shuffle ? originalQueue : null,
          similarTo,
          isPlaying: false,
          awaitingMore: false,
        })
      },

      patchTrack: (trackId, patch) => {
        const { queue, originalQueue } = get()
        if (!queue.some((t) => t.id === trackId)) return
        // New entry objects (so selectors re-render) that inherit the old entries' keys (so the
        // engine and drag-and-drop still see the same entries); shared by both orders.
        const replaced = new Map<PlayableTrack, PlayableTrack>()
        const swap = (entry: PlayableTrack): PlayableTrack => {
          if (entry.id !== trackId) return entry
          let next = replaced.get(entry)
          if (!next) {
            next = { ...entry, ...patch }
            inheritKey(entry, next)
            replaced.set(entry, next)
          }
          return next
        }
        set({ queue: queue.map(swap), originalQueue: originalQueue ? originalQueue.map(swap) : null })
      },
    }),
    {
      name: 'rainy.player',
      version: 1,
      storage: createJSONStorage(() => localStorage),
      // Preferences only; the queue is persisted by the engine (`lib/queue-storage.ts`).
      partialize: (s) => ({
        volume: s.volume,
        muted: s.muted,
        repeat: s.repeat,
        infinite: s.infinite,
        nowPlayingLyrics: s.nowPlayingLyrics,
        stageTurntable: s.stageTurntable,
      }),
      merge: (persisted, current) => {
        const p = (persisted ?? {}) as Partial<PlayerState>
        return {
          ...current,
          ...p,
          nowPlayingLyrics: sanitizeNowPlayingLyrics(p.nowPlayingLyrics),
          stageTurntable: typeof p.stageTurntable === 'boolean' ? p.stageTurntable : current.stageTurntable,
        }
      },
    },
  ),
)

/** The track at `index`, or `undefined` when nothing is loaded. */
export const useCurrentTrack = (): PlayableTrack | undefined =>
  usePlayer((s) => (s.index >= 0 ? s.queue[s.index] : undefined))

// ---------------------------------------------------------------------------------------------
// Entry keys
// ---------------------------------------------------------------------------------------------

const keys = new WeakMap<object, string>()
let keySeq = 0

/**
 * Stable, unique key for a queue entry (React keys, drag-and-drop ids, "is this still the same
 * entry" checks in the engine). Survives {@link PlayerState.patchTrack}.
 */
export function entryKey(entry: PlayableTrack): string {
  let key = keys.get(entry)
  if (!key) {
    keySeq += 1
    key = `q${keySeq}`
    keys.set(entry, key)
  }
  return key
}

function inheritKey(from: PlayableTrack, to: PlayableTrack): void {
  keys.set(to, entryKey(from))
  inheritOutcome(from, to)
}

// ---------------------------------------------------------------------------------------------
// High-frequency playback position
// ---------------------------------------------------------------------------------------------

export type SeekHandler = (time: number) => void

export interface PlaybackState {
  /** Seconds. */
  currentTime: number
  /** Seconds (0 while unknown, and for live streams). */
  duration: number
  /** Seconds buffered ahead from the start (end of the buffered range containing currentTime). */
  buffered: number
  /** Waiting for data while playback was requested. */
  buffering: boolean
  overlap: boolean
  /** Seek the audio engine (no-op until an engine registered its handler). */
  seek(time: number): void
  /** Used by the audio engine to publish progress. */
  update(patch: Partial<Pick<PlaybackState, 'currentTime' | 'duration' | 'buffered' | 'buffering' | 'overlap'>>): void
  /** The audio engine registers how to seek; returns an unregister function. */
  registerSeekHandler(handler: SeekHandler): () => void
}

let seekHandler: SeekHandler | null = null

export const usePlayback: UseBoundStore<StoreApi<PlaybackState>> = create<PlaybackState>()((set, get) => ({
  currentTime: 0,
  duration: 0,
  buffered: 0,
  buffering: false,
  overlap: false,
  seek: (time) => {
    if (!Number.isFinite(time)) return
    const { duration } = get()
    const target = Math.max(0, duration > 0 ? Math.min(time, duration) : time)
    set({ currentTime: target })
    seekHandler?.(target)
  },
  update: (patch) => set(patch),
  registerSeekHandler: (handler) => {
    seekHandler = handler
    return () => {
      if (seekHandler === handler) seekHandler = null
    }
  },
}))
