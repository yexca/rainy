// Run with `pnpm test` (node --test).
import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import {
  autoEntries,
  manualInsertAt,
  MAX_SEEDS,
  mixExclude,
  mixRequest,
  mixSeeds,
  needsRefill,
  refillKey,
  type QueueItem,
} from '../src/features/player/lib/infinite.ts'
import {
  inheritOutcome,
  markListened,
  markSkipped,
  noteListening,
  outcomeOf,
  type PlayOutcome,
} from '../src/features/player/lib/play-outcome.ts'

function track(id: string, extra: Partial<QueueItem> = {}): QueueItem {
  return { id, ...extra }
}

const q = (...ids: string[]) => ids.map((id) => track(id))
const auto = (...ids: string[]) => ids.map((id) => track(id, { autoAdded: true }))

/** The outcomes of a queue whose listed songs were listened to or skipped. */
function outcomes(listened: string[], skipped: string[] = []) {
  return ({ id }: QueueItem): PlayOutcome | undefined =>
    listened.includes(id) ? 'listened' : skipped.includes(id) ? 'skipped' : undefined
}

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

  it('never refills after a program episode, nor seeds a mix from one', () => {
    const queue = [track('song'), track('episode', { program: true })]
    assert.equal(needsRefill({ infinite: true, repeat: 'off', queue, index: 1 }), false)
    assert.equal(needsRefill({ infinite: true, repeat: 'off', queue, index: 0 }), true)
    assert.deepEqual(mixSeeds(queue, 1, outcomes(['song', 'episode'])), ['song'])
  })
})

describe('mixSeeds', () => {
  it('sends the latest songs up to the current one plus songs the user queued, newest last', () => {
    const queue = [...q('a', 'b', 'c', 'd', 'e', 'f', 'g'), ...auto('auto')]
    const heard = outcomes(['a', 'b', 'c', 'd', 'e', 'f'])
    assert.deepEqual(mixSeeds(queue, 6, heard), ['c', 'd', 'e', 'f', 'g'])
    assert.equal(mixSeeds(queue, 6, heard).length, MAX_SEEDS)
    // The user's own upcoming song counts; suggestions don't.
    assert.deepEqual(mixSeeds([...q('a', 'b'), ...auto('x'), track('mine')], 1, heard), ['a', 'b', 'mine'])
  })

  it('reaches back over skipped songs to the ones listened to', () => {
    const queue = [...q('a', 'b'), ...auto('s1', 's2', 's3', 's4', 's5', 's6', 's7', 's8')]
    const skips = ['s2', 's3', 's4', 's5', 's6']
    // s7 has only just started: one more suggestion nobody listened to.
    assert.deepEqual(mixSeeds(queue, 8, outcomes(['a', 'b', 's1'], skips)), ['a', 'b', 's1'])
    assert.deepEqual(mixSeeds(queue, 8, outcomes(['a', 'b', 's1', 's7'], skips)), ['a', 'b', 's1', 's7'])
    // They stay in the queue, so they are not suggested again.
    assert.deepEqual(mixExclude(queue).filter((id) => skips.includes(id)).length, skips.length)
  })

  it('sends no seeds when nothing was listened to', () => {
    assert.deepEqual(mixSeeds([...q('a'), ...auto('s1', 's2')], 2, outcomes([], ['a', 's1'])), [])
  })

  it('leaves out songs passed over, and the user’s own song once it was skipped', () => {
    const queue = q('a', 'b', 'c', 'd')
    // Jumped from a to c, which was then left early; it is still current at the end of a queue.
    assert.deepEqual(mixSeeds(queue.slice(0, 3), 2, outcomes(['a'], ['c'])), ['a'])
    // Gone back to a: b and c come up again, c was skipped before.
    assert.deepEqual(mixSeeds(queue, 0, outcomes(['a'], ['c'])), ['a', 'b', 'd'])
  })

  it('leaves out radio and repeats', () => {
    const queue = [track('a'), track('live', { isRadio: true }), track('a'), track('b')]
    assert.deepEqual(mixSeeds(queue, 3, outcomes(['a', 'live'])), ['a', 'b'])
  })
})

describe('mixRequest', () => {
  const heard = outcomes(['old', 'a', 's1', 's2', 's3'])
  const queue = [...q('old', 'a'), ...auto('s1', 's2', 's3', 's4')]

  it('always starts from the chosen song, with the last two listened to since', () => {
    const similarTo = { id: 'a', title: 'A' }
    const seedsAt = (index: number) => mixRequest({ queue: queue.slice(0, index + 1), index, similarTo }, heard).seeds
    assert.deepEqual(seedsAt(1), ['a'], 'not what played before it was chosen')
    assert.deepEqual(seedsAt(2), ['a', 's1'])
    assert.deepEqual(seedsAt(5), ['a', 's2', 's3'])
    // Also once it was removed from the queue.
    assert.deepEqual(mixRequest({ queue: auto('s1', 's2'), index: 1, similarTo }, heard).seeds, ['a', 's1', 's2'])
  })

  it('asks for similar songs only then, and never for one that is queued', () => {
    const similar = mixRequest({ queue, index: 5, similarTo: { id: 'a', title: 'A' } }, heard)
    assert.equal(similar.similar, true)
    assert.deepEqual(similar.exclude, ['s4', 's3', 's2', 's1', 'a', 'old'])
    assert.deepEqual(mixRequest({ queue, index: 5 }, heard), {
      seeds: ['old', 'a', 's1', 's2', 's3'], exclude: similar.exclude, limit: similar.limit,
    })
  })
})

describe('play outcome', () => {
  it('keeps a song listened to once, whatever came before or after', () => {
    const [skippedFirst, listenedFirst] = q('a', 'b')
    markSkipped(skippedFirst)
    assert.equal(outcomeOf(skippedFirst), 'skipped')
    markListened(skippedFirst)
    markListened(listenedFirst)
    markSkipped(listenedFirst)
    assert.deepEqual([skippedFirst, listenedFirst].map(outcomeOf), ['listened', 'listened'])
  })

  it('belongs to the queue entry, not to the song', () => {
    const entry = track('a')
    markSkipped(entry)
    assert.equal(outcomeOf({ ...entry }), undefined)
    const patched = { ...entry }
    inheritOutcome(entry, patched)
    assert.equal(outcomeOf(patched), 'skipped')
  })

  it('takes 30 seconds, or half of a short song', () => {
    const enough = (duration: number, seconds: number) => {
      const entry = { duration }
      noteListening(entry, seconds)
      return outcomeOf(entry) === 'listened'
    }
    assert.deepEqual([29, 30].map((s) => enough(240, s)), [false, true])
    assert.deepEqual([19, 20].map((s) => enough(40, s)), [false, true])
    assert.deepEqual([29, 30].map((s) => enough(0, s)), [false, true], 'unknown length')
  })
})

describe('mixExclude', () => {
  it('lists every queued song once', () => {
    assert.deepEqual(mixExclude([...q('a', 'b', 'a'), track('live', { isRadio: true })]), ['a', 'b'])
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
