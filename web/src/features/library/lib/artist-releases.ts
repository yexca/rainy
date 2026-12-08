/**
 * Pure helpers for an artist page's releases filter. Kept free of path aliases so `node --test`
 * imports it directly.
 */

/**
 * Filters in display order: everything, the artist's own albums, the albums of its groups, guest
 * appearances, compilations.
 */
export const RELEASE_FILTERS = ['all', 'albums', 'groups', 'appearsOn', 'compilations'] as const
export type ReleaseFilter = (typeof RELEASE_FILTERS)[number]

/** Where a release comes from: the artist's own albums, one of its groups' albums, or another artist's album. */
export type ReleaseSource = 'own' | 'group' | 'appearsOn'

export interface ReleaseAlbum {
  id: string
  name: string
  year: number
  /** `YYYY-MM` or `YYYY-MM-DD` in `year`, or `''`. */
  releaseDate: string
  compilation: boolean
}

export interface Release<T extends ReleaseAlbum> {
  album: T
  source: ReleaseSource
}

export interface ArtistReleases<T extends ReleaseAlbum> {
  /** Every release, newest first. */
  all: Release<T>[]
  /** Non-empty filters in display order; `all` only when two other filters have releases. */
  filters: ReleaseFilter[]
}

/** Newest year first; within a year the latest release date first and undated releases last, then by name. */
const newestFirst = (a: ReleaseAlbum, b: ReleaseAlbum) =>
  b.year - a.year ||
  Number(!a.releaseDate) - Number(!b.releaseDate) ||
  (a.releaseDate === b.releaseDate ? 0 : a.releaseDate < b.releaseDate ? 1 : -1) ||
  a.name.localeCompare(b.name)

/**
 * Splits an artist's releases into their own albums, the albums of the groups they are a member
 * of, the albums of others they appear on, and the compilations they appear on. Own and group
 * albums stay under their filter even when tagged as compilations, such as a best-of.
 */
export function artistReleases<T extends ReleaseAlbum>(
  albums: readonly T[],
  appearsOn: readonly T[],
  groupAlbums: readonly T[] = [],
): ArtistReleases<T> {
  const all: Release<T>[] = [
    ...albums.map((album) => ({ album, source: 'own' as const })),
    ...groupAlbums.map((album) => ({ album, source: 'group' as const })),
    ...appearsOn.map((album) => ({ album, source: 'appearsOn' as const })),
  ].sort((a, b) => newestFirst(a.album, b.album))
  const counts: Record<Exclude<ReleaseFilter, 'all'>, number> = {
    albums: albums.length,
    groups: groupAlbums.length,
    appearsOn: appearsOn.filter((album) => !album.compilation).length,
    compilations: appearsOn.filter((album) => album.compilation).length,
  }
  const kinds = RELEASE_FILTERS.filter((filter) => filter !== 'all' && counts[filter] > 0)
  return { all, filters: kinds.length > 1 ? ['all', ...kinds] : kinds }
}

/** Whether a release belongs under `filter`. */
export function matchesRelease(filter: ReleaseFilter, release: Release<ReleaseAlbum>): boolean {
  switch (filter) {
    case 'all':
      return true
    case 'albums':
      return release.source === 'own'
    case 'groups':
      return release.source === 'group'
    case 'appearsOn':
      return release.source === 'appearsOn' && !release.album.compilation
    case 'compilations':
      return release.source === 'appearsOn' && release.album.compilation
  }
}

/**
 * Active filter: `selected` while it has releases, else the artist's own albums, else the first
 * non-empty filter. `null` when the artist has no releases.
 */
export function resolveReleaseFilter(selected: string | null, available: readonly ReleaseFilter[]): ReleaseFilter | null {
  if (available.length === 0) return null
  const wanted = available.find((filter) => filter === selected)
  if (wanted) return wanted
  return available.includes('albums') ? 'albums' : available.find((filter) => filter !== 'all')!
}
