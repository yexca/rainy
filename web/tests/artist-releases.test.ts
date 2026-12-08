// Run with `pnpm test` (node --test).
import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import { artistReleases, matchesRelease, resolveReleaseFilter } from '../src/features/library/lib/artist-releases.ts'

const album = (id: string, year: number, compilation = false, releaseDate = '') => ({
  id,
  name: id,
  year,
  releaseDate,
  compilation,
})

describe('artistReleases', () => {
  const own = [album('debut', 2010), album('best-of', 2020, true)]
  const appearsOn = [album('guest', 2015), album('various', 2018, true)]

  it('lists every release newest first and files each under one filter', () => {
    const { all, filters } = artistReleases(own, appearsOn)
    assert.deepEqual(
      all.map((r) => r.album.id),
      ['best-of', 'various', 'guest', 'debut'],
    )
    assert.deepEqual(filters, ['all', 'albums', 'appearsOn', 'compilations'])
    const ids = (filter: (typeof filters)[number]) => all.filter((r) => matchesRelease(filter, r)).map((r) => r.album.id)
    // The artist's own best-of stays with their albums; a various-artists compilation does not.
    assert.deepEqual(ids('albums'), ['best-of', 'debut'])
    assert.deepEqual(ids('appearsOn'), ['guest'])
    assert.deepEqual(ids('compilations'), ['various'])
  })

  it('orders releases of one year by release date, latest first and undated last', () => {
    const { all } = artistReleases(
      [album('spring', 2023, false, '2023-05-04'), album('undated', 2023), album('autumn', 2023, false, '2023-10-29')],
      [album('summer', 2023, false, '2023-08'), album('older', 2022, false, '2022-12-31')],
    )
    assert.deepEqual(
      all.map((r) => r.album.id),
      ['autumn', 'summer', 'spring', 'undated', 'older'],
    )
  })

  it('files the albums of the artist’s groups under their own filter, after its own albums', () => {
    const groupAlbums = [album('band-debut', 2012), album('band-best-of', 2016, true)]
    const { all, filters } = artistReleases(own, appearsOn, groupAlbums)
    assert.deepEqual(filters, ['all', 'albums', 'groups', 'appearsOn', 'compilations'])
    assert.deepEqual(
      all.map((r) => r.album.id),
      ['best-of', 'various', 'band-best-of', 'guest', 'band-debut', 'debut'],
    )
    // A group's best-of stays with the group, not with the compilations.
    assert.deepEqual(
      all.filter((r) => matchesRelease('groups', r)).map((r) => r.album.id),
      ['band-best-of', 'band-debut'],
    )
    assert.deepEqual(
      all.filter((r) => matchesRelease('compilations', r)).map((r) => r.album.id),
      ['various'],
    )
    assert.equal(resolveReleaseFilter(null, artistReleases([], [], groupAlbums).filters), 'groups')
  })

  it('offers no filters when the releases are all of one kind', () => {
    assert.deepEqual(artistReleases(own, []).filters, ['albums'])
    assert.deepEqual(artistReleases([], [album('guest', 2015)]).filters, ['appearsOn'])
    assert.deepEqual(artistReleases([], [], [album('band', 2015)]).filters, ['groups'])
    assert.deepEqual(artistReleases([], []).filters, [])
  })
})

describe('resolveReleaseFilter', () => {
  it('opens on the artist’s own albums, else the first kind they have', () => {
    assert.equal(resolveReleaseFilter(null, ['all', 'albums', 'appearsOn']), 'albums')
    assert.equal(resolveReleaseFilter(null, ['all', 'appearsOn', 'compilations']), 'appearsOn')
    assert.equal(resolveReleaseFilter(null, []), null)
  })

  it('keeps a chosen filter while it has releases and ignores unknown ones', () => {
    assert.equal(resolveReleaseFilter('all', ['all', 'albums', 'appearsOn']), 'all')
    assert.equal(resolveReleaseFilter('compilations', ['all', 'albums', 'appearsOn']), 'albums')
    assert.equal(resolveReleaseFilter('bogus', ['albums']), 'albums')
  })
})
