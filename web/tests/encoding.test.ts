// Run with `pnpm test` (node --test).
import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import { encodingPreview, repairEncoding } from '../src/features/manage/lib/encoding.ts'
import type { Track } from '../src/lib/api/types.ts'

describe('encoding repair', () => {
  it('leaves the track list out to preview every flagged track, as the server reads an empty one as none', () => {
    assert.deepEqual(encodingPreview([]), { apply: false })
    assert.deepEqual(encodingPreview(['a', 'b']), { trackIds: ['a', 'b'], apply: false })
  })

  it('repairs more tracks than one request may name, and adds up the results', async () => {
    const ids = Array.from({ length: 5001 }, (_, i) => `t${i}`)
    const sent: { trackIds: string[]; apply: boolean }[] = []
    const result = await repairEncoding(ids, (body) => {
      sent.push(body)
      const [first, ...rest] = body.trackIds
      return Promise.resolve({
        result: { updated: rest.map((id) => ({ id }) as Track), errors: [{ trackId: first, path: '', error: 'gone' }] },
      })
    })
    assert.deepEqual(
      sent.map((b) => [b.trackIds.length, b.apply]),
      [
        [5000, true],
        [1, true],
      ],
    )
    assert.deepEqual(
      sent.flatMap((b) => b.trackIds),
      ids,
    )
    assert.equal(result.updated.length, 4999)
    assert.deepEqual(
      result.errors.map((e) => e.trackId),
      ['t0', 't5000'],
    )
  })
})
