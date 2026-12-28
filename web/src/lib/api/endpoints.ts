/**
 * Typed functions for every native API endpoint (docs/architecture/contract.md §7).
 *
 * Conventions:
 * - Areas with several endpoints are namespaces (`api.albums.list`, `api.albums.get`), single
 *   endpoints are plain functions (`api.home()`, `api.search({q})`).
 * - GET functions take an optional trailing {@link CallOptions} so React Query's `signal` can be
 *   passed through: `queryFn: ({ signal }) => api.albums.get(id, { signal })`.
 * - URL builders (`streamUrl`, `downloadUrl`, …) return same-origin paths for `<audio>`/`<a>`.
 *   Cover images: use `coverUrl` from `@/lib/cover`.
 */
import { batches } from '@/lib/batches'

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
  MixInput,
  OnlinePlatform,
  OnlineQualityType,
  OnlineSearchResult,
  OnlineSong,
  OnlineStatus,
  Page,
  Placement,
  Play,
  PlayOrigin,
  PlayQueue,
  Playlist,
  PlaylistDetail,
  PlaylistImportPreview,
  Programs,
  ProgramShow,
  RadioStation,
  RelinkCandidate,
  RenamePlan,
  ScanStatus,
  ScrobbleAccount,
  ScrobbleService,
  ScrobblingAdmin,
  SearchResult,
  Settings,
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

// ---------------------------------------------------------------------------------------------
// Parameter & body types
// ---------------------------------------------------------------------------------------------

export type SortOrder = 'asc' | 'desc'

export interface PageParams {
  offset?: number
  /** Default 50, max 1000. */
  limit?: number
}

/**
 * With `sort: 'random'`, an integer from 1 to 4294967295 that fixes the order, so the pages of
 * a list fit together. Without it every request draws its own order.
 */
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
  /** Program shows are left out unless asked for (or the list is the starred albums). */
  programs?: ProgramsFilter
}

/** `include`: program shows / episodes too; `only`: nothing else. Ignored for random order. */
export type ProgramsFilter = 'include' | 'only'

export type ArtistSort = 'name' | 'albumCount' | 'songCount' | 'played' | 'frequent' | 'random' | 'recent'

export interface ArtistListParams extends PageParams, SeedParam {
  q?: string
  sort?: ArtistSort
  order?: SortOrder
  /** Include artists without albums of their own (track artists only). */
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
  /** Managers only: include missing tracks, or list only missing ones. */
  missing?: 'include' | 'only'
  ids?: string[]
  /** Program episodes are left out unless asked for, or the list is narrowed to ids, an album, a folder or the starred songs. */
  programs?: ProgramsFilter
}

export interface SearchParams {
  q: string
  /** Max artists (default 6). */
  artists?: number
  /** Max albums (default 12). */
  albums?: number
  /** Max tracks (default 30). */
  tracks?: number
}

export interface RandomParams {
  /** Default 50, max 500. */
  size?: number
  genre?: string
  fromYear?: number
  toYear?: number
}

export interface Credentials { username: string; password: string }
/** First-run setup: the administrator's credentials and the setup code from the server log (401 `setup_code_invalid` without it). */
export interface SetupInput extends Credentials { setupCode: string }
/** A user with two-factor sign-in on adds `code`; without it the login answers 401 `totp_required`. */
export interface LoginInput extends Credentials { code?: string }
/** Turning two-factor sign-in on or off: the account password and a code from the authenticator app. */
export interface TotpInput { password: string; code: string }
export interface UpdateMeInput { displayName?: string; email?: string }
export interface ChangePasswordInput { currentPassword: string; newPassword: string }

export interface StarInput { type: StarType; ids: string[]; starred: boolean }
export interface RatingInput { type: StarType; id: string; /** 0 clears, 1–5. */ rating: number }
/** `/api/listening/report`: plays with from <= playedAt < to (unix ms; 0 = since the first play / now). */
export interface ListeningReportParams { from?: number; to?: number; /** IANA time zone for days and hours. */ tz?: string; limit?: number }
export interface ListeningHistoryParams { from?: number; to?: number; offset?: number; limit?: number }
export interface ScrobbleInput {
  trackId: string
  submission: boolean
  /** unix ms */
  time?: number
  /** How the song of a completed play got into the queue; omitted when that isn't known. */
  origin?: PlayOrigin
}
export interface SkipInput { trackId: string }

/** `/api/starred` response (same shape as a search result). */
export type Starred = SearchResult

export interface CreatePlaylistInput { name: string; comment?: string; public?: boolean; trackIds?: string[] }
export interface UpdatePlaylistInput { name?: string; comment?: string; public?: boolean }

export interface SaveQueueInput {
  trackIds: string[]
  currentId: string
  positionMs: number
  /** Index of the current entry in `trackIds` (disambiguates a song queued twice). */
  currentIndex?: number
  /** Segment position of each entry (0 = the whole track). */
  segments?: number[]
}

export interface RadioInput { name: string; streamUrl: string; homepageUrl?: string }

export type StreamFormat = 'raw' | 'mp3' | 'opus' | 'aac'
export interface StreamOptions {
  /** `raw` (or omitted) streams the original file unless `bitrate` forces a transcode. */
  format?: StreamFormat
  /** kbps */
  bitrate?: number
  /** Start offset in seconds (transcoded streams). */
  offset?: number
}

// ---- manage
export interface SetCoverInput {
  file: Blob
  /** File name sent with the upload (defaults to `File.name` or `cover.jpg`). */
  fileName?: string
  trackIds?: string[]
  albumId?: string
  /** Embed into the audio files (default true). */
  embed?: boolean
  /** Also save as the folder image (default false). */
  saveToFolder?: boolean
}
export interface RemoveCoverInput { trackIds?: string[]; albumId?: string; removeFolderImage?: boolean }
/** A song of `manage.setSegments`, in milliseconds (in time order, at least a second, not overlapping). */
export type SegmentInput = Omit<TrackSegment, 'position'>
export interface SetLyricsInput { /** Empty text removes the lyrics. */ text: string; target: 'embedded' | 'lrc' }
export interface RenameInput { trackIds: string[]; pattern: string }

/** A file to upload; `path` may contain sub-directories (folder uploads). */
export type UploadItem = File | { file: Blob; path: string }
export interface UploadInput {
  files: UploadItem[]
  libraryId: number
  /** Target directory (library-relative). */
  dir?: string
  /** Place files by the rename pattern (under `dir`). Omit to follow `settings.organizeByTags`. */
  organize?: boolean
}
export interface UploadCallOptions {
  signal?: AbortSignal
  onProgress?: (progress: UploadProgress) => void
}

export interface FolderParams { libraryId: number; dir?: string }
export interface IssuesParams extends PageParams { type: IssueType }
export interface EncodingInput { trackIds: string[]; apply: boolean }
export interface EncodingResult { items: EncodingFix[]; result?: BatchResult }
export interface EditLogParams extends PageParams { trackId?: string }
export interface Purged { purged: number }
export interface StartDownloadInput {
  /** A YouTube, bilibili or SoundCloud link (share text containing one is accepted). */
  url: string
  libraryId: number
  dir?: string
  organize?: boolean
  format?: DownloadFormat
  /** Download the whole playlist the link belongs to (at most 100 entries). */
  playlist?: boolean
  /** Hold the files in Add › Review instead of importing them. Omit to follow `settings.reviewDownloads`. */
  review?: boolean
}
export interface MetadataSearchParams { provider: MetadataProviderId; q: string; limit?: number; region?: string }
export interface OnlineSearchParams { platform: OnlinePlatform; q: string; page?: number; limit?: number }
export interface OnlineDownloadInput {
  songs: OnlineSong[]
  /** The best quality wanted; a lower one is used when the song or the sources lack it. */
  quality: OnlineQualityType
  libraryId: number
  dir?: string
  organize?: boolean
  /** Embed the catalogue's lyrics (with a paired translation when there is one). */
  lyrics?: boolean
  /** Embed the catalogue's cover. */
  cover?: boolean
  /** Hold the files in Add › Review instead of importing them. Omit to follow `settings.reviewDownloads`. */
  review?: boolean
}
/** Changes to a staged download: tags to write (other keys untouched, `[]` deletes) and its destination. */
export interface StagedUpdateInput { tags?: TagMap; libraryId?: number; dir?: string; organize?: boolean }
export interface ImportSourceInput { script?: string; url?: string }
export interface UpdateSourceInput { enabled?: boolean; allowUpdateAlert?: boolean }

// ---- admin
export interface CreateUserInput {
  username: string
  password: string
  displayName?: string
  email?: string
  isAdmin?: boolean
  canManage?: boolean
  canDownload?: boolean
  /** Limit a listener to `libraryIds` and `libraryFolders`; administrators and managers always see every library. */
  restrictLibraries?: boolean
  libraryIds?: number[]
  libraryFolders?: LibraryFolder[]
}
export type UpdateUserInput = Partial<CreateUserInput>
export interface LibraryInput { name: string; path: string; /** A program library: every track is a program episode. */ program?: boolean }
export interface StartScanInput { full?: boolean; libraryId?: number }

// ---------------------------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------------------------

function uploadName(item: UploadItem): [Blob, string] {
  if (item instanceof File) return [item, item.webkitRelativePath || item.name]
  return [item.file, item.path]
}

// ---------------------------------------------------------------------------------------------
// API
// ---------------------------------------------------------------------------------------------

const noAuthRedirect = { skipAuthHandler: true } as const

/** Track ids per `GET /bookmarks` (about 2.5 KB of query string; the server takes up to 1000). */
const BOOKMARK_BATCH = 100

export const api = {
  // ---- §7.1 auth & me
  auth: {
    status: (opts?: CallOptions) => request<AuthStatus>('/auth/status', { ...opts, ...noAuthRedirect }),
    setup: (body: SetupInput) => request<User>('/auth/setup', { method: 'POST', body, ...noAuthRedirect }),
    login: (body: LoginInput) => request<User>('/auth/login', { method: 'POST', body, ...noAuthRedirect }),
    logout: () => request<void>('/auth/logout', { method: 'POST', ...noAuthRedirect }),
  },
  /** Demo servers only: the copyright contact and the music credits. */
  demo: {
    info: (opts?: CallOptions) => request<DemoInfo>('/demo', opts),
  },
  me: {
    get: (opts?: CallOptions) => request<User>('/me', opts),
    update: (body: UpdateMeInput) => request<User>('/me', { method: 'PUT', body }),
    // Wrong current password returns 403; 401 means the session expired and should redirect.
    changePassword: (body: ChangePasswordInput) =>
      request<void>('/me/password', { method: 'PUT', body }),
    createApiKey: () => request<{ apiKey: string }>('/me/apikey', { method: 'POST' }),
    deleteApiKey: () => request<void>('/me/apikey', { method: 'DELETE' }),
    /** Two-factor sign-in. Only `setup` returns the secret; only `enable` and `newAppPassword` the app password. */
    totp: {
      setup: () => request<TotpSetup>('/me/totp/setup', { method: 'POST' }),
      cancelSetup: () => request<void>('/me/totp/setup', { method: 'DELETE' }),
      // A wrong password is 403, a wrong code 400 `totp_invalid`.
      enable: (body: TotpInput) => request<AppPassword>('/me/totp', { method: 'PUT', body }),
      disable: (body: TotpInput) => request<User>('/me/totp', { method: 'DELETE', body }),
    },
    newAppPassword: () => request<AppPassword>('/me/app-password', { method: 'POST' }),
    // ---- §7.8 scrobbling accounts (Last.fm, ListenBrainz)
    scrobbling: {
      get: (opts?: CallOptions) => request<ScrobbleAccount[]>('/me/scrobbling', opts),
      /** Starts the Last.fm web sign-in; open the returned URL. `callback` is where Last.fm sends the browser back. */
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

  // ---- §7.2 library
  /** `reshuffle` picks new Discover albums (otherwise the server keeps them for an hour). */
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
    /** The letters of the list sorted by name, with the same filters (`sort`, `offset` and `limit` do not apply). */
    index: (params: ArtistIndexParams = {}, opts?: CallOptions) =>
      request<ArtistLetter[]>('/artists/index', { ...opts, query: { ...params } }),
    get: (id: string, opts?: CallOptions) => request<ArtistDetail>(`/artists/${seg(id)}`, opts),
    /** Artists of the library sharing genres with this one, best first. */
    similar: (id: string, opts?: CallOptions) => request<Artist[]>(`/artists/${seg(id)}/similar`, opts),
  },
  tracks: {
    list: (params: TrackListParams = {}, opts?: CallOptions) =>
      request<Page<Track>>('/tracks', { ...opts, query: { ...params } }),
    get: (id: string, opts?: CallOptions) => request<Track>(`/tracks/${seg(id)}`, opts),
    /** Songs inside the track's file (empty without a cue sheet). */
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
  /** Program shows with the user's progress, most recent activity first. */
  programs: (opts?: CallOptions) => request<ProgramShow[]>('/programs', opts),
  bookmarks: {
    /**
     * The user's saved positions in these tracks (shared with Subsonic bookmarks), asked for in
     * batches so a long show stays within the server's id limit and proxies' URL limits.
     */
    list: async (trackIds: string[], opts?: CallOptions) => {
      const pages = await Promise.all(
        batches(trackIds, BOOKMARK_BATCH).map((ids) =>
          request<Bookmark[]>('/bookmarks', { ...opts, query: { trackIds: ids.join(',') } }),
        ),
      )
      return pages.flat()
    },
    save: (trackId: string, positionMs: number, opts?: CallOptions) =>
      request<Bookmark>(`/bookmarks/${seg(trackId)}`, { ...opts, method: 'PUT', body: { positionMs } }),
    delete: (trackId: string, opts?: CallOptions) =>
      request<void>(`/bookmarks/${seg(trackId)}`, { ...opts, method: 'DELETE' }),
  },

  // ---- §7.8 listening
  listening: {
    report: (params: ListeningReportParams = {}, opts?: CallOptions) =>
      request<ListeningReport>('/listening/report', { ...opts, query: { ...params } }),
    history: (params: ListeningHistoryParams = {}, opts?: CallOptions) =>
      request<Page<Play>>('/listening/history', { ...opts, query: { ...params } }),
  },

  // ---- §7.9 recommendations
  recommend: {
    mix: (body: MixInput, opts?: CallOptions) => request<Track[]>('/recommend/mix', { ...opts, method: 'POST', body }),
    daily: (params: { tz?: string } = {}, opts?: CallOptions) =>
      request<DailyMix>('/recommend/daily', { ...opts, query: { ...params } }),
    weekly: (params: { tz?: string } = {}, opts?: CallOptions) =>
      request<WeeklyMix>('/recommend/weekly', { ...opts, query: { ...params } }),
    picks: (opts?: CallOptions) => request<SongPicks>('/recommend/picks', opts),
  },

  // ---- §7.3 annotations
  star: (body: StarInput) => request<void>('/star', { method: 'POST', body }),
  rating: (body: RatingInput) => request<void>('/rating', { method: 'POST', body }),
  scrobble: (body: ScrobbleInput, opts?: CallOptions) =>
    request<void>('/scrobble', { ...opts, method: 'POST', body }),
  skip: (body: SkipInput, opts?: CallOptions) => request<void>('/skip', { ...opts, method: 'POST', body }),

  // ---- §7.4 playlists, queue, radio
  playlists: {
    previewImport: (body: { text: string; baseDir?: string; libraryId?: number }) =>
      request<PlaylistImportPreview>('/playlists/import/preview', { method: 'POST', body }),
    exportUrl: (id: string) => apiUrl(`/playlists/${seg(id)}/export`),
    list: (opts?: CallOptions) => request<Playlist[]>('/playlists', opts),
    create: (body: CreatePlaylistInput) => request<Playlist>('/playlists', { method: 'POST', body }),
    get: (id: string, opts?: CallOptions) => request<PlaylistDetail>(`/playlists/${seg(id)}`, opts),
    update: (id: string, body: UpdatePlaylistInput) =>
      request<Playlist>(`/playlists/${seg(id)}`, { method: 'PUT', body }),
    delete: (id: string) => request<void>(`/playlists/${seg(id)}`, { method: 'DELETE' }),
    /** Append tracks. */
    addTracks: (id: string, trackIds: string[]) =>
      request<Playlist>(`/playlists/${seg(id)}/tracks`, { method: 'POST', body: { trackIds } }),
    /** Replace the whole track order. */
    setTracks: (id: string, trackIds: string[]) =>
      request<Playlist>(`/playlists/${seg(id)}/tracks`, { method: 'PUT', body: { trackIds } }),
    /** Remove entries by 0-based position. */
    removeTracks: (id: string, positions: number[]) =>
      request<Playlist>(`/playlists/${seg(id)}/tracks`, { method: 'DELETE', body: { positions } }),
  },
  queue: {
    get: (opts?: CallOptions) => request<PlayQueue>('/queue', opts),
    save: (body: SaveQueueInput, opts?: CallOptions) => request<void>('/queue', { ...opts, method: 'PUT', body }),
  },
  radios: {
    list: (opts?: CallOptions) => request<RadioStation[]>('/radios', opts),
    create: (body: RadioInput) => request<RadioStation>('/radios', { method: 'POST', body }),
    update: (id: string, body: RadioInput) => request<RadioStation>(`/radios/${seg(id)}`, { method: 'PUT', body }),
    delete: (id: string) => request<void>(`/radios/${seg(id)}`, { method: 'DELETE' }),
  },

  // ---- §7.5 media
  lyrics: (trackId: string, opts?: CallOptions) => request<Lyrics>(`/lyrics/${seg(trackId)}`, opts),
  /**
   * Loudness of the track's file; the server measures it the first time. With `sound`, also a file
   * whose stored loudness has no sound span.
   */
  loudness: (trackId: string, params: { sound?: boolean } = {}, opts?: CallOptions) =>
    request<Loudness>(`/loudness/${seg(trackId)}`, { ...opts, query: { ...params } }),
  /** Audio stream URL (`raw` → original file with Range support). */
  streamUrl: (trackId: string, opts: StreamOptions = {}) =>
    apiUrl(`/stream/${seg(trackId)}`, {
      format: opts.format,
      bitrate: opts.bitrate || undefined,
      offset: opts.offset ? Math.max(0, Math.round(opts.offset * 1000) / 1000) : undefined,
    }),
  /** Original file as an attachment (allowed when `AuthStatus.mayDownload`; album zips too). */
  downloadUrl: (trackId: string) => apiUrl(`/download/${seg(trackId)}`),
  /** Whole album as a streamed zip. */
  albumDownloadUrl: (albumId: string) => apiUrl(`/download/album/${seg(albumId)}`),
  /** Server-sent events endpoint (see `useServerEvents`). */
  eventsUrl: () => apiUrl('/events'),

  // ---- §7.6 manage (canManage / admin)
  manage: {
    /** Every group with a member list, by name, with its members. */
    artistGroups: (opts?: CallOptions) => request<ArtistGroup[]>('/manage/artist-groups', opts),
    /** Replace a group's members (names in order; `[]` removes them all). */
    setArtistMembers: (artistId: string, members: string[]) =>
      request<{ members: ArtistMember[] }>(`/manage/artists/${seg(artistId)}/members`, { method: 'PUT', body: { members } }),
    /** Remove a group's member list, also of a group without songs (404 without members). */
    deleteArtistMembers: (artistId: string) => request<void>(`/manage/artists/${seg(artistId)}/members`, { method: 'DELETE' }),
    /** Every artist with other names merged into it, by shown name. */
    mergedArtists: (opts?: CallOptions) => request<MergedArtist[]>('/manage/merged-artists', opts),
    /** Merge names into an artist (in order; `[]` splits them all off) and pick the name it is shown with. */
    setArtistAliases: (artistId: string, aliases: string[], display: string) =>
      request<{ artist: Artist; names: ArtistAliases | null }>(`/manage/artists/${seg(artistId)}/aliases`, {
        method: 'PUT',
        body: { aliases, display },
      }),
    /** Split every merged name off an artist, also of one without songs (404 without aliases). */
    deleteArtistAliases: (artistId: string) => request<void>(`/manage/artists/${seg(artistId)}/aliases`, { method: 'DELETE' }),
    /** The group on MusicBrainz with its members, to prefill the list (403 unless `settings.onlineMetadata`). */
    artistMembersMusicBrainz: (artistId: string, opts?: CallOptions) =>
      request<{ candidates: GroupCandidate[] }>(`/manage/artists/${seg(artistId)}/members/musicbrainz`, opts),
    tags: {
      get: (trackId: string, opts?: CallOptions) =>
        request<TrackTags>(`/manage/tracks/${seg(trackId)}/tags`, opts),
      save: (edits: TagEdit[]) => request<BatchResult>('/manage/tags', { method: 'POST', body: { edits } }),
      rebuild: (trackIds: string[]) => request<BatchResult>('/manage/tags/rebuild', { method: 'POST', body: { trackIds } }),
    },
    /** Embedded picture bytes of a track (404 when none) — for `<img src>`. */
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
    /** Replace the songs of a track (writes its `.cue` sheet; none removes it). */
    setSegments: (trackId: string, segments: SegmentInput[]) =>
      request<Track>(`/manage/tracks/${seg(trackId)}/segments`, { method: 'PUT', body: { segments } }),
    /** Live tracks whose file the missing track can take over, best first. */
    relinkCandidates: (trackId: string, opts?: CallOptions) =>
      request<RelinkCandidate[]>(`/manage/tracks/${seg(trackId)}/relink-candidates`, opts),
    /** The missing track keeps its id and data and takes over the file of `fileTrackId`. */
    relink: (trackId: string, fileTrackId: string) =>
      request<Track>(`/manage/tracks/${seg(trackId)}/relink`, { method: 'POST', body: { fileTrackId } }),
    rename: {
      preview: (body: RenameInput, opts?: CallOptions) =>
        request<{ items: RenamePlan[] }>('/manage/rename/preview', { ...opts, method: 'POST', body }),
      apply: (body: RenameInput) => request<BatchResult>('/manage/rename', { method: 'POST', body }),
    },
    /** The active libraries, without host paths: upload, download and folder targets. */
    libraries: (opts?: CallOptions) => request<LibraryInfo[]>('/manage/libraries', opts),
    /** Whether uploads and downloads are organized by tags, and the pattern used. */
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
    /** Move files to the trash. */
    deleteTracks: (trackIds: string[]) =>
      request<BatchResult>('/manage/delete', { method: 'POST', body: { trackIds } }),
    trash: {
      list: (opts?: CallOptions) => request<TrashEntry[]>('/manage/trash', opts),
      restore: (ids: string[]) => request<BatchResult>('/manage/trash/restore', { method: 'POST', body: { ids } }),
      /** Omit `ids` to empty the trash. */
      purge: (ids?: string[]) => request<Purged>('/manage/trash/purge', { method: 'POST', body: ids ? { ids } : {} }),
    },
    missing: {
      /** Omit `trackIds` to purge every missing track. */
      purge: (trackIds?: string[]) =>
        request<Purged>('/manage/missing/purge', { method: 'POST', body: trackIds ? { trackIds } : {} }),
    },
    /** Program libraries and folders; marking and unmarking a folder answer with the new lists. */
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
      /** A raster image file inside a library folder — for `<img src>`. */
      imageUrl: (libraryId: number, path: string, version?: string | number) =>
        apiUrl('/manage/folders/file', { libraryId, path, v: version }),
      /** Bounded text / lyrics preview for a folder file. */
      text: (params: { libraryId: number; path: string }, opts?: CallOptions) =>
        request<FolderTextPreview>('/manage/folders/text', { ...opts, query: { ...params } }),
    },
    issues: {
      /** The last check's report; never checks. */
      summary: (opts?: CallOptions) => request<IssueReport>('/manage/issues/summary', opts),
      /** Run every check (joins one already running) and return the new report. */
      check: () => request<IssueReport>('/manage/issues/check', { method: 'POST' }),
      list: (params: IssuesParams, opts?: CallOptions) =>
        request<Page<Issue>>('/manage/issues', { ...opts, query: { ...params } }),
    },
    /** Preview (`apply: false`) or apply mojibake repairs. */
    encoding: (body: EncodingInput) => request<EncodingResult>('/manage/encoding', { method: 'POST', body }),
    log: (params: EditLogParams = {}, opts?: CallOptions) =>
      request<Page<EditLogEntry>>('/manage/log', { ...opts, query: { ...params } }),
    /** Online metadata lookup (403 unless an admin enabled `settings.onlineMetadata`). */
    metadata: {
      status: (opts?: CallOptions) => request<MetadataStatus>('/manage/metadata', opts),
      search: (params: MetadataSearchParams, opts?: CallOptions) =>
        request<{ items: MetadataResult[] }>('/manage/metadata/search', { ...opts, query: { ...params } }),
      lyrics: (provider: MetadataProviderId, id: string, opts?: CallOptions) =>
        request<MetadataLyrics>('/manage/metadata/lyrics', { ...opts, query: { provider, id } }),
      /** A result's cover (or thumbnail) proxied through the server — for `<img src>` and `fetch`. */
      coverUrl: (url: string) => apiUrl('/manage/metadata/cover', { url }),
    },
    /** Downloads from YouTube / bilibili / SoundCloud (starting one is 403 unless `settings.ytdlpEnabled`). */
    downloads: {
      status: (opts?: CallOptions) => request<DownloadsStatus>('/manage/downloads', opts),
      start: (body: StartDownloadInput) => request<DownloadJob>('/manage/downloads', { method: 'POST', body }),
      /** Cancels a queued or running job; removes a finished one from the list. */
      remove: (id: string) => request<void>(`/manage/downloads/${seg(id)}`, { method: 'DELETE' }),
    },
    /** Online music search and downloads (403 unless `settings.lxSourcesEnabled`); jobs appear in `downloads`. */
    online: {
      status: (opts?: CallOptions) => request<OnlineStatus>('/manage/online', opts),
      search: (params: OnlineSearchParams, opts?: CallOptions) =>
        request<OnlineSearchResult>('/manage/online/search', { ...opts, query: { ...params } }),
      /** A result's cover proxied through the server — for `<img src>`. */
      coverUrl: (url: string) => apiUrl('/manage/online/cover', { url }),
      download: (body: OnlineDownloadInput) =>
        request<{ jobs: DownloadJob[] }>('/manage/online/downloads', { method: 'POST', body }),
    },
    /** Downloads waiting for review (jobs started with `review`). */
    staging: {
      list: (opts?: CallOptions) => request<{ items: StagedItem[] }>('/manage/staging', opts),
      /** How many downloads wait (cheap: no tags or duplicate checks), for the Tracks tab badge. */
      count: (opts?: CallOptions) => request<{ count: number }>('/manage/staging/count', opts),
      update: (id: string, body: StagedUpdateInput) => request<StagedItem>(`/manage/staging/${seg(id)}`, { method: 'PATCH', body }),
      /** The cover embedded in a staged file (404 when none) — for `<img src>`. */
      pictureUrl: (id: string, version?: string | number) => apiUrl(`/manage/staging/${seg(id)}/picture`, { v: version }),
      import: (ids: string[], onConflict: StagedConflictPolicy) =>
        request<StagedImportResult>('/manage/staging/import', { method: 'POST', body: { ids, onConflict } }),
      discard: (ids: string[]) => request<{ discarded: number }>('/manage/staging/discard', { method: 'POST', body: { ids } }),
    },
  },

  // ---- §7.7 admin
  admin: {
    users: {
      list: (opts?: CallOptions) => request<User[]>('/admin/users', opts),
      create: (body: CreateUserInput) => request<User>('/admin/users', { method: 'POST', body }),
      update: (id: string, body: UpdateUserInput) =>
        request<User>(`/admin/users/${seg(id)}`, { method: 'PUT', body }),
      delete: (id: string) => request<void>(`/admin/users/${seg(id)}`, { method: 'DELETE' }),
      /** Turns the user's two-factor sign-in off, for a lost authenticator. */
      resetTotp: (id: string) => request<User>(`/admin/users/${seg(id)}/totp`, { method: 'DELETE' }),
    },
    libraries: {
      list: (opts?: CallOptions) => request<LibraryInfo[]>('/admin/libraries', opts),
      create: (body: LibraryInput) => request<LibraryInfo>('/admin/libraries', { method: 'POST', body }),
      update: (id: number, body: Partial<LibraryInput>) =>
        request<LibraryInfo>(`/admin/libraries/${seg(id)}`, { method: 'PUT', body }),
      /** Removes the library but keeps its songs and their user data; never touches files. */
      delete: (id: number) => request<void>(`/admin/libraries/${seg(id)}`, { method: 'DELETE' }),
      /** Makes a removed library active again and scans it. */
      restore: (id: number) => request<LibraryInfo>(`/admin/libraries/${seg(id)}/restore`, { method: 'POST' }),
      /** Permanently deletes a removed library's songs and their user data, after a database snapshot. */
      purge: (id: number) => request<LibraryPurge>(`/admin/libraries/${seg(id)}/purge`, { method: 'POST' }),
    },
    scan: {
      status: (opts?: CallOptions) => request<ScanStatus>('/admin/scan', opts),
      /** 409 `conflict` when a scan is already running. */
      start: (body: StartScanInput = {}) => request<ScanStatus>('/admin/scan', { method: 'POST', body }),
    },
    settings: {
      get: (opts?: CallOptions) => request<Settings>('/admin/settings', opts),
      update: (body: Partial<Settings>) => request<Settings>('/admin/settings', { method: 'PUT', body }),
    },
    stats: (opts?: CallOptions) => request<LibraryStats>('/admin/stats', opts),
    system: (opts?: CallOptions) => request<SystemInfo>('/admin/system', opts),
    clearCache: () => request<{ freed: number }>('/admin/cache/clear', { method: 'POST' }),
    /** Last.fm / ListenBrainz; the Last.fm shared secret is never returned. */
    scrobbling: {
      get: (opts?: CallOptions) => request<ScrobblingAdmin>('/admin/scrobbling', opts),
      /** Omitted fields stay unchanged; `''` removes. */
      setLastfm: (body: { apiKey?: string; secret?: string }) =>
        request<ScrobblingAdmin>('/admin/scrobbling/lastfm', { method: 'PUT', body }),
    },
    ytdlp: {
      get: (opts?: CallOptions) => request<YtdlpInfo>('/admin/ytdlp', opts),
      /** Asks GitHub for the latest release. */
      check: () => request<YtdlpInfo>('/admin/ytdlp/check', { method: 'POST' }),
      /** Installs / updates in the background; poll `get` while `install.running`. */
      install: () => request<YtdlpInfo>('/admin/ytdlp/install', { method: 'POST' }),
      /** Stores cookies encrypted on the server; they are never returned. */
      setCookies: (site: DownloadSite, text: string) =>
        request<CookieSaveResult>(`/admin/ytdlp/cookies/${seg(site)}`, { method: 'PUT', body: { text } }),
      deleteCookies: (site: DownloadSite) => request<void>(`/admin/ytdlp/cookies/${seg(site)}`, { method: 'DELETE' }),
      /** The server's bilibili QR sign-in; the server polls bilibili itself, so poll `get` while waiting. */
      bilibiliQr: {
        get: (opts?: CallOptions) => request<BilibiliQRState>('/admin/ytdlp/bilibili/qr', opts),
        start: () => request<BilibiliQRState>('/admin/ytdlp/bilibili/qr', { method: 'POST' }),
        cancel: () => request<BilibiliQRState>('/admin/ytdlp/bilibili/qr', { method: 'DELETE' }),
      },
    },
    /** lx-music source scripts (never returned by the server). */
    sources: {
      get: (opts?: CallOptions) => request<LxSourcesInfo>('/admin/sources', opts),
      /** Import a script's text, or download it from a link (the link needs `lxSourcesEnabled`). */
      import: (body: ImportSourceInput) => request<LxSource>('/admin/sources', { method: 'POST', body }),
      update: (id: string, body: UpdateSourceInput) =>
        request<LxSource>(`/admin/sources/${seg(id)}`, { method: 'PUT', body }),
      remove: (id: string) => request<void>(`/admin/sources/${seg(id)}`, { method: 'DELETE' }),
      /** Priority order: every source id once. */
      reorder: (ids: string[]) => request<LxSourcesInfo>('/admin/sources/order', { method: 'PUT', body: { ids } }),
      /** (Re)starts the script; the result shows whether it works. */
      reload: (id: string) => request<LxSource>(`/admin/sources/${seg(id)}/reload`, { method: 'POST' }),
      /** Downloads the script again from the link it was imported from. */
      refresh: (id: string) => request<LxSource>(`/admin/sources/${seg(id)}/refresh`, { method: 'POST' }),
    },
  },
} as const

export type Api = typeof api
