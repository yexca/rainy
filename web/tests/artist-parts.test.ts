// Run with `pnpm test` (node --test). Synthetic values only.
import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import { artistParts } from '../src/features/library/lib/artist-parts.ts'

const a = { id: 'a', name: 'Artist A' }
const b = { id: 'b', name: 'Artist B' }

describe('artistParts', () => {
  it('links each artist inside the display string and keeps the text between them', () => {
    assert.deepEqual(artistParts('Artist A / Artist B', [a, b]), [
      { text: 'Artist A', artist: a },
      { text: ' / ' },
      { text: 'Artist B', artist: b },
    ])
    assert.deepEqual(artistParts('Artist A (feat. Artist B)', [a, b])?.map((p) => p.text), [
      'Artist A',
      ' (feat. ',
      'Artist B',
      ')',
    ])
  })

  it('gives up when the display string does not name every artist in order', () => {
    assert.equal(artistParts('Someone Else', [a, b]), null)
    assert.equal(artistParts('Artist B / Artist A', [a, b]), null)
  })
})
