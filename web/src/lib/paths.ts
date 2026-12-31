export function albumPath(album: { id: string; program: boolean }): string {
  const id = encodeURIComponent(album.id)
  return album.program ? `/radio/programs/${id}` : `/albums/${id}`
}

export function isAlbumPath(pathname: string, id: string): boolean {
  return pathname === albumPath({ id, program: false }) || pathname === albumPath({ id, program: true })
}

export const artistPath = (id: string) => `/artists/${encodeURIComponent(id)}`
export const playlistPath = (id: string) => `/playlists/${encodeURIComponent(id)}`
