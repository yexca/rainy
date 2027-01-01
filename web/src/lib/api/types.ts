export interface Page<T> { items: T[]; total: number }
export interface ApiErrorBody { error: { code: string; message: string } }

export interface User {
  id: string; username: string; displayName: string; email: string
  isAdmin: boolean; canManage: boolean; canDownload: boolean; hasApiKey: boolean
  twoFactor: boolean; hasAppPassword: boolean
  restrictLibraries: boolean; libraryIds: number[]; libraryFolders: LibraryFolder[]
  createdAt: number; updatedAt: number; lastLoginAt: number; lastSeenAt: number
}
export interface LibraryFolder { libraryId: number; path: string }
/** `updatedAt` is 0 until the user saves one of them. */
export interface Preferences { skipLongTracks: boolean; longTrackMinutes: number; skipInstrumentals: boolean; updatedAt: number }
export interface AuthStatus {
  initialized: boolean; user: User | null; serverId: string; version: string; apiRevision: number; demo: boolean; mayDownload: boolean
  transcodeFormats: string[]; loudness: boolean
}
/** `name` is `''` when neither the client nor its user agent named the device. */
export interface SessionInfo { id: string; name: string; ip: string; createdAt: number; lastSeenAt: number; expiresAt: number; current: boolean }
export interface TokenSignIn { token: string; expiresAt: number; user: User }

export interface DemoLink { name: string; url: string }
export interface DemoAlbumCredit { title: string; artist: string; year: number; tracks: number; license: DemoLink; sources: DemoLink[]; note: string }
export interface DemoImageCredit { subject: string; author: string; license: DemoLink; sources: DemoLink[]; note: string }
export interface DemoCredits { changes: string; albums: DemoAlbumCredit[]; images: DemoImageCredit[] }
export interface DemoInfo { contact: string; credits: DemoCredits }

export interface Track {
  id: string; libraryId: number; path: string; dir: string; filename: string; suffix: string
  size: number; mtime: number
  title: string; album: string; artist: string; albumArtist: string
  albumId: string; artistId: string; albumArtistId: string
  trackNumber: number; trackTotal: number; discNumber: number; discTotal: number; discSubtitle: string
  year: number; date: string; releaseDate: string; originalYear: number
  genre: string; genres: string[]; composer: string; comment: string
  hasLrc: boolean; hasLyrics: boolean; bpm: number; compilation: boolean
  duration: number; bitrate: number; sampleRate: number; bitDepth: number; channels: number
  codec: string; lossless: boolean; instrumental: boolean; hasCover: boolean
  rgTrackGain: number | null; rgTrackPeak: number | null; rgAlbumGain: number | null; rgAlbumPeak: number | null
  mbzTrackId: string; mbzAlbumId: string; mbzArtistId: string; mbzAlbumArtistId: string
  sortTitle: string; sortAlbum: string; sortArtist: string; sortAlbumArtist: string
  missing: boolean; createdAt: number; updatedAt: number
  starred: boolean; starredAt: number | null; rating: number; playCount: number; playedAt: number
  coverArt: string; contentType: string
  program: boolean
  segmentCount: number
  artists: ArtistRef[]
  albumArtists: ArtistRef[]
}
export interface ArtistRef { id: string; name: string }
export interface TrackSegment { position: number; startMs: number; endMs: number; title: string; artist: string; instrumental: boolean }
export interface Album {
  id: string; libraryId: number; name: string; sortName: string; artist: string; artistId: string
  year: number; genre: string; compilation: boolean; songCount: number; discCount: number
  duration: number; size: number; mbzAlbumId: string; createdAt: number; updatedAt: number
  starred: boolean; starredAt: number | null; rating: number; playCount: number; playedAt: number
  coverArt: string
  releaseDate: string
  program: boolean
  artists: ArtistRef[]
}
export interface DiscArt { disc: number; coverArt: string }
export interface Oklch { l: number; c: number; h: number }
export interface CoverColors { main: Oklch; vivid: Oklch | null; glow: Oklch[] }
export interface AlbumDetail extends Album {
  tracks: Track[]; discs: number[]
  discArt: DiscArt[]
  coverIsDisc: boolean
  episodesByDate: boolean
  bookmarks: Bookmark[]
}
export interface ProgramShow extends Album {
  episodes: number; played: number; inProgress: number; latestEpisodeAt: number; activityAt: number
}
export interface Bookmark { trackId: string; positionMs: number; comment: string; createdAt: number; updatedAt: number }
export interface Artist {
  id: string; name: string; sortName: string; indexKey: string; albumCount: number; songCount: number
  mbzArtistId: string; createdAt: number; updatedAt: number
  starred: boolean; starredAt: number | null; rating: number; playCount: number; playedAt: number
  coverArt: string
}
export interface ArtistLetter { key: string; count: number; offset: number }
export interface ArtistMember extends Artist { hasPage: boolean }
export interface ArtistGroup extends ArtistMember { members: ArtistMember[] }
export interface ArtistAliases { name: string; aliases: string[]; display: string }
export interface MergedArtist extends ArtistMember { names: ArtistAliases }
export interface ArtistDetail extends Artist {
  albums: Album[]; appearsOn: Album[]; groupAlbums: Album[]; programs: Album[]; topTracks: Track[]; members: ArtistMember[]; memberOf: ArtistMember[]
  names: ArtistAliases | null
}
export interface Genre { id: string; name: string; songCount: number; albumCount: number }
export interface Year { year: number; songCount: number; albumCount: number }
export interface SearchResult { artists: Artist[]; albums: Album[]; tracks: Track[] }
export interface Home {
  recentlyAdded: Album[]; recentlyPlayed: Album[]; random: Album[]
  stats: { tracks: number; albums: number; artists: number }
}
export interface Playlist {
  id: string; name: string; comment: string; ownerId: string; ownerName: string; public: boolean
  songCount: number; duration: number; createdAt: number; updatedAt: number; coverArt: string
}
export interface SavedPlaylist extends Playlist { version: string }
export interface PlaylistDetail extends SavedPlaylist { tracks: Track[]; readonly: boolean }
export interface PlaylistImportEntry { line: number; path: string; status: 'matched' | 'missing' | 'ambiguous' | 'invalid'; trackId: string }
export interface PlaylistImportPreview { entries: PlaylistImportEntry[]; libraries: { id: number; name: string }[] }
export interface PlayQueue { trackIds: string[]; segments: number[]; currentId: string; currentIndex: number; positionMs: number; changedBy: string; updatedAt: number; tracks: Track[] }
export interface RadioStation { id: string; name: string; streamUrl: string; homepageUrl: string; createdAt: number; updatedAt: number }
export interface LyricsWord { start: number; end: number; text: string }
export type LyricsLang = 'ja' | 'ko' | 'zh' | ''
export interface LyricsTranslation { text: string; lang: LyricsLang }
export interface LyricsLine { start: number; text: string; lang: LyricsLang; translations: LyricsTranslation[]; words?: LyricsWord[] }
export type LyricsPriority = 'lrc' | 'embedded'
export interface Lyrics { synced: boolean; lines: LyricsLine[]; source: 'lrc' | 'embedded' | 'none'; raw: string; offset: number; lang: string }

export interface Loudness { gain: number; peak: number; sound?: SoundSpan }

export interface SoundSpan { start: number; rise: number; fall: number; end: number }

export type StarType = 'track' | 'album' | 'artist'

export type TagMap = Record<string, string[]>
export interface PictureInfo { type: string; description: string; mimeType: string }
export interface FileInfo {
  path: string; size: number; mtime: number; format: string; codec: string; duration: number
  bitrate: number; sampleRate: number; bitDepth: number; channels: number
}
export interface TrackTags {
  track: Track; tags: TagMap; pictures: PictureInfo[]; file: FileInfo; writable: boolean
  lyrics: string
  lrc: string | null
  lrcFile: string
  lrcShared: boolean
  lyricsPriority: LyricsPriority
}
export interface TagEdit { trackId: string; tags: TagMap }
export interface ItemError { trackId: string; path: string; error: string }
export interface BatchResult {
  updated: Track[]; errors: ItemError[]
  untagged?: string[]
}
export interface Placement {
  organize: boolean; renamePattern: string
  review: boolean
}
export interface RenameSample { title: string; artist: string; album: string; genre: string; composer: string }
export interface SplitSample { value: string; artistSeparators: string; artistSplitExceptions: string }
export interface RenamePlan { trackId: string; from: string; to: string; status: 'ok' | 'unchanged' | 'conflict' | 'invalid'; message?: string }
export interface FolderEntry { name: string; path: string; trackCount: number; hasSubfolders: boolean }
export interface FileEntry { name: string; path: string; size: number; mtime: number; isAudio: boolean; isImage: boolean; trackId: string | null; track: Track | null }
export interface FolderListing { libraryId: number; dir: string; parent: string | null; writable: boolean; folders: FolderEntry[]; files: FileEntry[] }
export interface FolderTextPreview { name: string; path: string; size: number; mtime: number; content: string; truncated: boolean }
export type IssueType = 'missing_tags' | 'no_cover' | 'duplicates' | 'album_duplicates' | 'missing_files' | 'encoding'
export interface IssueReport { checkedAt: number | null; counts: Record<IssueType, number> | null; running: boolean }
export interface Issue {
  key: string; type: IssueType; message: string; tracks: Track[]; album?: Album; hasUserData?: boolean
  fields?: string[]
  encoding?: string
  shared?: 'title' | 'number' | 'either'
}
export interface RelinkCandidate { track: Track; libraryName: string; sameAlbum: boolean }
export interface EncodingFix { trackId: string; path: string; encoding: string; changes: Record<string, { old: string[]; new: string[] }> }
export interface EditLogEntry { id: number; userId: string; username: string; action: string; trackId: string; path: string; details: unknown; createdAt: number }
export type MetadataProviderId = 'netease' | 'qq' | 'kugou' | 'kuwo' | 'itunes'
export interface MetadataProvider { id: MetadataProviderId; lyrics: boolean; regions: string[] }
export interface MetadataStatus { enabled: boolean; providers: MetadataProvider[] }
export interface GroupMember { mbid: string; name: string; former: boolean }
export interface GroupCandidate {
  mbid: string; name: string; type: string; disambiguation: string; country: string; members: GroupMember[]
}
export interface MetadataResult {
  provider: MetadataProviderId; id: string; title: string; artists: string[]; album: string; albumArtist: string
  trackNumber: number; trackTotal: number; discNumber: number; discTotal: number
  date: string; genre: string; duration: number; coverUrl: string; thumbUrl: string
}
export interface MetadataLyrics { text: string; translation: string }
export type DownloadSite = 'youtube' | 'bilibili' | 'soundcloud'
export type DownloadFormat = 'best' | 'm4a' | 'mp3' | 'opus'
export type DownloadJobStatus = 'queued' | 'running' | 'importing' | 'done' | 'error' | 'canceled'
export type DownloadJobKind = 'link' | 'online'
export interface DownloadJob {
  id: string; kind: DownloadJobKind
  url: string
  site: '' | DownloadSite
  title: string; status: DownloadJobStatus
  phase: '' | 'downloading' | 'processing'
  progress: number
  item: number; items: number
  speed: number; eta: number
  error: string
  libraryId: number; dir: string; organize: boolean
  review: boolean
  format: '' | DownloadFormat; playlist: boolean
  needsPlaylist: boolean
  trackIds: string[]
  untagged: string[]
  stagedIds: string[]
  errors: ItemError[]; createdBy: string; createdAt: number; startedAt: number; finishedAt: number
  online: OnlineJob | null
}

export type OnlinePlatform = 'kw' | 'kg' | 'tx' | 'wy' | 'mg'
export type OnlineQualityType = '128k' | '320k' | 'flac' | 'flac24bit'
export interface OnlineQuality { type: OnlineQualityType; size: string; hash?: string }
export interface OnlineSong {
  platform: OnlinePlatform; id: string; title: string; artists: string[]; album: string; albumId: string
  duration: number; coverUrl: string
  qualities: OnlineQuality[]
  extra: Record<string, string>
  pageUrl: string
}
export interface OnlineSearchResult { items: OnlineSong[]; total: number; page: number; limit: number }
export interface OnlineStatus {
  enabled: boolean
  sources: number
  platforms: { id: OnlinePlatform; qualities: OnlineQualityType[] }[]
}
export interface OnlineJob {
  song: OnlineSong; quality: OnlineQualityType
  got: '' | OnlineQualityType; source: string
  lyrics: boolean; cover: boolean
}
export interface DownloadsStatus {
  enabled: boolean; ready: boolean
  sites: { id: DownloadSite; cookies: boolean }[]
  jobs: DownloadJob[]
}
export interface StagedItem {
  id: string; kind: DownloadJobKind
  source: string
  site: '' | DownloadSite
  title: string
  name: string
  format: string; size: number; duration: number
  libraryId: number; dir: string; organize: boolean
  createdBy: string; createdAt: number
  tags: TagMap
  hasCover: boolean
  target: string
  error: string
  conflict: StagedConflict
}
export interface StagedConflict {
  exists: boolean
  sameSource: StagedMatch[]
  similar: StagedMatch[]
}
export interface StagedMatch { trackId: string; libraryId: number; path: string }
export type StagedConflictPolicy = 'keep' | 'skip'
export interface StagedImportResult {
  imported: string[]; skipped: string[]
  errors: { id: string; error: string }[]
  updated: Track[]; untagged: string[]
}
export interface TrashEntry { id: string; libraryId: number; originalPath: string; trashPath: string; size: number; title: string; artist: string; album: string; trackId: string; deletedBy: string; deletedAt: number }

export interface Library { id: number; name: string; path: string; program: boolean; createdAt: number; updatedAt: number; lastScanAt: number; removedAt: number }
export interface ProgramFolder { libraryId: number; path: string; createdAt: number }
export interface Programs { libraries: number[]; folders: ProgramFolder[] }
export interface LibraryInfo extends Library { trackCount: number; exists: boolean; writable: boolean }
export interface LibraryPurge { backup: string }
export interface ScanStatus {
  scanning: boolean; full: boolean; libraryId: number
  phase: 'idle' | 'walking' | 'reading' | 'refreshing' | 'done' | 'error'
  filesSeen: number; added: number; updated: number; removed: number; moved: number; errors: number
  startedAt: number; finishedAt: number; lastError: string
  failures: ScanFailure[]
}
export interface ScanFailure {
  libraryId: number; path: string
  reason: 'unsupported' | 'wrongExtension' | 'permission' | 'missing' | 'unreadable' | 'saveFailed' | 'library'
  format: string
}
export interface Settings {
  scanInterval: string; scanOnStart: boolean; genreSeparators: string; ignoredArticles: string; coverArtFiles: string
  lyricsPriority: LyricsPriority
  artistSeparators: string
  artistSplitExceptions: string
  transcodeFormat: 'mp3' | 'opus' | 'aac'; transcodeBitrate: number; renamePattern: string
  organizeByTags: boolean
  reviewDownloads: boolean
  fixEncodingOnScan: boolean; enableDownloads: boolean; onlineMetadata: boolean; onlineMetadataChinaIp: boolean
  ytdlpEnabled: boolean
  ytdlpBilibiliRefresh: boolean
  lxSourcesEnabled: boolean; lxSourceMode: LxSourceMode; lxSourceId: string
  lastfmEnabled: boolean; listenBrainzEnabled: boolean
}
export interface LibraryStats {
  tracks: number; albums: number; artists: number; genres: number; playlists: number; users: number
  missingTracks: number; totalDuration: number; totalSize: number
  formats: { suffix: string; count: number; size: number }[]; playsLast30Days: number
}
export interface SystemInfo {
  version: string; commit: string; buildDate: string; goVersion: string; os: string; arch: string
  uptimeSec: number; dataDir: string; dbSize: number; cacheSize: number; trashSize: number
  ffmpeg: { available: boolean; version: string; path: string }
  libraries: LibraryInfo[]
}
export interface CookieInfo {
  site: DownloadSite; configured: boolean; count: number
  signedIn: boolean; expiresAt: number; updatedAt: number
  via: '' | 'file' | 'qr'
  refreshable: boolean; checkedAt: number; refreshedAt: number
  refreshError: '' | 'expired' | 'failed'
}
export interface CookieSaveResult extends CookieInfo { dropped: number }
export interface QRPicture { size: number; path: string }
export type BilibiliQRStatus = '' | 'waiting' | 'scanned' | 'signed_in' | 'expired' | 'failed'
export interface BilibiliQRState { state: BilibiliQRStatus; error: string; expiresAt: number; qr: QRPicture | null }
export interface TotpSetup { secret: string; uri: string; qr: QRPicture; expiresAt: number }
export interface AppPassword { appPassword: string }
export interface YtdlpInstallState { running: boolean; error: string; finishedAt: number }
export interface YtdlpInfo {
  enabled: boolean; managed: boolean; installed: boolean; version: string; error: string
  bilibiliRefresh: boolean
  latest: string; checkedAt: number; asset: string
  jsRuntime: '' | 'deno' | 'node' | 'quickjs'; ffmpeg: boolean
  install: YtdlpInstallState; cookies: CookieInfo[]
}
export type LxSourceMode = 'auto' | 'fixed'
export type LxSourceStatus = 'idle' | 'loading' | 'ready' | 'error'
export interface LxSourceUpdateAlert { log: string; url: string; at: number }
export interface LxSource {
  id: string; name: string; description: string; version: string; author: string
  homepage: string; sourceUrl: string
  size: number; enabled: boolean; position: number; allowUpdateAlert: boolean
  platforms: { platform: OnlinePlatform; qualities: OnlineQualityType[] }[]
  status: LxSourceStatus; error: string; updateAlert: LxSourceUpdateAlert | null
  loadedAt: number; createdAt: number; updatedAt: number
}
export interface LxSourcesInfo { enabled: boolean; mode: LxSourceMode; sourceId: string; sources: LxSource[] }
export interface NowPlayingEntry { userId: string; username: string; trackId: string; player: string; since: number }
export interface ServerEvent { type: 'scan' | 'library' | 'nowPlaying'; data: unknown }

export type PlayOrigin = 'user' | 'auto' | 'mix' | 'picks'
export type PlayEnd = 'finished' | 'next' | 'other'
export interface PlayReport {
  id: string; trackId: string; startedAt: number; listened: number; end?: PlayEnd; origin?: PlayOrigin
}
export interface PlayResults { results: { id: string; result: 'played' | 'skipped' | 'none' | 'notFound' }[] }
export interface Play {
  id: number; trackId: string; playedAt: number; client: string
  title: string; artist: string; album: string; albumArtist: string; artistId: string; albumId: string; duration: number
  track: Track | null
}
export interface ListeningTotals { plays: number; duration: number; tracks: number; artists: number; albums: number }
export type ListeningBucket = 'hour' | 'day' | 'week' | 'month'
export interface ListeningTimelineBucket { start: number; plays: number; duration: number }
export interface ListeningTopEntry {
  id: string; name: string; artist: string; plays: number; duration: number; coverArt: string; available: boolean
}
export interface ListeningTopTrack extends ListeningTopEntry { track: Track | null }
export interface ListeningReport {
  period: string; from: number; to: number; days: number; tz: string; bucket: ListeningBucket; firstPlayAt: number
  totals: ListeningTotals
  previous: ListeningTotals | null
  change: { plays: number | null; duration: number | null }
  newTracks: number; newArtists: number; activeDays: number; longestStreak: number
  timeline: ListeningTimelineBucket[]
  clock: number[][]
  busiest: { weekday: number; hour: number } | null
  topArtists: ListeningTopEntry[]; topAlbums: ListeningTopEntry[]; topTracks: ListeningTopTrack[]
  topGenres: ListeningTopEntry[]; clients: ListeningTopEntry[]
}

export interface NextInput {
  queue: { trackId: string; origin?: PlayOrigin; listened?: number; end?: PlayEnd }[]
  current: number
  similarTo?: string | null
  limit?: number
  filter?: { instrumentals?: boolean; minutes?: number }
}
export interface DailyMix { date: string; createdAt: number; tracks: Track[] }
export interface WeeklyMix { week: string; createdAt: number; tracks: Track[] }
export interface PickReason { kind: 'newArtist' | 'rareArtist' | 'newGenre' | 'rareGenre'; name: string }
export interface SongPicks {
  quick: Track[]; tryNew: Track[]; onRepeat: Track[]; rediscover: Track[]
  reasons: Record<string, PickReason>
}

export type ScrobbleService = 'lastfm' | 'listenbrainz'
export interface ScrobbleAccount {
  service: ScrobbleService
  available: boolean
  linked: boolean
  needsRelink: boolean
  username: string; enabled: boolean; queued: number
  lastError: string; lastErrorAt: number; lastSentAt: number; linkedAt: number
}
export interface ScrobblingAdmin {
  lastfm: { enabled: boolean; apiKey: string; hasSecret: boolean; configured: boolean; users: number }
  listenBrainz: { enabled: boolean; users: number }
}
