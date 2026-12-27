// Run with `pnpm test` (node --test).
import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import { pageItem, playOrigin, playSource } from '../src/features/player/lib/play-source.ts'

const SONG = { albumId: 'a1', album: 'Album One', program: false }

describe('playOrigin', () => {
  it('is what the entry says, a suggestion otherwise, or unknown', () => {
    assert.equal(playOrigin({ origin: 'mix' }), 'mix')
    assert.equal(playOrigin({ autoAdded: true }), 'auto')
    assert.equal(playOrigin({ origin: 'user', autoAdded: true }), 'user', 'a suggestion queued again by the user')
    assert.equal(playOrigin({}), undefined)
  })
})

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

  it('passes over a page that no longer resolves', () => {
    const entry = { ...SONG, from: '/playlists/p1', fromName: 'Road trip' }
    const gone = (...paths: string[]) => (path: string) => paths.includes(path)
    // The playlist was deleted (or hidden from this user): back to the song's album.
    assert.deepEqual(playSource(entry, gone('/playlists/p1')), { path: '/albums/a1', name: 'Album One', kind: 'album' })
    // The album is gone too: nowhere to go.
    assert.equal(playSource(entry, gone('/playlists/p1', '/albums/a1')), null)
    assert.equal(playSource({ ...SONG, from: '/albums/a1' }, gone('/albums/a1')), null)
  })

  it('knows which pages show an item that can disappear', () => {
    assert.deepEqual(pageItem('/playlists/p%201'), { kind: 'playlist', id: 'p 1' })
    assert.deepEqual(pageItem('/albums/a1?x=1'), { kind: 'album', id: 'a1' })
    assert.deepEqual(pageItem('/radio/programs/show'), { kind: 'album', id: 'show' })
    assert.deepEqual(pageItem('/artists/ar1/'), { kind: 'artist', id: 'ar1' })
    for (const path of ['/', '/daily', '/albums', '/search?q=x', '/albums/a1/extra', '/playlists/%E0']) {
      assert.equal(pageItem(path), null, path)
    }
  })

  it('has nowhere to go for radio or a song without an album', () => {
    assert.equal(playSource({ isRadio: true, albumId: '', album: '', program: false }), null)
    assert.equal(playSource({ albumId: '', album: '', program: false }), null)
  })
})
