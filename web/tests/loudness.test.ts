// Run with `pnpm test` (node --test).
import assert from 'node:assert/strict'
import { afterEach, describe, it, mock } from 'node:test'

import { LoudnessLookup } from '../src/features/player/lib/loudness.ts'
import { replayGainFactor } from '../src/features/player/lib/replay-gain.ts'

const tags = (rgTrackGain: number | null = null, rgAlbumGain: number | null = null) => ({
  rgTrackGain,
  rgTrackPeak: null,
  rgAlbumGain,
  rgAlbumPeak: null,
})

describe('replayGainFactor', () => {
  const measured = { gain: -20, peak: 1 }

  it('uses the measured loudness of a track without tags, in song and album mode', () => {
    assert.equal(replayGainFactor(tags(), 'track', measured), 0.1)
    assert.equal(replayGainFactor(tags(), 'album', measured), 0.1)
    assert.equal(replayGainFactor(tags(), 'off', measured), 1)
    assert.equal(replayGainFactor(tags(), 'track'), 1)
  })

  it('prefers either tag over the measurement', () => {
    assert.equal(replayGainFactor(tags(-40), 'track', measured), 0.01)
    assert.equal(replayGainFactor(tags(null, -40), 'track', measured), 0.01)
  })

  it('keeps the measured peak below full scale and never boosts', () => {
    assert.equal(replayGainFactor(tags(), 'track', { gain: 0, peak: 2 }), 0.5)
    assert.equal(replayGainFactor(tags(), 'track', { gain: 6, peak: 0.1 }), 1)
  })
})

const BUSY_MS = 5000
const busyError = new Error('busy')

/** A lookup whose requests are settled by hand: measured, failed, or busy (retried after BUSY_MS). */
function setup() {
  const requests: {
    id: string
    signal: AbortSignal
    settle: (ok: boolean) => void
    answer: (loudness: { gain: number; peak: number; sound?: object }) => void
    busy: () => void
  }[] = []
  const spans: string[] = []
  const measured: string[] = []
  const lookup = new LoudnessLookup(
    (id, signal, sound) =>
      new Promise<{ gain: number; peak: number; sound?: object }>((resolve, reject) => {
        if (sound) spans.push(id)
        requests.push({
          id,
          signal,
          settle: (ok) => (ok ? resolve({ gain: -8, peak: 1 }) : reject(new Error('unavailable'))),
          answer: resolve,
          busy: () => reject(busyError),
        })
      }),
    (id) => measured.push(id),
    (error) => (error === busyError ? BUSY_MS : undefined),
  )
  return { lookup, requests, measured, spans, ids: () => requests.map((r) => r.id) }
}

const settled = () => new Promise((resolve) => setImmediate(resolve))

describe('LoudnessLookup', () => {
  it('measures the current track first, then the next, and remembers both', async () => {
    const { lookup, requests, measured, ids } = setup()
    lookup.want(['a', 'b'])
    lookup.want(['a', 'b'])
    assert.deepEqual(ids(), ['a'])
    requests[0].settle(true)
    await settled()
    assert.deepEqual(lookup.get('a'), { gain: -8, peak: 1 })
    assert.deepEqual(ids(), ['a', 'b'])
    requests[1].settle(true)
    await settled()
    lookup.want(['b', 'a'])
    assert.deepEqual(ids(), ['a', 'b'])
    assert.deepEqual(measured, ['a', 'b'])
  })

  it('keeps a request whose track became current and aborts one that is skipped', () => {
    const { lookup, requests, ids } = setup()
    lookup.want(['a', 'b'])
    lookup.want(['b', 'a'])
    assert.equal(requests[0].signal.aborted, false)
    lookup.want(['c', 'd'])
    assert.equal(requests[0].signal.aborted, true)
    assert.deepEqual(ids(), ['a', 'c'])
    lookup.want([])
    assert.equal(requests[1].signal.aborted, true)
  })

  it('repeats a failed request only once another track leads', async () => {
    const { lookup, requests, ids } = setup()
    lookup.want(['a'])
    requests[0].settle(false)
    await settled()
    lookup.want(['a'])
    assert.deepEqual(ids(), ['a'])
    lookup.want(['b', 'a'])
    requests[1].settle(true)
    await settled()
    assert.deepEqual(ids(), ['a', 'b', 'a'])
  })

  it('while paused, starts nothing and stops a request for a track that was skipped', async () => {
    const { lookup, requests, ids } = setup()
    lookup.keep(['a'])
    assert.deepEqual(ids(), [])
    lookup.want(['a', 'b'])
    lookup.keep(['a', 'c'])
    assert.equal(requests[0].signal.aborted, false)
    requests[0].settle(true)
    await settled()
    assert.deepEqual(ids(), ['a'])
    lookup.want(['b', 'c'])
    lookup.keep(['c'])
    assert.equal(requests[1].signal.aborted, true)
    assert.deepEqual(ids(), ['a', 'b'])
  })

  it('does not repeat a failure because playback paused and resumed', async () => {
    const { lookup, requests, ids } = setup()
    lookup.want(['a'])
    requests[0].settle(false)
    await settled()
    lookup.keep(['a'])
    lookup.want(['a'])
    assert.deepEqual(ids(), ['a'])
  })

  describe('with tracks whose sound span is needed', () => {
    const sound = { start: 0, rise: 0, fall: 9, end: 10 }

    it('learns every loudness before it asks for a missing span', async () => {
      const { lookup, requests, measured, spans, ids } = setup()
      lookup.want(['a', 'b', 'c'], ['a', 'b'])
      for (const n of [0, 1, 2]) {
        requests[n].answer({ gain: -8, peak: 1, ...(ids()[n] === 'b' ? { sound } : {}) })
        await settled()
      }
      assert.deepEqual(lookup.get('a'), { gain: -8, peak: 1 })
      assert.deepEqual([ids(), spans], [['a', 'b', 'c', 'a'], ['a']])
      requests[3].answer({ gain: -8, peak: 1, sound })
      await settled()
      assert.deepEqual(lookup.get('a'), { gain: -8, peak: 1, sound })
      assert.deepEqual(measured, ['a', 'b', 'c', 'a'])
      assert.equal(ids().length, 4)
    })

    it('asks for the span of a known track once it is needed, and once only', async () => {
      const { lookup, requests, spans, ids } = setup()
      lookup.want(['a'])
      requests[0].settle(true)
      await settled()
      assert.deepEqual(ids(), ['a'])
      lookup.want(['a'], ['a'])
      requests[1].settle(true)
      await settled()
      lookup.want(['b', 'a'], ['a'])
      requests[2].settle(true)
      await settled()
      assert.deepEqual([ids(), spans], [['a', 'a', 'b'], ['a']])
    })

    it('starts no measurement of a span while paused', async () => {
      const { lookup, requests, spans, ids } = setup()
      lookup.want(['a'], ['a'])
      lookup.keep(['a'])
      requests[0].settle(true)
      await settled()
      assert.deepEqual(ids(), ['a'])
      lookup.want(['a'], ['a'])
      assert.deepEqual(spans, ['a'])
    })
  })

  describe('with a busy server', () => {
    afterEach(() => mock.timers.reset())

    it('asks for the same track again after the delay instead of giving up on it', async () => {
      mock.timers.enable({ apis: ['setTimeout'] })
      const { lookup, requests, measured, ids } = setup()
      lookup.want(['a', 'b'])
      requests[0].busy()
      await settled()
      lookup.want(['a', 'b'])
      assert.deepEqual(ids(), ['a'])
      mock.timers.tick(BUSY_MS - 1)
      assert.deepEqual(ids(), ['a'])
      mock.timers.tick(1)
      assert.deepEqual(ids(), ['a', 'a'])
      requests[1].settle(true)
      await settled()
      assert.deepEqual(measured, ['a'])
      assert.deepEqual(ids(), ['a', 'a', 'b'])
    })

    it('asks for the track that leads once the delay is over', async () => {
      mock.timers.enable({ apis: ['setTimeout'] })
      const { lookup, requests, ids } = setup()
      lookup.want(['a', 'b'])
      requests[0].busy()
      await settled()
      lookup.want(['c', 'd'])
      assert.deepEqual(ids(), ['a'])
      mock.timers.tick(BUSY_MS)
      assert.deepEqual(ids(), ['a', 'c'])
    })

    it('stops waiting while paused', async () => {
      mock.timers.enable({ apis: ['setTimeout'] })
      const { lookup, requests, ids } = setup()
      lookup.want(['a'])
      requests[0].busy()
      await settled()
      lookup.keep(['a'])
      mock.timers.tick(BUSY_MS)
      assert.deepEqual(ids(), ['a'])
      lookup.want(['a'])
      assert.deepEqual(ids(), ['a', 'a'])
    })

    it('stops waiting when nothing is wanted', async () => {
      mock.timers.enable({ apis: ['setTimeout'] })
      const { lookup, requests, ids } = setup()
      lookup.want(['a'])
      requests[0].busy()
      await settled()
      lookup.want([])
      mock.timers.tick(BUSY_MS)
      assert.deepEqual(ids(), ['a'])
      lookup.want(['a'])
      assert.deepEqual(ids(), ['a', 'a'])
    })
  })
})
