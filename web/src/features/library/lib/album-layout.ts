/** The layout this browser shows each album page in (`lib/timeline.ts`), kept in localStorage. */
import { useCallback, useSyncExternalStore } from 'react'

// The albums shown as a timeline in this browser (ids, the most recent choice last).
const STORAGE_KEY = 'rainy.library.timelineAlbums'
const MAX_ALBUMS = 500
const listeners = new Set<() => void>()
let cache: { raw: string | null; ids: ReadonlySet<string> } | null = null

function readIds(): ReadonlySet<string> {
  let raw: string | null = null
  try {
    raw = localStorage.getItem(STORAGE_KEY)
  } catch {
    // Storage unavailable: nothing is remembered.
  }
  if (cache?.raw === raw) return cache.ids
  let ids: string[] = []
  try {
    const parsed: unknown = raw ? JSON.parse(raw) : []
    if (Array.isArray(parsed)) ids = parsed.filter((id): id is string => typeof id === 'string')
  } catch {
    ids = []
  }
  cache = { raw, ids: new Set(ids) }
  return cache.ids
}

function writeIds(ids: string[]) {
  try {
    if (ids.length === 0) localStorage.removeItem(STORAGE_KEY)
    else localStorage.setItem(STORAGE_KEY, JSON.stringify(ids.slice(-MAX_ALBUMS)))
  } catch {
    // Storage unavailable or full: the choice lasts until the page reloads.
  }
  listeners.forEach((l) => l())
}

function subscribe(listener: () => void) {
  listeners.add(listener)
  const onStorage = (event: StorageEvent) => {
    if (event.key === STORAGE_KEY) listener()
  }
  window.addEventListener('storage', onStorage)
  return () => {
    listeners.delete(listener)
    window.removeEventListener('storage', onStorage)
  }
}

export type AlbumLayout = 'album' | 'timeline'

/** The layout this browser shows an album in (`album` until the user picks the timeline). */
export function useAlbumLayout(albumId: string): [AlbumLayout, (layout: AlbumLayout) => void] {
  const timeline = useSyncExternalStore(
    subscribe,
    () => readIds().has(albumId),
    () => false,
  )
  const setLayout = useCallback(
    (layout: AlbumLayout) => {
      const ids = [...readIds()].filter((id) => id !== albumId)
      if (layout === 'timeline') ids.push(albumId)
      writeIds(ids)
    },
    [albumId],
  )
  return [timeline ? 'timeline' : 'album', setLayout]
}
