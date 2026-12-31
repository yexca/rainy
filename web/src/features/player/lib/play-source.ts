import { albumPath } from '../../../lib/paths.ts'
import type { PlayOrigin } from '../../../lib/api/types.ts'
import type { PlayableTrack } from '../types.ts'

export interface PlaySource {
  path: string
  name: string | null
  kind: 'home' | 'search' | 'page' | 'album'
  query?: string
}

export function playOrigin(entry: Pick<PlayableTrack, 'origin' | 'autoAdded'>): PlayOrigin | undefined {
  return entry.origin ?? (entry.autoAdded ? 'auto' : undefined)
}

/** Browsers take `//host` and `/\host` for another site. */
function isInAppPath(path: unknown): path is string {
  return typeof path === 'string' && path.startsWith('/') && !path.startsWith('//') && !path.startsWith('/\\')
}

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
