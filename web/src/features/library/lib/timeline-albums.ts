/** The albums this browser shows as a timeline (`album-layout.ts`). */

// The albums shown as a timeline in this browser (ids, the most recent choice last).
export const STORAGE_KEY = 'rainy.library.timelineAlbums'
const MAX_ALBUMS = 500

export type AlbumLayout = 'album' | 'timeline'

type LayoutStorage = Pick<Storage, 'getItem' | 'setItem' | 'removeItem'>

/**
 * The albums shown as a timeline, held in memory and saved to `storage()` when it can be. The
 * memory is the truth for this page, so a choice works even when storage is unavailable or full
 * (it then lasts until the page reloads); `reload` reads storage again after another tab wrote it.
 * Pure, so it can be unit-tested (web/tests/timeline-albums.test.ts): it uses no browser API.
 */
export function timelineAlbumStore(storage: () => LayoutStorage | null) {
  const listeners = new Set<() => void>()
  let ids: ReadonlySet<string> | null = null

  function load(): ReadonlySet<string> {
    try {
      const raw = storage()?.getItem(STORAGE_KEY)
      const parsed: unknown = raw ? JSON.parse(raw) : []
      if (Array.isArray(parsed)) return new Set(parsed.filter((id): id is string => typeof id === 'string'))
    } catch {
      // Storage unavailable or unreadable: nothing is remembered.
    }
    return new Set()
  }

  const current = () => (ids ??= load())
  const notify = () => listeners.forEach((l) => l())

  return {
    has: (albumId: string) => current().has(albumId),
    set(albumId: string, layout: AlbumLayout) {
      const next = [...current()].filter((id) => id !== albumId)
      if (layout === 'timeline') next.push(albumId)
      const kept = next.slice(-MAX_ALBUMS)
      ids = new Set(kept)
      try {
        const s = storage()
        if (kept.length === 0) s?.removeItem(STORAGE_KEY)
        else s?.setItem(STORAGE_KEY, JSON.stringify(kept))
      } catch {
        // Storage unavailable or full: the choice lasts until the page reloads.
      }
      notify()
    },
    reload() {
      ids = null
      notify()
    },
    subscribe(listener: () => void) {
      listeners.add(listener)
      return () => {
        listeners.delete(listener)
      }
    },
  }
}
