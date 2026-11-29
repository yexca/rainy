import type { ArtistRef } from '../../../lib/api/types.ts'

export type ArtistPart = { text: string; artist?: ArtistRef }

/**
 * Splits `display` into its artists' names and the text between them, in order. Null when
 * a name is not found, so a display string that names someone else (a song inside a file)
 * keeps one link.
 */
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
