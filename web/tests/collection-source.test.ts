// Run with `pnpm test` (node --test).
import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import { collectionPath } from '../src/features/library/lib/collection-source.ts'

describe('collectionPath', () => {
  it('plays an album, artist or playlist from its own page', () => {
    assert.equal(collectionPath({ kind: 'album', id: 'al 1' }), '/albums/al%201')
    assert.equal(collectionPath({ kind: 'artist', id: 'ar1' }), '/artists/ar1')
    assert.equal(collectionPath({ kind: 'playlist', id: 'p1' }), '/playlists/p1')
  })

  it('plays a genre, the favorites and a library shuffle from the page they were started on', () => {
    // The Songs page filtered by genre or favorites: not the genre's albums or the Favorites page.
    assert.equal(collectionPath({ kind: 'genre', name: 'Rock' }), undefined)
    assert.equal(collectionPath({ kind: 'starred' }), undefined)
    assert.equal(collectionPath({ kind: 'library' }), undefined)
  })
})
