/** The layout this browser shows each album page in (`lib/timeline.ts`), kept in localStorage. */
import { useCallback, useSyncExternalStore } from 'react'

import { STORAGE_KEY, timelineAlbumStore, type AlbumLayout } from './timeline-albums'

export type { AlbumLayout }

const store = timelineAlbumStore(() => {
  try {
    return localStorage
  } catch {
    return null
  }
})

function subscribe(listener: () => void) {
  const unsubscribe = store.subscribe(listener)
  const onStorage = (event: StorageEvent) => {
    if (event.key === STORAGE_KEY) store.reload()
  }
  window.addEventListener('storage', onStorage)
  return () => {
    unsubscribe()
    window.removeEventListener('storage', onStorage)
  }
}

/** The layout this browser shows an album in (`album` until the user picks the timeline). */
export function useAlbumLayout(albumId: string): [AlbumLayout, (layout: AlbumLayout) => void] {
  const timeline = useSyncExternalStore(
    subscribe,
    () => store.has(albumId),
    () => false,
  )
  const setLayout = useCallback((layout: AlbumLayout) => store.set(albumId, layout), [albumId])
  return [timeline ? 'timeline' : 'album', setLayout]
}
