// Run with `pnpm test` (node --test).
import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import { isTabActive, manageInHeader, mobileTabs } from '../src/layouts/nav.ts'
import { radioAvailable } from '../src/lib/radio-available.ts'

const paths = (options: { isManager: boolean; radio: boolean }) => mobileTabs(options).map((tab) => tab.to)

describe('mobileTabs', () => {
  it('lists Home, Library, Playlists and, for managers, Manage without radio', () => {
    assert.deepEqual(paths({ isManager: true, radio: false }), ['/', '/library', '/playlists', '/manage'])
    assert.deepEqual(paths({ isManager: false, radio: false }), ['/', '/library', '/playlists'])
    assert.equal(manageInHeader({ isManager: true, radio: false }), false)
  })

  it('gives Radio the tab after Library and moves Manage to the header', () => {
    assert.deepEqual(paths({ isManager: true, radio: true }), ['/', '/library', '/radio', '/playlists'])
    assert.deepEqual(paths({ isManager: false, radio: true }), ['/', '/library', '/radio', '/playlists'])
    assert.equal(manageInHeader({ isManager: true, radio: true }), true)
    assert.equal(manageInHeader({ isManager: false, radio: true }), false)
  })

  it('keeps Radio pages under Library until Radio has a tab', () => {
    const active = (radio: boolean, pathname: string) =>
      mobileTabs({ isManager: true, radio })
        .filter((tab) => isTabActive(tab, pathname))
        .map((tab) => tab.to)
    assert.deepEqual(active(false, '/radio/programs/al-1'), ['/library'])
    assert.deepEqual(active(true, '/radio/programs/al-1'), ['/radio'])
    assert.deepEqual(active(true, '/albums/al-1'), ['/library'])
  })
})

describe('radioAvailable', () => {
  it('is true once either list has an item, false once both load empty, unknown before', () => {
    assert.equal(radioAvailable([{}], undefined), true)
    assert.equal(radioAvailable(undefined, [{}]), true)
    assert.equal(radioAvailable([], []), false)
    assert.equal(radioAvailable([], undefined), null)
    assert.equal(radioAvailable(undefined, undefined), null)
  })
})
