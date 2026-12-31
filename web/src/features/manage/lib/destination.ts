import { useQuery } from '@tanstack/react-query'
import { create } from 'zustand'

import { useLibraries } from '@/hooks/use-libraries'
import { DEFAULT_RENAME_PATTERN } from '@/lib/admin-queries'
import type { LibraryInfo } from '@/lib/api/types'

import { placementQuery } from '../queries'

interface DestinationState {
  libraryId: number | null
  dir: string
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

export function cleanDir(dir: string): string {
  return dir.trim().replace(/\\/g, '/').replace(/^\/+|\/+$/g, '')
}

export interface DestinationTarget {
  libraryId: number
  noLibrary: boolean
  library: LibraryInfo | undefined
  dir: string
  invalidDir: boolean
  organize: boolean
  renamePattern: string
  review: boolean | undefined
}

export function useDestinationTarget(): DestinationTarget {
  const { libraries, isLoading, error } = useLibraries()
  const libraryId = useDestination((s) => s.libraryId)
  const dir = useDestination((s) => s.dir)
  const review = useDestination((s) => s.review)
  const placement = useQuery({ ...placementQuery, staleTime: 60_000 }).data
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
