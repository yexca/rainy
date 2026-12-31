import { infiniteQueryOptions, keepPreviousData, queryOptions } from '@tanstack/react-query'
import { useMemo } from 'react'

import {
  api,
  type AlbumListParams,
  type ArtistIndexParams,
  type ArtistListParams,
  type SearchParams,
  type TrackListParams,
} from '@/lib/api/endpoints'
import type { Page } from '@/lib/api/types'
import { queryKeys } from '@/lib/query-keys'

import { localDay, localMonday } from './mix-period'

export const ALBUM_PAGE_SIZE = 120
export const TRACK_PAGE_SIZE = 200
export const ARTIST_PAGE_SIZE = 200

type Paged = Omit<AlbumListParams | ArtistListParams | TrackListParams, 'offset' | 'limit'>

function hasOneOrder(params: { sort?: string; seed?: number }): boolean {
  return params.sort !== 'random' || params.seed !== undefined
}

export function nextOffset<T>(lastPage: Page<T>, allPages: Page<T>[]): number | undefined {
  const loaded = allPages.reduce((n, p) => n + p.items.length, 0)
  if (lastPage.items.length === 0 || loaded >= lastPage.total) return undefined
  return loaded
}

function clean<T extends Paged>(params: T): T {
  const out: Record<string, unknown> = {}
  for (const [key, value] of Object.entries(params)) {
    if (value === undefined || value === '' || value === false) continue
    out[key] = value
  }
  return out as T
}

function filtersBesidesText(params: object): string {
  return JSON.stringify(Object.entries(clean(params as Paged)).filter(([key]) => key !== 'q'))
}

function onlyTextChanged(previousKey: readonly unknown[] | undefined, params: Paged): boolean {
  const previous = previousKey?.[2]
  return !!previous && typeof previous === 'object' && filtersBesidesText(previous) === filtersBesidesText(params)
}

export const homeQuery = () =>
  queryOptions({
    queryKey: queryKeys.home,
    queryFn: ({ signal }) => api.home({}, { signal }),
  })

export function browserTimeZone(): string {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || ''
  } catch {
    return ''
  }
}

export const dailyMixQuery = () => {
  const tz = browserTimeZone()
  return queryOptions({
    queryKey: [...queryKeys.recommend, 'daily', localDay(), tz],
    queryFn: ({ signal }) => api.recommend.daily({ tz }, { signal }),
    staleTime: 5 * 60_000,
  })
}

export const weeklyMixQuery = () => {
  const tz = browserTimeZone()
  return queryOptions({
    queryKey: [...queryKeys.recommend, 'weekly', localMonday(), tz],
    queryFn: ({ signal }) => api.recommend.weekly({ tz }, { signal }),
    staleTime: 5 * 60_000,
  })
}

export const songPicksQuery = () =>
  queryOptions({
    queryKey: [...queryKeys.random, 'picks'],
    queryFn: ({ signal }) => api.recommend.picks({ signal }),
    staleTime: 30 * 60_000,
  })

export const albumQuery = (id: string) =>
  queryOptions({
    queryKey: queryKeys.album(id),
    queryFn: ({ signal }) => api.albums.get(id, { signal }),
    staleTime: 60_000,
  })

export const artistQuery = (id: string) =>
  queryOptions({
    queryKey: queryKeys.artist(id),
    queryFn: ({ signal }) => api.artists.get(id, { signal }),
    staleTime: 60_000,
  })

export const similarArtistsQuery = (id: string) =>
  queryOptions({
    queryKey: [...queryKeys.artist(id), 'similar'],
    queryFn: ({ signal }) => api.artists.similar(id, { signal }),
    staleTime: 60_000,
  })

export const playlistQuery = (id: string) =>
  queryOptions({
    queryKey: queryKeys.playlist(id),
    queryFn: ({ signal }) => api.playlists.get(id, { signal }),
  })

export const playlistsQuery = () =>
  queryOptions({
    queryKey: queryKeys.playlists,
    queryFn: ({ signal }) => api.playlists.list({ signal }),
  })

export const genresQuery = () =>
  queryOptions({
    queryKey: queryKeys.genres,
    queryFn: ({ signal }) => api.genres({ signal }),
    staleTime: 5 * 60_000,
  })

export const starredQuery = () =>
  queryOptions({
    queryKey: queryKeys.starred,
    queryFn: ({ signal }) => api.starred({ signal }),
  })

export const bookmarksQuery = (trackIds: string[]) =>
  queryOptions({
    queryKey: [...queryKeys.bookmarks, trackIds],
    queryFn: ({ signal }) => api.bookmarks.list(trackIds, { signal }),
    enabled: trackIds.length > 0,
  })

export const searchQuery = (params: SearchParams) =>
  queryOptions({
    queryKey: [...queryKeys.search(params.q.trim()), params.artists ?? 0, params.albums ?? 0, params.tracks ?? 0],
    queryFn: ({ signal }) => api.search({ ...params, q: params.q.trim() }, { signal }),
    enabled: params.q.trim().length > 0,
    placeholderData: keepPreviousData,
    staleTime: 60_000,
  })

export const albumListQuery = (params: AlbumListParams) =>
  queryOptions({
    queryKey: [...queryKeys.albums, 'list', clean(params), params.offset ?? 0, params.limit ?? 0],
    queryFn: ({ signal }) => api.albums.list(params, { signal }),
  })

export const albumsInfiniteQuery = (params: Omit<AlbumListParams, 'offset' | 'limit'>) =>
  infiniteQueryOptions({
    queryKey: [...queryKeys.albums, 'list', clean(params), 'infinite'],
    queryFn: ({ signal, pageParam }) =>
      api.albums.list({ ...params, offset: pageParam, limit: ALBUM_PAGE_SIZE }, { signal }),
    initialPageParam: 0,
    getNextPageParam: nextOffset,
    enabled: hasOneOrder(params),
    staleTime: 30_000,
    placeholderData: (previous, previousQuery) => (onlyTextChanged(previousQuery?.queryKey, params) ? previous : undefined),
  })

export const artistsInfiniteQuery = (params: Omit<ArtistListParams, 'offset' | 'limit'>) =>
  infiniteQueryOptions({
    queryKey: [...queryKeys.artists, 'list', clean(params), 'infinite'],
    queryFn: ({ signal, pageParam }) =>
      api.artists.list({ ...params, offset: pageParam, limit: ARTIST_PAGE_SIZE }, { signal }),
    initialPageParam: 0,
    getNextPageParam: nextOffset,
    placeholderData: (previous, previousQuery) => (onlyTextChanged(previousQuery?.queryKey, params) ? previous : undefined),
  })

export const artistIndexQuery = (params: ArtistIndexParams) =>
  queryOptions({
    queryKey: [...queryKeys.artists, 'index', clean(params)],
    queryFn: ({ signal }) => api.artists.index(params, { signal }),
    staleTime: 30_000,
  })

export const artistNamePageQuery = (params: ArtistIndexParams, page: number) =>
  queryOptions({
    queryKey: [...queryKeys.artists, 'list', clean(params), 'name', page],
    queryFn: ({ signal }) =>
      api.artists.list({ ...params, sort: 'name', offset: page * ARTIST_PAGE_SIZE, limit: ARTIST_PAGE_SIZE }, { signal }),
    staleTime: 30_000,
  })

export const tracksInfiniteQuery = (params: Omit<TrackListParams, 'offset' | 'limit'>) =>
  infiniteQueryOptions({
    queryKey: [...queryKeys.tracks, 'list', clean(params), 'infinite'],
    queryFn: ({ signal, pageParam }) =>
      api.tracks.list({ ...params, offset: pageParam, limit: TRACK_PAGE_SIZE }, { signal }),
    initialPageParam: 0,
    getNextPageParam: nextOffset,
    enabled: hasOneOrder(params),
    staleTime: 30_000,
    placeholderData: (previous, previousQuery) => (onlyTextChanged(previousQuery?.queryKey, params) ? previous : undefined),
  })

export function flattenPages<T extends { id: string }>(
  data: { pages: Page<T>[] } | undefined,
  hasNextPage: boolean,
): { items: T[]; total: number } {
  if (!data || data.pages.length === 0) return { items: [], total: 0 }
  const seen = new Set<string>()
  const items: T[] = []
  for (const page of data.pages) {
    for (const item of page.items) {
      if (seen.has(item.id)) continue
      seen.add(item.id)
      items.push(item)
    }
  }
  // Once everything is loaded the list is complete, whatever `total` said.
  if (!hasNextPage) return { items, total: items.length }
  const last = data.pages[data.pages.length - 1]
  return { items, total: Math.max(last.total, items.length) }
}

export function useFlattenedPages<T extends { id: string }>(
  data: { pages: Page<T>[] } | undefined,
  hasNextPage: boolean,
): { items: T[]; total: number } {
  return useMemo(() => flattenPages(data, hasNextPage), [data, hasNextPage])
}
