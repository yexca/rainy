// Run with `pnpm test` (node --test).
import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import { isInstrumental } from '../src/features/player/lib/instrumentals.ts'
import { isLongTrack } from '../src/features/player/lib/long-tracks.ts'
import { withoutSkipped, type SkipRule } from '../src/features/player/lib/queue-filter.ts'

interface Item {
  id: string
  title: string
  duration: number
}

const LIMIT = 600
const LONG: SkipRule<Item> = { kind: 'long', matches: (t) => isLongTrack(t, LIMIT) }
const INST: SkipRule<Item> = { kind: 'instrumental', matches: isInstrumental }
const BOTH = [LONG, INST]

function track(id: string, duration = 240, title = id): Item {
  return { id, title, duration }
}

const ids = (items: readonly Item[]) => items.map((t) => t.id)

describe('withoutSkipped', () => {
  const list = [
    track('a'),
    track('mix', 3600),
    track('a-inst', 240, 'a (Instrumental)'),
    track('b'),
    track('b-inst', 240, 'b -off vocal-'),
    track('live', 1200),
  ]

  it('leaves out what each rule matches and counts it per rule', () => {
    const r = withoutSkipped(list, BOTH)
    assert.deepEqual(ids(r.tracks), ['a', 'b'])
    assert.deepEqual(r.skipped, { long: 2, instrumental: 2 })
    assert.equal(r.index, -1)
  })

  it('keeps a plain picked song and maps it to its new position', () => {
    const r = withoutSkipped(list, BOTH, 3)
    assert.deepEqual(ids(r.tracks), ['a', 'b'])
    assert.equal(r.index, 1)
  })

  it('keeps the songs of the rule the picked song matches, and applies the other rules', () => {
    // Picking a long piece plays on through the other long ones; instrumental versions still go.
    const long = withoutSkipped(list, BOTH, 5)
    assert.deepEqual(ids(long.tracks), ['a', 'mix', 'b', 'live'])
    assert.equal(long.index, 3)
    assert.deepEqual(long.skipped, { long: 0, instrumental: 2 })

    const inst = withoutSkipped(list, BOTH, 4)
    assert.deepEqual(ids(inst.tracks), ['a', 'a-inst', 'b', 'b-inst'])
    assert.equal(inst.index, 3)
    assert.deepEqual(inst.skipped, { long: 2, instrumental: 0 })
  })

  it('never leaves a list empty', () => {
    // A single of only versions: every rule would leave nothing, so the list is queued as it is.
    const versions = [track('x-inst', 240, 'x (Inst.)'), track('x-karaoke', 250, 'x (Karaoke)')]
    assert.deepEqual(withoutSkipped(versions, BOTH), { tracks: versions, index: -1, skipped: { long: 0, instrumental: 0 } })
    // The long rule leaves only an instrumental version, which the next rule then keeps.
    const mixed = [track('long', 900), track('y-inst', 240, 'y (伴奏)')]
    const r = withoutSkipped(mixed, BOTH)
    assert.deepEqual(ids(r.tracks), ['y-inst'])
    assert.deepEqual(r.skipped, { long: 1, instrumental: 0 })
  })

  it('keeps the picked copy of a song listed twice', () => {
    const song = track('s')
    const r = withoutSkipped([song, track('t-inst', 240, 't (Instrumental)'), song], BOTH, 2)
    assert.deepEqual(ids(r.tracks), ['s', 's'])
    assert.equal(r.index, 1)
  })

  it('changes nothing without rules', () => {
    const r = withoutSkipped(list, [], 1)
    assert.deepEqual(ids(r.tracks), ids(list))
    assert.equal(r.index, 1)
    assert.deepEqual(r.skipped, { long: 0, instrumental: 0 })
  })
})
