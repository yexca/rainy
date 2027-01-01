// Run with `pnpm test` (node --test).
import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import {
  autoEntries,
  manualInsertAt,
  MAX_QUEUE,
  needsRefill,
  nextInput,
  refillKey,
  type QueueItem,
} from '../src/features/player/lib/infinite.ts'
import { endPlay, factsOf, inheritFacts, noteEarlier, noteListened } from '../src/features/player/lib/play-facts.ts'

function track(id: string, extra: Partial<QueueItem> = {}): QueueItem {
  return { id, ...extra }
}

const q = (...ids: string[]) => ids.map((id) => track(id))
const auto = (...ids: string[]) => ids.map((id) => track(id, { autoAdded: true }))

describe('needsRefill', () => {
  it('asks for more when two or fewer songs are left, only with infinite on and repeat off', () => {
    const queue = q('a', 'b', 'c', 'd')
    assert.equal(needsRefill({ infinite: true, repeat: 'off', queue, index: 0 }), false)
    assert.equal(needsRefill({ infinite: true, repeat: 'off', queue, index: 1 }), true)
    assert.equal(needsRefill({ infinite: true, repeat: 'off', queue, index: 3 }), true)
    assert.equal(needsRefill({ infinite: false, repeat: 'off', queue, index: 3 }), false)
    assert.equal(needsRefill({ infinite: true, repeat: 'all', queue, index: 3 }), false)
    assert.equal(needsRefill({ infinite: true, repeat: 'one', queue, index: 3 }), false)
    assert.equal(needsRefill({ infinite: true, repeat: 'off', queue: [], index: -1 }), false)
  })

  it('asks for songs similar to one with infinite off too, unless repeat is on', () => {
    const state = { infinite: false, similarTo: { id: 'a', title: 'A' }, queue: q('a'), index: 0 }
    assert.equal(needsRefill({ ...state, repeat: 'off' }), true)
    assert.equal(needsRefill({ ...state, repeat: 'all' }), false)
  })

  it('never refills behind live radio', () => {
    const queue = [track('live', { isRadio: true })]
    assert.equal(needsRefill({ infinite: true, repeat: 'off', queue, index: 0 }), false)
  })

  it('never refills after a program episode', () => {
    const queue = [track('song'), track('episode', { program: true })]
    assert.equal(needsRefill({ infinite: true, repeat: 'off', queue, index: 1 }), false)
    assert.equal(needsRefill({ infinite: true, repeat: 'off', queue, index: 0 }), true)
  })
})

describe('nextInput', () => {
  const filter = { skipLongTracks: true, longTrackMinutes: 10, skipInstrumentals: true }

  it('sends what is known of every song, and leaves the choice to the server', () => {
    const queue = [
      track('before', { origin: 'user' }),
      track('live', { isRadio: true }),
      track('heard', { origin: 'mix' }),
      track('passed'),
      ...auto('playing', 'next'),
    ]
    noteEarlier(queue[0])
    noteListened(queue[2], 12.5)
    endPlay(queue[2], 'next')
    endPlay(queue[3], 'next')
    noteListened(queue[4], 3)
    assert.deepEqual(nextInput({ queue, index: 4, similarTo: { id: 'heard', title: 'Heard' } }, filter), {
      queue: [
        { trackId: 'before', origin: 'user', listened: undefined, end: undefined },
        { trackId: 'heard', origin: 'mix', listened: 12.5, end: 'next' },
        { trackId: 'passed', origin: undefined, listened: 0, end: 'next' },
        { trackId: 'playing', origin: 'auto', listened: 3, end: undefined },
        { trackId: 'next', origin: 'auto', listened: 0, end: undefined },
      ],
      current: 3,
      similarTo: 'heard',
      limit: 10,
      filter,
    })
    assert.equal(nextInput({ queue, index: 4 }, filter).similarTo, null)
  })

  it('sends the end of a queue that is longer than the server takes', () => {
    const queue = q(...Array.from({ length: MAX_QUEUE + 20 }, (_, i) => `s${i}`))
    const input = nextInput({ queue, index: MAX_QUEUE + 18 }, filter)
    assert.deepEqual([input.queue.length, input.queue[0].trackId, input.queue[input.current].trackId], [MAX_QUEUE, 's20', `s${MAX_QUEUE + 18}`])
  })
})

describe('play facts', () => {
  it('keep the pass that went furthest and the end that says most', () => {
    const [entry] = q('a')
    assert.deepEqual(factsOf(entry), { listened: 0 })
    noteListened(entry, 40)
    endPlay(entry, 'other')
    noteListened(entry, 5)
    endPlay(entry, 'next')
    assert.deepEqual(factsOf(entry), { listened: 40, end: 'next' })
    endPlay(entry, 'finished')
    endPlay(entry, 'next')
    assert.deepEqual(factsOf(entry), { listened: 40, end: 'finished' })
  })

  it('belong to the queue entry, not to the song', () => {
    const [entry] = q('a')
    const patched = { ...entry }
    inheritFacts(entry, patched)
    noteListened(entry, 7)
    assert.equal(factsOf(patched).listened, 7)
    assert.equal(factsOf({ ...entry }).listened, 0)
  })
})

describe('refillKey', () => {
  it('changes when the queue moves on, so a failed request is retried only after a change', () => {
    const queue = q('a', 'b', 'c')
    assert.equal(refillKey(queue, 2), refillKey(q('a', 'b', 'c'), 2))
    assert.notEqual(refillKey(queue, 2), refillKey(queue, 1))
    assert.notEqual(refillKey(queue, 2), refillKey(q('a', 'b', 'c', 'd'), 2))
  })
})

describe('manualInsertAt', () => {
  it('puts songs the user adds before the suggestions', () => {
    const queue = [...q('a', 'b'), track('s1', { autoAdded: true }), track('s2', { autoAdded: true })]
    assert.equal(manualInsertAt(queue, 0), 2)
    assert.equal(manualInsertAt(queue, 2), 3)
    assert.equal(manualInsertAt(q('a', 'b'), 0), 2)
  })

  it('ignores suggestions that already played', () => {
    const queue = [track('s1', { autoAdded: true }), ...q('a', 'b')]
    assert.equal(manualInsertAt(queue, 1), 3)
  })
})

describe('autoEntries', () => {
  it('marks new entries and drops songs already queued or repeated', () => {
    const got = autoEntries([track('a'), track('x'), track('x'), track('y')], q('a', 'b'))
    assert.deepEqual(
      got.map((t) => [t.id, t.autoAdded]),
      [
        ['x', true],
        ['y', true],
      ],
    )
  })
})
