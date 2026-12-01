/** Pure helpers for a restricted listener's library and folder grants. */
// Relative `.ts` import and no runtime imports, so node --test (tests/library-grants.test.ts) can load it.
import type { LibraryFolder } from '../../../lib/api/types.ts'

/** What a restricted listener may read: whole libraries, plus folders of the libraries not granted whole. */
export interface Grants {
  libraryIds: number[]
  libraryFolders: LibraryFolder[]
}

/** Whether the library-relative `path` is `folder` or lies below it. */
export function folderContains(folder: string, path: string): boolean {
  return path === folder || path.startsWith(`${folder}/`)
}

/** The folder grants that still matter: those of libraries not granted whole. */
export function effectiveFolders(grants: Grants): LibraryFolder[] {
  return grants.libraryFolders.filter((f) => !grants.libraryIds.includes(f.libraryId))
}

/** A library's checkbox: whole (`true`), some of its folders (`'indeterminate'`), or nothing. */
export function libraryState(grants: Grants, libraryId: number): boolean | 'indeterminate' {
  if (grants.libraryIds.includes(libraryId)) return true
  return grants.libraryFolders.some((f) => f.libraryId === libraryId) ? 'indeterminate' : false
}

/** Grants or revokes a whole library; either way its folder grants are dropped. */
export function setLibrary(grants: Grants, libraryId: number, on: boolean): Grants {
  const libraryIds = grants.libraryIds.filter((id) => id !== libraryId)
  return {
    libraryIds: on ? [...libraryIds, libraryId] : libraryIds,
    libraryFolders: grants.libraryFolders.filter((f) => f.libraryId !== libraryId),
  }
}

/** A folder's checkbox: checked itself, covered by its library or a checked parent, or not. */
export function folderState(grants: Grants, libraryId: number, path: string): 'granted' | 'implied' | 'none' {
  if (grants.libraryIds.includes(libraryId)) return 'implied'
  let state: 'granted' | 'implied' | 'none' = 'none'
  for (const f of grants.libraryFolders) {
    if (f.libraryId !== libraryId) continue
    if (f.path === path) state = 'granted'
    else if (folderContains(f.path, path)) return 'implied'
  }
  return state
}

/** Checks `path` (dropping the folders below it, which it now covers) or unchecks it. */
export function setFolder(grants: Grants, libraryId: number, path: string, on: boolean): Grants {
  const rest = grants.libraryFolders.filter(
    (f) => f.libraryId !== libraryId || (on ? !folderContains(path, f.path) : f.path !== path),
  )
  return { ...grants, libraryFolders: on ? [...rest, { libraryId, path }] : rest }
}

/** Whether a folder strictly below `dir` (`''` = the library root) is checked, so the tree opens to it. */
export function hasGrantBelow(grants: Grants, libraryId: number, dir: string): boolean {
  return grants.libraryFolders.some(
    (f) => f.libraryId === libraryId && f.path !== dir && (dir === '' || folderContains(dir, f.path)),
  )
}
