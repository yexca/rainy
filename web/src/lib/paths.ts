/** Route builders shared across features (docs/architecture/contract.md §9.1). */

/**
 * The page of an album: `/radio/programs/:id` for a program show, else `/albums/:id`. Whether
 * an album is a program follows the program folders, so the album page redirects a link that
 * guessed wrong (a track's `program` only hints at its album's).
 */
export function albumPath(album: { id: string; program: boolean }): string {
  const id = encodeURIComponent(album.id)
  return album.program ? `/radio/programs/${id}` : `/albums/${id}`
}

/** Whether `pathname` is album `id`'s page, as an album or as a program. */
export function isAlbumPath(pathname: string, id: string): boolean {
  return pathname === albumPath({ id, program: false }) || pathname === albumPath({ id, program: true })
}

export const artistPath = (id: string) => `/artists/${encodeURIComponent(id)}`
export const playlistPath = (id: string) => `/playlists/${encodeURIComponent(id)}`
