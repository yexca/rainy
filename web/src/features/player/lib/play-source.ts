/**
 * Where a queue entry was played from (docs/architecture/contract.md §9.4). Its page: its `from` page, else
 * its album's. The "Playing from" link at the top of Now Playing and a double-click on its artwork
 * (floating window, full-screen stage) go there. And its origin, which the player reports with a
 * completed play: whether the user or Rainy chose the song.
 */
// Relative with the extension so `node --test` resolves it (web/tests/play-source.test.ts).
import { albumPath } from '../../../lib/paths.ts'
import type { PlayOrigin } from '../../../lib/api/types.ts'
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

/**
 * How `entry` got into the queue. `undefined` when that isn't known: queues restored from the
 * server or from track ids alone don't say, nor do those saved before entries had an origin,
 * apart from suggestions.
 */
export function playOrigin(entry: Pick<PlayableTrack, 'origin' | 'autoAdded'>): PlayOrigin | undefined {
  return entry.origin ?? (entry.autoAdded ? 'auto' : undefined)
}

/** Whether `path` is an in-app path (not a protocol-relative URL). */
function isInAppPath(path: unknown): path is string {
  return typeof path === 'string' && path.startsWith('/') && !path.startsWith('//') && !path.startsWith('/\\')
}

/**
 * The album (or program), artist or playlist an in-app page shows: the pages that stop resolving
 * when the item is deleted or the user loses access to it. `null` for any other page.
 */
export function pageItem(path: string): { kind: 'album' | 'artist' | 'playlist'; id: string } | null {
  const match = /^\/(albums|radio\/programs|artists|playlists)\/([^/?#]+)\/?(?:[?#].*)?$/.exec(path)
  if (!match) return null
  let id: string
  try {
    id = decodeURIComponent(match[2])
  } catch {
    return null
  }
  return { kind: match[1] === 'artists' ? 'artist' : match[1] === 'playlists' ? 'playlist' : 'album', id }
}

/**
 * The page `entry` was played from: its `from` (restored queues may carry anything), else its
 * album's; `null` for a live radio entry without `from` or a song without an album. A page known
 * to be `missing` (it no longer resolves) is passed over: a missing `from` falls back to the
 * album, and a missing album leaves nowhere to go.
 */
export function playSource(
  entry: Pick<PlayableTrack, 'from' | 'fromName' | 'isRadio' | 'albumId' | 'album' | 'program'>,
  missing: (path: string) => boolean = () => false,
): PlaySource | null {
  if (isInAppPath(entry.from) && !missing(entry.from)) {
    const url = new URL(entry.from, 'http://rainy.invalid')
    const name = typeof entry.fromName === 'string' && entry.fromName.trim() ? entry.fromName : null
    if (url.pathname === '/') return { path: entry.from, name, kind: 'home' }
    const query = url.pathname === '/search' ? url.searchParams.get('q')?.trim() : undefined
    if (query) return { path: entry.from, name, kind: 'search', query }
    return { path: entry.from, name, kind: 'page' }
  }
  if (entry.isRadio || !entry.albumId) return null
  const path = albumPath({ id: entry.albumId, program: entry.program })
  if (missing(path)) return null
  return { path, name: entry.album || null, kind: 'album' }
}
