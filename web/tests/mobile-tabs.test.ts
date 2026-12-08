// Run with `pnpm test` (node --test).
import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import {
  ADD_SECTION,
  ADMIN_SECTION,
  isSectionPath,
  isManagePage,
  isTabActive,
  MAINTENANCE_SECTION,
  MANAGE_HOME,
  MANAGE_TAB,
  manageInHeader,
  manageSections,
  mobileTabs,
  TRACKS_SECTION,
} from '../src/layouts/nav.ts'
import { radioAvailable } from '../src/lib/radio-available.ts'

const paths = (options: { isManager: boolean; radio: boolean }) => mobileTabs(options).map((tab) => tab.to)

describe('mobileTabs', () => {
  it('lists Home, Library, Playlists and, for managers, Manage without radio', () => {
    assert.deepEqual(paths({ isManager: true, radio: false }), ['/', '/library', '/playlists', MANAGE_HOME])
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

describe('manageSections', () => {
  const labels = (isAdmin: boolean) => manageSections(isAdmin).map((section) => section.labelKey)

  it('gives managers Tracks, Add and Maintenance, and administrators Admin too', () => {
    assert.deepEqual(labels(false), ['nav.tracks', 'nav.add', 'nav.maintenance'])
    assert.deepEqual(labels(true), ['nav.tracks', 'nav.add', 'nav.maintenance', 'nav.admin'])
  })

  it('puts every manager page in exactly one section, under the Manage tab', () => {
    const sections = manageSections(true)
    const pages = sections.flatMap((section) => section.tabs).map((page) => page.to)
    for (const path of pages) {
      const owners = sections.filter((section) => isSectionPath(section, path))
      assert.equal(owners.length, 1, `${path} belongs to ${owners.length} sections`)
      assert.ok(isTabActive(MANAGE_TAB, path), `Manage is active on ${path}`)
    }
    assert.ok(isSectionPath(TRACKS_SECTION, '/manage/folders'))
    assert.ok(isSectionPath(ADD_SECTION, '/manage/review'))
    assert.ok(isSectionPath(MAINTENANCE_SECTION, '/manage/history'))
    assert.ok(isSectionPath(ADMIN_SECTION, '/admin/status'))
    assert.ok(isTabActive(MANAGE_TAB, MANAGE_HOME))
    assert.ok(!sections.some((section) => isSectionPath(section, MANAGE_HOME)))
  })
})

describe('isManagePage', () => {
  it('accepts the section list and section pages the role may open, not error pages', () => {
    for (const path of [MANAGE_HOME, '/manage', '/manage/folders', '/manage/review', '/manage/history']) {
      assert.ok(isManagePage(path, false), path)
    }
    assert.ok(isManagePage('/admin/users', true))
    assert.ok(!isManagePage('/admin/users', false), 'a manager is forbidden the Admin pages')
    assert.ok(!isManagePage('/manage/unknown', true), 'a mistyped path is not a page')
    assert.ok(!isManagePage('/albums', true))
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
