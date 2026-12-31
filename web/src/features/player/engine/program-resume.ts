import { api } from '@/lib/api/endpoints'
import { isDemo } from '@/lib/demo'
import type { AlbumDetail, Bookmark } from '@/lib/api/types'
import { isOutdated } from '@/lib/errors'
import { queryClient } from '@/lib/query-client'
import { queryKeys } from '@/lib/query-keys'

import { changeAge } from '../lib/change-age'
import { bookmarkAction, resumeAt, sameAction, saveDue, type BookmarkAction } from '../lib/program-resume'
import { usePlayer } from '../store'
import type { PlayableTrack } from '../types'

const LOOKUP_TIMEOUT_MS = 4000

function isEpisode(entry: PlayableTrack | undefined): entry is PlayableTrack {
  return !!entry?.program && !entry.isRadio
}

function cachedBookmarkMs(entry: PlayableTrack): number | undefined {
  const album = queryClient.getQueryData<AlbumDetail>(queryKeys.album(entry.albumId))
  if (!album?.program || !album.tracks.some((t) => t.id === entry.id)) return undefined
  return album.bookmarks.find((b) => b.trackId === entry.id)?.positionMs ?? 0
}

function showSaved(albumId: string, saved: Bookmark): void {
  const queryKey = queryKeys.album(albumId)
  const state = queryClient.getQueryState<AlbumDetail>(queryKey)
  if (!state?.data?.program) return
  // A patch would make a stale album count as fresh, and an answer on its way may be older than this save.
  if (state.isInvalidated || state.fetchStatus !== 'idle') {
    void queryClient.invalidateQueries({ queryKey })
    return
  }
  const bookmarks = [...state.data.bookmarks.filter((b) => b.trackId !== saved.trackId), saved]
  queryClient.setQueryData<AlbumDetail>(queryKey, { ...state.data, bookmarks }, { updatedAt: state.dataUpdatedAt })
}

export class ProgramResume {
  private entry: PlayableTrack | undefined
  private ready = false
  private lookupFailed = false
  private seq = 0
  /** Null until played, paused or sought: a restored entry must not overwrite its bookmark with 0. */
  private time: number | null = null
  private timeAt = 0
  /** The `timeAt` of a position that another device's newer one kept out. */
  private outdatedAt = 0
  private lastSaveAt = 0
  private last: BookmarkAction | null = null
  private lookup: AbortController | null = null
  private readonly known = new Map<string, number>()
  private readonly writes = new Map<string, Promise<unknown>>()

  startHint(entry: PlayableTrack | undefined): number | undefined {
    if (!isEpisode(entry)) return undefined
    const ms = this.known.get(entry.id) ?? cachedBookmarkMs(entry)
    return ms === undefined ? undefined : resumeAt(ms, entry.duration)
  }

  get unread(): boolean {
    return this.lookupFailed && this.time === null
  }

  async enter(entry: PlayableTrack | undefined): Promise<number> {
    this.flush()
    this.lookup?.abort()
    const seq = ++this.seq
    this.entry = isEpisode(entry) ? entry : undefined
    this.ready = false
    this.lookupFailed = false
    this.time = null
    this.outdatedAt = 0
    this.last = null
    this.lastSaveAt = Date.now()
    const target = this.entry
    if (!target) return 0
    const ctrl = new AbortController()
    this.lookup = ctrl
    const timer = setTimeout(() => ctrl.abort(), LOOKUP_TIMEOUT_MS)
    try {
      await this.writes.get(target.id)?.catch(() => undefined)
      if (seq !== this.seq) return 0
      const bookmarks = await api.bookmarks.list([target.id], { signal: ctrl.signal })
      const saved = bookmarks.find((b) => b.trackId === target.id)
      if (seq !== this.seq) return 0
      this.known.set(target.id, saved?.positionMs ?? 0)
      this.last = saved ? { kind: 'save', positionMs: saved.positionMs } : { kind: 'clear' }
      return resumeAt(saved?.positionMs, target.duration)
    } catch {
      if (seq === this.seq) this.lookupFailed = true
      return 0
    } finally {
      clearTimeout(timer)
      if (seq === this.seq) this.ready = true
    }
  }

  tick(time: number, playing: boolean): void {
    if (!this.entry || !playing) return
    this.reach(time)
    if (saveDue(Date.now(), this.lastSaveAt)) this.save()
  }

  stopped(time: number): void {
    if (!this.entry) return
    this.reach(time)
    this.save()
  }

  finished(): void {
    if (this.entry) this.stopped(Math.max(this.time ?? 0, this.entry.duration))
  }

  flush(keepalive = false): void {
    if (this.entry) this.save(keepalive)
  }

  private reach(time: number): void {
    // Pausing a player that has stalled is no progress.
    if (time === this.time) return
    this.time = time
    this.timeAt = Date.now()
  }

  private save(keepalive = false): void {
    const entry = this.entry
    const at = this.timeAt
    if (!entry || !this.ready || this.time === null || at === this.outdatedAt || isDemo()) return
    this.lastSaveAt = Date.now()
    const action = bookmarkAction(this.time, entry.duration)
    if (sameAction(this.last, action)) return
    this.last = action
    this.known.set(entry.id, action.kind === 'save' ? action.positionMs : 0)
    const ageMs = changeAge(at, usePlayer.getState().isPlaying, this.lastSaveAt)
    const request: Promise<Bookmark | void> =
      action.kind === 'save'
        ? api.bookmarks.save(entry.id, { positionMs: action.positionMs, ageMs }, { keepalive })
        : api.bookmarks.delete(entry.id, { ageMs }, { keepalive })
    const write = request.then(
      (saved) => {
        if (keepalive) return
        void queryClient.invalidateQueries({ queryKey: queryKeys.programs })
        if (saved) showSaved(entry.albumId, saved)
        else void queryClient.invalidateQueries({ queryKey: queryKeys.album(entry.albumId) })
      },
      (error: unknown) => {
        this.known.delete(entry.id)
        const latest = this.entry === entry && this.last === action
        if (latest) this.last = null
        if (!isOutdated(error)) return
        if (latest) this.outdatedAt = at
        void queryClient.invalidateQueries({ queryKey: queryKeys.programs })
        void queryClient.invalidateQueries({ queryKey: queryKeys.album(entry.albumId) })
      },
    )
    this.writes.set(entry.id, write)
    void write.finally(() => {
      if (this.writes.get(entry.id) === write) this.writes.delete(entry.id)
    })
  }
}
