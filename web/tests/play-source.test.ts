// Run with `pnpm test` (node --test).
import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import { playSource } from '../src/features/player/lib/play-source.ts'

const SONG = { albumId: 'a1', album: 'Album One', program: false }

describe('playSource', () => {
  it('goes back to the page the entry was played from, with its name', () => {
    assert.deepEqual(playSource({ ...SONG, from: '/playlists/p1', fromName: 'Road trip' }), {
      path: '/playlists/p1',
      name: 'Road trip',
      kind: 'page',
    })
    assert.deepEqual(playSource({ ...SONG, from: '/daily' }), { path: '/daily', name: null, kind: 'page' })
    assert.deepEqual(playSource({ from: '/radio', fromName: 'Radio', isRadio: true, albumId: '', album: '', program: false }), {
      path: '/radio',
      name: 'Radio',
      kind: 'page',
    })
  })

  it('leaves naming Home and a search to where it is shown', () => {
    assert.equal(playSource({ ...SONG, from: '/', fromName: 'Good evening' })?.kind, 'home')
    assert.deepEqual(playSource({ ...SONG, from: '/search?q=rain%20song', fromName: 'Search' }), {
      path: '/search?q=rain%20song',
      name: 'Search',
      kind: 'search',
      query: 'rain song',
    })
    assert.equal(playSource({ ...SONG, from: '/search' })?.kind, 'page')
  })

  it("falls back to the song's album page", () => {
    assert.deepEqual(playSource({ albumId: 'a 1', album: 'Album One', program: false }), {
      path: '/albums/a%201',
      name: 'Album One',
      kind: 'album',
    })
    assert.equal(playSource({ albumId: 'show', album: 'Show', program: true })?.path, '/radio/programs/show')
  })

  it('ignores a restored from that is not an in-app path', () => {
    for (const from of ['https://example.com/', '//example.com/x', '/\\example.com', 'albums/a1', 42]) {
      assert.equal(playSource({ ...SONG, from: from as string })?.path, '/albums/a1')
    }
  })

  it('has nowhere to go for radio or a song without an album', () => {
    assert.equal(playSource({ isRadio: true, albumId: '', album: '', program: false }), null)
    assert.equal(playSource({ albumId: '', album: '', program: false }), null)
  })
})
