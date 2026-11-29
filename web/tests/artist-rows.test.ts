// Run with `pnpm test` (node --test).
import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import {
  artistRange,
  buildArtistRows,
  indexSections,
  pagesForRange,
} from '../src/features/library/lib/artist-rows.ts'

const PAGE = 200
// A synthetic library of 5000 artists, as GET /api/artists/index returns it.
const index = [
  { key: '#', count: 3, offset: 0 },
  { key: 'A', count: 5, offset: 3 },
  { key: 'M', count: 4792, offset: 8 },
  { key: 'Z', count: 200, offset: 4800 },
]

describe('artist rows from the A–Z index', () => {
  it('lays out every letter header and grid row before any artist is loaded', () => {
    const { rows, letterRows } = buildArtistRows(indexSections(index, true), 4, false)
    assert.deepEqual([...letterRows.keys()], ['#', 'A', 'M', 'Z'])
    assert.deepEqual(rows.slice(0, 5), [
      { type: 'header', letter: '#' },
      { type: 'cards', start: 0, end: 3 },
      { type: 'header', letter: 'A' },
      { type: 'cards', start: 3, end: 7 },
      { type: 'cards', start: 7, end: 8 },
    ])
    // Each letter starts a new grid row; the Z section holds 200 / 4 rows.
    assert.deepEqual(rows[letterRows.get('Z')! + 1], { type: 'cards', start: 4800, end: 4804 })
    assert.equal(rows.length - letterRows.get('Z')! - 1, 50)
  })

  it('jumps to a letter by loading only the pages at its offset', () => {
    const { rows, letterRows } = buildArtistRows(indexSections(index, true), 4, false)
    const header = letterRows.get('Z')!
    // The rows in view after scrolling to the Z header.
    const range = artistRange(rows, header, header + 8)
    assert.deepEqual(range, [4800, 4831])
    const pages = pagesForRange(range![0], range![1], PAGE, 5000)
    assert.deepEqual(pages, [23, 24])
    assert.ok(pages.every((p) => p * PAGE >= 4600), 'nothing before the letter loads')
  })

  it('lists one artist per row on phones, marking the end of each letter', () => {
    const { rows, letterRows } = buildArtistRows(indexSections(index.slice(0, 2), true), 1, true)
    assert.equal(letterRows.get('A'), 4)
    assert.deepEqual(rows.slice(3, 6), [
      { type: 'item', index: 2, last: true },
      { type: 'header', letter: 'A' },
      { type: 'item', index: 3, last: false },
    ])
    assert.deepEqual(rows.at(-1), { type: 'item', index: 7, last: true })
  })

  it('keeps the index order, so a descending list starts at Z', () => {
    const desc = [
      { key: 'Z', count: 2, offset: 0 },
      { key: 'B', count: 1, offset: 2 },
    ]
    const { rows, letterRows } = buildArtistRows(indexSections(desc, true), 3, false)
    assert.deepEqual([...letterRows.entries()], [['Z', 0], ['B', 2]])
    assert.deepEqual(rows[3], { type: 'cards', start: 2, end: 3 })
  })

  it('draws a small desktop library as one grid without headers', () => {
    const sections = indexSections(index.slice(0, 2), false)
    assert.deepEqual(sections, [{ letter: null, start: 0, count: 8 }])
    const { rows, letterRows } = buildArtistRows(sections, 4, false)
    assert.equal(letterRows.size, 0)
    assert.deepEqual(rows, [
      { type: 'cards', start: 0, end: 4 },
      { type: 'cards', start: 4, end: 8 },
    ])
    assert.deepEqual(indexSections([], false), [])
  })

  it('maps header-only views to no artists', () => {
    const { rows } = buildArtistRows(indexSections(index, true), 4, false)
    assert.equal(artistRange(rows, 0, 0), null)
    assert.equal(artistRange(rows, -1, -1), null)
  })
})

describe('pages for the visible artists', () => {
  it('loads the first page alongside the index, before the total is known', () => {
    assert.deepEqual(pagesForRange(0, 0, PAGE, 0), [0])
  })

  it('loads the neighbouring page within half a page of it, and never past the end', () => {
    assert.deepEqual(pagesForRange(10, 40, PAGE, 5000), [0])
    assert.deepEqual(pagesForRange(120, 160, PAGE, 5000), [0, 1])
    assert.deepEqual(pagesForRange(250, 280, PAGE, 5000), [0, 1])
    assert.deepEqual(pagesForRange(4950, 4999, PAGE, 5000), [24])
  })
})
