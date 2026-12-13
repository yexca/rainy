/**
 * React Query keys + helpers of the manage area. Every key starts with a library root
 * (`manage`, `tracks`, `albums` or `artists`) so `library` server events refresh it.
 */
import { queryOptions, type QueryClient } from '@tanstack/react-query'

import { api, type TrackListParams } from '@/lib/api/endpoints'
import type { IssueType } from '@/lib/api/types'
import { LIBRARY_QUERY_ROOTS, queryKeys } from '@/lib/query-keys'

import { isActiveJob } from './lib/downloads'

export const manageKeys = {
  all: ['manage'] as const,
  trash: ['manage', 'trash'] as const,
  artistGroups: ['manage', 'artist-groups'] as const,
  mergedArtists: ['manage', 'merged-artists'] as const,
  folders: (libraryId: number, dir: string) => ['manage', 'folders', libraryId, dir] as const,
  programFolders: ['manage', 'program-folders'] as const,
  /** `mtime` makes a changed file a new preview. */
  folderText: (libraryId: number, path: string, mtime: number) => ['manage', 'folder-text', libraryId, path, mtime] as const,
  issuesSummary: ['manage', 'issues', 'summary'] as const,
  issueLists: ['manage', 'issues', 'list'] as const,
  issues: (type: IssueType) => ['manage', 'issues', 'list', type] as const,
  log: (trackId: string) => ['manage', 'log', trackId] as const,
  relinkCandidates: (trackId: string) => ['manage', 'relink-candidates', trackId] as const,
  downloads: ['manage', 'downloads'] as const,
  online: ['manage', 'online'] as const,
  placement: queryKeys.managePlacement,
  /** Downloads waiting for review; invalidating it also refreshes `stagingCount`. */
  staging: ['manage', 'staging'] as const,
  stagingCount: queryKeys.manageStagingCount,
  /** Online search results: not a library root, so library events don't refetch them. */
  onlineSearch: (platform: string, q: string) => ['online-search', platform, q] as const,
  /** Paged track table of the library manager (`tracks` root). */
  trackPage: (params: TrackListParams, page: number) => ['tracks', 'manage', params, page] as const,
  trackTotal: (params: TrackListParams) => ['tracks', 'manage', params] as const,
  /** How many tracks the libraries hold (the phone Manage list). */
  trackCount: ['tracks', 'total'] as const,
  track: (id: string) => ['tracks', id] as const,
  /** Album / artist pickers (`albums` / `artists` root). Only `entityPickerQuery` fills them. */
  picker: (kind: 'album' | 'artist', q: string) => [...(kind === 'album' ? queryKeys.albums : queryKeys.artists), 'picker', q] as const,
}

/** An album or artist offered by a Manage picker. */
export interface EntityOption {
  id: string
  name: string
  detail?: string
  coverArt?: string
}

/**
 * The first albums or artists by name that match `q`: the Tracks album and artist filters and the
 * Groups and Names artist picker. They share this one query, so a picker key always holds `EntityOption[]`
 * and never a raw `Page` that another picker cached under the same key.
 */
export function entityPickerQuery(kind: 'album' | 'artist', q: string) {
  return queryOptions({
    queryKey: manageKeys.picker(kind, q),
    staleTime: 60_000,
    queryFn: async ({ signal }): Promise<EntityOption[]> => {
      if (kind === 'album') {
        const page = await api.albums.list({ q: q || undefined, sort: 'name', limit: 30 }, { signal })
        return page.items.map((a) => ({ id: a.id, name: a.name, detail: a.artist, coverArt: a.coverArt }))
      }
      const page = await api.artists.list({ q: q || undefined, sort: 'name', limit: 30, all: true }, { signal })
      return page.items.map((a) => ({ id: a.id, name: a.name, coverArt: a.coverArt }))
    },
  })
}

/** Refresh everything derived from the library (after edits, deletes, uploads, …). */
export function invalidateLibrary(queryClient: QueryClient): Promise<void> {
  return queryClient.invalidateQueries({
    predicate: (query) => LIBRARY_QUERY_ROOTS.has(String(query.queryKey[0])),
  })
}

/** Download jobs (links and online music); polled every second while one is active. */
export const downloadsQuery = queryOptions({
  queryKey: manageKeys.downloads,
  queryFn: ({ signal }) => api.manage.downloads.status({ signal }),
  refetchInterval: (query) => (query.state.data?.jobs.some(isActiveJob) ? 1000 : false),
})

export const onlineStatusQuery = queryOptions({
  queryKey: manageKeys.online,
  queryFn: ({ signal }) => api.manage.online.status({ signal }),
})

/** Downloads waiting for review (Add › Review). */
export const stagingQuery = queryOptions({
  queryKey: manageKeys.staging,
  queryFn: async ({ signal }) => (await api.manage.staging.list({ signal })).items,
})

export { stagingCountQuery } from '@/lib/admin-queries'

/** How many tracks the libraries hold: one row is asked for, the total comes with it. */
export const trackCountQuery = queryOptions({
  queryKey: manageKeys.trackCount,
  queryFn: async ({ signal }) => (await api.tracks.list({ limit: 1 }, { signal })).total,
})

/** Where uploads and downloads go (the server settings, readable by managers). */
export const placementQuery = queryOptions({
  queryKey: manageKeys.placement,
  queryFn: ({ signal }) => api.manage.placement({ signal }),
})
