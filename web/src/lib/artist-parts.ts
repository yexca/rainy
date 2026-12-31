import type { ArtistRef } from './api/types.ts'

export type ArtistPart = { text: string; artist?: ArtistRef }

export function artistParts(display: string, artists: ArtistRef[]): ArtistPart[] | null {
  const parts: ArtistPart[] = []
  let at = 0
  for (const artist of artists) {
    const i = artist.name ? display.indexOf(artist.name, at) : -1
    if (i < 0) return null
    if (i > at) parts.push({ text: display.slice(at, i) })
    parts.push({ text: artist.name, artist })
    at = i + artist.name.length
  }
  if (at < display.length) parts.push({ text: display.slice(at) })
  return parts
}
