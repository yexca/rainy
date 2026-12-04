/**
 * Where added music goes (Tracks → Upload, Links and Online share it, so switching tabs keeps
 * the chosen library and folder). Whether files are organized by tags is a server setting;
 * whether downloads wait for review follows one too, unless changed here for this session.
 */
import { useQuery } from '@tanstack/react-query'
import { create } from 'zustand'

import { useLibraries } from '@/hooks/use-libraries'
import { DEFAULT_RENAME_PATTERN } from '@/lib/admin-queries'
import type { LibraryInfo } from '@/lib/api/types'

import { placementQuery } from '../queries'

interface DestinationState {
  /** `null` = the first library. */
  libraryId: number | null
  /** Folder as typed (see `cleanDir`). */
  dir: string
  /** Downloads wait in Tracks › Review; `null` = `settings.reviewDownloads`. */
  review: boolean | null
  setLibraryId: (id: number | null) => void
  setDir: (dir: string) => void
  setReview: (review: boolean) => void
}

export const useDestination = create<DestinationState>((set) => ({
  libraryId: null,
  dir: '',
  review: null,
  setLibraryId: (libraryId) => set({ libraryId }),
  setDir: (dir) => set({ dir }),
  setReview: (review) => set({ review }),
}))

/** Library-relative folder without surrounding slashes (backslashes become slashes). */
export function cleanDir(dir: string): string {
  return dir.trim().replace(/\\/g, '/').replace(/^\/+|\/+$/g, '')
}

export interface DestinationTarget {
  /** The chosen active library, else the first one; `0` while none is known. */
  libraryId: number
  /** There is no active library yet: nothing can be added until an admin adds one. */
  noLibrary: boolean
  library: LibraryInfo | undefined
  /** Cleaned folder (`cleanDir`). */
  dir: string
  /** The folder has "." or ".." segments. */
  invalidDir: boolean
  /**
   * The server organizes added files by tags (`settings.organizeByTags`; assumed on until it
   * answers). Shown only: requests leave `organize` out, so the server decides.
   */
  organize: boolean
  /** The pattern organized files are placed by. */
  renamePattern: string
  /**
   * Downloads (links and online music) wait in Tracks › Review instead of being imported: the
   * choice made here, else `settings.reviewDownloads`. `undefined` until the setting is known;
   * requests then omit `review`, so the server setting decides.
   */
  review: boolean | undefined
}

/** The destination as the API wants it. */
export function useDestinationTarget(): DestinationTarget {
  const { libraries, isLoading, error } = useLibraries()
  const libraryId = useDestination((s) => s.libraryId)
  const dir = useDestination((s) => s.dir)
  const review = useDestination((s) => s.review)
  const placement = useQuery({ ...placementQuery, staleTime: 60_000 }).data
  // A chosen library counts while the list loads and as long as it is still active.
  const chosen = libraryId !== null && (isLoading || libraries.some((l) => l.id === libraryId))
  const effective = chosen ? libraryId : (libraries[0]?.id ?? 0)
  const clean = cleanDir(dir)
  return {
    libraryId: effective,
    noLibrary: !isLoading && !error && libraries.length === 0,
    library: libraries.find((l) => l.id === effective),
    dir: clean,
    invalidDir: clean.split('/').some((p) => p === '..' || p === '.'),
    organize: placement?.organize ?? true,
    renamePattern: placement?.renamePattern || DEFAULT_RENAME_PATTERN,
    review: review ?? placement?.review,
  }
}
