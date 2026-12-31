import type { LibraryFolder } from '../../../lib/api/types.ts'

export interface Grants {
  libraryIds: number[]
  libraryFolders: LibraryFolder[]
}

export function folderContains(folder: string, path: string): boolean {
  return path === folder || path.startsWith(`${folder}/`)
}

export function effectiveFolders(grants: Grants): LibraryFolder[] {
  return grants.libraryFolders.filter((f) => !grants.libraryIds.includes(f.libraryId))
}

export function libraryState(grants: Grants, libraryId: number): boolean | 'indeterminate' {
  if (grants.libraryIds.includes(libraryId)) return true
  return grants.libraryFolders.some((f) => f.libraryId === libraryId) ? 'indeterminate' : false
}

export function setLibrary(grants: Grants, libraryId: number, on: boolean): Grants {
  const libraryIds = grants.libraryIds.filter((id) => id !== libraryId)
  return {
    libraryIds: on ? [...libraryIds, libraryId] : libraryIds,
    libraryFolders: grants.libraryFolders.filter((f) => f.libraryId !== libraryId),
  }
}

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

export function setFolder(grants: Grants, libraryId: number, path: string, on: boolean): Grants {
  const rest = grants.libraryFolders.filter(
    (f) => f.libraryId !== libraryId || (on ? !folderContains(path, f.path) : f.path !== path),
  )
  return { ...grants, libraryFolders: on ? [...rest, { libraryId, path }] : rest }
}

export function hasGrantBelow(grants: Grants, libraryId: number, dir: string): boolean {
  return grants.libraryFolders.some(
    (f) => f.libraryId === libraryId && f.path !== dir && (dir === '' || folderContains(dir, f.path)),
  )
}
