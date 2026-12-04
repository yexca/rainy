/**
 * The collections `usePlayCollection` (`play.ts`) plays and the page each is played from. Pure,
 * so it can be unit-tested (web/tests/collection-source.test.ts).
 */
import { albumPath, artistPath, playlistPath } from '../../../lib/paths.ts'

/** A collection to play; `name` is what Now Playing calls it ("Playing from"). */
export type CollectionSource =
  | { kind: 'album'; id: string; name?: string }
  | { kind: 'artist'; id: string; name?: string }
  | { kind: 'playlist'; id: string; name?: string }
  | { kind: 'genre'; name: string }
  | { kind: 'starred' }
  | { kind: 'library' }

/**
 * The page a collection's songs are played from (the queue entries' `from`): its own page, or
 * `undefined` for the page it was started on, with that page's title — a genre's or the
 * favorites' songs and a library shuffle are played from a filtered or plain Songs page, whose
 * address holds the filter.
 */
export function collectionPath(source: CollectionSource): string | undefined {
  switch (source.kind) {
    case 'album':
      return albumPath({ id: source.id, program: false })
    case 'artist':
      return artistPath(source.id)
    case 'playlist':
      return playlistPath(source.id)
    case 'genre':
    case 'starred':
    case 'library':
      return undefined
  }
}
