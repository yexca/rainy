// Run with `pnpm test` (node --test). Synthetic libraries and paths only.
import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import {
  effectiveFolders,
  folderState,
  hasGrantBelow,
  libraryState,
  setFolder,
  setLibrary,
  type Grants,
} from '../src/features/admin/lib/library-grants.ts'

const none: Grants = { libraryIds: [], libraryFolders: [] }

describe('library grants', () => {
  it('half checks a library with folder grants and fully checks one granted whole', () => {
    const grants = setFolder(none, 1, 'Rock/Artist', true)
    assert.equal(libraryState(grants, 1), 'indeterminate')
    assert.equal(libraryState(setLibrary(grants, 2, true), 2), true)
    assert.equal(libraryState(grants, 3), false)
  })

  it('granting a library whole replaces its folder grants, and revoking it clears everything', () => {
    let grants = setFolder(setFolder(none, 1, 'Rock', true), 2, 'Jazz', true)
    grants = setLibrary(grants, 1, true)
    assert.deepEqual(grants, { libraryIds: [1], libraryFolders: [{ libraryId: 2, path: 'Jazz' }] })
    assert.equal(folderState(grants, 1, 'Rock/Artist'), 'implied')
    grants = setLibrary(grants, 1, false)
    assert.deepEqual(grants, { libraryIds: [], libraryFolders: [{ libraryId: 2, path: 'Jazz' }] })
  })

  it('checking a folder drops the folders below it, which it now covers', () => {
    let grants = setFolder(setFolder(none, 1, 'Rock/A', true), 1, 'Rock/B', true)
    grants = setFolder(setFolder(grants, 2, 'Rock/A', true), 1, 'Rock', true)
    assert.deepEqual(grants.libraryFolders, [
      { libraryId: 2, path: 'Rock/A' },
      { libraryId: 1, path: 'Rock' },
    ])
    assert.equal(folderState(grants, 1, 'Rock'), 'granted')
    assert.equal(folderState(grants, 1, 'Rock/A'), 'implied')
    // Matched by path segment, not by prefix.
    assert.equal(folderState(grants, 1, 'Rockabilly'), 'none')
    assert.deepEqual(setFolder(grants, 1, 'Rock', false).libraryFolders, [{ libraryId: 2, path: 'Rock/A' }])
  })

  it('opens the tree only down to checked folders', () => {
    const grants = setFolder(none, 1, 'Rock/Artist/Album', true)
    assert.equal(hasGrantBelow(grants, 1, ''), true)
    assert.equal(hasGrantBelow(grants, 1, 'Rock'), true)
    assert.equal(hasGrantBelow(grants, 1, 'Rock/Artist/Album'), false)
    assert.equal(hasGrantBelow(grants, 1, 'Jazz'), false)
    assert.equal(hasGrantBelow(grants, 2, ''), false)
  })

  it('saves only the folders of libraries not granted whole', () => {
    const grants: Grants = {
      libraryIds: [1],
      libraryFolders: [
        { libraryId: 1, path: 'Rock' },
        { libraryId: 2, path: 'Jazz' },
      ],
    }
    assert.deepEqual(effectiveFolders(grants), [{ libraryId: 2, path: 'Jazz' }])
  })
})
