import { albumPath, artistPath, playlistPath } from '../../../lib/paths.ts'

export type CollectionSource =
  | { kind: 'album'; id: string; name?: string }
  | { kind: 'artist'; id: string; name?: string }
  | { kind: 'playlist'; id: string; name?: string }
  | { kind: 'genre'; name: string }
  | { kind: 'starred' }
  | { kind: 'library' }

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
