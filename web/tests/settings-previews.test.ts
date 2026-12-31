// Run with `pnpm test` (node --test).
// The sample that Maintenance › Groups has the server split (TestSettingsPreviews in internal/api).
import assert from 'node:assert/strict'
import { it } from 'node:test'

import { splitSample } from '../src/features/manage/lib/split-sample.ts'

it('joins sample names with the configured separators, so each one shows in the preview', () => {
  assert.equal(splitSample('、 & feat.', ''), 'Artist A、Artist B & Artist C feat. Artist D')
})

it('ends with the first name kept whole', () => {
  assert.equal(splitSample('& /', 'Example & Band\nUp/Down'), 'Artist A & Artist B / Example & Band')
})

it('names several artists also without separators', () => {
  assert.equal(splitSample('', ''), 'Artist A、Artist B feat. Artist C')
})
