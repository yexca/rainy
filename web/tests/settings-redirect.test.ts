// Run with `pnpm test` (node --test).
import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import { movedSettingsPath } from '../src/features/admin/lib/settings-redirect.ts'

describe('movedSettingsPath', () => {
  it('sends the old Admin › Settings pages to where their settings live now', () => {
    assert.equal(movedSettingsPath('ytdlp'), '/manage/links?settings=1')
    assert.equal(movedSettingsPath('sources'), '/manage/online?settings=1')
    assert.equal(movedSettingsPath('scrobbling'), '/admin/settings#scrobbling')
    assert.equal(movedSettingsPath('system'), '/admin/status')
    assert.equal(movedSettingsPath('general'), '/admin/settings')
  })

  it('opens the settings page for any other part, inherited object keys included', () => {
    assert.equal(movedSettingsPath('unknown'), '/admin/settings')
    assert.equal(movedSettingsPath('constructor'), '/admin/settings')
    assert.equal(movedSettingsPath(''), '/admin/settings')
  })
})
