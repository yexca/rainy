import { apiUrl, request, seg, upload, type CallOptions, type UploadProgress } from './client'
import type {
  Album,
  AlbumDetail,
  Artist,
  ArtistAliases,
  ArtistDetail,
  ArtistGroup,
  ArtistMember,
  ArtistLetter,
  AppPassword,
  AuthStatus,
  BatchResult,
  BilibiliQRState,
  Bookmark,
  CookieSaveResult,
  CoverColors,
  DailyMix,
  DemoInfo,
  DownloadFormat,
  DownloadJob,
  DownloadSite,
  DownloadsStatus,
  EditLogEntry,
  EncodingFix,
  FolderListing,
  FolderTextPreview,
  Genre,
  GroupCandidate,
  Home,
  Issue,
  IssueReport,
  IssueType,
  LibraryFolder,
  LibraryInfo,
  LibraryPurge,
  LibraryStats,
  ListeningReport,
  LxSource,
  LxSourcesInfo,
  Loudness,
  Lyrics,
  MergedArtist,
  MetadataLyrics,
  MetadataProviderId,
  MetadataResult,
  MetadataStatus,
  NextInput,
  OnlinePlatform,
  OnlineQualityType,
  OnlineSearchResult,
  OnlineSong,
  OnlineStatus,
  Page,
  Placement,
  Play,
  PlayQueue,
  PlayReport,
  PlayResults,
  Playlist,
  PlaylistDetail,
  PlaylistImportPreview,
  Preferences,
  Programs,
  ProgramShow,
  RadioStation,
  RelinkCandidate,
  RenamePlan,
  RenameSample,
  SavedPlaylist,
  ScanStatus,
  ScrobbleAccount,
  ScrobbleService,
  ScrobblingAdmin,
  SearchResult,
  SessionInfo,
  Settings,
  SplitSample,
  SongPicks,
  StagedConflictPolicy,
  StagedImportResult,
  StagedItem,
  StarType,
  SystemInfo,
  TagEdit,
  TagMap,
  TotpSetup,
  Track,
  TrackSegment,
  TrackTags,
  TrashEntry,
  User,
  WeeklyMix,
  YtdlpInfo,
} from './types'

export type { CallOptions, UploadProgress } from './client'

export type SortOrder = 'asc' | 'desc'

export interface PageParams {
  offset?: number
  limit?: number
}

export interface SeedParam { seed?: number }

export type AlbumSort =
  | 'name' | 'artist' | 'year' | 'recent' | 'random' | 'played' | 'frequent' | 'starred' | 'rating'
  | 'songCount' | 'duration'

export interface AlbumListParams extends PageParams, SeedParam {
  q?: string
  sort?: AlbumSort
  order?: SortOrder
  artistId?: string
  genre?: string
  fromYear?: number
  toYear?: number
  starred?: boolean
  libraryId?: number
  programs?: ProgramsFilter
}

export type ProgramsFilter = 'include' | 'only'

export type ArtistSort = 'name' | 'albumCount' | 'songCount' | 'played' | 'frequent' | 'random' | 'recent'

export interface ArtistListParams extends PageParams, SeedParam {
  q?: string
  sort?: ArtistSort
  order?: SortOrder
  all?: boolean
  starred?: boolean
}
export type ArtistIndexParams = Omit<ArtistListParams, 'sort' | 'seed' | 'offset' | 'limit'>

export type TrackSort =
  | 'title' | 'artist' | 'album' | 'albumArtist' | 'year' | 'duration' | 'recent' | 'updated' | 'played'
  | 'frequent' | 'rating' | 'starred' | 'random' | 'path' | 'track' | 'size' | 'bitrate' | 'suffix'

export interface TrackListParams extends PageParams, SeedParam {
  q?: string
  sort?: TrackSort
  order?: SortOrder
  albumId?: string
  artistId?: string
  genre?: string
  starred?: boolean
  fromYear?: number
  toYear?: number
  libraryId?: number
  dir?: string
  dirPrefix?: string
  missing?: 'include' | 'only'
  ids?: string[]
  programs?: ProgramsFilter
}

export interface SearchParams {
  q: string
  artists?: number
  albums?: number
  tracks?: number
}

export interface RandomParams {
  size?: number
  genre?: string
  fromYear?: number
  toYear?: number
}

export interface Credentials { username: string; password: string }
export interface SetupInput extends Credentials { setupCode: string }
export interface LoginInput extends Credentials { code?: string }
export interface TotpInput { password: string; code: string }
export interface UpdateMeInput { displayName?: string; email?: string }
export interface ChangePasswordInput { currentPassword: string; newPassword: string }

export interface StarInput { type: StarType; ids: string[]; starred: boolean; ageMs: number }
export interface RatingInput { type: StarType; id: string; rating: number; ageMs: number }
export interface ListeningReportParams { period?: string; from?: number; to?: number; tz?: string; limit?: number }
export interface ListeningHistoryParams { period?: string; from?: number; to?: number; tz?: string; offset?: number; limit?: number }
export interface PlaysInput { player: string; plays: PlayReport[] }
export interface NowPlayingInput { trackId: string; player: string }

export type Starred = SearchResult

export interface CreatePlaylistInput { name: string; comment?: string; public?: boolean; trackIds?: string[] }
export interface UpdatePlaylistInput { name?: string; comment?: string; public?: boolean }

export interface SaveQueueInput {
  trackIds: string[]
  currentId: string
  positionMs: number
  currentIndex?: number
  segments?: number[]
  ageMs: number
  player?: string
}

export interface RadioInput { name: string; streamUrl: string; homepageUrl?: string }

export type StreamFormat = 'raw' | 'mp3' | 'opus' | 'aac'
export interface StreamOptions {
  format?: StreamFormat
  bitrate?: number
  offset?: number
}

export interface SetCoverInput {
  file: Blob
  fileName?: string
  trackIds?: string[]
  albumId?: string
  embed?: boolean
  saveToFolder?: boolean
}
export interface RemoveCoverInput { trackIds?: string[]; albumId?: string; removeFolderImage?: boolean }
export type SegmentInput = Omit<TrackSegment, 'position' | 'instrumental'>
export interface SetLyricsInput { text: string; target: 'embedded' | 'lrc' }
export interface RenameInput { trackIds: string[]; pattern: string }

export type UploadItem = File | { file: Blob; path: string }
export interface UploadInput {
  files: UploadItem[]
  libraryId: number
  dir?: string
  organize?: boolean
}
export interface UploadCallOptions {
  signal?: AbortSignal
  onProgress?: (progress: UploadProgress) => void
}

export interface FolderParams { libraryId: number; dir?: string }
export interface IssuesParams extends PageParams { type: IssueType }
export interface EncodingInput { trackIds?: string[]; apply: boolean }
export interface EncodingResult { items: EncodingFix[]; result?: BatchResult }
export interface EditLogParams extends PageParams { trackId?: string }
export interface Purged { purged: number }
export interface StartDownloadInput {
  url: string
  libraryId: number
  dir?: string
  organize?: boolean
  format?: DownloadFormat
  playlist?: boolean
  review?: boolean
}
export interface MetadataSearchParams { provider: MetadataProviderId; q: string; limit?: number; region?: string }
export interface OnlineSearchParams { platform: OnlinePlatform; q: string; page?: number; limit?: number }
export interface OnlineDownloadInput {
  songs: OnlineSong[]
  quality: OnlineQualityType
  libraryId: number
  dir?: string
  organize?: boolean
  lyrics?: boolean
  cover?: boolean
  review?: boolean
}
export interface StagedUpdateInput { tags?: TagMap; libraryId?: number; dir?: string; organize?: boolean }
export interface ImportSourceInput { script?: string; url?: string }
export interface UpdateSourceInput { enabled?: boolean; allowUpdateAlert?: boolean }

export interface CreateUserInput {
  username: string
  password: string
  displayName?: string
  email?: string
  isAdmin?: boolean
  canManage?: boolean
  canDownload?: boolean
  restrictLibraries?: boolean
  libraryIds?: number[]
  libraryFolders?: LibraryFolder[]
}
export type UpdateUserInput = Partial<CreateUserInput>
export interface LibraryInput { name: string; path: string; program?: boolean }
export interface StartScanInput { full?: boolean; libraryId?: number }

function uploadName(item: UploadItem): [Blob, string] {
  if (item instanceof File) return [item, item.webkitRelativePath || item.name]
  return [item.file, item.path]
}

const noAuthRedirect = { skipAuthHandler: true } as const

export const api = {
  auth: {
    status: (opts?: CallOptions) => request<AuthStatus>('/auth/status', { ...opts, ...noAuthRedirect }),
    setup: (body: SetupInput) => request<User>('/auth/setup', { method: 'POST', body, ...noAuthRedirect }),
    login: (body: LoginInput) => request<User>('/auth/login', { method: 'POST', body, ...noAuthRedirect }),
    logout: () => request<void>('/auth/logout', { method: 'POST', ...noAuthRedirect }),
  },
  demo: {
    info: (opts?: CallOptions) => request<DemoInfo>('/demo', opts),
  },
  me: {
    get: (opts?: CallOptions) => request<User>('/me', opts),
    update: (body: UpdateMeInput) => request<User>('/me', { method: 'PUT', body }),
    preferences: {
      get: (opts?: CallOptions) => request<Preferences>('/me/preferences', opts),
      update: (body: Partial<Omit<Preferences, 'updatedAt'>>) => request<Preferences>('/me/preferences', { method: 'PUT', body }),
    },
    changePassword: (body: ChangePasswordInput) => request<void>('/me/password', { method: 'PUT', body }),
    createApiKey: () => request<{ apiKey: string }>('/me/apikey', { method: 'POST' }),
    deleteApiKey: () => request<void>('/me/apikey', { method: 'DELETE' }),
    totp: {
      setup: () => request<TotpSetup>('/me/totp/setup', { method: 'POST' }),
      cancelSetup: () => request<void>('/me/totp/setup', { method: 'DELETE' }),
      enable: (body: TotpInput) => request<AppPassword>('/me/totp', { method: 'PUT', body }),
      disable: (body: TotpInput) => request<User>('/me/totp', { method: 'DELETE', body }),
    },
    newAppPassword: () => request<AppPassword>('/me/app-password', { method: 'POST' }),
    sessions: {
      list: (opts?: CallOptions) => request<SessionInfo[]>('/me/sessions', opts),
      end: (id: string) => request<void>(`/me/sessions/${seg(id)}`, { method: 'DELETE' }),
      endOthers: () => request<void>('/me/sessions', { method: 'DELETE' }),
    },
    scrobbling: {
      get: (opts?: CallOptions) => request<ScrobbleAccount[]>('/me/scrobbling', opts),
      lastfmAuth: (callback: string) =>
        request<{ url: string }>('/me/scrobbling/lastfm/auth', { method: 'POST', body: { callback } }),
      linkLastfm: (body: { token: string; state: string }) =>
        request<ScrobbleAccount>('/me/scrobbling/lastfm', { method: 'POST', body }),
      linkListenBrainz: (token: string) =>
        request<ScrobbleAccount>('/me/scrobbling/listenbrainz', { method: 'POST', body: { token } }),
      setEnabled: (service: ScrobbleService, enabled: boolean) =>
        request<ScrobbleAccount>(`/me/scrobbling/${seg(service)}`, { method: 'PUT', body: { enabled } }),
      unlink: (service: ScrobbleService) => request<void>(`/me/scrobbling/${seg(service)}`, { method: 'DELETE' }),
    },
  },

  home: (params: { reshuffle?: boolean } = {}, opts?: CallOptions) =>
    request<Home>('/home', { ...opts, query: { ...params } }),
  albums: {
    list: (params: AlbumListParams = {}, opts?: CallOptions) =>
      request<Page<Album>>('/albums', { ...opts, query: { ...params } }),
    get: (id: string, opts?: CallOptions) => request<AlbumDetail>(`/albums/${seg(id)}`, opts),
  },
  artists: {
    list: (params: ArtistListParams = {}, opts?: CallOptions) =>
      request<Page<Artist>>('/artists', { ...opts, query: { ...params } }),
    index: (params: ArtistIndexParams = {}, opts?: CallOptions) =>
      request<ArtistLetter[]>('/artists/index', { ...opts, query: { ...params } }),
    get: (id: string, opts?: CallOptions) => request<ArtistDetail>(`/artists/${seg(id)}`, opts),
    similar: (id: string, opts?: CallOptions) => request<Artist[]>(`/artists/${seg(id)}/similar`, opts),
  },
  tracks: {
    list: (params: TrackListParams = {}, opts?: CallOptions) =>
      request<Page<Track>>('/tracks', { ...opts, query: { ...params } }),
    get: (id: string, opts?: CallOptions) => request<Track>(`/tracks/${seg(id)}`, opts),
    segments: (id: string, opts?: CallOptions) => request<TrackSegment[]>(`/tracks/${seg(id)}/segments`, opts),
  },
  genres: (opts?: CallOptions) => request<Genre[]>('/genres', opts),
  search: (params: SearchParams, opts?: CallOptions) =>
    request<SearchResult>('/search', { ...opts, query: { ...params } }),
  starred: (opts?: CallOptions) => request<Starred>('/starred', opts),
  random: (params: RandomParams = {}, opts?: CallOptions) =>
    request<Track[]>('/random', { ...opts, query: { ...params } }),
  recentTracks: (params: { limit?: number } = {}, opts?: CallOptions) =>
    request<Track[]>('/recent-tracks', { ...opts, query: { ...params } }),
  programs: (opts?: CallOptions) => request<ProgramShow[]>('/programs', opts),
  bookmarks: {
    list: (trackIds: string[], opts?: CallOptions) =>
      request<Bookmark[]>('/bookmarks', { ...opts, query: { trackIds: trackIds.join(',') } }),
    save: (trackId: string, body: { positionMs: number; ageMs: number }, opts?: CallOptions) =>
      request<Bookmark>(`/bookmarks/${seg(trackId)}`, { ...opts, method: 'PUT', body }),
    delete: (trackId: string, params: { ageMs: number }, opts?: CallOptions) =>
      request<void>(`/bookmarks/${seg(trackId)}`, { ...opts, method: 'DELETE', query: { ...params } }),
  },

  listening: {
    report: (params: ListeningReportParams = {}, opts?: CallOptions) =>
      request<ListeningReport>('/listening/report', { ...opts, query: { ...params } }),
    history: (params: ListeningHistoryParams = {}, opts?: CallOptions) =>
      request<Page<Play>>('/listening/history', { ...opts, query: { ...params } }),
  },

  recommend: {
    next: (body: NextInput, opts?: CallOptions) =>
      request<{ tracks: Track[] }>('/recommend/next', { ...opts, method: 'POST', body }),
    daily: (params: { tz?: string } = {}, opts?: CallOptions) =>
      request<DailyMix>('/recommend/daily', { ...opts, query: { ...params } }),
    weekly: (params: { tz?: string } = {}, opts?: CallOptions) =>
      request<WeeklyMix>('/recommend/weekly', { ...opts, query: { ...params } }),
    picks: (opts?: CallOptions) => request<SongPicks>('/recommend/picks', opts),
  },

  star: (body: StarInput) => request<void>('/star', { method: 'POST', body }),
  rating: (body: RatingInput) => request<void>('/rating', { method: 'POST', body }),
  plays: (body: PlaysInput, opts?: CallOptions) => request<PlayResults>('/plays', { ...opts, method: 'POST', body }),
  nowPlaying: (body: NowPlayingInput, opts?: CallOptions) =>
    request<void>('/now-playing', { ...opts, method: 'POST', body }),

  playlists: {
    previewImport: (body: { text: string; baseDir?: string; libraryId?: number }) =>
      request<PlaylistImportPreview>('/playlists/import/preview', { method: 'POST', body }),
    exportUrl: (id: string) => apiUrl(`/playlists/${seg(id)}/export`),
    list: (opts?: CallOptions) => request<Playlist[]>('/playlists', opts),
    create: (body: CreatePlaylistInput) => request<SavedPlaylist>('/playlists', { method: 'POST', body }),
    get: (id: string, opts?: CallOptions) => request<PlaylistDetail>(`/playlists/${seg(id)}`, opts),
    update: (id: string, body: UpdatePlaylistInput) =>
      request<SavedPlaylist>(`/playlists/${seg(id)}`, { method: 'PUT', body }),
    delete: (id: string) => request<void>(`/playlists/${seg(id)}`, { method: 'DELETE' }),
    addTracks: (id: string, trackIds: string[]) =>
      request<SavedPlaylist>(`/playlists/${seg(id)}/tracks`, { method: 'POST', body: { trackIds } }),
    setTracks: (id: string, trackIds: string[], ifVersion: string) =>
      request<SavedPlaylist>(`/playlists/${seg(id)}/tracks`, { method: 'PUT', body: { trackIds, ifVersion } }),
    removeTracks: (id: string, positions: number[], ifVersion: string) =>
      request<SavedPlaylist>(`/playlists/${seg(id)}/tracks`, { method: 'DELETE', body: { positions, ifVersion } }),
  },
  queue: {
    get: (opts?: CallOptions) => request<PlayQueue>('/queue', opts),
    save: (body: SaveQueueInput, opts?: CallOptions) => request<Pick<PlayQueue, 'updatedAt'>>('/queue', { ...opts, method: 'PUT', body }),
  },
  radios: {
    list: (opts?: CallOptions) => request<RadioStation[]>('/radios', opts),
    create: (body: RadioInput) => request<RadioStation>('/radios', { method: 'POST', body }),
    update: (id: string, body: RadioInput) => request<RadioStation>(`/radios/${seg(id)}`, { method: 'PUT', body }),
    delete: (id: string) => request<void>(`/radios/${seg(id)}`, { method: 'DELETE' }),
  },

  coverColors: (coverArt: string, opts?: CallOptions) => request<CoverColors | null>(`/cover/${seg(coverArt)}/colors`, opts),
  lyrics: (trackId: string, params: { segment?: number } = {}, opts?: CallOptions) =>
    request<Lyrics>(`/lyrics/${seg(trackId)}`, { ...opts, query: { ...params } }),
  loudness: (trackId: string, params: { sound?: boolean } = {}, opts?: CallOptions) =>
    request<Loudness>(`/loudness/${seg(trackId)}`, { ...opts, query: { ...params } }),
  streamUrl: (trackId: string, opts: StreamOptions = {}) =>
    apiUrl(`/stream/${seg(trackId)}`, {
      format: opts.format,
      bitrate: opts.bitrate || undefined,
      offset: opts.offset ? Math.max(0, Math.round(opts.offset * 1000) / 1000) : undefined,
    }),
  downloadUrl: (trackId: string) => apiUrl(`/download/${seg(trackId)}`),
  albumDownloadUrl: (albumId: string) => apiUrl(`/download/album/${seg(albumId)}`),
  eventsUrl: () => apiUrl('/events'),

  manage: {
    artistGroups: (opts?: CallOptions) => request<ArtistGroup[]>('/manage/artist-groups', opts),
    setArtistMembers: (artistId: string, members: string[]) =>
      request<{ members: ArtistMember[] }>(`/manage/artists/${seg(artistId)}/members`, { method: 'PUT', body: { members } }),
    deleteArtistMembers: (artistId: string) => request<void>(`/manage/artists/${seg(artistId)}/members`, { method: 'DELETE' }),
    mergedArtists: (opts?: CallOptions) => request<MergedArtist[]>('/manage/merged-artists', opts),
    setArtistAliases: (artistId: string, aliases: string[], display: string) =>
      request<{ artist: Artist; names: ArtistAliases | null }>(`/manage/artists/${seg(artistId)}/aliases`, {
        method: 'PUT',
        body: { aliases, display },
      }),
    deleteArtistAliases: (artistId: string) => request<void>(`/manage/artists/${seg(artistId)}/aliases`, { method: 'DELETE' }),
    artistMembersMusicBrainz: (artistId: string, opts?: CallOptions) =>
      request<{ candidates: GroupCandidate[] }>(`/manage/artists/${seg(artistId)}/members/musicbrainz`, opts),
    tags: {
      get: (trackId: string, opts?: CallOptions) =>
        request<TrackTags>(`/manage/tracks/${seg(trackId)}/tags`, opts),
      save: (edits: TagEdit[]) => request<BatchResult>('/manage/tags', { method: 'POST', body: { edits } }),
      rebuild: (trackIds: string[]) => request<BatchResult>('/manage/tags/rebuild', { method: 'POST', body: { trackIds } }),
    },
    pictureUrl: (trackId: string, version?: string | number) =>
      apiUrl(`/manage/tracks/${seg(trackId)}/picture`, { v: version }),
    cover: {
      set: (input: SetCoverInput, opts?: CallOptions) => {
        const form = new FormData()
        const name = input.fileName ?? (input.file instanceof File ? input.file.name : 'cover.jpg')
        form.append('file', input.file, name)
        if (input.trackIds?.length) form.append('trackIds', input.trackIds.join(','))
        if (input.albumId) form.append('albumId', input.albumId)
        if (input.embed !== undefined) form.append('embed', String(input.embed))
        if (input.saveToFolder !== undefined) form.append('saveToFolder', String(input.saveToFolder))
        return request<BatchResult>('/manage/cover', { ...opts, method: 'POST', body: form })
      },
      remove: (body: RemoveCoverInput) => request<BatchResult>('/manage/cover', { method: 'DELETE', body }),
    },
    setLyrics: (trackId: string, body: SetLyricsInput) =>
      request<Track>(`/manage/tracks/${seg(trackId)}/lyrics`, { method: 'PUT', body }),
    setSegments: (trackId: string, segments: SegmentInput[]) =>
      request<Track>(`/manage/tracks/${seg(trackId)}/segments`, { method: 'PUT', body: { segments } }),
    relinkCandidates: (trackId: string, opts?: CallOptions) =>
      request<RelinkCandidate[]>(`/manage/tracks/${seg(trackId)}/relink-candidates`, opts),
    relink: (trackId: string, fileTrackId: string) =>
      request<Track>(`/manage/tracks/${seg(trackId)}/relink`, { method: 'POST', body: { fileTrackId } }),
    rename: {
      preview: (body: RenameInput, opts?: CallOptions) =>
        request<{ items: RenamePlan[] }>('/manage/rename/preview', { ...opts, method: 'POST', body }),
      apply: (body: RenameInput) => request<BatchResult>('/manage/rename', { method: 'POST', body }),
    },
    libraries: (opts?: CallOptions) => request<LibraryInfo[]>('/manage/libraries', opts),
    placement: (opts?: CallOptions) => request<Placement>('/manage/placement', opts),
    upload: (input: UploadInput, opts: UploadCallOptions = {}) => {
      const form = new FormData()
      for (const item of input.files) {
        const [blob, name] = uploadName(item)
        form.append('files', blob, name)
      }
      form.append('libraryId', String(input.libraryId))
      if (input.dir) form.append('dir', input.dir)
      if (input.organize !== undefined) form.append('organize', String(input.organize))
      return upload<BatchResult>('/manage/upload', form, opts)
    },
    deleteTracks: (trackIds: string[]) =>
      request<BatchResult>('/manage/delete', { method: 'POST', body: { trackIds } }),
    trash: {
      list: (opts?: CallOptions) => request<TrashEntry[]>('/manage/trash', opts),
      restore: (ids: string[]) => request<BatchResult>('/manage/trash/restore', { method: 'POST', body: { ids } }),
      purge: (ids?: string[]) => request<Purged>('/manage/trash/purge', { method: 'POST', body: ids ? { ids } : {} }),
    },
    missing: {
      purge: (trackIds?: string[]) =>
        request<Purged>('/manage/missing/purge', { method: 'POST', body: trackIds ? { trackIds } : {} }),
    },
    programFolders: {
      list: (opts?: CallOptions) => request<Programs>('/manage/program-folders', opts),
      mark: (body: { libraryId: number; path: string }) =>
        request<Programs>('/manage/program-folders', { method: 'PUT', body }),
      unmark: (body: { libraryId: number; path: string }) =>
        request<Programs>('/manage/program-folders', { method: 'DELETE', body }),
    },
    folders: {
      list: (params: FolderParams, opts?: CallOptions) =>
        request<FolderListing>('/manage/folders', { ...opts, query: { ...params } }),
      rescan: (body: { libraryId: number; dir: string }) =>
        request<void>('/manage/folders/rescan', { method: 'POST', body }),
      imageUrl: (libraryId: number, path: string, version?: string | number) =>
        apiUrl('/manage/folders/file', { libraryId, path, v: version }),
      text: (params: { libraryId: number; path: string }, opts?: CallOptions) =>
        request<FolderTextPreview>('/manage/folders/text', { ...opts, query: { ...params } }),
    },
    issues: {
      summary: (opts?: CallOptions) => request<IssueReport>('/manage/issues/summary', opts),
      check: () => request<IssueReport>('/manage/issues/check', { method: 'POST' }),
      list: (params: IssuesParams, opts?: CallOptions) =>
        request<Page<Issue>>('/manage/issues', { ...opts, query: { ...params } }),
    },
    encoding: (body: EncodingInput) => request<EncodingResult>('/manage/encoding', { method: 'POST', body }),
    log: (params: EditLogParams = {}, opts?: CallOptions) =>
      request<Page<EditLogEntry>>('/manage/log', { ...opts, query: { ...params } }),
    metadata: {
      status: (opts?: CallOptions) => request<MetadataStatus>('/manage/metadata', opts),
      search: (params: MetadataSearchParams, opts?: CallOptions) =>
        request<{ items: MetadataResult[] }>('/manage/metadata/search', { ...opts, query: { ...params } }),
      lyrics: (provider: MetadataProviderId, id: string, opts?: CallOptions) =>
        request<MetadataLyrics>('/manage/metadata/lyrics', { ...opts, query: { provider, id } }),
      coverUrl: (url: string) => apiUrl('/manage/metadata/cover', { url }),
    },
    downloads: {
      status: (opts?: CallOptions) => request<DownloadsStatus>('/manage/downloads', opts),
      start: (body: StartDownloadInput) => request<DownloadJob>('/manage/downloads', { method: 'POST', body }),
      remove: (id: string) => request<void>(`/manage/downloads/${seg(id)}`, { method: 'DELETE' }),
    },
    online: {
      status: (opts?: CallOptions) => request<OnlineStatus>('/manage/online', opts),
      search: (params: OnlineSearchParams, opts?: CallOptions) =>
        request<OnlineSearchResult>('/manage/online/search', { ...opts, query: { ...params } }),
      coverUrl: (url: string) => apiUrl('/manage/online/cover', { url }),
      download: (body: OnlineDownloadInput) =>
        request<{ jobs: DownloadJob[] }>('/manage/online/downloads', { method: 'POST', body }),
    },
    staging: {
      list: (opts?: CallOptions) => request<{ items: StagedItem[] }>('/manage/staging', opts),
      count: (opts?: CallOptions) => request<{ count: number }>('/manage/staging/count', opts),
      update: (id: string, body: StagedUpdateInput) => request<StagedItem>(`/manage/staging/${seg(id)}`, { method: 'PATCH', body }),
      pictureUrl: (id: string, version?: string | number) => apiUrl(`/manage/staging/${seg(id)}/picture`, { v: version }),
      import: (ids: string[], onConflict: StagedConflictPolicy) =>
        request<StagedImportResult>('/manage/staging/import', { method: 'POST', body: { ids, onConflict } }),
      discard: (ids: string[]) => request<{ discarded: number }>('/manage/staging/discard', { method: 'POST', body: { ids } }),
    },
  },

  admin: {
    users: {
      list: (opts?: CallOptions) => request<User[]>('/admin/users', opts),
      create: (body: CreateUserInput) => request<User>('/admin/users', { method: 'POST', body }),
      update: (id: string, body: UpdateUserInput) =>
        request<User>(`/admin/users/${seg(id)}`, { method: 'PUT', body }),
      delete: (id: string) => request<void>(`/admin/users/${seg(id)}`, { method: 'DELETE' }),
      resetTotp: (id: string) => request<User>(`/admin/users/${seg(id)}/totp`, { method: 'DELETE' }),
    },
    libraries: {
      list: (opts?: CallOptions) => request<LibraryInfo[]>('/admin/libraries', opts),
      create: (body: LibraryInput) => request<LibraryInfo>('/admin/libraries', { method: 'POST', body }),
      update: (id: number, body: Partial<LibraryInput>) =>
        request<LibraryInfo>(`/admin/libraries/${seg(id)}`, { method: 'PUT', body }),
      delete: (id: number) => request<void>(`/admin/libraries/${seg(id)}`, { method: 'DELETE' }),
      restore: (id: number) => request<LibraryInfo>(`/admin/libraries/${seg(id)}/restore`, { method: 'POST' }),
      purge: (id: number) => request<LibraryPurge>(`/admin/libraries/${seg(id)}/purge`, { method: 'POST' }),
    },
    scan: {
      status: (opts?: CallOptions) => request<ScanStatus>('/admin/scan', opts),
      start: (body: StartScanInput = {}) => request<ScanStatus>('/admin/scan', { method: 'POST', body }),
    },
    settings: {
      get: (opts?: CallOptions) => request<Settings>('/admin/settings', opts),
      update: (body: Partial<Settings>) => request<Settings>('/admin/settings', { method: 'PUT', body }),
      renamePreview: (body: { pattern: string; sample: RenameSample }, opts?: CallOptions) =>
        request<{ path: string }>('/admin/settings/rename-preview', { ...opts, method: 'POST', body }),
      splitPreview: (body: SplitSample, opts?: CallOptions) =>
        request<{ artists: string[] }>('/admin/settings/split-preview', { ...opts, method: 'POST', body }),
    },
    stats: (opts?: CallOptions) => request<LibraryStats>('/admin/stats', opts),
    system: (opts?: CallOptions) => request<SystemInfo>('/admin/system', opts),
    clearCache: () => request<{ freed: number }>('/admin/cache/clear', { method: 'POST' }),
    scrobbling: {
      get: (opts?: CallOptions) => request<ScrobblingAdmin>('/admin/scrobbling', opts),
      setLastfm: (body: { apiKey?: string; secret?: string }) =>
        request<ScrobblingAdmin>('/admin/scrobbling/lastfm', { method: 'PUT', body }),
    },
    ytdlp: {
      get: (opts?: CallOptions) => request<YtdlpInfo>('/admin/ytdlp', opts),
      check: () => request<YtdlpInfo>('/admin/ytdlp/check', { method: 'POST' }),
      install: () => request<YtdlpInfo>('/admin/ytdlp/install', { method: 'POST' }),
      setCookies: (site: DownloadSite, text: string) =>
        request<CookieSaveResult>(`/admin/ytdlp/cookies/${seg(site)}`, { method: 'PUT', body: { text } }),
      deleteCookies: (site: DownloadSite) => request<void>(`/admin/ytdlp/cookies/${seg(site)}`, { method: 'DELETE' }),
      bilibiliQr: {
        get: (opts?: CallOptions) => request<BilibiliQRState>('/admin/ytdlp/bilibili/qr', opts),
        start: () => request<BilibiliQRState>('/admin/ytdlp/bilibili/qr', { method: 'POST' }),
        cancel: () => request<BilibiliQRState>('/admin/ytdlp/bilibili/qr', { method: 'DELETE' }),
      },
    },
    sources: {
      get: (opts?: CallOptions) => request<LxSourcesInfo>('/admin/sources', opts),
      import: (body: ImportSourceInput) => request<LxSource>('/admin/sources', { method: 'POST', body }),
      update: (id: string, body: UpdateSourceInput) =>
        request<LxSource>(`/admin/sources/${seg(id)}`, { method: 'PUT', body }),
      remove: (id: string) => request<void>(`/admin/sources/${seg(id)}`, { method: 'DELETE' }),
      reorder: (ids: string[]) => request<LxSourcesInfo>('/admin/sources/order', { method: 'PUT', body: { ids } }),
      reload: (id: string) => request<LxSource>(`/admin/sources/${seg(id)}/reload`, { method: 'POST' }),
      refresh: (id: string) => request<LxSource>(`/admin/sources/${seg(id)}/refresh`, { method: 'POST' }),
    },
  },
} as const

export type Api = typeof api
