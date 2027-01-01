export const queryKeys = {
  auth: ['auth'] as const,
  sessions: ['sessions'] as const,
  preferences: ['preferences'] as const,
  playlists: ['playlists'] as const,
  playlist: (id: string) => ['playlists', id] as const,
  home: ['home'] as const,
  albums: ['albums'] as const,
  album: (id: string) => ['albums', id] as const,
  artists: ['artists'] as const,
  artist: (id: string) => ['artists', id] as const,
  tracks: ['tracks'] as const,
  track: (id: string) => ['tracks', id] as const,
  genres: ['genres'] as const,
  search: (q: string) => ['search', q] as const,
  starred: ['starred'] as const,
  random: ['random'] as const,
  picks: ['random', 'picks'] as const,
  recentTracks: ['recent-tracks'] as const,
  lyrics: (trackId: string) => ['lyrics', trackId] as const,
  segments: (trackId: string) => ['segments', trackId] as const,
  radios: ['radios'] as const,
  programs: ['programs'] as const,
  queue: ['queue'] as const,
  listening: ['listening'] as const,
  recommend: ['recommend'] as const,
  scrobbling: ['scrobbling'] as const,
  manage: ['manage'] as const,
  manageLibraries: ['manage', 'libraries'] as const,
  managePlacement: ['manage', 'placement'] as const,
  manageStagingCount: ['manage', 'staging', 'count'] as const,
  admin: ['admin'] as const,
} as const

export const LIBRARY_QUERY_ROOTS: ReadonlySet<string> = new Set([
  'home',
  'albums',
  'artists',
  'tracks',
  'genres',
  'search',
  'starred',
  'recent-tracks',
  'listening',
  'recommend',
  'programs',
  'playlists',
  'lyrics',
  'segments',
  'manage',
  'admin',
])

const DISK_ROOTS: ReadonlySet<string> = new Set(['lyrics', 'manage', 'admin'])
const PER_TRACK_ROOTS: ReadonlySet<string> = new Set(['lyrics', 'segments'])
const TRACKLESS_ROOTS: ReadonlySet<string> = new Set(['home', 'genres', 'programs'])

function isTracklessList(key: readonly unknown[]): boolean {
  return (key[0] === 'albums' || key[0] === 'artists') && (key[1] === 'list' || key[1] === 'index' || key[1] === 'picker')
}

// `reason` is the one of `events.Library` in Go.
export function libraryEventAffects(reason: string | undefined, key: readonly unknown[]): boolean {
  const root = String(key[0])
  if (!LIBRARY_QUERY_ROOTS.has(root)) return false
  switch (reason) {
    case 'scan_unchanged':
      return DISK_ROOTS.has(root)
    case 'lyrics':
    case 'segments':
      return !TRACKLESS_ROOTS.has(root) && !isTracklessList(key)
    case 'cover':
    case 'programs':
      return !PER_TRACK_ROOTS.has(root) && root !== 'genres'
    case 'artists':
      return !PER_TRACK_ROOTS.has(root)
    default:
      return true
  }
}
