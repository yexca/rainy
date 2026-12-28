/**
 * Native API (`/api`) JSON contract — docs/architecture/contract.md §8.
 * Mirrors the Go models in `internal/model`. Keep both sides in sync with the document.
 */

export interface Page<T> { items: T[]; total: number }
export interface ApiErrorBody { error: { code: string; message: string } }

export interface User {
  id: string; username: string; displayName: string; email: string
  isAdmin: boolean; canManage: boolean; canDownload: boolean; hasApiKey: boolean
  /** Two-factor sign-in is on: the web login asks for a code and Subsonic takes only the app password. */
  twoFactor: boolean; hasAppPassword: boolean
  restrictLibraries: boolean; libraryIds: number[]; libraryFolders: LibraryFolder[]
  createdAt: number; updatedAt: number; lastLoginAt: number; lastSeenAt: number
}
/** A folder of a library granted to a restricted user; `path` is library-relative (never the root). */
export interface LibraryFolder { libraryId: number; path: string }
/**
 * `demo`: the server runs RAINY_MODE=demo — every request is the read-only demo account.
 * `mayDownload`: the server serves this user's downloads now (download role and `settings.enableDownloads`;
 * false signed out and in demo mode). `user.canDownload` is only the stored role.
 */
export interface AuthStatus { initialized: boolean; user: User | null; version: string; demo: boolean; mayDownload: boolean }

/** A named http(s) link in the demo credits. `DemoLicense.url` may be `''`. */
export interface DemoLink { name: string; url: string }
/** One album of a demo library. `year` and `tracks` are 0 when not given. */
export interface DemoAlbumCredit { title: string; artist: string; year: number; tracks: number; license: DemoLink; sources: DemoLink[]; note: string }
/** A picture in a demo library that is not an album cover, such as an artist photo. */
export interface DemoImageCredit { subject: string; author: string; license: DemoLink; sources: DemoLink[]; note: string }
/** `<data>/credits.json` of a demo server; `changes` says how the works were changed from their sources. */
export interface DemoCredits { changes: string; albums: DemoAlbumCredit[]; images: DemoImageCredit[] }
/** `GET /api/demo`. `contact`: RAINY_DEMO_CONTACT, an email address, an http(s) link, or `''`. */
export interface DemoInfo { contact: string; credits: DemoCredits }

export interface Track {
  id: string; libraryId: number; path: string; dir: string; filename: string; suffix: string
  size: number; mtime: number
  title: string; album: string; artist: string; albumArtist: string
  albumId: string; artistId: string; albumArtistId: string
  trackNumber: number; trackTotal: number; discNumber: number; discTotal: number; discSubtitle: string
  year: number; date: string; originalYear: number
  genre: string; genres: string[]; composer: string; comment: string
  hasLrc: boolean; hasLyrics: boolean; bpm: number; compilation: boolean
  duration: number; bitrate: number; sampleRate: number; bitDepth: number; channels: number
  codec: string; hasCover: boolean
  rgTrackGain: number | null; rgTrackPeak: number | null; rgAlbumGain: number | null; rgAlbumPeak: number | null
  mbzTrackId: string; mbzAlbumId: string; mbzArtistId: string; mbzAlbumArtistId: string
  sortTitle: string; sortAlbum: string; sortArtist: string; sortAlbumArtist: string
  missing: boolean; createdAt: number; updatedAt: number
  starred: boolean; starredAt: number | null; rating: number; playCount: number; playedAt: number
  coverArt: string; contentType: string
  /** In a program folder (computed by the server): a spoken-word episode, kept out of mixes and random picks. */
  program: boolean
  /** Songs the sidecar `.cue` sheet marks inside the file (`GET /api/tracks/{id}/segments`). */
  segmentCount: number
  /** Every artist of the multi-valued ARTIST tag in order (`artist` joins them for display); `artistId` is the first. */
  artists: ArtistRef[]
  /** Every album artist in order (`albumArtist` joins them); `albumArtistId` is the first. */
  albumArtists: ArtistRef[]
}
/** One artist of a track or album. */
export interface ArtistRef { id: string; name: string }
/** A song inside a track's file, in milliseconds from the start of the file (`position` is 1-based). */
export interface TrackSegment { position: number; startMs: number; endMs: number; title: string; artist: string }
export interface Album {
  id: string; libraryId: number; name: string; sortName: string; artist: string; artistId: string
  year: number; genre: string; compilation: boolean; songCount: number; discCount: number
  duration: number; size: number; mbzAlbumId: string; createdAt: number; updatedAt: number
  starred: boolean; starredAt: number | null; rating: number; playCount: number; playedAt: number
  coverArt: string
  /** Most common month- or day-precise date of its tracks (`2023-05`, `2023-05-04`) in `year`, or `''`. */
  releaseDate: string
  /** Every present track is a program episode: the album is a program show. */
  program: boolean
  /** The album artists of its present tracks, `artistId` first (`artist` is the display string). */
  artists: ArtistRef[]
}
/** A picture of one disc's printed face, found next to the album's tracks (`disc.jpg`, `cd2.png`). */
export interface DiscArt { disc: number; coverArt: string }
export interface AlbumDetail extends Album {
  tracks: Track[]; discs: number[]
  /** By disc number; discs without a picture are left out. */
  discArt: DiscArt[]
  /** No folder image or embedded picture: `coverArt` shows the lowest disc's art. */
  coverIsDisc: boolean
}
/** GET /api/programs: a program show with the user's progress; `played` excludes bookmarked episodes. */
export interface ProgramShow extends Album {
  episodes: number; played: number; inProgress: number; latestEpisodeAt: number; activityAt: number
}
/** A saved position in a track, shared with Subsonic bookmarks. */
export interface Bookmark { trackId: string; positionMs: number; comment: string; createdAt: number; updatedAt: number }
export interface Artist {
  id: string; name: string; sortName: string; indexKey: string; albumCount: number; songCount: number
  mbzArtistId: string; createdAt: number; updatedAt: number
  starred: boolean; starredAt: number | null; rating: number; playCount: number; playedAt: number
  coverArt: string
}
/**
 * GET /api/artists/index: one index letter ('#' or 'A'–'Z', `Artist.indexKey`) of the artist list sorted by
 * name, in list order, with its artist count and the list offset of its first artist.
 */
export interface ArtistLetter { key: string; count: number; offset: number }
/**
 * A member of a group or a group of a member. Without `hasPage` (no song the user can see) only `id` and `name`
 * are set.
 */
export interface ArtistMember extends Artist { hasPage: boolean }
/** GET /api/manage/artist-groups: a group with a member list, with its members in list order. */
export interface ArtistGroup extends ArtistMember { members: ArtistMember[] }
/**
 * The names of an artist other names are merged into: `name` is the one its id comes from, `aliases` the others in
 * list order, `display` the one it is shown with (one of them).
 */
export interface ArtistAliases { name: string; aliases: string[]; display: string }
/** GET /api/manage/merged-artists: an artist with other names merged into it. */
export interface MergedArtist extends ArtistMember { names: ArtistAliases }
/**
 * `albums`, `appearsOn`, `groupAlbums` and `topTracks` leave program shows and episodes out; `programs` lists the
 * shows. `members` are the group's members in list order; `memberOf` the groups the artist is a member of;
 * `groupAlbums` those groups' albums that are in neither `albums` nor `appearsOn`, newest first. `names` is set when
 * other names are merged into the artist (the id of an alias answers with the artist it is merged into).
 */
export interface ArtistDetail extends Artist {
  albums: Album[]; appearsOn: Album[]; groupAlbums: Album[]; programs: Album[]; topTracks: Track[]; members: ArtistMember[]; memberOf: ArtistMember[]
  names: ArtistAliases | null
}
export interface Genre { id: string; name: string; songCount: number; albumCount: number }
export interface SearchResult { artists: Artist[]; albums: Album[]; tracks: Track[] }
/** Home shelves (≤ 12 albums each, program shows left out); `recentlyAdded` holds only albums added in the last 14 days; `random` stays for an hour unless `api.home({ reshuffle: true })`. */
export interface Home {
  recentlyAdded: Album[]; recentlyPlayed: Album[]; random: Album[]
  stats: { tracks: number; albums: number; artists: number }
}
export interface Playlist {
  id: string; name: string; comment: string; ownerId: string; ownerName: string; public: boolean
  songCount: number; duration: number; createdAt: number; updatedAt: number; coverArt: string
}
export interface PlaylistDetail extends Playlist { tracks: Track[]; readonly: boolean }
export interface PlaylistImportEntry { line: number; path: string; status: 'matched' | 'missing' | 'ambiguous' | 'invalid'; trackId: string }
export interface PlaylistImportPreview { entries: PlaylistImportEntry[]; libraries: { id: number; name: string }[] }
export interface PlayQueue { trackIds: string[]; /** Segment position of each entry (0 = the whole track). */ segments: number[]; currentId: string; /** Index in trackIds, before unavailable tracks are filtered; -1 when absent. */ currentIndex: number; positionMs: number; /** Client name of the last writer. */ changedBy: string; updatedAt: number; tracks: Track[] }
export interface RadioStation { id: string; name: string; streamUrl: string; homepageUrl: string; createdAt: number; updatedAt: number }
export interface LyricsWord { start: number; end: number; text: string }   // ms; end -1 = unknown (a line's last word only)
/** `words`: the timed words, whose texts joined are `text`; absent when only the line is timed. */
export interface LyricsLine { start: number; text: string; words?: LyricsWord[] }   // start ms, -1 unsynced
export type LyricsPriority = 'lrc' | 'embedded'
export interface Lyrics { synced: boolean; lines: LyricsLine[]; source: 'lrc' | 'embedded' | 'none'; raw: string; offset: number; lang: string }

/** Measured loudness of a track's file, in ReplayGain terms: dB to -18 LUFS, and the true peak (1 = full scale). */
export interface Loudness { gain: number; peak: number; sound?: SoundSpan }

/**
 * Where the sound of a file lies (seconds): silence until `start`, near its opening level from `rise`, near its closing
 * level until `fall`, silence after `end`. In a silent file all four are its duration.
 */
export interface SoundSpan { start: number; rise: number; fall: number; end: number }

export type StarType = 'track' | 'album' | 'artist'

// ---- manage
export type TagMap = Record<string, string[]>
export interface PictureInfo { type: string; description: string; mimeType: string }
export interface FileInfo {
  path: string; size: number; mtime: number; format: string; codec: string; duration: number
  bitrate: number; sampleRate: number; bitDepth: number; channels: number
}
export interface TrackTags {
  track: Track; tags: TagMap; pictures: PictureInfo[]; file: FileInfo; writable: boolean
  lyrics: string          // embedded LYRICS text ('' if none)
  lrc: string | null      // sidecar .lrc content, null if no sidecar
  lrcFile: string         // basename of the existing sidecar .lrc file ('' if none)
  lrcShared: boolean      // true when another audio file of the same stem shares lrcFile
  lyricsPriority: LyricsPriority
}
export interface TagEdit { trackId: string; tags: TagMap }
export interface ItemError { trackId: string; path: string; error: string }
export interface BatchResult {
  updated: Track[]; errors: ItemError[]
  untagged?: string[]               // imports only: ids of the new tracks without an artist or album tag
}
/** Where uploads and downloads go (readable by managers, unlike `Settings`). */
export interface Placement {
  organize: boolean; renamePattern: string
  review: boolean                   // settings.reviewDownloads: downloads wait in Add › Review unless a request says otherwise
}
export interface RenamePlan { trackId: string; from: string; to: string; status: 'ok' | 'unchanged' | 'conflict' | 'invalid'; message?: string }
export interface FolderEntry { name: string; path: string; trackCount: number; hasSubfolders: boolean }
export interface FileEntry { name: string; path: string; size: number; mtime: number; isAudio: boolean; isImage: boolean; trackId: string | null; track: Track | null }
export interface FolderListing { libraryId: number; dir: string; parent: string | null; writable: boolean; folders: FolderEntry[]; files: FileEntry[] }
export interface FolderTextPreview { name: string; path: string; size: number; mtime: number; content: string; truncated: boolean }
export type IssueType = 'missing_tags' | 'no_cover' | 'duplicates' | 'album_duplicates' | 'missing_files' | 'encoding'
/** The library doctor's last check in the caller's library scope (`checkedAt` unix ms; both `null` before the first check). */
export interface IssueReport { checkedAt: number | null; counts: Record<IssueType, number> | null; running: boolean }
/**
 * `message` is English; the interface words an issue from its codes (`features/manage/lib/issues.ts`).
 * `hasUserData` (missing files): someone starred, rated, played, bookmarked or listed the missing track; never who.
 */
export interface Issue {
  key: string; type: IssueType; message: string; tracks: Track[]; album?: Album; hasUserData?: boolean
  fields?: string[]                          // tag keys: the missing ones (missing_tags) or the garbled ones (encoding)
  encoding?: string                          // character set of the garbled tags (encoding)
  shared?: 'title' | 'number' | 'either'     // what the tracks have in common (album_duplicates)
}
/** A live track whose file a missing track can take over (`sameAlbum`: on its album, else by its artist). */
export interface RelinkCandidate { track: Track; libraryName: string; sameAlbum: boolean }
export interface EncodingFix { trackId: string; path: string; encoding: string; changes: Record<string, { old: string[]; new: string[] }> }
export interface EditLogEntry { id: number; userId: string; username: string; action: string; trackId: string; path: string; details: unknown; createdAt: number }
export type MetadataProviderId = 'netease' | 'qq' | 'kugou' | 'kuwo' | 'itunes'
export interface MetadataProvider { id: MetadataProviderId; lyrics: boolean; regions: string[] }
export interface MetadataStatus { enabled: boolean; providers: MetadataProvider[] }
/** A member of a MusicBrainz group; `former` when every membership MusicBrainz records has ended. */
export interface GroupMember { mbid: string; name: string; former: boolean }
/** GET /api/manage/artists/{id}/members/musicbrainz: a MusicBrainz artist that may be the group (current members first). */
export interface GroupCandidate {
  mbid: string; name: string; type: string; disambiguation: string; country: string; members: GroupMember[]
}
export interface MetadataResult {
  provider: MetadataProviderId; id: string; title: string; artists: string[]; album: string; albumArtist: string
  trackNumber: number; trackTotal: number; discNumber: number; discTotal: number
  date: string; genre: string; duration: number; coverUrl: string; thumbUrl: string   // 0 / '' = unknown
}
export interface MetadataLyrics { text: string; translation: string }
export type DownloadSite = 'youtube' | 'bilibili' | 'soundcloud'
export type DownloadFormat = 'best' | 'm4a' | 'mp3' | 'opus'
export type DownloadJobStatus = 'queued' | 'running' | 'importing' | 'done' | 'error' | 'canceled'
export type DownloadJobKind = 'link' | 'online'
export interface DownloadJob {
  id: string; kind: DownloadJobKind
  url: string                       // link jobs: the link; online jobs: the song's page on its catalogue
  site: '' | DownloadSite           // '' for online jobs
  title: string; status: DownloadJobStatus
  phase: '' | 'downloading' | 'processing'
  progress: number                  // 0…1 overall, -1 = unknown
  item: number; items: number       // current playlist entry (1-based) / entries, 0 = unknown
  speed: number; eta: number        // bytes per second; seconds, -1 = unknown
  error: string                     // failure, or what failed for some entries of a finished job
  libraryId: number; dir: string; organize: boolean
  review: boolean                   // the files wait for review (stagedIds) instead of being imported
  format: '' | DownloadFormat; playlist: boolean   // link jobs only
  /** Failed because the link is a playlist itself and `playlist` was off; nothing was downloaded. */
  needsPlaylist: boolean
  trackIds: string[]
  untagged: string[]                // the trackIds imported without an artist or album tag
  stagedIds: string[]               // review: the staged items the job left in Add › Review
  errors: ItemError[]; createdBy: string; createdAt: number; startedAt: number; finishedAt: number
  online: OnlineJob | null                         // online jobs only
}

// ---- online music (lx-music sources)
export type OnlinePlatform = 'kw' | 'kg' | 'tx' | 'wy' | 'mg'
export type OnlineQualityType = '128k' | '320k' | 'flac' | 'flac24bit'
export interface OnlineQuality { type: OnlineQualityType; size: string /* '' = unknown */; hash?: string }
export interface OnlineSong {
  platform: OnlinePlatform; id: string; title: string; artists: string[]; album: string; albumId: string
  duration: number; coverUrl: string
  qualities: OnlineQuality[]         // lowest first
  extra: Record<string, string>      // platform ids the sources need (opaque to the UI)
  pageUrl: string                    // the song's page on the catalogue's website
}
export interface OnlineSearchResult { items: OnlineSong[]; total: number; page: number; limit: number }
export interface OnlineStatus {
  enabled: boolean
  sources: number                    // usable sources (enabled; in fixed mode the chosen one)
  platforms: { id: OnlinePlatform; qualities: OnlineQualityType[] }[]   // known from the sources' last start
}
export interface OnlineJob {
  song: OnlineSong; quality: OnlineQualityType   // requested (the best wanted)
  got: '' | OnlineQualityType; source: string     // quality asked from / name of the source that answered
  lyrics: boolean; cover: boolean
}
export interface DownloadsStatus {
  enabled: boolean; ready: boolean               // yt-dlp installed and runnable, ffmpeg present
  sites: { id: DownloadSite; cookies: boolean }[]
  jobs: DownloadJob[]                            // newest first
}
/** A download waiting for review (`/api/manage/staging`). */
export interface StagedItem {
  id: string; kind: DownloadJobKind
  source: string                    // the link, or the song's catalogue page
  site: '' | DownloadSite
  title: string                     // as the site or catalogue reported it
  name: string                      // library-relative name when not organized
  format: string; size: number; duration: number
  libraryId: number; dir: string; organize: boolean
  createdBy: string; createdAt: number
  tags: TagMap                      // without LYRICS
  hasCover: boolean
  target: string                    // where an import would put it now ('' with `error`)
  error: string
  conflict: StagedConflict
}
export interface StagedConflict {
  exists: boolean                   // a file already has the target name
  sameSource: StagedMatch[]         // tracks downloaded from the same source before
  similar: StagedMatch[]            // tracks with the same artist and title and about the same duration
}
export interface StagedMatch { trackId: string; libraryId: number; path: string }
/** What to do when a staged item's target already exists: import as "name (n)", or leave it staged. */
export type StagedConflictPolicy = 'keep' | 'skip'
export interface StagedImportResult {
  imported: string[]; skipped: string[]   // staged ids imported / left staged because the target exists
  errors: { id: string; error: string }[] // left staged
  updated: Track[]; untagged: string[]
}
export interface TrashEntry { id: string; libraryId: number; originalPath: string; trashPath: string; size: number; title: string; artist: string; album: string; trackId: string; deletedBy: string; deletedAt: number }

// ---- admin
/**
 * `program`: a program library, whose every track is a program episode. `removedAt`: when an
 * administrator removed it (0 = active); a removed library keeps its songs until it is restored or purged.
 */
export interface Library { id: number; name: string; path: string; program: boolean; createdAt: number; updatedAt: number; lastScanAt: number; removedAt: number }
/** A folder whose tracks, in it and below it, are program episodes; `path` is library-relative (never the root). */
export interface ProgramFolder { libraryId: number; path: string; createdAt: number }
/** GET /api/manage/program-folders: program libraries (ids) and program folders. */
export interface Programs { libraries: number[]; folders: ProgramFolder[] }
/** `trackCount`: the playable songs of an active library, the songs a removed library keeps. */
export interface LibraryInfo extends Library { trackCount: number; exists: boolean; writable: boolean }
/** POST /api/admin/libraries/{id}/purge: the database snapshot taken first. */
export interface LibraryPurge { backup: string }
export interface ScanStatus {
  scanning: boolean; full: boolean; libraryId: number
  phase: 'idle' | 'walking' | 'reading' | 'refreshing' | 'done' | 'error'
  filesSeen: number; added: number; updated: number; removed: number; moved: number; errors: number
  startedAt: number; finishedAt: number; lastError: string
  /** The first 50 errors; `errors` counts every one. */
  failures: ScanFailure[]
}
/** A file the scan could not index (`path` library-relative), or a skipped library (`reason: 'library'`, `path: ''`). */
export interface ScanFailure {
  libraryId: number; path: string
  reason: 'unsupported' | 'wrongExtension' | 'permission' | 'missing' | 'unreadable' | 'saveFailed' | 'library'
  /** For `wrongExtension`: the extension the content needs, such as `flac`; otherwise empty. */
  format: string
}
export interface Settings {
  scanInterval: string; scanOnStart: boolean; genreSeparators: string; ignoredArticles: string; coverArtFiles: string
  lyricsPriority: LyricsPriority
  /** Space-separated texts that split one ARTIST / ALBUMARTIST value, such as `、 feat.`; empty: only multi-valued tags split. */
  artistSeparators: string
  /** Artist names, one per line, such as groups, that artistSeparators never split. */
  artistSplitExceptions: string
  transcodeFormat: 'mp3' | 'opus' | 'aac'; transcodeBitrate: number; renamePattern: string
  organizeByTags: boolean           // place uploads and downloads by renamePattern (a request's `organize` overrides it)
  reviewDownloads: boolean          // hold link and online downloads for review (a request's `review` overrides it)
  fixEncodingOnScan: boolean; enableDownloads: boolean; onlineMetadata: boolean; onlineMetadataChinaIp: boolean
  ytdlpEnabled: boolean
  ytdlpBilibiliRefresh: boolean     // renew the bilibili QR sign-in in the background (while ytdlpEnabled)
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
  signedIn: boolean; expiresAt: number; updatedAt: number   // ms; expiresAt 0 = unknown / session
  /** How the cookies were given; `''` while none are stored. */
  via: '' | 'file' | 'qr'
  /** bilibili QR sign-in only: the server holds its refresh token and can renew the cookies. */
  refreshable: boolean; checkedAt: number; refreshedAt: number   // ms; 0 = never
  refreshError: '' | 'expired' | 'failed'   // outcome of the last refresh check
}
export interface CookieSaveResult extends CookieInfo { dropped: number }
/** A QR code as one SVG path over a `size`-module square (quiet zone included); draw it dark on white. */
export interface QRPicture { size: number; path: string }
export type BilibiliQRStatus = '' | 'waiting' | 'scanned' | 'signed_in' | 'expired' | 'failed'
/** `/api/admin/ytdlp/bilibili/qr`: the server's QR sign-in. `qr` and `expiresAt` only while waiting or scanned. */
export interface BilibiliQRState { state: BilibiliQRStatus; error: string; expiresAt: number; qr: QRPicture | null }
/** POST /api/me/totp/setup: the new secret (base32), its otpauth:// address and QR code. */
export interface TotpSetup { secret: string; uri: string; qr: QRPicture; expiresAt: number }
/** Shown once: the password Subsonic clients use while two-factor sign-in is on. */
export interface AppPassword { appPassword: string }
export interface YtdlpInstallState { running: boolean; error: string; finishedAt: number }
export interface YtdlpInfo {
  enabled: boolean; managed: boolean; installed: boolean; version: string; error: string
  /** settings.ytdlpBilibiliRefresh: renew a bilibili QR sign-in in the background. */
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
  homepage: string; sourceUrl: string   // sourceUrl '' = imported from a file
  size: number; enabled: boolean; position: number; allowUpdateAlert: boolean
  platforms: { platform: OnlinePlatform; qualities: OnlineQualityType[] }[]   // from the last successful start
  status: LxSourceStatus; error: string; updateAlert: LxSourceUpdateAlert | null
  loadedAt: number; createdAt: number; updatedAt: number
}
export interface LxSourcesInfo { enabled: boolean; mode: LxSourceMode; sourceId: string; sources: LxSource[] }
export interface NowPlayingEntry { userId: string; username: string; trackId: string; player: string; since: number }
export interface ServerEvent { type: 'scan' | 'library' | 'nowPlaying'; data: unknown }

// ---- listening & scrobbling
/**
 * How the song of a play got into the queue: the user chose it, infinite mode added it, or it was
 * one of a daily or weekly mix or of the home page's song picks.
 */
export type PlayOrigin = 'user' | 'auto' | 'mix' | 'picks'
/** One entry of the listening history; names come from the snapshot when the track was purged. */
export interface Play {
  id: number; trackId: string; playedAt: number; client: string
  title: string; artist: string; album: string; albumArtist: string; artistId: string; albumId: string; duration: number
  /** The live track, `null` when it was purged or is missing. */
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
  from: number; to: number; tz: string; bucket: ListeningBucket; firstPlayAt: number
  totals: ListeningTotals
  /** The period of the same length just before; `null` for all time. */
  previous: ListeningTotals | null
  newTracks: number; newArtists: number; activeDays: number; longestStreak: number
  timeline: ListeningTimelineBucket[]
  /** Plays by weekday (0 = Monday) × hour, in `tz`. */
  clock: number[][]
  topArtists: ListeningTopEntry[]; topAlbums: ListeningTopEntry[]; topTracks: ListeningTopTrack[]
  topGenres: ListeningTopEntry[]; clients: ListeningTopEntry[]
}

// ---- recommendations
/** `POST /api/recommend/mix` body: songs to follow `seeds` (newest last), never one of `exclude`. */
export interface MixInput { seeds: string[]; exclude?: string[]; limit?: number /* ≤ 50, default 10 */; similar?: boolean /* songs like the seeds only, while there are any */ }
/** The user's daily mix: the same songs all day (`date` is the local day, YYYY-MM-DD). */
export interface DailyMix { date: string; createdAt: number; tracks: Track[] }
/** The user's weekly mix: the same songs from Monday to Sunday (`week` is the local date of that Monday). */
export interface WeeklyMix { week: string; createdAt: number; tracks: Track[] }
/** Why a song was picked; `name` is the genre of a genre reason, else ''. */
export interface PickReason { kind: 'newArtist' | 'rareArtist' | 'newGenre' | 'rareGenre'; name: string }
/**
 * Home song shelves (≤ 12 songs each, a song on one shelf only); every shelf but `onRepeat` differs on every
 * request. `reasons` says why a song was picked, by track id: every `tryNew` song has one.
 */
export interface SongPicks {
  quick: Track[]; tryNew: Track[]; onRepeat: Track[]; rediscover: Track[]
  reasons: Record<string, PickReason>
}

export type ScrobbleService = 'lastfm' | 'listenbrainz'
export interface ScrobbleAccount {
  service: ScrobbleService
  /** The administrator turned the service on (and configured Last.fm). */
  available: boolean
  linked: boolean
  /** The service revoked access: link again. */
  needsRelink: boolean
  username: string; enabled: boolean; queued: number
  lastError: string; lastErrorAt: number; lastSentAt: number; linkedAt: number
}
export interface ScrobblingAdmin {
  lastfm: { enabled: boolean; apiKey: string; hasSecret: boolean; configured: boolean; users: number }
  listenBrainz: { enabled: boolean; users: number }
}
