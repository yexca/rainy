import { api } from '@/lib/api/endpoints'
import { isDemo } from '@/lib/demo'
import type { Bookmark } from '@/lib/api/types'
import { queryClient } from '@/lib/query-client'
import { queryKeys } from '@/lib/query-keys'

import { bookmarkAction, resumeAt, sameAction, saveDue, type BookmarkAction } from '../lib/program-resume'
import type { PlayableTrack } from '../types'

const LOOKUP_TIMEOUT_MS = 4000

function isEpisode(entry: PlayableTrack | undefined): entry is PlayableTrack {
  return !!entry?.program && !entry.isRadio
}

function cachedBookmarkMs(trackId: string): number | undefined {
  let found: number | undefined
  let updatedAt = -1
  for (const query of queryClient.getQueryCache().findAll({ queryKey: queryKeys.bookmarks })) {
    const ids = query.queryKey[1]
    const data = query.state.data as Bookmark[] | undefined
    if (!data || !Array.isArray(ids) || !ids.includes(trackId) || query.state.dataUpdatedAt <= updatedAt) continue
    updatedAt = query.state.dataUpdatedAt
    found = data.find((b) => b.trackId === trackId)?.positionMs ?? 0
  }
  return found
}

export class ProgramResume {
  private entry: PlayableTrack | undefined
  private ready = false
  private lookupFailed = false
  private seq = 0
  /** Null until played, paused or sought: a restored entry must not overwrite its bookmark with 0. */
  private time: number | null = null
  private lastSaveAt = 0
  private last: BookmarkAction | null = null
  private lookup: AbortController | null = null
  private readonly known = new Map<string, number>()
  private readonly writes = new Map<string, Promise<unknown>>()

  startHint(entry: PlayableTrack | undefined): number | undefined {
    if (!isEpisode(entry)) return undefined
    const ms = this.known.get(entry.id) ?? cachedBookmarkMs(entry.id)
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
    this.time = time
    if (saveDue(Date.now(), this.lastSaveAt)) this.save()
  }

  stopped(time: number): void {
    if (!this.entry) return
    this.time = time
    this.save()
  }

  finished(): void {
    if (this.entry) this.stopped(Math.max(this.time ?? 0, this.entry.duration))
  }

  flush(keepalive = false): void {
    if (this.entry) this.save(keepalive)
  }

  private save(keepalive = false): void {
    const entry = this.entry
    if (!entry || !this.ready || this.time === null || isDemo()) return
    this.lastSaveAt = Date.now()
    const action = bookmarkAction(this.time, entry.duration)
    if (sameAction(this.last, action)) return
    this.last = action
    this.known.set(entry.id, action.kind === 'save' ? action.positionMs : 0)
    const request =
      action.kind === 'save'
        ? api.bookmarks.save(entry.id, action.positionMs, { keepalive })
        : api.bookmarks.delete(entry.id, { keepalive })
    const write = request.then(
      () => {
        if (keepalive) return
        void queryClient.invalidateQueries({ queryKey: queryKeys.bookmarks })
        void queryClient.invalidateQueries({ queryKey: queryKeys.programs })
        if (action.kind === 'clear') void queryClient.invalidateQueries({ queryKey: queryKeys.album(entry.albumId) })
      },
      () => {
        this.known.delete(entry.id)
        if (this.entry === entry && this.last === action) this.last = null
      },
    )
    this.writes.set(entry.id, write)
    void write.finally(() => {
      if (this.writes.get(entry.id) === write) this.writes.delete(entry.id)
    })
  }
}
