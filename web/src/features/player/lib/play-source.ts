/**
 * Where a queue entry was played from (docs/architecture/contract.md §9.4): its `from` page, else
 * its album's. The "Playing from" link at the top of Now Playing and a double-click on its artwork
 * (floating window, full-screen stage) go there.
 */
// Relative with the extension so `node --test` resolves it (web/tests/play-source.test.ts).
import { albumPath } from '../../../lib/paths.ts'
import type { PlayableTrack } from '../types.ts'

export interface PlaySource {
  /** In-app path. */
  path: string
  /**
   * What to call it, when known: the page's name when the entry was played, or the album's.
   * `home` and `search` pages are named where shown (`kind`), in the current language.
   */
  name: string | null
  kind: 'home' | 'search' | 'page' | 'album'
  /** The search, for `kind: 'search'`. */
  query?: string
}

/** Whether `path` is an in-app path (not a protocol-relative URL). */
function isInAppPath(path: unknown): path is string {
  return typeof path === 'string' && path.startsWith('/') && !path.startsWith('//') && !path.startsWith('/\\')
}

/**
 * The page `entry` was played from: its `from` (restored queues may carry anything), else its
 * album's; `null` for a live radio entry without `from` or a song without an album.
 */
export function playSource(
  entry: Pick<PlayableTrack, 'from' | 'fromName' | 'isRadio' | 'albumId' | 'album' | 'program'>,
): PlaySource | null {
  if (isInAppPath(entry.from)) {
    const url = new URL(entry.from, 'http://rainy.invalid')
    const name = typeof entry.fromName === 'string' && entry.fromName.trim() ? entry.fromName : null
    if (url.pathname === '/') return { path: entry.from, name, kind: 'home' }
    const query = url.pathname === '/search' ? url.searchParams.get('q')?.trim() : undefined
    if (query) return { path: entry.from, name, kind: 'search', query }
    return { path: entry.from, name, kind: 'page' }
  }
  if (entry.isRadio || !entry.albumId) return null
  return { path: albumPath({ id: entry.albumId, program: entry.program }), name: entry.album || null, kind: 'album' }
}
