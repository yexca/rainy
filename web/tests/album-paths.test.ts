// Run with `pnpm test` (node --test).
import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import { albumPath, isAlbumPath } from '../src/lib/paths.ts'

describe('albumPath', () => {
  it('files program shows under Radio and other albums under Albums', () => {
    assert.equal(albumPath({ id: 'al-1', program: false }), '/albums/al-1')
    assert.equal(albumPath({ id: 'al-1', program: true }), '/radio/programs/al-1')
  })

  it('encodes the id as one path segment', () => {
    assert.equal(albumPath({ id: 'a/b?c', program: false }), '/albums/a%2Fb%3Fc')
  })
})

describe('isAlbumPath', () => {
  it('matches the album page under either route', () => {
    assert.ok(isAlbumPath('/albums/al-1', 'al-1'))
    assert.ok(isAlbumPath('/radio/programs/al-1', 'al-1'))
    assert.ok(!isAlbumPath('/albums/al-2', 'al-1'))
    assert.ok(!isAlbumPath('/radio', 'al-1'))
  })
})
