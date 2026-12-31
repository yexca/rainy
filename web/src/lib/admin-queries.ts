import { queryOptions } from '@tanstack/react-query'

import { api } from '@/lib/api/endpoints'
import type { RenameSample, SplitSample } from '@/lib/api/types'
import { queryKeys } from '@/lib/query-keys'

export const adminKeys = {
  all: ['admin'] as const,
  users: ['admin', 'users'] as const,
  libraries: ['admin', 'libraries'] as const,
  libraryFolders: ['admin', 'library-folders'] as const,
  scan: ['admin', 'scan'] as const,
  settings: ['admin', 'settings'] as const,
  renamePreview: (pattern: string, sample: RenameSample) => ['admin', 'rename-preview', pattern, sample] as const,
  splitPreview: (sample: SplitSample) => ['admin', 'split-preview', sample] as const,
  stats: ['admin', 'stats'] as const,
  system: ['admin', 'system'] as const,
  ytdlp: ['admin', 'ytdlp'] as const,
  sources: ['admin', 'sources'] as const,
  scrobbling: ['admin', 'scrobbling'] as const,
}

export const librariesQuery = queryOptions({
  queryKey: adminKeys.libraries,
  queryFn: ({ signal }) => api.admin.libraries.list({ signal }),
  select: (libraries) => libraries.filter((library) => !library.removedAt),
})

export const manageLibrariesQuery = queryOptions({
  queryKey: queryKeys.manageLibraries,
  queryFn: ({ signal }) => api.manage.libraries({ signal }),
})

export const stagingCountQuery = queryOptions({
  queryKey: queryKeys.manageStagingCount,
  queryFn: async ({ signal }) => (await api.manage.staging.count({ signal })).count,
})

export const librariesWithRemovedQuery = queryOptions({
  queryKey: adminKeys.libraries,
  queryFn: ({ signal }) => api.admin.libraries.list({ signal }),
})

export const settingsQuery = queryOptions({
  queryKey: adminKeys.settings,
  queryFn: ({ signal }) => api.admin.settings.get({ signal }),
})

export const sourcesQuery = queryOptions({
  queryKey: adminKeys.sources,
  queryFn: ({ signal }) => api.admin.sources.get({ signal }),
})

export const scrobblingQuery = queryOptions({
  queryKey: adminKeys.scrobbling,
  queryFn: ({ signal }) => api.admin.scrobbling.get({ signal }),
})

export const ytdlpQuery = queryOptions({
  queryKey: adminKeys.ytdlp,
  queryFn: ({ signal }) => api.admin.ytdlp.get({ signal }),
})

// Same as `model.DefaultSettings` in Go.
export const DEFAULT_RENAME_PATTERN = '{albumartist}/{album}/[{disc}-]{track:2} {title}'

