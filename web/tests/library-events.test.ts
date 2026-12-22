// Run with `pnpm test` (node --test).
import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import { LIBRARY_QUERY_ROOTS, libraryEventAffects, queryKeys } from '../src/lib/query-keys.ts'

/** Queries a page may have mounted when a `library` event arrives. */
const KEYS = {
  home: queryKeys.home,
  albumList: ['albums', 'list', { sort: 'random', seed: 7 }, 'infinite'],
  album: queryKeys.album('al1'),
  artistList: ['artists', 'list', {}, 'infinite'],
  artistIndex: ['artists', 'index', {}],
  artist: queryKeys.artist('ar1'),
  tracks: ['tracks', 'list', {}, 'infinite'],
  manageTable: ['tracks', 'manage', {}, 0],
  genres: queryKeys.genres,
  search: [...queryKeys.search('x'), 6, 12, 30],
  playlist: queryKeys.playlist('pl1'),
  history: ['listening', 'history', 0, 1],
  lyrics: queryKeys.lyrics('tr1'),
  segments: queryKeys.segments('tr1'),
  bookmarks: ['bookmarks', ['tr1']],
  folders: ['manage', 'folders', 1, ''],
  libraries: ['admin', 'libraries'],
} as const

type Name = keyof typeof KEYS
const names = Object.keys(KEYS) as Name[]
const refreshed = (reason: string | undefined) => names.filter((name) => libraryEventAffects(reason, KEYS[name]))
const without = (...left: Name[]) => names.filter((name) => !left.includes(name))

describe('libraryEventAffects', () => {
  it('refreshes every library query when the library changed, for an unknown reason and after a reconnect', () => {
    for (const reason of ['scan', 'rescan', 'tags', 'tag_rebuild', 'encoding', 'rename', 'delete', 'restore', 'purge',
      'upload', 'download', 'relink', 'libraries', 'from-a-newer-server', '', undefined]) {
      assert.deepEqual(refreshed(reason), names, String(reason))
      for (const root of LIBRARY_QUERY_ROOTS) assert.ok(libraryEventAffects(reason, [root]), `${reason} ${root}`)
    }
  })

  it('refreshes only what is read from disk, and scan times, after a scan without changes', () => {
    assert.deepEqual(refreshed('scan_unchanged'), ['lyrics', 'folders', 'libraries'])
  })

  it('leaves lists without tracks alone when one track gets lyrics or segments', () => {
    const expected = without('home', 'albumList', 'artistList', 'artistIndex', 'genres', 'bookmarks')
    assert.deepEqual(refreshed('lyrics'), expected)
    assert.deepEqual(refreshed('segments'), expected)
  })

  it('refreshes every list after cover, program and artist name changes', () => {
    assert.deepEqual(refreshed('cover'), without('genres', 'lyrics', 'segments', 'bookmarks'))
    assert.deepEqual(refreshed('programs'), without('genres', 'lyrics', 'segments', 'bookmarks'))
    // Merged artists can merge albums, which the genre counts include.
    assert.deepEqual(refreshed('artists'), without('lyrics', 'segments', 'bookmarks'))
  })

  it('never refreshes queries outside the library, such as the random song picks', () => {
    for (const key of [['random', 'picks'], ['auth'], ['queue'], ['radios'], ['online-search', 'x', 'y']]) {
      for (const reason of ['tags', 'scan_unchanged', undefined]) assert.equal(libraryEventAffects(reason, key), false)
    }
  })
})
