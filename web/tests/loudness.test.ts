// Run with `pnpm test` (node --test).
import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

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

/** A lookup whose requests are settled by hand. */
function setup() {
  const requests: { id: string; signal: AbortSignal; settle: (ok: boolean) => void }[] = []
  const measured: string[] = []
  const lookup = new LoudnessLookup(
    (id, signal) =>
      new Promise((resolve, reject) => {
        requests.push({ id, signal, settle: (ok) => (ok ? resolve({ gain: -8, peak: 1 }) : reject(new Error('unavailable'))) })
      }),
    (id) => measured.push(id),
  )
  return { lookup, requests, measured, ids: () => requests.map((r) => r.id) }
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
})
