# Rainy — Architecture & Contracts

Rainy is a self-hosted music server for NAS devices. It streams your music library to the
built-in web app (installable PWA with an iOS-style player) and to any Subsonic/OpenSubsonic
client (Symfonium, play:Sub, Substreamer, Feishin, Amperfy, DSub, …). Unlike Navidrome it has
first-class **library management**: tag editing (single + batch), cover art, lyrics,
rename/organize by pattern, upload, trash, a "library doctor" and an edit history.

This document is the **single source of truth** for everyone working on the code. When code
and this document disagree, fix the code (or, if the document is wrong, update the document in
the same change and say so in the change description). Code comments cite its sections as
`contract.md §<n>`; section numbers are stable.

For a reading path, start with [Architecture](index.md) and
[Core boundaries](core-boundaries.md). This reference owns precise schemas,
APIs, shared types, and design tokens. Day-to-day commands belong in
[Development](../development/index.md); job selection and release automation
belong in [CI](../development/ci.md).

---------------------------------------------------------------------------------------------

## 1. Stack

| Layer | Choice | Notes |
|---|---|---|
| Language | Go 1.26 (`go.mod` toolchain line) | module name `rainy` |
| HTTP | `github.com/go-chi/chi/v5` | net/http compatible |
| DB | SQLite via `modernc.org/sqlite` (pure Go, no CGO) + `github.com/jmoiron/sqlx` | WAL mode; separate reader pool + single-connection writer |
| Tags | `go.senan.xyz/taglib` (TagLib 2 compiled to WASM, run by `wazero`; `go.mod` replaces it with the pinned Navidrome fork `github.com/deluan/go-taglib`) | read + write tags, properties, embedded pictures; non-throwing UTF-8 conversion |
| Images | `image/jpeg`, `image/png`, `image/gif`, `golang.org/x/image/{draw,webp,bmp}` | cover resizing, JPEG output |
| Text | `golang.org/x/text` (normalization, GBK/Big5/Shift-JIS decoders), `github.com/mozillazg/go-pinyin` | search normalization, CJK index letters, mojibake repair |
| Concurrency | `golang.org/x/sync` (`errgroup`, `singleflight`) | |
| QR codes | `rsc.io/qr` | two-factor setup and bilibili sign-in codes, drawn as SVG by `util/qrsvg` |
| Transcoding | external `ffmpeg` / `ffprobe` binaries | shipped in the docker image |
| Link downloads | external `yt-dlp` binary (opt-in, §5.14) | installed at runtime into `<data>/ytdlp`; QuickJS (`qjs`) shipped in the image for YouTube |
| Online music | `github.com/dop251/goja` (pure-Go ECMAScript interpreter) | runs lx-music custom source scripts in a sandbox (opt-in, §5.15) |
| Frontend | Vite 8 + React 19 + TypeScript 6 + Tailwind CSS v4 + shadcn/ui (`radix-ui`, style `new-york`) | Node ≥ 22, pnpm |
| FE data | `@tanstack/react-query` v5, `react-router` v7 (data router), `zustand` v5 | |
| FE misc | `motion` (`motion/react`), `vaul` (via shadcn Drawer), `sonner`, `cmdk`, `lucide-react`, `@tanstack/react-virtual`, `@dnd-kit/*`, `react-hook-form` + `zod`, `@fontsource-variable/inter`, `i18next` + `react-i18next` + `i18next-browser-languagedetector`, `vite-plugin-pwa` | |
| Deploy | multi-stage Dockerfile (node → go → alpine with ffmpeg, quickjs, tzdata, su-exec), docker compose | amd64 + arm64 |

CGO is **disabled** for release builds (`CGO_ENABLED=0`). Do not add CGO dependencies.

## 2. Repository layout

```
rainy/
├── cmd/rainy/                   entrypoint + maintenance CLI (see backend.md)
├── internal/
│   ├── buildinfo/               Version, Commit, BuildDate (ldflags)
│   ├── backup/                  scheduled and CLI database-and-key snapshots, restore checks (§5.19)
│   ├── config/                  env config
│   ├── deps/                    blank imports that keep pinned modules in go.mod
│   ├── db/                      Open, Migrate, migrations/*.sql (embedded), dbtest helper
│   ├── model/                   shared structs (DB rows + JSON shapes)
│   ├── util/                    ids, time, text normalization, cover-art ids, mime, safe paths; qrsvg/ (QR codes as SVG)
│   ├── outbound/                the only outbound HTTP client constructor: redirect policy, proxy, timeouts, size limit (§5.20)
│   ├── store/                   all shared SQL (repository layer)
│   ├── auth/                    password crypto, sessions, middleware, rate limit
│   ├── events/                  in-process pub/sub (SSE feed)
│   ├── nowplaying/              in-memory "now playing" tracker
│   ├── tags/                    taglib wrapper: read/write tags, pictures, mojibake repair
│   ├── scanner/                 library scanner + scheduler + targeted rescans
│   ├── artwork/                 cover art resolution, resizing, disk cache
│   ├── transcode/               ffmpeg streaming, and measuring loudness and the sound span
│   ├── loudness/                measured loudness and sound span of files (§5.22)
│   ├── lyrics/                  LRC parsing, sidecar/embedded lyrics loading, bilingual lines, segment lyrics
│   ├── manage/                  tag editing, covers, lyrics, rename, upload, trash, doctor, edit log
│   ├── metasearch/              opt-in online metadata lookup (NetEase, QQ Music, Kugou, Kuwo, iTunes; MusicBrainz group members)
│   ├── ytdlp/                   opt-in downloads from YouTube / bilibili / SoundCloud: yt-dlp binary, cookies, runs
│   ├── lxmusic/                 opt-in online music: catalogue search, lx-music source scripts (goja sandbox), downloads of their links
│   ├── listening/               listening reports from the play history (§5.17)
│   ├── recommend/               infinite-mode mixes, daily and weekly mixes and home song picks from the user's library and plays (§5.18)
│   ├── scrobble/                opt-in scrobbling to Last.fm / ListenBrainz: queue, sender, account linking (§5.16)
│   ├── demo/                    music credits a demo server shows (credits.json, §5.21)
│   ├── app/                     dependency container wiring every service
│   ├── api/                     native JSON API for the web UI (/api)
│   ├── subsonic/                Subsonic + OpenSubsonic API (/rest)
│   └── server/                  router assembly, middleware, SPA static serving, graceful shutdown
├── web/                         Vite React app (see §9); `web/embed.go` embeds `web/dist`
├── scripts/                     repository checks (docs links, sensitive data, releases, CI plan) and
│                                gen-testdata.sh, which generates a small tagged test library into testdata/music (gitignored)
├── docs/                        public documentation (docs/README.md); docs/architecture/contract.md is this file
├── docker/entrypoint.sh, docker/dev.yml, Dockerfile, docker-compose.yml, .dockerignore, Makefile, VERSION
└── README.md (English) + docs/readme/README.{zh-Hans,ja}.md
```

## 3. Conventions

### General
- IDs are opaque strings. Tracks, users, playlists, radio stations, trash entries: `util.NewID()`
  (22-char random base62). Albums, artists, genres: deterministic `util.HashID(kind, parts...)`
  so they survive re-scans: `util.AlbumID(albumArtist, name)` (the effective album artist; two MusicBrainz releases with
  the same album artist and name add their release id, §5.8), `util.ArtistID(name)`,
  `util.GenreID(name)`. `HashID` trims and lower-cases every part itself, so callers pass raw names.
- Timestamps: `int64` unix **milliseconds** in DB, Go models and JSON. `0` = never/unknown.
  Subsonic responses convert to RFC3339 (`time.UnixMilli(ms).UTC().Format(time.RFC3339)`).
- Durations: `float64` seconds in DB/model/JSON (Subsonic: integer seconds, rounded).
- Paths in the DB/API are **library-relative with forward slashes**. Convert with
  `filepath.ToSlash`/`filepath.FromSlash`; build absolute paths only via `util.SafeJoin(root, rel)`,
  which rejects anything escaping the root (`..`, absolute input, NUL); serving or mutating files also calls the
  link-aware `util.EnsureWithinRoot(root, abs)`.
- The server may run on Windows during development — never hardcode `/` for OS paths.
- Logging: `log/slog` (JSON handler in docker, text handler in dev). No `fmt.Println`.
- Errors: wrap with `fmt.Errorf("doing x: %w", err)`. Store returns `store.ErrNotFound` for
  missing rows (HTTP 404 / Subsonic error 70), `store.ErrConflict` for unique violations (409),
  `store.ErrOutdated` for a write based on something older than what is stored (409 `outdated`) and
  `store.ErrInvalid` for bad arguments (400).
- Context: every store / service method takes `ctx context.Context` first.
- Keep packages free of import cycles: `db`, `model`, `util`, `config`, `buildinfo`, `deps`,
  `tags`, `events`, `nowplaying` and `outbound` import nothing internal; `store` imports `db`,
  `model`, `util`; `auth` imports `store` and primitives; services import `store` but never
  `api`, `subsonic`, `server` or `app` (layering in the
  [backend agent guide](../../internal/AGENTS.md#layering)). The `depguard` rules in
  `scripts/golangci-lint.yml` enforce this.

### Go style
- Idiomatic, small functions, table-driven tests (`*_test.go` next to code).
- Tests must not need network or ffmpeg unless they `t.Skip` when unavailable.
- Use `dbtest.New(t)` (temp-file SQLite, migrated) for store-backed tests.

### TypeScript style
- Strict TS. No `any` unless unavoidable (then comment why).
- Path alias `@/` → `web/src/`.
- Components: function components, named exports, file names kebab-case.
- All user-visible strings go through i18next (`t('key')`), with `en`, `zh`, and `ja` translations.

## 4. Configuration

Environment variables (all optional):

| Var | Default | Meaning |
|---|---|---|
| `RAINY_ADDRESS` | `0.0.0.0` (`127.0.0.1` in development mode) | listen address |
| `RAINY_PORT` | `7650` | listen port |
| `RAINY_DATA_DIR` | `./config` (docker: `/config`) | DB, secret key, caches, trash |
| `RAINY_MUSIC_DIR` | `./data` (docker: `/data`) | demo mode only: the library `app.New` creates on first start when the path exists and does not overlap the data directory. Other modes create no library; an administrator adds one under Admin → Libraries |
| `RAINY_SCAN_INTERVAL` | `0` | periodic quick scan (Go duration, also `d` days such as `1d12h`); `0` disables. Default for the DB setting `scanInterval` |
| `RAINY_SCAN_ON_START` | `false` | default for the DB setting `scanOnStart`: `serve` starts a quick scan of every library when it is true (demo mode always does) |
| `RAINY_BACKUP_INTERVAL` | `24h` | scheduled snapshot of the database and key under `<data>/backups/auto-*` (§5.19); `0` disables, otherwise at least `1h` |
| `RAINY_BACKUP_KEEP` | `7` | scheduled snapshots kept, `1`–`100` |
| `RAINY_BACKUP_ON_UPGRADE` | `true` | snapshot an existing database under `<data>/backups/auto-pre-*` before pending migrations run; a failed snapshot stops startup (§5.19) |
| `RAINY_FFMPEG_PATH` | `ffmpeg` | ffmpeg binary |
| `RAINY_YTDLP_PATH` | `` | a yt-dlp binary the operator manages; empty = Rainy installs and updates yt-dlp in `<data>/ytdlp` (§5.14) |
| `RAINY_LOG_LEVEL` | `info` | debug/info/warn/error |
| `RAINY_LOG_FORMAT` | `text` (docker: `json`) | |
| `RAINY_SESSION_TTL` | `720h` | web session lifetime (sliding; at least `1m`) |
| `RAINY_TRUST_PROXY` | `false` | honour the last X-Forwarded-For hop (else X-Real-IP) and X-Forwarded-Proto |
| `RAINY_DEV_CORS` | `` | extra allowed origin for /api during development (e.g. `http://localhost:5173`) |
| `RAINY_MODE` | `production` | `production` \| `development` \| `demo`; development: `/api` requests without a valid session or API key are signed in as `RAINY_DEV_USER` (`auth.DevelopmentMiddleware` after `auth.Middleware`; a valid session still wins); `/rest` is unchanged. Local preview only (`docker/dev.yml` defaults to it). demo: read-only showcase, see [Demo mode](../operations/configuration.md#demo-mode) — `/api` uses `auth.DemoMiddleware` instead of `auth.Middleware`, then `demoReadOnly` (§7); `/rest` signs `u=demo` in with any password and refuses write methods (§6); `app.Settings` applies `app.DemoSettings`; `cmd/rainy` scans once at startup and skips `Scanner.Schedule` and `backup.Schedule`; `app.New` refuses to start without a valid `<data>/credits.json` (`demo.LoadCredits`, §5.21) |
| `RAINY_DEV_USER` | `dev` | development-mode account; `app.New` calls `Auth.EnsureDevelopmentUser`, which creates a missing account as an administrator with a random password and uses an existing one unchanged (`App.DevUserID`) |
| `RAINY_DEV_HOSTS` | `` | development mode only: comma-separated host names it answers besides `localhost`, `*.localhost` and IP literals (`server` router below); lower-cased, one trailing dot dropped, empty entries skipped; a scheme, port, wildcard or other non-name (labels of 1–63 letters, digits, `-` or `_`, 253 characters in all) stops the server |
| `RAINY_DEMO_CONTACT` | `` | demo mode's copyright contact, returned by `GET /api/v1/demo` (§7.1): a bare email address or an `http(s)` link without credentials, anything else stops the server; empty = none (demo mode logs a warning) |

Values are trimmed; an empty value counts as unset. Booleans accept `1/0`, `true/false`, `yes/no`,
`on/off`, `t/f` and `y/n` in any case. Invalid values stop the server with one error per variable.

`config.Load() (*config.Config, error)` reads them (`LoadFrom(lookup)` for tests); `Config` fields:
`Address string; Port int; DataDir, MusicDir string /*absolute after Load*/; ScanInterval time.Duration; ScanOnStart bool;
BackupInterval time.Duration; BackupKeep int; BackupOnUpgrade bool; FFmpegPath, YtdlpPath string; LogLevel, LogFormat string; SessionTTL time.Duration; TrustProxy bool; DevCORS string;
Mode, DevUser, DemoContact string; DevHosts []string` (`Development()` reports `Mode == ModeDevelopment`, `Demo()` reports `Mode == ModeDemo`)
plus helpers `ListenAddr()`, `DBPath()`, `CacheDir()`, `ArtworkCacheDir()`, `TrashDir()`, `TmpDir()`, `StagingDir()`, `YtdlpDir()`,
`SecretKeyPath()`, `SetupCodePath()` and `EnsureDirs()` (creates the data, cache, artwork cache, trash, tmp and staging directories).

Data dir layout:
```
/config/rainy.db (+ -wal, -shm)
/config/secret.key        32 random bytes, created on first start (AES key + misc HMAC)
/config/setup-code.txt    the first-run setup code and a newline (0600), while no user exists (§5.12)
/config/cache/artwork/    resized covers and their colors
/config/trash/<libraryId>/<original relative path>   deleted files (restorable)
/config/tmp/              upload staging; ytdlp-job-<id>/ and online-job-<id>/ work directories of running downloads
/config/staging/<id>/     downloads waiting for review (§7.6)
/config/backups/          snapshots of the database and key (§5.19)
/config/ytdlp/            yt-dlp binary installed by Rainy, cache/, cookies/<site>.enc (0700/0600, encrypted with secret.key)
/config/credits.json      music credits written by the operator; read at startup in demo mode only (§5.21)
```

Runtime-editable settings live in the `settings` table (see `model.Settings`, §5.2).

## 5. Backend contracts

### 5.1 Database
The schema is the numbered migrations `internal/db/migrations/0001_init.sql` … `0030_annotation_changes.sql`; read them,
their column comments are part of this contract. Migrations are embedded, applied in lexical order, each in its own
transaction, and tracked in `schema_migrations(version TEXT PK, applied_at INTEGER)`. Released migrations are immutable;
a schema change adds the next number (see [Migrations](../development/migrations.md)).

Conventions: timestamps are INTEGER unix ms (0 = never/unknown), booleans INTEGER 0/1, stored paths library-relative
with `/`, text columns `NOT NULL DEFAULT ''` unless NULL carries meaning.

| Table | Key | Holds |
|---|---|---|
| `settings` | `key` | one row per `model.Settings` field (JSON value) plus server values outside it (§5.4 `GetValue`) |
| `libraries` | `id` autoincrement | name, absolute root `path` (unique, also among removed libraries), `program` (a program library: every track is a program episode, §5.4), `last_scan_at`, `removed_at` (0 = active; a removed library keeps its row, tracks and grants until it is restored or purged, §5.4) |
| `users` | `id` | `username` (unique, NOCASE), `password_enc` (AES-256-GCM, reversible for Subsonic token auth), roles, `restrict_libraries`, `api_key_hash` (unique, NULL = none), two-factor sign-in: `totp_secret_enc` (AES-256-GCM; `''` = off), `totp_last_step` (each code works once), `app_password_enc` (AES-256-GCM; the Subsonic password while two-factor sign-in is on) |
| `user_libraries` | `(user_id, library_id)` | the libraries a user with `restrict_libraries = 1` may read; both sides cascade on delete |
| `user_folders` | `(user_id, library_id, path)` | the folders (library-relative, never the root) a user with `restrict_libraries = 1` may read besides `user_libraries`: tracks whose `dir` is the folder or lies below it; both sides cascade on delete |
| `sessions` | `token_hash` | user, user agent, `device_name` (what the app called its device; `''` = a web sign-in), ip at sign-in, `expires_at` (sliding) |
| `user_preferences` | `user_id` | what the user wants left out of queues and recommendations (`model.Preferences`): `skip_long_tracks`, `long_track_minutes`, `skip_instrumentals`, `updated_at`; no row: never saved, the defaults of `model.DefaultPreferences`; cascade on user delete |
| `artists`, `albums` | hash id | aggregates refreshed from tracks (§5.4); `albums.release_date` (`YYYY-MM` or `YYYY-MM-DD` in `albums.year`, or `''`), `albums.cover_path` / `cover_track_id`, `artists.image_path`, `search_text` and `search_readings` |
| `album_discs` | `(album_id, disc)` | disc art (§5.8): the absolute `path` of the picture of each disc's printed face, `disc` ≥ 1 (tracks without a disc number are disc 1); cascade on album delete |
| `tracks` | random id | one audio file; `UNIQUE (library_id, path)`; tag, property and sort columns, the effective `album_artist` and the raw `album_artist_tag` (§5.8), `cover_hash` (the embedded picture's hash, indexed; tracks with the same one share a cover-art id, §5.2), `search_text` (`util.NormalizeSearch` of the names, file name and sort tags) and `search_readings` (`util.Readings` of the same), `missing`, `segment_count` and `segments_sig` (size and mtime of the indexed `.cue` and the file's duration) |
| `track_segments` | `(track_id, position)` | the songs inside a track's file, indexed from its sidecar `.cue` (§5.8): 1-based `position`, `start_ms` < `end_ms` ≤ duration, `title`, `artist`; cascade on track delete |
| `track_loudness` | `track_id` | the measured loudness of one version of a track's file (§5.22): `size` and `mtime` of that version, `gain`, `peak`, and the sound span `sound_start` ≤ `sound_rise` ≤ `sound_fall` ≤ `sound_end` in seconds (`sound_end` 0 = not measured); written on demand, used only while they match the file; cascade on track delete |
| `genres`, `track_genres` | hash id; `(track_id, genre_id)` | genre names (unique, NOCASE) and their tracks |
| `track_artists` | `(track_id, role, position)` | every artist of a track (§5.8): one row per artist of its ARTIST tag (`role` `'artist'`) and of its effective album artist (`'album_artist'`), 0-based `position` in tag order, `artist_id` = `util.ArtistID` of the single name, or the artist that name is an alias of (`artist_aliases`), `name` as spelled on the track (two rows of a track may share an id); indexed by `(artist_id, role)`; cascade on track delete. `tracks.artist` / `album_artist` keep the joined display strings and `tracks.artist_id` / `album_artist_id` the first ids |
| `annotations` | `(user_id, item_type, item_id)` | stars, ratings, play counts and last play per user for tracks, albums, artists; `star_changed_at` and `rating_changed_at`: when the user last changed each, a removed star included, so that an older change arriving later is refused (§7.4); 0 = unknown |
| `play_history` | autoincrement | one row per play with the client, a snapshot of title, artist, album, album artist, their ids and duration, and `origin`: how the song got into the web player's queue (`model.PlayOrigin…`: `user`, `auto` infinite mode or "Play similar songs", `mix` a daily or weekly mix, `picks` the home page's song picks; `''` unknown: recorded before the column, by a Subsonic client, or not reported). Only the recommendations read `origin` (§5.18). `listened`: seconds of the recording that were heard (0 = not reported). `report_key`, unique per user unless `''`: `id:` and the id the player gave the play, or `at:<track id>:<start ms>` for a play reported with a start time but no id; it tells a repeated report from a new play (§5.16) |
| `track_skips` | autoincrement | songs a user moved on from early (§5.16), one row per skip with `skipped_at`, the time the song was played: no play, so reports, histories, play counts and scrobbling know nothing of them; only the recommendations read them. Rows older than `store.SkipKeep` (180 days) are deleted with the next skip of any user and at startup; cascade on user and track delete |
| `play_reports` | `(user_id, id)` | the play reports with an id that are no play (§5.16): `track_id` and `started_at` of the first report, the largest `listened` of any, and `result`: `none` (a later report of the id may still make it a play or a skip) or `skipped` (final). A report that becomes a play moves to `play_history`. Rows not reported again for `store.SkipKeep` are deleted along with old skips; cascade on user and track delete |
| `playlists`, `playlist_tracks` | id; `(playlist_id, position)` | positions are 0-based and contiguous; entries have no FK so they survive missing or purged tracks |
| `play_queues` | `user_id` | JSON `track_ids` and parallel `segments` (segment position per entry, 0 = the whole track), `current_id`, `current_index` (−1 = first occurrence of `current_id`), `position_ms`, `changed_by`, `updated_at` (when the change was made, §7.4) |
| `bookmarks` | `(user_id, track_id)` | position and comment; shared by Subsonic bookmarks and the web player's program resume; `updated_at` is when the change was made (§7.4) |
| `bookmark_deletions` | `(user_id, track_id)` | `deleted_at`: when the user deleted the bookmark of a track, or cleared one that did not exist, so that an older position arriving later is refused (§7.4). No reader of `bookmarks` sees it. A track is here or in `bookmarks`, never in both. Rows older than `store.BookmarkDeletionKeep` (180 days) are deleted with the next deletion of any user and at startup; cascade on user and track delete |
| `artist_members` | `(group_id, member_id)` | the members of a group (§5.4): artist ids (`util.ArtistID` of each name, never equal) and the names as a manager entered them, 0-based `position` in the group's list, `created_at`; indexed by `member_id`; no FK, so rows outlive the artists' songs and rescans |
| `artist_aliases` | `alias_id` | the other names merged into an artist (§5.4): `alias_id` / `artist_id` = `util.ArtistID` of `alias_name` / `artist_name` (never equal; an artist with aliases is never an alias), 0-based `position` in the artist's list, `display` 1 on at most one alias per artist (partial unique index; none: shown with `artist_name`), `created_at`; indexed by `artist_id`; no FK, user state that rescans keep |
| `program_folders` | `(library_id, path)` | library folders (library-relative, never the root) whose tracks, in them and below them, are program episodes (`Track.Program`, §5.4); cascade on library delete |
| `radio_stations` | id | stream and homepage URLs |
| `edit_log` | autoincrement | user, action, track, path at the time, JSON `details` |
| `trash` | id | original library-relative path, path under `<data>/trash`, size and names of the deleted file; the deleted track stays a missing track, indexed at the placeholder path `.rainy-trash/<track id>` so that its original path is free |
| `lx_sources` | id | lx-music source scripts (§5.15): script, `script_hash` (unique), priority `position`, last start result, update notice |
| `scrobble_accounts`, `scrobble_queue` | `(user_id, service)`; autoincrement | linked Last.fm / ListenBrainz accounts with encrypted credentials, and the plays waiting to be sent (§5.16) |
| `daily_mixes`, `weekly_mixes` | `(user_id, day)`; `(user_id, week)` | stored mixes as JSON track ids (§5.18) |

Indexes cover the common lookups: tracks by album (`album_id, disc_number, track_number`), artist, album artist,
`(library_id, dir)`, `created_at` and `(size, missing)` (moved-file candidates, §5.8; no index leads with the boolean `missing`, so the planner finds an album's tracks through the album index); albums by album artist, sort name, `created_at`, year; play history by
`(user_id, played_at DESC)` and `(user_id, track_id, played_at)`; skips by `(user_id, skipped_at)`, track and time; bookmark deletions by track and time; the scrobble queue by `(service, next_attempt_at)`
and `(user_id, service, played_at)`.

`internal/db`:
```go
type DB struct {
    R *sqlx.DB // reader pool: max(4, 2*NumCPU) connections, query_only
    W *sqlx.DB // writer: MaxOpenConns(1), transactions BEGIN IMMEDIATE
}
const ShuffleFunc = "rainy_shuffle"   // SQL function (id text, seed integer) → pseudo-random integer: a repeatable shuffle (§5.4)
func Open(path string) (*DB, error) // parent dir must exist; pragmas: journal_mode=WAL, busy_timeout=10000, foreign_keys=ON, synchronous=NORMAL, cache_size=-20000
func (d *DB) Migrate(ctx context.Context) error
func (d *DB) Versions(ctx context.Context) ([]string, error) // applied migrations
func MigrationVersions() ([]string, error) // embedded migration names, ordered; no database opened
func (d *DB) Optimize(ctx context.Context) error // PRAGMA optimize=0x10002 on W: ANALYZE (row-limited) of tables never analyzed or much changed; at startup and after scans that refreshed aggregates
func (d *DB) Tx(ctx context.Context, fn func(tx *sqlx.Tx) error) error // on W; rollback on error/panic
func (d *DB) Close() error                                              // writer closed last (WAL checkpoint)
// package dbtest: func New(t testing.TB) *db.DB — temp dir file DB, migrated, closed via t.Cleanup
//                 func SeedFile(t testing.TB, path string) — only the migrated file, for tests that start app.New; the migrations run once per test binary
```

### 5.2 Models (`internal/model`)
Go structs carry both `db:"col"` and `json:"camelCase"` tags; the JSON form **is** the native API
shape (mirrored in `web/src/lib/api/types.ts`, §8). Fields marked *computed* are `db:"-"` and
filled by the store before returning (`Fill()` helpers).

```go
type Library struct { ID int64; Name, Path string /*absolute*/; Program bool; CreatedAt, UpdatedAt, LastScanAt int64
    RemovedAt int64 /*0 = active; a removed library is kept until an administrator purges it (§7.7)*/ }
// json: id,name,path,program,createdAt,updatedAt,lastScanAt,removedAt
func (l *Library) Removed() bool

type User struct {
    ID, Username, DisplayName, Email string
    PasswordEnc string          // json:"-"
    IsAdmin, CanManage, CanDownload bool
    RestrictLibraries bool       // only LibraryIDs and LibraryFolders are readable; never set for admins and managers;
                                 // without it every library is readable, also one added later
    LibraryIDs []int64          // db:"-"; granted whole libraries when restricted, else []
    LibraryFolders []LibraryFolder // db:"-"; granted folders when restricted, else []
    APIKeyHash *string          // json:"-"
    HasAPIKey bool              // computed
    TOTPSecretEnc, AppPasswordEnc string; TOTPLastStep int64 // json:"-"
    TwoFactor, HasAppPassword bool // computed: two-factor sign-in on; an app password exists
    CreatedAt, UpdatedAt, LastLoginAt, LastSeenAt int64
}
type Preferences struct { SkipLongTracks bool; LongTrackMinutes int /*1–600*/; SkipInstrumentals bool; UpdatedAt int64 /*0 = never saved*/ }
// json: skipLongTracks,longTrackMinutes,skipInstrumentals,updatedAt — a user's settings on every device
func DefaultPreferences() Preferences              // skip both; 10 minutes
type LibraryFolder struct { LibraryID int64; Path string } // json: libraryId,path; Path library-relative, never ""
func (f LibraryFolder) Contains(libraryID int64, dir string) bool // dir is f or lies below it
func CleanFolderPath(p string) (string, bool)        // "/" separators, no surrounding slashes; false for the root, "", ".", ".." segments, control characters, invalid UTF-8, over 1024 bytes
func (u *User) CanEdit() bool { return u.IsAdmin || u.CanManage }
func (u *User) HasDownloadRole() bool { return u.IsAdmin || u.CanDownload }
func (u *User) MayDownload(s Settings) bool { return u.HasDownloadRole() && s.EnableDownloads } // the download rule of §6, §7.5, /auth/status
func (u *User) RestrictedLibraries() ([]int64, []LibraryFolder, bool) // granted libraries and folders and true, or false for every library
func (u *User) ReadableLibraries() []int64         // libraries reached whole or through a folder, sorted
func (u *User) NormalizeLibraries()                // admins and managers are never restricted; grants are [] unless restricted;
                                                   // folders cleaned, sorted, distinct, without those a granted library or folder contains;
                                                   // an invalid folder stays, for the store to refuse

type Track struct {
    ID string; LibraryID int64; Path, Dir /*"" = the library root*/, Filename, Suffix /*lower-case, no dot*/ string; Size, Mtime int64
    Title, Album, Artist, AlbumArtist, AlbumID, ArtistID, AlbumArtistID string
    TrackNumber, TrackTotal, DiscNumber, DiscTotal int; DiscSubtitle string
    Year int; Date string /*the raw tag*/; ReleaseDate string /*computed: util.ReleaseDate(Date, Year)*/; OriginalYear int
    Genre string; Genres []string /*computed from Genre, split on "; "*/; Composer, Comment string
    Lyrics string /*json:"-" — only loaded by GetTrack*/; HasLrc bool; BPM int; Compilation bool
    Duration float64; Bitrate /*kbit/s*/, SampleRate, BitDepth, Channels int; Codec string; Lossless, Instrumental bool /*computed, §5.4*/; HasCover bool
    CoverHash string /*json:"-" — hex SHA-256 of the embedded picture ReadPicture returns, "-" unreadable, "" none or not read yet*/
    RGTrackGain, RGTrackPeak, RGAlbumGain, RGAlbumPeak *float64
    MbzTrackID, MbzAlbumID, MbzArtistID, MbzAlbumArtistID string
    SortTitle, SortAlbum, SortArtist, SortAlbumArtist string
    SearchText, SearchReadings string /*json:"-"*/; Missing bool; CreatedAt, UpdatedAt int64
    AlbumArtistTag string /*json:"-" — raw ALBUMARTIST; AlbumArtist is the effective album artist (§5.8)*/
    Artists, AlbumArtists []ArtistRef /*every artist and album artist in tag order (track_artists); Artist / AlbumArtist join
        them for display, ArtistID / AlbumArtistID are the first; never nil in JSON*/; ArtistLinks string /*json:"-" — encoded form*/
    // per-user annotation (LEFT JOIN annotations, zero values when no user)
    StarredAt *int64; Rating, PlayCount int; PlayedAt int64
    // query helpers selected by the store, never serialised
    HasEmbeddedLyrics bool /*(lyrics != '')*/; AlbumUpdatedAt int64 /*albums.updated_at, for CoverArt*/
    CoverRef string /*smallest id of the live tracks readable by the context whose 64-character cover_hash equals this one, for CoverArt*/
    Program bool /*selected by the store, never stored: the track lies in a program folder*/
    MeasuredGain, MeasuredPeak *float64 /*json:"-" — the stored loudness of the indexed file version (§5.22), nil when not measured; selected by the store, never written with the track*/
    SegmentCount int /*songs its sidecar .cue marks in the file*/; SegmentsSig string /*json:"-" — the indexed sheet, for the scanner*/
    // computed
    Starred bool; CoverArt string; ContentType string; HasLyrics bool
}
type Segment struct { Position int; StartMs, EndMs int64; Title, Artist string; Instrumental bool /*computed, §5.4*/ } // json: position,startMs,endMs,title,artist,instrumental
// a song inside a track's file; Position 1-based in time order, StartMs < EndMs ≤ the duration
// JSON names: id, libraryId, path, dir, filename, suffix, size, mtime, title, album, artist,
// albumArtist, albumId, artistId, albumArtistId, trackNumber, trackTotal, discNumber, discTotal,
// discSubtitle, year, date, releaseDate, originalYear, genre, genres, composer, comment, hasLrc, bpm,
// compilation, duration, bitrate, sampleRate, bitDepth, channels, codec, lossless, instrumental, hasCover, rgTrackGain,
// rgTrackPeak, rgAlbumGain, rgAlbumPeak, mbzTrackId, mbzAlbumId, mbzArtistId, mbzAlbumArtistId,
// sortTitle, sortAlbum, sortArtist, sortAlbumArtist, missing, createdAt, updatedAt, starredAt,
// rating, playCount, playedAt, starred, coverArt, contentType, hasLyrics, program, segmentCount, artists, albumArtists
type Loudness struct { Gain, Peak float64; Sound SoundSpan } // json: gain, peak, sound (omitted when zero = not measured) — measured loudness in ReplayGain terms: dB to -18 LUFS (0 for silence), true peak (1 = full scale)
type SoundSpan struct { Start, Rise, Fall, End float64 } // json: start, rise, fall, end — seconds into the file: silence until Start, near its opening level from Rise and near its closing level until Fall, silence after End (§5.10); all four = the duration for a silent file
type ArtistRef struct { ID, Name string } // json: id, name — one artist of a track or album

type Album struct {
    ID string; LibraryID int64; Name, SortName string
    AlbumArtist string /*json:"artist"*/; AlbumArtistID string /*json:"artistId"*/
    Year int; ReleaseDate string /*"YYYY-MM" or "YYYY-MM-DD" in Year, or ""*/; Genre string; Compilation bool
    SongCount, DiscCount int; Duration float64; Size int64
    CoverPath, CoverTrackID string /*json:"-"*/; MbzAlbumID string; SearchText, SearchReadings string /*json:"-"*/
    CreatedAt, UpdatedAt int64
    StarredAt *int64; Rating, PlayCount int; PlayedAt int64
    Program bool // selected by the store, never stored: the album has present tracks and all lie in program folders
    Artists []ArtistRef // selected by the store: the album artists of its present tracks, AlbumArtistID first, then in tag order;
                        // their encoded form is ArtistLinks (json:"-")
    Starred bool; CoverArt string // computed
}
type DiscArt struct { Disc int; Path string /*json:"-"; absolute*/; CoverArt string /*set by the API: util.DiscCoverArtID*/ } // album_discs
type Artist struct {
    ID, Name, SortName, IndexKey string; AlbumCount, SongCount int; MbzArtistID string
    ImagePath string /*json:"-"*/; SearchText, SearchReadings string /*json:"-"*/; CreatedAt, UpdatedAt int64
    StarredAt *int64; Rating, PlayCount int; PlayedAt int64
    Starred bool; CoverArt string // computed
}
type ArtistLetter struct { Key string /*"#" or "A".."Z": Artist.IndexKey*/; Count, Offset int /*list offset of its first artist*/ }
type Genre struct { ID, Name string; SongCount, AlbumCount int }
type Year struct { Year, SongCount, AlbumCount int }
type Playlist struct {
    ID, Name, Comment, OwnerID string; OwnerName string /*joined*/; Public bool
    SongCount int; Duration float64 /*computed via join over non-missing tracks*/
    CreatedAt, UpdatedAt int64; CoverArt string /*computed "pl-<id>_<v>"*/
    Version string /*json omitempty; of the visible tracks (§7.4), empty in lists and from GetPlaylist*/
    AlbumsUpdatedAt int64 /*json:"-"; latest updated_at of its tracks' albums, versions CoverArt*/
}
type PlayQueue struct { TrackIDs []string; Segments []int /*segment position per entry, 0 = whole track*/
    CurrentID string; PositionMs int64; ChangedBy string /*the player named by the web app or another /api client, or the Subsonic client name*/; UpdatedAt int64
    CurrentIndex int /*json:"-"; position of the current entry in TrackIDs, normalized by the store (CurrentPos)*/ }
type Bookmark struct { TrackID string; PositionMs int64; Comment string; CreatedAt, UpdatedAt int64 }
type ProgramFolder struct { LibraryID int64; Path string; CreatedAt int64 } // json: libraryId,path,createdAt; Path never ""
type ArtistMember struct { Artist; HasPage bool } // json: …Artist, hasPage; without a page (no song the reader can see) only ID and Name are set
type ArtistGroup struct { ArtistMember; Members []ArtistMember } // json: …ArtistMember, members (in list order)
type ArtistAliases struct { Name string; Aliases []string; Display string } // json: name (its id's), aliases (list order), display (one of them)
type MergedArtist struct { ArtistMember; Names ArtistAliases } // json: …ArtistMember, names
type RadioStation struct { ID, Name, StreamURL, HomepageURL string; CreatedAt, UpdatedAt int64 }
type EditLogEntry struct { ID int64; UserID, Username, Action, TrackID, Path string; Details json.RawMessage; CreatedAt int64 }
type TrashEntry struct { ID string; LibraryID int64; OriginalPath, TrashPath string; Size int64; Title, Artist, Album, TrackID, DeletedBy string; DeletedAt int64 }
type Session struct { TokenHash, UserID, UserAgent, DeviceName, IP string; CreatedAt, LastSeenAt, ExpiresAt int64 }
type SessionInfo struct { ID, Name, IP string; CreatedAt, LastSeenAt, ExpiresAt int64; Current bool } // one row of GET /api/v1/me/sessions; json like the TS type (§8)

type Settings struct {
    ScanInterval      string `json:"scanInterval"`      // Go duration, "0" = disabled; default from RAINY_SCAN_INTERVAL ("0")
    ScanOnStart       bool   `json:"scanOnStart"`       // quick scan of every library when the server starts; default from RAINY_SCAN_ON_START (false)
    GenreSeparators   string `json:"genreSeparators"`   // default ";/,"
    ArtistSeparators  string `json:"artistSeparators"`  // default "/ 、 ; ； & feat. ft." (DefaultArtistSeparators): space-separated texts that split one ARTIST / ALBUMARTIST value (§5.8); "" = only multi-valued tags split
    ArtistSplitExceptions string `json:"artistSplitExceptions"` // default "": newline-separated artist names ArtistSeparators never split (§5.8); trimmed, de-duplicated, ≤ 4000 runes
    IgnoredArticles   string `json:"ignoredArticles"`   // default "The El La Los Las Le Les", separated by spaces
    CoverArtFiles     string `json:"coverArtFiles"`     // default "cover.*,folder.*,front.*,album.*,albumart*.*", the first match wins
    LyricsPriority    string `json:"lyricsPriority"`    // default "lrc" (sidecar .lrc first) | "embedded" (embedded tag first)
    TranscodeFormat   string `json:"transcodeFormat"`   // default "mp3" (mp3|opus|aac)
    TranscodeBitrate  int    `json:"transcodeBitrate"`  // default 192 (kbit/s)
    RenamePattern     string `json:"renamePattern"`     // default "{albumartist}/{album}/[{disc}-]{track:2} {title}"
    OrganizeByTags    bool   `json:"organizeByTags"`    // default true: uploads and downloads are placed by RenamePattern unless the request's `organize` says otherwise (§7.6)
    ReviewDownloads   bool   `json:"reviewDownloads"`   // default true: link and online downloads wait for review unless the request's `review` says otherwise (§7.6)
    FixEncodingOnScan bool   `json:"fixEncodingOnScan"` // default true: repair GBK/Big5/SJIS mojibake when *reading* (files untouched)
    EnableDownloads   bool   `json:"enableDownloads"`   // default true
    OnlineMetadata    bool   `json:"onlineMetadata"`    // default false: allow managers to search online catalogues (§5.13)
    OnlineMetadataChinaIP bool `json:"onlineMetadataChinaIp"` // default false: metasearch.Options.ChinaIP (§5.13)
    YtdlpEnabled      bool   `json:"ytdlpEnabled"`      // default false: allow downloads from YouTube / bilibili / SoundCloud with yt-dlp (§5.14)
    YtdlpBilibiliRefresh bool `json:"ytdlpBilibiliRefresh"` // default true: renew a bilibili QR sign-in in the background (§5.14)
    LxSourcesEnabled  bool   `json:"lxSourcesEnabled"`  // default false: allow online music and lx-music source scripts (§5.15)
    LxSourceMode      string `json:"lxSourceMode"`      // default "auto" (enabled sources by priority) | "fixed" (only LxSourceID)
    LxSourceID        string `json:"lxSourceId"`        // default "": the source used in fixed mode
    LastfmEnabled     bool   `json:"lastfmEnabled"`     // default false: allow users to scrobble to Last.fm (§5.16; also needs the API account)
    ListenBrainzEnabled bool `json:"listenBrainzEnabled"` // default false: allow users to scrobble to ListenBrainz (§5.16)
}
func DefaultSettings(scanInterval time.Duration) Settings
const LyricsPriorityLRC, LyricsPriorityEmbedded = "lrc", "embedded"
const LxSourceModeAuto, LxSourceModeFixed = "auto", "fixed"

// lx_sources row; db tags only — the API shape is lxmusic.SourceInfo and the script is never returned.
type LxSource struct {
    ID, Name, Description, Version, Author, Homepage, SourceURL, Script, ScriptHash string
    ScriptSize int /*computed length(script)*/; Enabled bool; Position int; AllowUpdateAlert bool
    Platforms string /*JSON {"kw":["128k",…]}*/; LastError string; LoadedAt int64
    UpdateLog, UpdateURL string; UpdateAt, CreatedAt, UpdatedAt int64
}

const PlayOriginUnknown, PlayOriginUser, PlayOriginAuto, PlayOriginMix, PlayOriginPicks = "", "user", "auto", "mix", "picks" // play_history.origin
func PlayOrigin(reported string) string                  // reported when known, else PlayOriginUnknown
const PlayEndFinished, PlayEndNext, PlayEndOther = "finished", "next", "other" // how a play ended; "" = it goes on, or unknown
const PlayResultPlayed, PlayResultSkipped, PlayResultNone, PlayResultNotFound = "played", "skipped", "none", "notFound"
type PlayReport struct { ID, TrackID string; StartedAt int64 /*unix ms*/; Listened float64 /*seconds of the recording*/; End, Origin string }
func ValidPlayEnd(end string) bool; ValidPlayOrigin(origin string) bool                   // "" is valid
func PlayResult(duration, listened float64, end string, program bool) string             // the rules of §5.16
func Heard(duration, listened float64, end string) bool  // listened to: finished, or ≥ min(duration / 2, 30 s); an unknown duration (≤ 0) has no half
// play_history row for the listening history (§5.17). Names, ids and duration come from the live track when it
// still exists, else from the snapshot taken at play time; Track is the live track (annotations filled), nil when
// purged or missing (a named field, never embedded: see Track.MarshalJSON).
type Play struct { ID int64; TrackID string; PlayedAt int64; Client, Title, Artist, Album, AlbumArtist, ArtistID, AlbumID string
    Duration float64; Track *Track }                     // json camelCase, track
const ScrobbleLastfm, ScrobbleListenBrainz = "lastfm", "listenbrainz"
// scrobble_accounts / scrobble_queue rows; db tags only (API shape: scrobble.AccountStatus).
type ScrobbleAccount struct { UserID, Service, Username, CredentialEnc /*encrypted; "" = revoked*/ string; Enabled bool
    LastError string; LastErrorAt, LastSentAt, CreatedAt, UpdatedAt int64 }
type QueuedScrobble struct { ID int64; UserID, Service, TrackID, Title, Artist, Album, AlbumArtist string; TrackNumber int
    Duration float64; MbzTrackID string; PlayedAt int64; Attempts int; NextAttemptAt int64; LastError string; CreatedAt int64 }
```
JSON tags on every struct follow the camelCase of the Go field name unless noted
(`ID`→`id`, `LibraryID`→`libraryId`, `BPM`→`bpm`, `RGTrackGain`→`rgTrackGain`, `StreamURL`→`streamUrl`,
`HomepageURL`→`homepageUrl`, `MbzTrackID`→`mbzTrackId`, `TrackIDs`→`trackIds`).
Slices are never `null` in JSON responses (`[]`).

`Track` and `EditLogEntry` implement `MarshalJSON` (`genres` is always an array, `details` defaults to `{}`), so
never embed them in another JSON struct: the promoted method would drop the outer fields. Use a named field
(`Track model.Track` tagged `json:"track"`). `PlayQueue` has no `MarshalJSON` and may be embedded.
Helpers: `User.CanEdit()` (admin or manager), `User.MayDownload(settings)` (download role while
`enableDownloads` is on; given `App.Settings`, which keep it off in demo mode), `User.RestrictedLibraries()`, `User.NormalizeLibraries()`, `Fill()` on `User`/`Track`/`Album`/`Artist` (derived fields),
`PlayQueue.CurrentPos()` (normalized current index, −1 when absent), `SplitGenre(s)` / `GenreJoiner` (`"; "`),
`FormatDuration(d)` (short form: `1h30m`, `0`), and `Settings.ScanIntervalDuration()` (0 when off or invalid), `IgnoredArticleList()`,
`ArtistSeparatorList()`, `ArtistSplitExceptionList()`, `CoverArtPatterns()`.

### 5.3 util
```go
func NewID() string                              // 22 chars base62, crypto/rand
func HashID(parts ...string) string              // trim + lower each part; lower-hex md5 of strings.Join(parts,"\x00"), first 22 chars
func AlbumID(albumArtist, name string) string; func ArtistID(name string) string; func GenreID(name string) string
func NowMs() int64; func FromMs(ms int64) time.Time; func RFC3339Ms(ms int64) string // 0 → the zero time, ""
func NormalizeDate(s string) string              // tag date → "YYYY" | "YYYY-MM" | "YYYY-MM-DD", "" unless valid (years 1000–2999);
                                                 // "-" "." "/" separators (one kind), unpadded parts, an ISO time after a day,
                                                 // "20230504", "2023年5月4日"
func ReleaseDate(date string, year int) string   // of a track: NormalizeDate(date), else a year above 0 alone, else ""
func DateParts(date string) (year, month, day int) // of a NormalizeDate result; missing parts are 0
func NormalizeSearch(parts ...string) string     // lower, NFKD, strip marks (kana voicing marks too: "ガ" → "カ"), full-width→ASCII,
                                                 // drop apostrophes, other punctuation/symbols → space ("EX/AMPLE" → "ex ample"),
                                                 // collapse spaces; CJK characters stay; joined by " "
func SearchTokens(q string) []string             // the distinct words of NormalizeSearch(q) (empty → nil)
func Readings(parts ...string) string            // Latin readings of the Chinese characters (pinyin without tones, every reading of a
                                                 // character) and kana (Hepburn and the other common spellings) of parts: syllables
                                                 // separated by " ", the readings of one by "|" ("" = may be left out), runs by "/"
                                                 // ("音乐" → "yin le|yue"); a run spans spaces and punctuation, not other letters,
                                                 // digits or two parts; "" without any
func IsReadingToken(token string) bool           // a search token that can match readings: 1–64 letters a–z
func MatchReadings(readings, token string) bool  // token reads consecutive syllables of a run from the start of one; the last may be incomplete
func EscapeLike(s string) string                 // escape % _ \ for LIKE … ESCAPE '\'
func StripArticle(name string, ignoredArticles []string) string // drops a leading article (any case) and its space, unless nothing remains
func SortName(name string, ignoredArticles []string) string // strip leading article + space, lowercase NormalizeSearch
func IndexKey(name string, ignoredArticles []string) string  // "A".."Z" | "#"; article and leading punctuation skipped, accents folded;
                                                 // Han → pinyin initial (go-pinyin); digits, kana, hangul → "#"
func FirstNonEmpty(values ...string) string      // the first that is not blank, untrimmed
const CoverKindAlbum, CoverKindArtist, CoverKindTrack, CoverKindPlaylist, CoverKindDisc = "al", "ar", "tr", "pl", "dc"
func CoverArtID(kind string, id string, version int64) string // → "al-<id>_<base36(version)>"; "" for an empty id
func ParseCoverArtID(s string) (kind, id string)  // tolerant: missing or unknown prefix → kind "" (any kind), strips "_<ver>"
func SplitCoverArtID(s string) (kind, id, version string)
func DiscCoverArtID(albumID string, disc int, version int64) string // → "dc-<albumID>-<disc>_<base36(version)>"; "" for disc < 1
func ParseDiscID(id string) (albumID string, disc int, ok bool)     // "<albumID>-<disc>" (the id part of a "dc" id)
func MimeType(suffix string) string               // audio, image and text types, dot and case ignored; default application/octet-stream
func IsImageSuffix(suffix string) bool            // a type Rainy takes as a cover: jpg, jpeg, png, webp
func IsLossless(suffix, codec string, bitDepth int) bool // by suffix or codec; a known lossy codec wins over the bit depth (TagLib reports 16 bit for AAC and a depth for any WMA; only WMA Lossless is lossless)
func IsInstrumentalTitle(title string) bool       // the title marks an instrumental, off-vocal or karaoke version, see below
func SplitMulti(values []string, seps string) []string // split each value on any rune in seps (none when ""), trim, drop empty, dedupe
                                                 // (case-insensitive, the first spelling wins); never nil
func SplitArtists(values []string, seps, keep []string) []string // the artist rules of §5.8: seps = artistSeparators, keep =
                                                 // artistSplitExceptions; then as SplitMulti
func ParseM3U(text, baseDir string) ([]M3UEntry, error); func FormatM3U(tracks []M3UTrack) (string, error) // playlist files, §7.4;
                                                 // control characters in exported names become spaces
var ErrUnsafePath error
func SafeJoin(root, rel string) (string, error)  // clean; reject abs, "..", NUL; result must stay under root
func EnsureWithinRoot(root, abs string) error     // link-aware: the resolved path stays under the resolved root; a dangling or
                                                  // unresolvable link on the way is ErrUnsafePath too
func ResolveLinks(p string) (string, error)       // absolute path with symlinks and Windows junctions/mount points resolved
                                                  // (filepath.EvalSymlinks skips junctions); p must exist; link loops fail
func IsLink(mode fs.FileMode) bool                // Lstat/DirEntry mode that may be a link: ModeSymlink, or on Windows an
                                                  // irregular non-directory (junction, mount point); resolve before following
func IsWithin(root, abs string) bool              // root itself or lexically inside it
func ToRel(root, abs string) (string, error)     // "" for root itself; ErrUnsafePath outside it
func PathParts(rel string) (dir, filename, suffix string) // suffix lower-case, without dot; "\" separates too
func IsHiddenOrSystem(name string) bool           // ".*" (incl. ".@__thumb"), "@eaDir", "#recycle", "#snapshot", "@Recycle",
                                                  // "$RECYCLE.BIN", "lost+found", "System Volume Information" (case-insensitive)
func DirSize(root string) (int64, error)         // sum of regular files; skips unreadable entries, returns the first error

// util/qrsvg (imports only rsc.io/qr)
type Picture struct { Size int; Path string }   // json: size,path; one SVG path over a Size × Size module square (4-module quiet zone)
func Encode(text string) (*Picture, error)       // error correction level M
```

Safe paths: `SafeJoin` takes `/` and `\` separators and returns the root for `""` and `"."`. On every OS it refuses (as
`ErrUnsafePath`) an empty root, a NUL byte, an absolute or volume path (`/x`, `\x`, `C:\x`, `C:x`, `\\server\share`) and
any `..` component, also one that would stay inside the root. On Windows it also refuses a component of only dots and
spaces, one with `:` (an alternate data stream) and a reserved device name (`NUL`, `COM1`), which the system would turn
into something else. The check is lexical; `EnsureWithinRoot` then resolves the links of both paths. A path that does
not exist yet is judged by its deepest existing ancestor, but a component missing in a link's target makes the link
dangling, since creating a file there would follow it. Unresolvable is a link whose target cannot be read, a Windows
target relative to a drive (`C:x`, `\x`), and a path through more than 255 links. A last component that Windows reports
as irregular without a readable target (a compressed or cloud placeholder file) is a file, not a link. Resolved Windows
paths are compared with short (8.3) names expanded and in the letter case on disk.

Readings: every character is one syllable with all its readings, because only the listener knows which one a name uses
and the combinations of a long title are too many to write out. A repeated run is kept once. Chinese characters have
only their pinyin, in Japanese names too, as reading those needs a dictionary (the sort tags often have it); ü reads `v`
and `u`. Kana are read as hiragana after widening half-width ones, and `々 ゝ ヽ ゞ ヾ` repeat the character before them
(`ゞ ヾ` voiced). `は`, `へ` and `を` also read as the particles `wa`, `e` and `o`; a long vowel or `ー` may be left out
(`とうきょう` → `toukyou`, `tokyo`); `っ` doubles the next consonant, with `t` before `ch` too (`マッチ` → `matchi`, `macchi`);
`ん` also reads `m` before b, m and p; a small kana contracts (`シャ` → `sha`, `ファ` → `fa`, `ウィ` → `wi`, `クァ` → `kwa`, `イェ`
→ `ye`) and a small vowel may also just follow (`ねぇ` → `nee`). A token matches from the start of a syllable: `chongq`
finds 重庆, `hongqing` does not.

`IsInstrumentalTitle` (NFKC, case-insensitive) looks for a version marker in an annotation: inside `()`, `[]`, `{}`,
`【】`, `〔〕` or `〈〉` (nested ones too), between dashes or tildes (`-Instrumental-`, `~off vocal~`), or after a spaced
`-`, `–`, `—`, `~` or `/`. Markers: instrumental(s), inst(.), off vocal, vocal off, karaoke, backing track, minus one,
no / without vocal(s), 伴奏 / 纯伴奏 (never 无伴奏, a cappella), 无人声, 卡拉OK, カラオケ, オフボーカル, インスト, 반주,
and `MR` as the whole annotation. A Latin marker counts only when version words (ver., version, mix, remix, edit,
TV size, short, full, remastered, numbers) or a list separator follow it, so `(Live) - Instrumental Hall` does not; an
annotation that credits someone (feat., ft., featuring, with, prod., CV, Vo.) never counts. 伴奏, 无人声, オフボーカル and
`off vocal` also count at the end of the title without brackets; カラオケ, インスト(ゥルメンタル), `instrumental`,
`inst.` and `karaoke` count there only with a version word (`曲名カラオケ版`, `Song Instrumental Ver.`), so
`ひとりカラオケ` does not. A title with nothing besides its annotations never counts; genre and album are not read.

### 5.4 store (`internal/store`)
```go
var ErrNotFound, ErrConflict /*unique violation*/, ErrOutdated /*something newer is stored*/, ErrInvalid /*bad argument, wrapped*/ error
type Store struct{ ... }
func New(d *db.DB) *Store
func (s *Store) DB() *db.DB   // for package-local specialised queries elsewhere (read via R, write via W)

// Users & sessions
CreateUser(ctx, u *model.User) error; GetUser(ctx, id) (*model.User, error) // users carry their library access; an unknown granted library or an invalid folder → ErrInvalid
GetUserByUsername(ctx, username) (*model.User, error); GetUserByAPIKeyHash(ctx, hash) (*model.User, error)
ListUsers(ctx) ([]model.User, error); UpdateUser(ctx, u *model.User) error; DeleteUser(ctx, id) error // Create/UpdateUser apply NormalizeLibraries
                                         // and replace the library and folder grants, except those on removed libraries: they stay even when left
                                         // out and apply again after a restore. UpdateUser writes no password, API key or sign-in time
GetPreferences(ctx, userID string) (model.Preferences, error)      // the defaults when the user never saved any
type PreferencesPatch struct { SkipLongTracks *bool; LongTrackMinutes *int; SkipInstrumentals *bool } // nil keeps one
UpdatePreferences(ctx, userID string, patch PreferencesPatch) (model.Preferences, error) // returns what is stored
SetUserProfile(ctx, id string, displayName, email *string) error // a user's own save: writes only these two (nil keeps one), never username, roles or library access
CountUsers(ctx) (int, error); SetUserPassword(ctx, id, passwordEnc string) error // also removes the app password
SetUserAPIKeyHash(ctx, id string, hash *string) error; TouchUserLogin(ctx, id) error; TouchUserSeen(ctx, id) error
EnableUserTwoFactor(ctx, id, secretEnc string, step int64, appPasswordEnc string) (bool, error) // false, changing nothing, when already on
ClearUserTwoFactor(ctx, id) error // turns it off and removes the app password
SpendTOTPStep(ctx, id string, step int64) (bool, error) // false when that step or a later one was accepted already
SetUserAppPassword(ctx, id, appPasswordEnc string) error // ErrNotFound unless two-factor sign-in is on
CreateSession(ctx, *model.Session) error; GetSession(ctx, tokenHash) (*model.Session, error) // expired ones too: the caller checks ExpiresAt
ListUserSessions(ctx, userID string, now int64) ([]model.Session, error) // the unexpired ones, last used first
TouchSession(ctx, tokenHash string, expiresAt int64) error; TouchSessionAt(ctx, tokenHash string, seenAt, expiresAt int64) error
DeleteSession(ctx, tokenHash) error // no error for an unknown one
DeleteUserSessions(ctx, userID) error; DeleteOtherUserSessions(ctx, userID, keepTokenHash string) error /*"" keeps none*/; PurgeExpiredSessions(ctx) error

// Libraries. Active ones have removed_at = 0; ListLibraries and GetLibrary (scans, Subsonic folders, pickers, media)
// see only them, the *WithRemoved variants (admin listing, restore, purge) see removed ones too.
ListLibraries(ctx) ([]model.Library, error); GetLibrary(ctx, id int64) (*model.Library, error) // removed → ErrNotFound
ListLibrariesWithRemoved(ctx) ([]model.Library, error); GetLibraryWithRemoved(ctx, id int64) (*model.Library, error)
CreateLibrary(ctx, *model.Library) error // ErrConflict for the path of any library, removed ones included
UpdateLibrary(ctx, *model.Library) error // active only (removed → ErrNotFound)
RemoveLibrary(ctx, id int64) ([]string, error) // sets removed_at, marks its tracks missing and returns their ids; keeps track
                                         // rows, annotations, bookmarks, playlist entries, play history, program folders and
                                         // user grants (**Deletes** below); no refresh. Already removed → ErrConflict
RestoreLibrary(ctx, *model.Library) error // removed → active with the given name and program flag, same id and path;
                                         // tracks stay missing until a scan; active → ErrConflict
PurgeLibrary(ctx, id int64) error        // removed only (active → ErrConflict): deletes the row, its tracks with their
                                         // annotations and bookmarks, program folders and grants (cascade); then RefreshAll
DeleteEmptyRemovedLibraries(ctx) ([]int64, error) // deletes removed libraries without track rows (every song moved to
                                         // another library), their program folders and grants with them; returns their ids
SetLibraryScanned(ctx, id int64, at int64) error
LibraryTrackCounts(ctx) (map[int64]int, error) // non-missing tracks per library
LibraryKeptCounts(ctx) (map[int64]int, error)  // track rows per removed library

// Tracks
type TrackQuery struct {
    UserID string; Q string; IDs []string /*non-nil empty matches nothing*/; AlbumID, ArtistID /*linked as artist or album artist (track_artists)*/ string
    Genre string /*genre name, any case*/; LibraryID int64; Dir string /*exact, case-sensitive like DirPrefix*/; DirPrefix string /*dir and its sub-directories*/
    FromYear, ToYear int /*swapped when From > To*/; Starred bool; Played bool /*play_count > 0*/
    Missing string /*"" exclude missing | "include" | "only"*/
    Programs string /*ProgramsAll "" | ProgramsExclude | ProgramsOnly — program episodes, see below*/
    Sort string /*"title","album","artist","albumArtist","track","year","recent","random","played","frequent","starred","rating","duration","bitrate","size","suffix","path","updated"*/
    Order string /*"asc"|"desc"|"" natural*/; Seed uint32 /*for "random", see below*/; Offset, Limit int /*Limit 0 = unlimited*/
}
// Sort values: "title","artist","album" (album,disc,track),"albumArtist","year","duration","recent"(created_at),
// "updated","played"(played_at),"frequent"(play_count),"rating","starred"(starred_at),"random","path",
// "track"(disc,track — album order),"size","bitrate","suffix". Unknown → "title". Always add a stable tiebreak (id).
// "random" of tracks, albums and artists: with Seed 0 every query draws a new order (ORDER BY RANDOM()), so its pages are
// unrelated picks. Any other Seed orders by db.ShuffleFunc(id, Seed), a hash of the two registered as a SQL function:
// always the same order, whatever the page, so rows added or removed do not move the others.
ListTracks(ctx, TrackQuery) ([]model.Track, int /*total ignoring offset/limit*/, error)
CountTracks(ctx) (int, error) // present readable tracks that are not program episodes (the ListTracks total with Programs: ProgramsExclude)
GetTrack(ctx, id, userID string) (*model.Track, error)                 // includes Lyrics, includes missing
GetTracks(ctx, ids []string, userID string) ([]model.Track, error)     // order of ids preserved; unknown ids skipped; includes missing
GetTrackByPath(ctx, libraryID int64, path string) (*model.Track, error)
type TrackFileState struct { ID string; Size, Mtime int64; Missing bool }
TrackFileStates(ctx, libraryID int64) (map[string]TrackFileState, error) // key: path
UpsertTracks(ctx, tracks []model.Track) error      // one tx; INSERT ... ON CONFLICT(id) DO UPDATE; keeps existing created_at;
                                                   // recomputes dir, filename, suffix, genre (joined "; "), search_text and search_readings,
                                                   // fills empty ids / timestamps; rewrites track_genres from t.Genres
                                                   // (or SplitMulti(Genre,";")); upserts genres; rewrites track_artists
                                                   // from t.Artists / t.AlbumArtists (ids from the names through artist_aliases,
                                                   // distinct names kept; empty: one artist
                                                   // from Artist / AlbumArtist) and sets ArtistID / AlbumArtistID to the first
SetCoverHashes(ctx, hashes map[string]string) error // track id → cover_hash for rows that are otherwise unchanged; updated_at stays;
                                                   // a changed (not first) hash bumps updated_at of the albums whose
                                                   // cover_track_id it is and of their album artists
TrackIDByCoverVersion(ctx, v int64) (string, error) // smallest id of the live tracks readable by ctx whose cover_hash has
                                                   // version v (first 12 hex digits); ErrNotFound when none
func CoverVersionMatches(t *model.Track, v int64) bool // v is t's cover_hash version (has_cover, live) or its updated_at
MarkTracksMissing(ctx, ids []string, missing bool) error
DeleteTracks(ctx, ids []string) error               // purge rows; what goes with them and what stays: **Deletes** below
UpdateTrackPath(ctx, id string, path string) error  // sets path, dir, filename, suffix, the search columns, updated_at; ErrConflict if taken
AlbumIDsForTracks(ctx, ids []string) ([]string, error); ArtistIDsForTracks(ctx, ids []string) ([]string, error) // every linked artist
type Adoption struct { Keep, From string }; type Adopted struct { Albums, Artists []string }
AdoptFile(ctx, keepID, fromID string) error // the missing track keepID takes over the file of the live track fromID, so a
                                         // song keeps the id that existed first. One tx: fromID's track annotations merge into
                                         // keepID's per user (earliest star, keepID's rating unless 0, the later time each was changed, plays summed, latest play),
                                         // bookmarks and their deletions keep the later change, play_history / track_skips / play_reports / playlist_tracks / scrobble_queue /
                                         // edit_log / track_genres / track_artists / track_segments / track_loudness and the JSON ids of play_queues, daily_mixes,
                                         // weekly_mixes (deduplicated in mixes) move to keepID; fromID's row is deleted and keepID
                                         // gets its file, tag and segment columns (created_at stays), missing = 0; then albums,
                                         // artists and genres
                                         // refresh. Unknown id → ErrNotFound; keepID live or in the trash, fromID missing, or
                                         // keepID == fromID → ErrConflict
AdoptFiles(ctx, []Adoption) (Adopted, error) // AdoptFile for many pairs, 200 per tx, without the refresh (returns what to refresh);
                                         // a pair that fails undoes its tx and stops, the earlier ones stay
TracksWithUserData(ctx, ids []string) (map[string]bool, error) // ids someone used: a track annotation with a star, rating or
                                         // plays, a bookmark, a play or a playlist entry; reports that only, never whose
type RelinkCandidate struct { Track model.Track; LibraryName string; SameAlbum bool } // json track libraryName sameAlbum
RelinkCandidates(ctx, id, userID string) ([]RelinkCandidate, error) // live tracks readable in ctx with the same title
                                         // (trimmed, case-insensitive) and a duration within 2 s, on the same album or else by
                                         // the same artist or album artist; same album first, then the smallest duration
                                         // difference, then path; at most 50. Unknown → ErrNotFound; live or trashed → ErrConflict
type AlbumArtistChange struct { TrackID, AlbumArtist, AlbumArtistID, AlbumID string; AlbumArtists []model.ArtistRef /*empty: AlbumArtist*/ }
SetAlbumArtists(ctx, changes []AlbumArtistChange) error // one tx (scanner album grouping, §5.8): sets album_artist,
                                                   // album_artist_id, album_id, the album-artist links, the search columns, bumps
                                                   // updated_at; the album
                                                   // annotations of an album left without non-missing tracks move to the albums
                                                   // its tracks went to (earliest star, highest rating, the latest time each was changed, summed plays, latest play)

// Aggregates (called by scanner/manage after track changes: the track writes above and RemoveLibrary do not refresh
// them; AdoptFile, PurgeLibrary, SetArtistAliases, DeleteArtistAliases and RelinkArtistAliases refresh what they change)
RefreshAlbums(ctx, ids []string) error   // nil = all. Recompute from non-missing tracks (name/artist from most common, ties: the
                                         // first in album order; library_id = the library most of them are in; year=max,
                                         // release_date = most common month- or day-precise util.NormalizeDate of
                                         // tracks.date (ties: earliest; "" unless in year), genre=most common, counts,
                                         // duration, size, created_at=min, cover_track_id=first has_cover ordered by disc,track; updated_at = max(tracks.updated_at, now if anything but the search columns changed)); delete albums with 0 tracks.
                                         // Search columns: name, album artist and their sort tags (ARTISTSORT when the album artist
                                         // is the track's artist and has none).
                                         // Preserves cover_path (scanner sets it).
RefreshArtists(ctx, ids []string) error  // nil = all; from the track_artists links of present tracks: album_count = albums as album
                                         // artist, song_count = tracks in either role, name = most common spelling (ties: the one
                                         // linked first), sort name and MusicBrainz id from tracks it is the only artist of in that role; delete artists with no links;
                                         // an alias id also refreshes its artist; an artist with aliases takes its shown name (a sort
                                         // tag only when that is the most common spelling). Search columns: all its names and those sort
                                         // tags; a change of them alone leaves updated_at
RefreshGenres(ctx) error                 // delete orphan genres
RefreshAll(ctx) error                    // RelinkArtistAliases, then albums, artists and genres
RefreshSearch(ctx) error                 // rewrites the search columns of every track, then RefreshAll, unless the settings value
                                         // "search.version" is the store's searchVersion; updated_at stays. app.New runs it: scans
                                         // only write tracks whose files changed. Raise searchVersion when the columns' rules change;
                                         // an interrupted run starts over at the next start
AggregatesStale(ctx) bool                // only RefreshAll brings the aggregates up to date: none succeeded since start, they
                                         // were marked stale after the last one began, or settings.ignoredArticles changed since
MarkAggregatesStale()                    // tracks changed without the refresh of their albums and artists; a failed
                                         // RefreshAlbums, RefreshArtists or RefreshAll does it by itself
SetAlbumCoverPath(ctx, albumID, coverPath string) error // bumps updated_at of the album and its album artist when changed
SetAlbumDiscArt(ctx, albumID string, art map[int]string) error // replaces album_discs (disc → path); bumps updated_at
                                         // of the album and its album artist when changed
AlbumDiscArt(ctx, albumID string) ([]model.DiscArt, error) // by disc, never nil
ListDiscArt(ctx) (map[string]map[int]string, error)        // album id → disc → path (scanner)
SetArtistImagePath(ctx, artistID, path string) error // bumps updated_at when changed
TouchAlbums(ctx, ids []string) error     // bump updated_at (cover cache busting)

// Albums / artists / genres
type AlbumQuery struct {
    UserID, Q, ArtistID /*an album artist of it (track_artists)*/, Genre string; SoleArtist bool /*with ArtistID: its only album artist*/; LibraryID int64 /*the one most of its tracks are in*/; FromYear, ToYear int /*swapped when From > To*/
    Starred bool; Played bool /*play_count > 0*/; Programs string /*ProgramsAll | ProgramsExclude | ProgramsOnly — program shows*/
    CreatedAfter int64 /*created_at >= it, unix ms; 0 = any*/; IDs []string /*only these when non-nil; empty matches nothing*/
    Sort string /*"name","artist","year","recent","random","played","frequent","starred","rating","songCount","duration"*/
    Order string; Seed uint32 /*as TrackQuery*/; Offset, Limit int; NoTotal bool /*skip the count; ListAlbums returns total -1*/
}
// Played + sort "played" / "frequent" = "recently / most played". Sort "year" orders by year, then release_date in the
// same direction with undated albums last within their year, then sort name; "artist" uses year, release_date, sort name.
ListAlbums(ctx, AlbumQuery) ([]model.Album, int, error); GetAlbum(ctx, id, userID) (*model.Album, error)
func AlbumSorts() []string; func ArtistSorts() []string; func TrackSorts() []string // the known Sort values, ordered
CountAlbums(ctx, AlbumQuery) (int, error) // the ListAlbums total (paging, sort and NoTotal ignored) without listing a page
AlbumsAppearsOn(ctx, artistID, userID string) ([]model.Album, error) // albums with present tracks linked to the artist as artist
                                         // whose album artists do not include it (compilations, features, a circle's albums),
                                         // ordered by year, release_date (undated last) and sort name
GroupAlbums(ctx, artistID, userID string) ([]model.Album, error) // albums of the groups the artist is a member of (artist_members) as
                                         // album artist, neither its own albums nor AlbumsAppearsOn's, outside program folders,
                                         // ordered by year, release_date (undated last) newest first, then sort name; never nil
type ArtistQuery struct {
    UserID, Q string; LibraryID int64 /*has a present track there, in either role*/; AlbumArtistsOnly bool /*album_count>0*/; Starred bool
    ExcludePrograms bool /*only artists with a readable present track outside program folders (of their own albums with AlbumArtistsOnly)*/
    Sort string /*"name","albumCount","songCount","played","frequent","random","recent","starred","rating"*/; Order string; Seed uint32 /*as TrackQuery*/; Offset, Limit int
}
// Sort "name" orders by index letter ("#" before "A".."Z", index_key) and then sort name, both in Order, so each
// letter is one contiguous run (a Han name sorts under its pinyin initial).
ListArtists(ctx, ArtistQuery) ([]model.Artist, int, error); GetArtist(ctx, id, userID) (*model.Artist, error) // an alias id: its artist
ArtistIndex(ctx, ArtistQuery) ([]model.ArtistLetter, error) // letters of ListArtists sorted by name with the same filters and
                                     // scope, in Order: {Key, Count, Offset of the letter's first artist}; Sort, Offset
                                     // and Limit ignored, empty letters left out, never nil
ListGenres(ctx) ([]model.Genre, error)   // with song/album counts over non-missing tracks, sorted by name
ListYears(ctx) ([]model.Year, error)     // 1900–2099, newest first: non-missing tracks by their own year, albums by Album.Year, as the
                                     // FromYear / ToYear filters match them, so either count may be 0; episodes count; never nil

// Search (Q "" = match everything — Subsonic search3 full-sync compatibility)
type SearchQuery struct { UserID, Q string; LibraryID int64; ArtistOffset, ArtistLimit, AlbumOffset, AlbumLimit, TrackOffset, TrackLimit int }
type SearchResult struct { Artists []model.Artist; Albums []model.Album; Tracks []model.Track }
Search(ctx, SearchQuery) (*SearchResult, error) // every token must match search_text (LIKE %tok% ESCAPE '\') or, for a util.IsReadingToken, search_readings
                                     // (util.MatchReadings, registered as the SQL function rainy_reads; the Q filters of the lists match
                                     // alike); rows found by a reading alone come last ("you" is also how many Chinese
                                     // names are read); artists only album_count>0 or song_count>0;
                                     // a limit <= 0 returns no items of that kind; slices never nil

// Annotations & plays (itemType: "track"|"album"|"artist")
SetStarred(ctx, userID, itemType string, ids []string, starred bool) error // SetStarredAgo, made now
SetStarredAgo(ctx, userID, itemType string, ids []string, starred bool, ageMs int64) error // unknown ids → ErrNotFound; starred_at is when the change
                                     // was made, and starring again keeps the first time; ErrOutdated when the star of one of ids
                                     // was changed later (§7.4); batch is atomic
SetRating(ctx, userID, itemType, id string, rating int) error   // SetRatingAgo, made now
SetRatingAgo(ctx, userID, itemType, id string, rating int, ageMs int64) error // 0 clears; unknown id → ErrNotFound; ErrOutdated when the
                                     // rating was changed later
RecordPlay(ctx, userID, trackID string, at int64, client, origin string /*model.PlayOrigin…*/) error // +1 play_count & latest played_at on track, its album and
                                     // each of its artists and album artists once;
                                     // insert play_history with the track's title/artist/album/album artist/ids/duration snapshot
RecordPlayOnce(ctx, userID, trackID string, at, reported int64 /*the start as the player sent it*/, client, origin string) (bool, error)
                                     // RecordPlay unless the user has a play of the track reported with the same start: false
type ReportedPlay struct { Result /*model.PlayResult…*/, TrackID string; PlayedAt int64; New bool /*recorded by this call*/ }
ReportPlay(ctx, userID, client string, p model.PlayReport) (ReportedPlay, error) // judges and stores a report (§5.16) in one tx, once per
                                     // user and p.ID also when it comes twice at once; unknown track of a new report → ErrNotFound
RecentlyPlayedTracks(ctx, userID string, limit int) ([]model.Track, error) // distinct, newest first, without missing ones; limit ≤ 0 = 50
const SkipKeep = 180 days
RecordSkip(ctx, userID, trackID string, at int64) error // a track_skips row, nothing else (0 = now); prunes; program episodes: no-op; ErrNotFound
PruneSkips(ctx) error                // deletes the skips and play_reports older than SkipKeep; app.New runs it
type Skip struct { TrackID string; SkippedAt int64 }
SkipsSincePlayed(ctx, userID string, since int64) ([]Skip, error) // the user's skips since then that no later play of the same track follows

// Listening (§5.17): one user's plays with from <= played_at < to (to <= 0 = no bound); live track values, else the snapshot
type ListeningTotals struct { Plays int; Duration float64; Tracks, Artists, Albums int /*distinct*/ } // json camelCase
ListeningTotals(ctx, userID string, from, to int64) (ListeningTotals, error)
type PlayTime struct { At int64; Duration float64 }
ListeningTimes(ctx, userID string, from, to int64) ([]PlayTime, error)  // oldest first
type ListeningTopItem struct { ID, Name, Artist string; Plays int; Duration float64 }
ListeningTop(ctx, userID, kind string /*TopTracks|TopAlbums|TopArtists|TopGenres|TopClients*/, from, to int64, limit int) ([]ListeningTopItem, error)
                                     // most plays first, ties most recent first; plays without an id are skipped; genres are the
                                     // track's present ones (a purged track has none); limit ≤ 0 = 10; unknown kind → ErrInvalid
ListeningFavorites(…) ([]ListeningTopItem, error) // ListeningTop for the recommendations only (§5.18): ranks with a play of a suggested song
                                     // (origin auto, mix or picks) counting half
ListeningFirsts(ctx, userID string, from, to int64) (tracks, artists int, err error) // first-ever plays inside the period
FirstPlayAt(ctx, userID) (int64, error)
ListPlays(ctx, userID string, from, to int64, offset, limit int) ([]model.Play, int, error) // newest first; limit ≤ 0 = 50

// Recommendations (§5.18)
SimilarArtists(ctx, artistID, userID string, limit int) ([]model.Artist, error) // SimilarArtistIDs as artists, best first, without "Various Artists" and "[Unknown Artist]"
SimilarArtistIDs(ctx, artistIDs []string, limit int) ([]string, error) // album artists with non-missing tracks in the genres of the
                                     // given artists' ones, most similar first (§5.18 Similar artists); never a given artist
TrackGenreIDs(ctx, trackIDs []string) ([]string, error)
const WebPlayer = "web"              // the play_history client of the web player
type TogetherQuery struct { Seeds []string; Skip map[string]bool; SkipArtists []string; Since int64; Limit int; Only *CandidateFilter }
type TogetherCandidate struct { Candidate; Strength float64 /*(0, 1]*/ }
PlayedTogether(ctx, userID, q TogetherQuery) ([]TogetherCandidate, error) // songs the user plays around the same time as the seeds or keeps
                                     // in a playlist with them (§5.18), strongest first, equals in random order; only this user's
                                     // plays and the playlists they can see; no seed, song of a seed's album, song rated one star,
                                     // Skip / SkipArtists, program episode, missing or out-of-scope track; ≤ 2 per track artist
type ListeningExposure struct { Plays int; Artists, Genres map[string]int }
ListeningExposure(ctx, userID) (*ListeningExposure, error) // the user's play counts (annotations) of tracks in scope that are
                                     // not program episodes, summed per track artist (a track once per track artist; album
                                     // artists never count) and per genre
type ArtistOpinion struct { ArtistID string; Starred bool; Rating int; Stars float64; Rated [6]float64 /*by stars*/; Plays float64 }
ArtistOpinions(ctx, userID) ([]ArtistOpinion, error) // per artist: the user's star and rating of the artist, and the number of the artist's
                                     // tracks starred, rated n stars, and plays (not of tracks rated 1–2); a track counts for its
                                     // track artists, divided among them; missing tracks count, whatever the scope
type LinkName struct { ID, Name string }; type TrackLinks struct { Artists, Genres []LinkName }
TrackLinksOf(ctx, trackIDs []string) (map[string]*TrackLinks, error) // track artists in tag order and genres by name; tracks
                                     // with neither are left out
type Candidate struct { ID, ArtistID, AlbumArtistID, AlbumID string; Duration float64; Plays int; PlayedAt int64; Starred bool; Rating int }
type CandidateQuery struct { ArtistIDs, GenreIDs []string /*artist or album artist listed OR has a genre; both empty = all*/
    Played string /*PlayedAny "" | PlayedNever | PlayedBefore*/; Before int64; Favorites bool /*starred or ≥ 2 plays*/; Limit int /*0 = 50, ≤ 1000*/
    Only *CandidateFilter }
type CandidateFilter struct { Exclude []string; ShorterThan float64 /*seconds, 0 = any*/; NoInstrumentals bool } // applied before the
                                     // limit, so a sample stays full; also leaves out songs the user rated one star
RecommendCandidates(ctx, userID string, q CandidateQuery) ([]Candidate, error) // random sample of non-missing tracks outside program
                                     // folders with the user's signals; every match is as likely as any other, in random order
type DailyMixRow struct { Day string; TrackIDs []string; CreatedAt int64 }
GetDailyMix(ctx, userID, day string) (*DailyMixRow, error)      // ErrNotFound
SaveDailyMix(ctx, userID string, mix DailyMixRow, pruneBefore int64) (*DailyMixRow, error) // the day's first mix wins; prunes the
                                     // user's mixes created before pruneBefore; returns the stored mix
type WeeklyMixRow struct { Week string /*local date of the week's Monday*/; TrackIDs []string; CreatedAt int64 }
GetWeeklyMix(ctx, userID, week string) (*WeeklyMixRow, error)   // ErrNotFound
SaveWeeklyMix(ctx, userID string, mix WeeklyMixRow, pruneBefore int64) (*WeeklyMixRow, error) // same rules as SaveDailyMix, per week
ReplaceDailyMix(ctx, userID string, mix DailyMixRow, prevCreatedAt int64) (*DailyMixRow, error) // replaces the day's mix only
                                         // while it still has created_at = prevCreatedAt (the first replacement wins); returns the stored mix
ReplaceWeeklyMix(ctx, userID string, mix WeeklyMixRow, prevCreatedAt int64) (*WeeklyMixRow, error) // the same per week

// Scrobbling (§5.16)
ListScrobbleAccounts(ctx, userID) ([]model.ScrobbleAccount, error); GetScrobbleAccount(ctx, userID, service) (*model.ScrobbleAccount, error)
SaveScrobbleAccount(ctx, *model.ScrobbleAccount) error          // link / re-link: enabled, error cleared, queue kept
SetScrobbleAccountEnabled(ctx, userID, service string, enabled bool) error // pausing drops the account's queue; ErrNotFound
SetScrobbleAccountError(ctx, userID, service, msg string, revoked bool) error // "" clears the error; revoked also empties the credential
MarkScrobbleAccountSent(ctx, userID, service string, at int64) error // clears the error
DeleteScrobbleAccount(ctx, userID, service) error               // with its queue
CountScrobbleAccounts(ctx, service) (int, error)                 // linked (credential present)
EnqueueScrobble(ctx, model.QueuedScrobble, services []string) ([]string, error) // for the user's enabled, linked accounts among services
ScrobbleDueUsers(ctx, service string, now int64) ([]string, error); DueScrobbles(ctx, userID, service string, now int64, limit int) ([]model.QueuedScrobble, error)
DeleteScrobbles(ctx, ids []int64) error; DeferScrobbles(ctx, ids []int64, next int64, msg string) error
PurgeScrobblesBefore(ctx, service string, before int64) (int64, error); CountQueuedScrobbles(ctx, userID, service) (int, error)
GetValue(ctx, key) (string, error); SetValue(ctx, key, value string) error // settings rows outside model.Settings ("" deletes), so
                                     // GET /api/admin/settings never returns them:
                                     // ValueLastfmAppKey "lastfm.apiKey", ValueLastfmSigningEnc "lastfm.secretEnc" (encrypted),
                                     // ValueServerID "server.id" (App.ServerID)

// Playlists (tracks join non-missing tracks only; create / set / append silently drop unknown track ids)
PreviewPlaylistImport(ctx, text, baseDir string, libraryID int64) (*PlaylistImportPreview, error) // §7.4; read-only indexed-path matching
const MaxPlaylistTracks = 10000 // entries of a playlist, hidden ones included (§7.4): every read, cover mosaic and ZIP walks them all
ListPlaylists(ctx, userID string) ([]model.Playlist, error) // own + public, by name
GetPlaylist(ctx, id string) (*model.Playlist, error) // whoever asks: callers check owner and public
PlaylistTracks(ctx, id, userID string) ([]model.Track, error) // playlist order, missing and out-of-scope tracks skipped (the "visible" list)
PlaylistVersion(visible []model.Track) string // of the PlaylistTracks answer (§7.4); a package function
CreatePlaylist(ctx, *model.Playlist, trackIDs []string) error // fills the playlist with what was stored, Version included
DeletePlaylist(ctx, id) error
// The writes below answer with the playlist as they left it, Version included, read in their own transaction: read
// afterwards, it could be the version of another change that the caller has not seen. A non-nil ifVersion other than the
// version of the visible list → ErrOutdated and nothing changes.
type PlaylistChanges struct { Name, Comment *string; Public *bool } // nil leaves a field as it is
UpdatePlaylist(ctx, id string, PlaylistChanges) (*model.Playlist, error)
SetPlaylistTracks(ctx, id string, trackIDs []string, ifVersion *string) (*model.Playlist, error) // replaces the visible order; entries of hidden tracks stay right after
                                     // the visible entry they followed (of a song listed twice, the same occurrence; at the end when it was
                                     // removed); entries of purged tracks are dropped
AppendPlaylistTracks(ctx, id string, trackIDs []string) (*model.Playlist, error)
RemovePlaylistPositions(ctx, id string, positions []int, ifVersion *string, exact bool) (*model.Playlist, error) // indexes into the visible list (like Subsonic songIndexToRemove), others skipped or, with exact, ErrInvalid;
                                     // out-of-range ignored; then renumber contiguous

// Queue, bookmarks, radio, settings, edit log, trash, stats
GetPlayQueue(ctx, userID) (*model.PlayQueue, error) // empty queue (non-nil TrackIDs) when none is saved, never ErrNotFound;
                                     // Segments always holds one position per track id
SavePlayQueue(ctx, userID string, q *model.PlayQueue, ageMs int64) error // Segments of another length (Subsonic: nil) or with negatives → zeros;
                                     // sets UpdatedAt; ErrOutdated when a later change is stored (§7.4)
ListSegments(ctx, trackID) ([]model.Segment, error)  // in time order, [] without a sheet (no scope check: callers read the track first)
SetSegments(ctx, trackID, sig string, segs []model.Segment) error // scanner only: replaces the rows (positions renumbered 1…n),
                                     // segment_count and segments_sig; bumps updated_at when the segments change; unknown track → no-op
TrackLoudness(ctx, trackID string, size, mtime int64) (model.Loudness, error) // of that file version, else ErrNotFound (no scope check: callers read the track first)
SetTrackLoudness(ctx, trackID string, size, mtime int64, l model.Loudness) error // replaces another version's; unknown track → no-op
ListBookmarks(ctx, userID) ([]model.Bookmark, error)
UpsertBookmark(ctx, userID string, b *model.Bookmark) error // with its comment, as a change made now
DeleteBookmark(ctx, userID, trackID string, ageMs int64) error // no bookmark: no error; records the deletion; prunes; ErrOutdated like SavePlayQueue
TrackBookmarks(ctx, userID string, trackIDs []string) ([]model.Bookmark, error) // of readable tracks only, unordered
ReadableBookmarks(ctx, userID string) ([]model.Bookmark, error) // of every readable track, updated_at DESC
SetBookmarkPosition(ctx, userID, trackID string, positionMs, ageMs int64) (*model.Bookmark, error) // keeps an existing comment; ErrOutdated like
                                     // SavePlayQueue, also when the bookmark was deleted later
const BookmarkDeletionKeep = 180 days
PruneBookmarkDeletions(ctx) error    // deletes the records older than BookmarkDeletionKeep; app.New runs it
ListRadioStations(ctx) ([]model.RadioStation, error); GetRadioStation(ctx, id); CreateRadioStation(ctx, *model.RadioStation) error; UpdateRadioStation; DeleteRadioStation
GetSettings(ctx, defaults model.Settings) (model.Settings, error); SaveSettings(ctx, model.Settings) error // unknown keys and
                                     // values that do not decode are ignored, one by one: the default stands
ListLxSources(ctx) ([]model.LxSource, error) /*by position, without scripts*/; GetLxSource(ctx, id) (*model.LxSource, error) /*with script*/
CreateLxSource(ctx, *model.LxSource) error /*appended to the priority order; duplicate script → ErrConflict*/
ReplaceLxSourceScript(ctx, *model.LxSource) error /*clears what the old script reported: platforms, error, update notice*/; SetLxSourceFlags(ctx, id string, enabled, allowUpdateAlert *bool) error
SetLxSourceLoaded(ctx, id, platformsJSON, lastError string, at int64) error /*an error keeps the platforms*/; SetLxSourceUpdateAlert(ctx, id, log, url string, at int64) error
DeleteLxSource(ctx, id) error; ReorderLxSources(ctx, ids []string) error /*every id exactly once, else ErrInvalid*/
AddEditLog(ctx, *model.EditLogEntry) error; ListEditLog(ctx, trackID string, offset, limit int) ([]model.EditLogEntry, int, error)
DownloadedTrackIDs(ctx, sources []string, limit int) (map[string][]string, error) // per details.source of "download" rows: track ids,
                                     // newest first, each once, ≤ limit per source; sources without rows are absent (staging duplicates)
AddTrash(ctx, *model.TrashEntry) error; ListTrash(ctx) ([]model.TrashEntry, error); GetTrash(ctx, id) (*model.TrashEntry, error); DeleteTrash(ctx, id) error
    // AddTrash reserves the associated track ID in the same transaction and releases its indexed path. A path that a trashed
    // track still holds is released when another file is indexed (UpsertTracks) or restored there.
FinishTrashRestore(ctx, *model.TrashEntry) error // for audio, checks that the index path is free or belongs to this track
    // rebinds the missing track to that path if present (it stays missing until a scan reads the file, so a
    // later quick scan completes an interrupted restore), clears shared IDs from other entries, and removes the entry atomically
type FormatStat struct { Suffix string; Count int; Size int64 }
type LibraryStats struct { Tracks, Albums, Artists, Genres, Playlists, Users, MissingTracks int; TotalDuration float64; TotalSize int64; Formats []FormatStat; PlaysLast30Days int }
Stats(ctx) (*LibraryStats, error)
```
All returned tracks/albums/artists/playlists have computed fields filled:
- `Track.CoverArt` = `CoverArtID("tr", cover_ref, <first 12 hex digits of cover_hash>)` when `HasCover` and `CoverRef` is set (every track with the same picture shares one id, so clients load it once; the hash versions it), else `CoverArtID("tr", id, updated_at)` if `HasCover`, else `CoverArtID("al", album_id, album.updated_at-or-track.updated_at)`.
- `Album.CoverArt` = `CoverArtID("al", id, updated_at)`; `Artist.CoverArt` = `CoverArtID("ar", id, updated_at)`;
  `Playlist.CoverArt` = `CoverArtID("pl", id, max(updated_at, albums_updated_at))` (latest version of its albums).
  A disc's art is `DiscCoverArtID(album_id, disc, album.updated_at)`, set by `GET /api/v1/albums/{id}` (§7).
  Every bump of the `updated_at` of an album, artist or playlist raises it by at least 1, so its cover-art id changes.
- `ContentType` = `util.MimeType(suffix)`, `Starred` = `StarredAt != nil`, `HasLyrics` = `lyrics != '' || has_lrc`
  (list queries select `(lyrics != '') AS has_embedded_lyrics` instead of the full text).
- `Track.Lossless` = `util.IsLossless(suffix, codec, bit_depth)`; `Track.Instrumental` = `util.IsInstrumentalTitle(title)`, false for
  a program episode; `Segment.Instrumental` = `util.IsInstrumentalTitle` of the segment's title (§5.3).

`SearchResult`, `LibraryStats`, `FormatStat` and `ListeningTotals` carry the JSON tags of their §8 types and are
returned by the API as they are.

**Deletes.** What goes with a row, and what stays:
- A track (`DeleteTracks`, `PurgeLibrary`) takes its genre and artist links, segments, loudness, skips and play reports (cascade), and
  every user's annotation and bookmark of it. Playlist entries, queues, stored mixes and plays (with their snapshot) keep
  its id, and edit log entries stay.
- A library (`PurgeLibrary`, `DeleteEmptyRemovedLibraries`) takes its program folders and grants (cascade), and
  `PurgeLibrary` its tracks. Trash entries stay, and files are never touched. `RemoveLibrary` deletes nothing.
- An album or artist row left without present tracks is deleted by the refresh, the album with its disc art (cascade). The
  annotations stay and apply again when a track brings the same id back.
- A user (`DeleteUser`) takes every row with their `user_id` in every table but `edit_log`, and their playlists, public
  ones too (cascade). Edit log and trash entries keep the username.

**Library scope.** `WithLibraryScope(ctx, ids []int64, folders ...model.LibraryFolder) context.Context` makes the
library reads done with ctx see only the tracks of those whole libraries and of those folders and every folder below
them (none = nothing). A folder matches a track's `dir` by path segment, so `Artist` never covers `Artist B` or
`Artists`; a folder that `model.CleanFolderPath` does not return unchanged is ignored. `LibraryScope(ctx) (ids, restricted
bool)` reports the libraries readable at least in part, `CanReadLibrary(ctx, id) bool` whether one is, and
`CanReadPath(ctx, id, path) bool` whether a library-relative file or folder is: in a whole library, or at or below a
granted folder. Folder images and disc art outside the tracks are checked with it before they are served.
`auth.WithUser` sets the scope for users limited to some libraries or folders (§5.5); other contexts (administrators,
managers, the scanner, background jobs) read every library. Within a scope:
- Unreadable tracks do not exist: `GetTrack` → `ErrNotFound`, `GetTracks`, `ListTracks`, `Search`,
  `RecentlyPlayedTracks`, recommendation and similar-artist queries leave them out; `RecordPlay`, `SetStarred` and
  `SetRating` on them → `ErrNotFound`, and playlists cannot gain them.
- An album or artist exists when one of its present tracks is readable. Artist `album_count` and `song_count` count only
  readable present tracks; album aggregates cover every track of the album. Genres count readable tracks, and the
  `AlbumQuery.Genre` filter matches an album only through a readable track of that genre. Years count readable tracks and
  the albums that exist in the scope, by the year of the whole album.
- `ListLibraries`, `GetLibrary` and their `*WithRemoved` variants return the libraries readable at least in part; playlist
  import matches readable tracks only.
- Unreadable playlist entries are hidden like entries of missing files: left out of the visible list, song count and
  duration, kept by `SetPlaylistTracks` and `RemovePlaylistPositions`.
- Listening reports use the play snapshot for unreadable tracks; `ListPlays` attaches no track to them.

A folder grant follows the path, not the tracks: a file moved out of a granted folder becomes unreadable, one moved
into it readable.

Indexing lookups (`GetTrackByPath`, `TrackFileStates`, aggregate refreshes) and the scanner ignore the scope.

**Program folders and libraries.** A track of a program library (`Library.Program`), or whose `dir` is a program
folder or lies below one (matched by path segment, like folder grants), is a program episode: `Track.Program` is
true. A program library behaves as if its root were a program folder; folders marked inside it add nothing. An album
is a program show (`Album.Program`) when it has present tracks and all of them are episodes, whatever the library
scope. The flags are computed in the track and album SELECTs from the program libraries and folders, which the store
caches and reloads after every change of a program folder and every library create, update or delete; they are not
stored.
```go
const ProgramsAll, ProgramsExclude, ProgramsOnly = "", "exclude", "only"
type Programs struct { Libraries []int64; Folders []model.ProgramFolder } // json: libraries, folders; never nil
ListPrograms(ctx) (Programs, error)                                      // program library ids ascending; folders by library and path
CreateLibrary / UpdateLibrary                                            // also save Library.Program
AddProgramFolder(ctx, libraryID int64, path string) error                // idempotent; invalid path → ErrInvalid, unknown library → ErrNotFound
RemoveProgramFolder(ctx, libraryID int64, path string) error             // ErrNotFound when not marked; marks above or below stay
type ProgramShow struct { model.Album; Episodes, Played /*played, no bookmark*/, InProgress /*bookmarked*/ int
    LatestEpisode, ActivityAt int64 }                                    // json: …Album, episodes, played, inProgress, latestEpisodeAt, activityAt
ListProgramShows(ctx, userID string) ([]ProgramShow, error)              // readable program shows with the user's progress over their
                                                                         // readable present episodes; latest of a new episode, a play or a bookmark first
OrderEpisodes(tracks []model.Track) (byDate bool)                        // puts a show's tracks, given in album order, in playing order: by ReleaseDate
                                                                         // when one of them tells the month (a year or month alone before the days in it,
                                                                         // undated last, ties in album order), else unchanged
ArtistMusicCounts(ctx, artistID string) (albums, songs int, err error)   // album_count / song_count over readable present non-episode tracks
const MaxArtistMembers, MaxArtistNameLength = 50, 200
SetArtistMembers(ctx, groupID, groupName string, names []string) error  // replaces the group's members in order; trimmed, empty and case-insensitive
                                                                         // duplicate names dropped; the group's own name, a name over 200 runes or over 50 members → ErrInvalid
ArtistMembers(ctx, artistID, userID string) (members, groups []model.ArtistMember, err error) // members in list order, groups by name;
                                                                         // the artist as ctx reads it when it has readable songs, else only id and name;
                                                                         // a scoped ctx leaves out artists whose songs are all unreadable; never nil
ArtistGroups(ctx, userID string) ([]model.ArtistGroup, error)           // every group with members, by name, resolved as ArtistMembers; never nil
DeleteArtistMembers(ctx, groupID string) error                           // removes the group's members, with or without songs; ErrNotFound without members
                                                                         // (members and groups listed under an alias count for its artist, shown once)
const MaxArtistAliases = 50
SetArtistAliases(ctx, artistID, artistName string, names []string, display string) error // merges names (order kept; trimmed, empty and
                                                                         // case-insensitive duplicates dropped) and shows the artist as display ("" or its own name, else
                                                                         // an alias); relinks track_artists, tracks.artist_id / album_artist_id of the tracks of every name
                                                                         // gained or lost (updated_at bumped), gives the artist each user's earliest favorite, highest rating,
                                                                         // the latest time each was changed, most plays and latest play among it and new aliases (the aliases keep theirs), refreshes the touched albums
                                                                         // and artists; ErrInvalid for its own name, a name over 200 runes, over 50 names, another artist's
                                                                         // alias, an artist with aliases, an artistID that is an alias or a display that is not its name
DeleteArtistAliases(ctx, artistID string) error                          // splits every alias off (relinking as above); ErrNotFound without aliases
ArtistAliases(ctx, artistID string) (*model.ArtistAliases, error)        // nil without aliases
ListMergedArtists(ctx, userID string) ([]model.MergedArtist, error)      // every artist with aliases, by shown name, resolved as ArtistMembers; never nil
RelinkArtistAliases(ctx) error                                          // relinks the tracks of every alias and merged artist that do not follow artist_aliases
                                                                         // (a write that raced a change of them)
ResolveArtistID(ctx, id string) (string, error)                          // the artist an alias id is merged into, else id
AndNotProgram(ctx, prefix string) string; AndNotProgramAlbum(ctx, alias string) string // " AND NOT …" conditions for queries outside the store
```
`Programs` filters default to `ProgramsAll`, so internal callers (scanner, manage, the folder browser, playlists,
search, starred items, lookups by id) see episodes like any track; the API and Subsonic handlers choose
`ProgramsExclude` for their lists (§6, §7.2). Stored aggregates (artist and album song counts) count episodes too.
`TracksFrom(ctx)`, `AlbumsFrom(ctx)` and `ArtistsFrom(ctx)` return the table as seen by ctx, for queries outside the
store (Subsonic, artwork): use them in place of `tracks`, `albums` and `artists`.
`LinkedToArtists(prefix, role string, n int)` is the condition "track `<prefix>id` is linked to one of n bound artist ids"
(role `RoleArtist`, `RoleAlbumArtist`, or `""` for either); `ArtistLinksColumn(alias)` selects a track's links as
`artist_links`, and `DecodeArtistLinks` splits them into the artist and album-artist lists.

### 5.5 auth
```go
const CookieName = "rainy_session"
func LoadOrCreateKey(path string) ([]byte, error) // 32 random bytes; a missing file is written atomically (0600), one of another
                                                  // length is an error
type Crypto struct{...}; func NewCrypto(key []byte) *Crypto // AES-256-GCM; a key of another length is stretched with SHA-256
func (c *Crypto) Encrypt(plain string) (string, error)      // base64(nonce || ciphertext)
func (c *Crypto) Decrypt(enc string) (string, error)        // ErrDecrypt: wrong key or damaged value
func NewToken() string            // 32 random bytes, base64url without padding (43 characters)
func HashToken(tok string) string // sha256 hex
type Service struct{...}
func NewService(st *store.Store, c *Crypto, sessionTTL time.Duration) *Service
func (s *Service) Crypto() *Crypto; func (s *Service) SessionTTL() time.Duration
const MinPasswordLength = 4
func ValidateUsername(username string) error  // 1–64 letters, digits or . _ - @ +  (ErrInvalidUsername)
func ValidatePassword(password string) error  // ≥ MinPasswordLength characters (ErrWeakPassword)
func (s *Service) CreateUser(ctx, u *model.User, password string) error      // validates, encrypts; duplicate username → store.ErrConflict
func (s *Service) Password(u *model.User) (string, error)                    // plain password, for Subsonic token auth
func (s *Service) CheckPassword(u *model.User, password string) bool          // constant-time compare after decrypt
func (s *Service) ChangePassword(ctx, userID, password string) error          // validates; revokes the app password and clears the
                                                                              // wrong-code budget; sessions and API key are kept
func (s *Service) Login(ctx, username, password, userAgent, ip string) (token string, u *model.User, err error) // LoginWithCode with no code
func (s *Service) LoginWithCode(ctx, username, password, code, userAgent, ip string) (token string, u *model.User, err error) // SignIn without a device name
type Device struct { Name, UserAgent, IP string }; type SignedIn struct { Token string; ExpiresAt int64; User *model.User }
func (s *Service) SignIn(ctx, username, password, code string, device Device) (SignedIn, error) // web and app sign-in alike
        // rate limited: ErrRateLimited, ErrInvalidCredentials; with two-factor sign-in on, a correct password without a code
        // is ErrTOTPRequired (not a failure) and a wrong or reused code ErrTOTPInvalid (a failure, and one of the
        // wrong-code budget); ErrTOTPLocked while that budget is spent; the code of a user without it is ignored
// Two-factor sign-in: RFC 6238 TOTP with what every authenticator app supports (SHA-1, 160-bit secret, 6 digits, 30 s), ±1 step,
// compared in constant time; spaces and dashes in a code are ignored. Each accepted step is spent, the confirming one of
// EnableTwoFactor too: a code of that step or an earlier one is refused, so a code works once
func (s *Service) BeginTwoFactor(u *model.User) (Enrollment, error)  // new secret held in memory for 10 min, replacing an open one;
                                                                     // ErrTwoFactorOn
type Enrollment struct { Secret, URI string; ExpiresAt time.Time }   // base32 secret, otpauth:// URI (issuer "Rainy")
func (s *Service) CancelTwoFactor(userID string)
func (s *Service) EnableTwoFactor(ctx, u *model.User, password, code string) (appPassword string, err error)
        // ErrNoEnrollment (none open, expired, or ended after 5 wrong codes), ErrInvalidCredentials, ErrTOTPInvalid,
        // ErrTwoFactorOn (already on, also when another confirmation won a race: the update is conditional)
func (s *Service) DisableTwoFactor(ctx, u *model.User, password, code string) error // removes the app password too; the code
                                                                                   // counts against the wrong-code budget (ErrTOTPLocked)
func (s *Service) ResetTwoFactor(ctx, userID string) error                         // recovery, no code: admin for another user, `rainy user reset-totp`;
                                                                                   // clears the wrong-code budget
func (s *Service) NewAppPassword(ctx, u *model.User) (string, error)              // replaces it; ErrTwoFactorOff
func (s *Service) SubsonicPassword(u *model.User) (string, error)  // app password while two-factor sign-in is on ("" = none), else Password
func (s *Service) CheckSubsonicPassword(u *model.User, password string) bool // constant time; "" never matches
func (s *Service) CreateSession(ctx, userID, userAgent, ip string) (string, error) // sign-in and first-run setup; the plain token
// First-run setup code, in memory (setup.go)
func (s *Service) BeginSetup() (string, error)          // new code, replacing any earlier one; app.New while no user exists
func (s *Service) SetupCode() string                    // the open code ("" when none); cmd/rainy prints it and app writes it to a file (§5.12); no response carries it
func (s *Service) CheckSetupCode(code, ip string) error // case, spaces and dashes ignored, constant-time; ErrRateLimited, ErrSetupCodeInvalid
                                                        // (also when none is open); a right code stays valid until EndSetup
func (s *Service) EndSetup()                            // after the first administrator exists (via App.EndSetup): no code works afterwards
// Failed-credential limiter (ratelimit.go), the one implementation behind every limit below, the password-change limit of
// api (§7.1) and the Subsonic limit (§6); each has its own instance
type Limiter struct{...}; func NewLimiter(max int, window, lockout time.Duration, now func() time.Time) *Limiter
func (l *Limiter) Acquire(keys ...string) bool          // false while a key is locked or its failures + in-flight attempts reach max;
                                                        // "" keys are ignored; true takes a slot that every path releases with Finish
func (l *Limiter) Finish(failed bool, keys ...string)   // releases the slot; the max-th failure within window locks the key for lockout
func (l *Limiter) Reset(key string)                     // forgets the key's failures and lock, never its in-flight attempts
func (l *Limiter) RetryAfter(keys ...string) time.Duration // the longest remaining lock of the keys; 1 s when only in-flight attempts fill the slots
type RetryError struct { Err error; After time.Duration } // Unwrap: Err. Every ErrRateLimited and ErrTOTPLocked of this package comes in one
func (s *Service) CodeRetryAfter(userID string) time.Duration // the same for the user's wrong-code budget
func (s *Service) Logout(ctx, token string) error
// Signed-in devices (sessions.go)
func CleanDeviceName(name string) (string, error)       // trimmed, 1–100 characters without control characters (ErrInvalidDevice)
func SessionID(tokenHash string) string                 // public id: 16 bytes, hex, of a labelled SHA-256 of the hash; neither the token nor its hash follows from it
func (s *Service) Sessions(ctx, userID, currentHash string) ([]model.SessionInfo, error) // unexpired, last used first; Current = currentHash ("" for none)
func (s *Service) EndSession(ctx, userID, id string) error // store.ErrNotFound for an unknown or expired one and for another user's
func (s *Service) SessionUser(ctx, token string) (*model.User, error)         // sliding expiry (touch at most once per minute)
func (s *Service) GenerateAPIKey(ctx, userID string) (string, error)          // returns plain key once, stores hash
func (s *Service) RevokeAPIKey(ctx, userID string) error
func (s *Service) UserByAPIKey(ctx, key string) (*model.User, error)          // this and SessionUser: ErrInvalidCredentials when unknown
func (s *Service) Middleware(next http.Handler) http.Handler // the RequestToken (as a bearer token also an API key) → ctx user;
                                     // never rejects; refreshes the cookie it used when the sliding expiry moves
func (s *Service) EnsureDevelopmentUser(ctx, username string) (*model.User, error) // RAINY_MODE=development account (§4)
func (s *Service) DevelopmentMiddleware(userID string) func(http.Handler) http.Handler // signs anonymous requests in as userID,
                                                                                       // read again each time so role changes apply
const DemoUsername = "demo"
func (s *Service) EnsureDemoUser(ctx) (*model.User, error) // RAINY_MODE=demo account: a missing one is created as a listener
                                                           // with a random password; stored roles are never changed
func (s *Service) DemoUser(ctx, userID string) (*model.User, error) // loads it with the demo view in memory: IsAdmin, CanManage,
                                                                    // no CanDownload, every library, no API key
func (s *Service) DemoMiddleware(userID string) func(http.Handler) http.Handler // every request is DemoUser; credentials are
                                                                                // never read and no cookie is set (500 when it cannot load)
func RequireUser(next http.Handler) http.Handler     // 401 JSON if no user
func RequireManager(next http.Handler) http.Handler  // 401 if no user, 403 unless CanEdit()
func RequireAdmin(next http.Handler) http.Handler    // 401 if no user, 403 unless IsAdmin
func WithUser(ctx context.Context, u *model.User) context.Context // also sets the store library scope of a restricted user
func UserFrom(ctx context.Context) *model.User
func RequestToken(r *http.Request) (token string, bearer bool) // the one credential of a native API request: with an "Authorization: Bearer"
                                     // header only its token, even an empty or invalid one, else the session cookie; other schemes are ignored
func WithTrustedProxy(ctx context.Context) context.Context // set by realIP (§5.12) under RAINY_TRUST_PROXY: X-Forwarded-Proto counts
func ClientIP(r *http.Request) string // RemoteAddr (realIP rewrites it) without port and zone, IPv4-mapped addresses as IPv4
func SetSessionCookie(w http.ResponseWriter, r *http.Request, token string, ttl time.Duration) // HttpOnly, SameSite=Lax, Path=/, Secure over TLS or X-Forwarded-Proto=https behind RAINY_TRUST_PROXY
func ClearSessionCookie(w http.ResponseWriter, r *http.Request)
func WriteError(w http.ResponseWriter, status int, code, msg string) // the §7 error envelope, no-store; api writes its errors with it
var ErrInvalidCredentials, ErrRateLimited, ErrDecrypt error
var ErrTOTPRequired, ErrTOTPInvalid, ErrNoEnrollment, ErrTwoFactorOn, ErrTwoFactorOff error
var ErrTOTPLocked error // errors.Is(ErrTOTPLocked, ErrRateLimited)
var ErrSetupCodeInvalid error
var ErrValidation error // wrapped by ErrInvalidUsername, ErrWeakPassword, ErrInvalidDevice
```
Login rate limit: in-memory, per (ip) and per (username, any case): 10 failures / 10 min → locked for 5 min. Unknown
usernames are compared against a dummy password so the timing does not reveal whether an account exists. A sign-in clears
the failures of its username, never those of its address: an account of one's own must not reset the count between
guesses at others. A username over 128 bytes is refused and counts for the address alone. The wait a refusal reports covers
both keys, made-up usernames lock like real ones, and the code step reports its own lock only after the correct password,
so no wait reveals whether an account exists.

Device names: a session shows its `device_name`, or for a web sign-in the browser and system that `browserName` finds in the
user agent, as in `Firefox · Windows`: product names, never translated, only the recognized part of the two, and `''` when
neither is known. The user agent itself never leaves the server.

Every `Limiter` holds at most 10,000 keys, so made-up usernames and addresses cannot fill the memory. A full one drops
expired keys first, then unlocked ones, then locked ones, but none with an attempt in flight.

Setup code: 12 characters from `23456789ABCDEFGHJKLMNPQRSTUVWXYZ` (60 bits) in groups of four (`XXXX-XXXX-XXXX`), from
`crypto/rand`, compared as SHA-256 hashes with `subtle.ConstantTimeCompare`. Wrong codes have their own limit, per (ip)
only: 5 failures / 15 min → locked for 15 min (`ErrRateLimited`, also for the right code). There is no global limit, so
nobody who reaches the port can lock the operator out of setup, and 60 bits are out of reach of guessing. A code over
64 bytes is wrong. A restart makes a new code and clears the limit.

Two-factor wrong-code budget: in-memory, per user ID, apart from the login rate limit and only reached after the correct
password (so it cannot be spent or used to lock a user out without the password, and users without two-factor sign-in
never touch it). 5 wrong codes (sign-in or `DisableTwoFactor`; in-flight checks count) lock the code step for 15 min,
also for the right code (`ErrTOTPLocked`); each further lock doubles, up to 24 h. A correct code, `ChangePassword` and
`ResetTwoFactor` clear it, as does 24 h without a wrong code after the last lock ends. A restart clears it; `rainy user`
commands run in a process of their own and do not reach the budget of a running server. At 10,000 users it drops expired
entries, then unlocked ones, never a locked one.

App password: 16 random characters from the lowercase base32 alphabet in four groups of four (80 bits), generated by the
server, stored encrypted like `password_enc` (Subsonic token authentication needs the plain text), and returned only by
the request that creates it. While two-factor sign-in is on, Subsonic `p` and `t`+`s` authentication accept only the app
password, never the account password (§6).

### 5.6 events / nowplaying
```go
// events
type Event struct { Type string `json:"type"`; Data any `json:"data"` }
const TypeScan, TypeLibrary, TypeNowPlaying = "scan", "library", "nowPlaying"
// data: scan → scanner.Status, library → LibraryData{Reason string `json:"reason"`}, nowPlaying → []nowplaying.Entry
func Library(reason string) Event
const ReasonScan, ReasonScanUnchanged = "scan", "scan_unchanged" // how a library scan ends (§5.8)
// The other reasons: "rescan" (a folder), "tags", "tag_rebuild", "encoding", "lyrics", "segments", "cover", "rename",
// "delete", "restore", "purge", "upload", "download", "relink", "libraries", "programs", "artists" (members, aliases)
const SubscriberBuffer = 32
type Bus struct{...}; func NewBus() *Bus
func (b *Bus) Publish(e Event); func (b *Bus) Subscribe() (<-chan Event, func()) // slow subscribers drop events
func (b *Bus) Subscribers() int

// nowplaying
type Entry struct { UserID, Username, TrackID, Player string; Since int64 } // json camelCase; one per (user, player); Player: "web" or the Subsonic client name
const TTL = 15 * time.Minute
type Tracker struct{...}; func New() *Tracker
func (t *Tracker) Set(e Entry) /*Since 0 = now*/; func (t *Tracker) Remove(userID, player string)
func (t *Tracker) List() []Entry // newest first; entries older than TTL are dropped
```

### 5.7 tags
```go
var AudioExtensions = map[string]bool{"mp3","flac","m4a","m4b","aac","alac","ogg","oga","opus","wav","aif","aiff","wma","ape","wv","mpc","dsf","dff","tta","spx"} // keys without dot
func IsAudioFile(name string) bool
type Metadata struct {
    Title, Album, Artist, AlbumArtist string
    Artists, AlbumArtists []string // the values of ARTIST / ALBUMARTIST; Artist / AlbumArtist join them
    TrackNumber, TrackTotal, DiscNumber, DiscTotal int; DiscSubtitle string
    Year int; Date string; OriginalYear int
    Genres []string; Composer, Comment, Lyrics string; BPM int; Compilation bool
    RGTrackGain, RGTrackPeak, RGAlbumGain, RGAlbumPeak *float64
    MbzTrackID, MbzAlbumID, MbzArtistID, MbzAlbumArtistID string
    SortTitle, SortAlbum, SortArtist, SortAlbumArtist string
    Duration float64; Bitrate, SampleRate, BitDepth, Channels int; Codec string
    HasPicture bool
    PictureHash string // with ReadOptions.HashPicture: hex SHA-256 of the ReadPicture bytes, PictureHashUnreadable ("-") if unreadable, "" without one
    Raw map[string][]string // all tags as returned by taglib (keys upper-case), never repaired
}
type ReadOptions struct { FixEncoding bool /*repair mojibake in text fields (not Raw)*/; HashPicture bool /*set PictureHash (scans)*/ }
type Picture struct { Type, Description, MimeType string } // json: type description mimeType
type Properties struct { Format, InnerCodec, Codec string; Duration float64; Bitrate, SampleRate, BitDepth, Channels int; Pictures []Picture }
    // Codec is the label tracks show: "mp3", "flac", "mp4/aac", "ogg/opus", "wav/pcm", … (container/inner codec; a codec in MP4 that TagLib does not name is read from its sample entry); Bitrate in kbit/s
func SetFFmpeg(ffmpeg string)                                // enables the ffprobe/ffmpeg read fallback (app.New passes RAINY_FFMPEG_PATH); a missing binary leaves it off
func Read(path string, opt ReadOptions) (*Metadata, error) // tags + properties; ffprobe fallback when enabled
func ReadRaw(path string) (map[string][]string, error)
func ReadProperties(path string) (*Properties, error)
func Write(path string, changes map[string][]string) error // merge: listed keys replaced, no or only blank values delete the key; other keys untouched
func Rebuild(path string, fallback map[string][]string) (source string, err error) // read old tags, TagLib-write verified copy, replace original;
    // source "file", "file+index" (some tags from fallback) or "index" (all of them); the caller holds the library lock
func ReadPicture(path string) ([]byte, error)               // the picture marked as front cover, else the first one; nil if none
func WritePicture(path string, img []byte) error             // front cover at index 0 (WebP/GIF/BMP converted to JPEG); nil removes all pictures; text tags kept
func SniffFormat(path string) string            // extension of the audio format the content is ("flac", "m4a", "mp3", "aac", "ogg", "opus", "wav", "aiff", …; an ID3v2 tag skipped), "" if unknown
func ExtensionFits(ext, format string) bool     // the extension suits that content (one container's extensions count as one: m4a/m4b/alac, ogg/oga/opus/spx, aif/aiff)
func FixMojibake(s string) (fixed string, encoding string, changed bool) // strict GBK/Big5/Shift-JIS heuristics, and UTF-8 read as Latin-1
const EncodingUTF8, EncodingGBK, EncodingBig5, EncodingShiftJIS = "utf-8", "gbk", "big5", "shift_jis"
var ErrUnsupported, ErrWriteFailed, ErrInvalidKey, ErrInvalidImage error // wrapped: a file that cannot be parsed or holds no audio stream; a file
    // or file system that is read-only, or a format that cannot store the tags; a key that is empty or holds a tab, line break, NUL or "="; no image
```
Every call instantiates a fresh TagLib WASM module, so the functions are safe for concurrent use.
Parsing rules: `TRACKNUMBER "3/12"` → 3,12 (also `TRACKTOTAL`/`TOTALTRACKS`); same for discs;
`DATE`/`YEAR` → `Date` (the raw value, which albums normalize with `util.NormalizeDate` for their release date) and the
first 4-digit year (1000–2999), else that of `RELEASEDATE`; `ORIGINALDATE`/`ORIGINALYEAR`; `COMPILATION` (or the iTunes `TCMP` / `CPIL`
frames) "1"/"true"/"yes"; ReplayGain `"-6.50 dB"` (gains beyond ±100 dB ignored), with Opus `R128_*` gains as a fallback
(+5 dB, from −23 to −18 LUFS); lyrics from `LYRICS` then `UNSYNCEDLYRICS`, then a `LYRICS:<description>`; `DISCSUBTITLE` or `SETSUBTITLE`;
`COMMENT` or `DESCRIPTION`; the values of `ARTIST` / `ALBUMARTIST` are kept in `Artists` / `AlbumArtists` (blank and case-insensitively repeated
values dropped) and joined with `MultiValueJoiner` (`" / "`) into `Artist` / `AlbumArtist`; multi-valued `COMPOSER` is
joined the same way.

`FixMojibake` never changes valid Western text (accented Latin, punctuation, symbols), since a wrong repair would corrupt
correct tags; every heuristic has adversarial tests. It undoes two mistakes, tried in this order:
- **UTF-8 read as Latin-1 / Windows-1252**: every character stands for one byte, the bytes are valid UTF-8, and each
  character they decode to is one that real text has at that place. An accented capital before punctuation (`CAFÉ–BAR`,
  `OLÉ…`) decodes to stray letters of other scripts and stays.
- **GBK, Shift-JIS or Big5 read as Latin-1**: every character is at most U+00FF and at least two are not ASCII; every
  non-ASCII byte belongs to a valid double-byte character, all of them CJK, kana or CJK punctuation (no half-width
  katakana, no four-byte GB18030) with at least one CJK character or kana. Decodings that look like accented Latin words
  are refused: a single character next to ASCII letters (`Größe`) or made of two symbols (`12 ½½`), and characters that
  all stand alone beside a letter (`Coração, coração`, `«Été»`). When several encodings fit, the one with the more common
  characters wins.

`WritePicture` embeds JPEG and PNG as they are; other formats become a JPEG (quality 92, transparency on white) because
most players cannot show them, and an image over 100 megapixels is refused with `ErrInvalidImage`. It reads the text tags
again afterwards, writes back any that the picture hid (a WAV with only INFO tags gets an ID3 tag that wins over them),
and fails when they cannot be kept.

Fallback reader: when TagLib cannot parse a file, `ReadRaw`, `ReadProperties` and `ReadPicture` use ffprobe / ffmpeg
(looked up next to the configured ffmpeg), for at most 30 s, 4 MiB of metadata and 20 MiB of picture; duplicate keys
prefer values that decoded cleanly (no U+FFFD), and lossy codecs get a bit depth of 0. Writing
always requires TagLib: files only ffprobe can read return per-track errors on save.
TagLib uses non-throwing UTF-8 conversion: a WAV with invalid-UTF-8 LIST/INFO tags still
reads its correctly declared UTF-16/UTF-8 ID3 tags, properties and cover without ffprobe.
Reading never rewrites the file. Invalid bytes in an INFO-only file can still become
U+FFFD; these lossy values cannot be repaired by `FixMojibake`. Rebuild uses readable
indexed fallbacks for lossy fields and fails without changing the original if such a
field cannot be reconstructed. Indexed values containing U+FFFD or invalid UTF-8 are
never used as fallbacks. The original is replaced only when the copy has all these tags, the same sample rate and
channels, a duration within 1 s and no fewer pictures. WAV INFO remains an active tag container saved normally through
TagLib; it is not converted to JUNK. Rewritten INFO text may be normalized to UTF-8,
so rebuilding does not promise byte-for-byte preservation of tag containers.
Codec labels remain independent of the TagLib bridge; WAV and AIFF-C
compression headers are checked before labelling a container as PCM.

### 5.8 scanner
```go
var ErrScanInProgress = errors.New("scan already in progress")
var ErrLibraryUnavailable error // a library root is missing, unreadable or unexpectedly empty (wrapped)
var ErrClosed error             // Start/Run after the scheduler shut down
const PhaseIdle, PhaseWalking, PhaseReading, PhaseRefreshing, PhaseDone, PhaseError = "idle", …
const IgnoreFile = ".rainyignore"
const UnknownAlbum, UnknownArtist, VariousArtist = "[Unknown Album]", "[Unknown Artist]", "Various Artists"
type Options struct { Full bool; LibraryID int64 /*0 = all*/ }
type Status struct {
    Scanning bool; Full bool; LibraryID int64; Phase string /*"idle"|"walking"|"reading"|"refreshing"|"done"|"error"*/
    FilesSeen, Added, Updated, Removed, Moved, Errors int; StartedAt, FinishedAt int64; LastError string
    Failures []Failure // the first 50 of Errors, never nil; reset when a scan starts
} // json camelCase
type Failure struct {
    LibraryID int64; Path string /*library-relative; "" for FailLibrary*/; Reason string
    Format string // FailWrongExtension: the extension the content needs (tags.SniffFormat); "" otherwise
} // json camelCase
const FailUnsupported, FailWrongExtension, FailPermission, FailMissing, FailUnreadable, FailSave, FailLibrary =
    "unsupported", "wrongExtension", "permission", "missing", "unreadable", "saveFailed", "library"
    // a file TagLib/ffprobe cannot parse, an unreadable file whose content is another audio format than its
    // extension, fs.ErrPermission, fs.ErrNotExist, any other read error, a failed upsert, a skipped library
    // (LastError has its message); raw errors go only to the log
type Scanner struct{...}
func New(st *store.Store, bus *events.Bus, cfg *config.Config) *Scanner
func (s *Scanner) Start(ctx context.Context, opt Options) error  // async (detached ctx), ErrScanInProgress
func (s *Scanner) Run(ctx context.Context, opt Options) error    // sync
func (s *Scanner) Status() Status
func (s *Scanner) RescanFiles(ctx context.Context, libraryID int64, relPaths []string) ([]model.Track, error)
    // sync; for each path: re-read (or mark missing if the file is gone, never delete), upsert, refresh affected
    // albums/artists/genres (old and new ids), update album cover paths; returns current tracks for existing files, in the
    // order given, and an error naming those it could not read or save. An image path updates the covers of the albums in
    // its folder and below. Publishes no event (the caller does).
    // Paths are library-relative; only `\` and outer `/` are normalised (spaces belong to file names)
func (s *Scanner) RescanDir(ctx context.Context, libraryID int64, relDir string) error // quick scan of one dir subtree, with the
    // covers of every album in it; tracks of a folder that is gone go missing. Publishes "library" (rescan) when a track changed
func (s *Scanner) RemoveLibrary(ctx context.Context, id int64) error // store.RemoveLibrary, reconciliation of its tracks,
    // deletion of empty removed libraries, RefreshAll and covers; the caller holds the library lock and publishes the event
func (s *Scanner) Schedule(ctx context.Context) // loop: re-reads settings.ScanInterval at least every minute; runs a quick scan
    // once that long passed since the start or the last scan of any kind; when ctx is done it does what Shutdown does
func (s *Scanner) Shutdown()                    // cancels a running scan, waits up to 10 s for it, refuses new ones (ErrClosed)
func (s *Scanner) LockLibrary() func()          // exclusive lock around file mutations (manage) and scans; returns unlock (idempotent)
func (s *Scanner) TryLockLibrary(ctx context.Context) (func(), error) // LockLibrary that gives up with ctx.Err() (HTTP handlers)
```
Locking: `Run`/`Start` hold the library lock for the whole scan. `RescanFiles`/`RescanDir` never take it (they
serialise their database work with scans through an internal mutex, always acquired after the library lock);
callers that mutate files hold `LockLibrary` (or `TryLockLibrary`) across the mutation *and* the rescan, passing
both old and new paths on renames. Scans stop promptly when their context is cancelled.

Behaviour: walk each library (skip `util.IsHiddenOrSystem` names, dirs containing a `.rainyignore`
file, and, with a warning, names containing a `\`, which library paths treat as a separator), audio files only; quick scan
re-reads only when size/mtime differ, the track is missing, it has an embedded
picture without a `cover_hash` (when nothing else differs, only the hash is written with `SetCoverHashes`, and the track does
not count as updated), or its codec is a bare `mp4`, as earlier versions stored for a codec that TagLib does not name; a `.lrc` file that came or went changes only the lyrics flag; full scan
re-reads everything and writes the tracks that differ. A file that cannot be read counts as an error and leaves its track,
if it has one, as it is. Worker pool (NumCPU) reads tags; single writer upserts in batches of 200.
Links (symlinks, Windows junctions) are followed only while `util.ResolveLinks` places them inside the library root,
the rule every read and write applies through `util.EnsureWithinRoot`: a link out of the root, or a dangling one, is
not followed and is logged; its subtree counts as unreadable, so tracks already indexed behind it are left unchanged
(never marked missing). `RescanFiles` leaves a path behind such a link unchanged too; cover images and cue sheets
linked from outside the root are ignored; a link loop is walked once
([Library management](library-management.md#links)).
Unseen tracks → `missing=1` (deleted files are marked missing, never purged by a scan), also those below a folder that got a
`.rainyignore`, but not those the scan leaves unchanged (links above, offline protection below). Moved-file detection
after the walk: a new file matching a vanished track of the library by size + duration (±1 s) + title (case-insensitive)
reuses that track id (path updated); files keeping their name (renamed folders) are matched first, so that copies of a song
keep their own ids, and a track that vanished in this scan beats an older missing one, which could be an old copy; then the
one from the same folder wins, then the smallest path. A file at the path of a *missing* track brings that track back,
unless it matches a track that vanished in this scan: then that live track moved there and keeps its own id, and the stale
row is purged (its annotations are lost). A track in the trash reserves its own ID for restoration and is excluded from these matches.
A replacement file can be indexed at the original path while the trash entry continues to refer to the deleted track.

Cross-library reconciliation runs after `scanAll` (once, after every selected library), `RescanDir`, `RescanFiles` and
`RemoveLibrary`, so a song keeps its id when its file moves to another library or reappears after its library was
removed, whichever library is scanned first:
- every track added in the run is matched against the missing tracks of every library, removed ones included;
- every track that went missing in the run and is still unmatched is matched against live tracks of *other*
  libraries that nobody has used (`store.TracksWithUserData`: no star, rating, play, bookmark or playlist entry), which covers a file copied
  to its new library before the old one was deleted or before its library was removed. Inside one library a copy that is
  still there keeps its own id when another copy is deleted.

Matching uses the moved-file criteria: files keeping their name first, then a track that vanished in the run before an
older missing one, then the smallest `(library_id, path, id)`. On a match the missing track adopts the file
(`store.AdoptFiles`): it keeps its id and user data and the other row goes. Two live files never merge, and trashed
tracks never adopt. Reconciled tracks count as `moved` (not added or removed) in the scan status. Removed libraries
left without tracks are deleted and a `library` event is published. Removed libraries are never scanned.

Fallbacks when building a `model.Track`: title ← filename without extension; album ←
`"[Unknown Album]"`; artist ← ARTIST, else ALBUMARTIST, else `"[Unknown Artist]"`; album artist ← ALBUMARTIST, else
`"Various Artists"` if compilation, else artist (the raw tag is kept in `album_artist_tag`); genres split on
`settings.genreSeparators`; bit rate ← size / duration when the file does not tell it. Each value of a multi-valued ARTIST or ALBUMARTIST tag is its own artist (`Track.Artists` /
`AlbumArtists`, stored in `track_artists`); `util.SplitArtists` also splits each value on the space-separated texts of
`settings.artistSeparators`, by default `/ 、 ; ； & feat. ft.` (`model.DefaultArtistSeparators`), so a name such as `Up/Down` splits unless it is listed below; empty splits only multi-valued tags. Separators match case-insensitively, the longest first. One with a letter or
digit, such as `feat.`, matches only as a word (after the start, a space or an opening bracket, and before a space or the
end), and a bracket the split leaves unmatched at the end of a part is dropped (`A (feat. B)` → A, B).
A name of `settings.artistSplitExceptions` is never split where it fills a whole part: it starts where the part starts
(after spaces and opening brackets) and ends the value or is followed, after spaces, by a separator or a closing
bracket; it matches case-insensitively, the longest name wins, and the tag's spelling is kept (`Solo & Example & Band`
with `&` and the name `Example & Band` → Solo, Example & Band).
`Artist` / `AlbumArtist` keep the joined tags for display; `artist_id` / `album_artist_id` are the ids of the first
artists, and the album id hashes the joined album artist. A changed `artistSeparators` or `artistSplitExceptions`
applies from the next full scan. `created_at` on first discovery = min(mtime, now).

Album grouping then settles what depends on the other tracks of an album, and saves it with `store.SetAlbumArtists`.
The *shared artist* of a set of tracks is the first artist all of them start with (the first of `Track.Artists`, up to
any `" / "` in it, spelled as on the first track by path), else `"Various Artists"`. A track whose album artist is its
artist gets its artists as album artists; a shared artist or `"Various Artists"` is a single album artist.
- **MusicBrainz releases.** Non-missing tracks with the same `MUSICBRAINZ_ALBUMID` (case-insensitive, across folders
  and libraries) form one album. Its album artist is the most common explicit album artist of its tracks (ALBUMARTIST,
  else `"Various Artists"` for a compilation); without one, the artist of its tracks, or their shared artist when there
  are several. Its album name is the most common one (both case-insensitive, on a tie the first by path). The album id is `util.AlbumID(albumArtist, name)` unless another
  release has the same album artist and name; then each such release gets
  `util.HashID("album", albumArtist, name, mbzAlbumID)`.
- **Folder groups.** Non-missing tracks without ALBUMARTIST, compilation flag or MusicBrainz album id are grouped by
  album folder (the track's folder, or its parent for per-disc folders such as `CD1` or `Disc 2`) and album name
  (case-insensitive). A per-disc folder is named `CD`, `Disc`, `Disk`, `DVD` or `Vinyl` and a number of up to three digits,
  with or without more after it (`DVD 1 - Live`). A group keeps each track's own artist as album artist when it has one artist, when the album is
  `"[Unknown Album]"`, or when two different artists share a disc and track number (different albums with the same
  name in one folder); otherwise every track gets the group's shared artist.

Every pass covers all tracks with a MusicBrainz album id, and the folder groups of every folder of the library on a
library scan, or of the album folders of changed, moved and vanished tracks on `RescanDir` / `RescanFiles`. A full scan
does not rewrite a track whose only difference is the album artist or album id the grouping gave it.

After a scan, the aggregates are refreshed when anything changed, on a full scan, or when `AggregatesStale` holds
(§5.4), followed by `db.Optimize` (errors logged). A quick scan refreshes only the albums and artists it touched
(`RefreshAlbums`, `RefreshArtists`, `RefreshGenres`): the old and new ids of every added, updated, moved, vanished,
regrouped or reconciled track, over all scanned libraries. `RefreshAll` runs instead on a full scan, when
`AggregatesStale` holds, and when the scan touched more than 200 albums and artists that are also more than a third of
all stored ones, where it is the cheaper way. A scan or rescan that stops after it stored rows (an error, a
cancellation) marks the aggregates stale: the same scan runs `RefreshAll` when it goes on with other libraries, else
the next one does, even when it finds no change.

Every scan then resolves for all albums the cover paths, as `artwork.FindFolderImage` does, in each
album's directories (settings.CoverArtFiles; the folder with most of its tracks first, each per-disc folder such as `CD1` or
`Disc 2` before the one above it), disc art
in the same folders and artist images (below), since images change without audio changes, and calls `SetLibraryScanned`.
It publishes `scan` events (throttled ≤ 2/s) and a final `library` event, which a cancelled scan leaves out. Its reason is
`scan_unchanged` when the scan left the index as it was: no track added, updated, removed or moved (sidecar lyrics,
segments and album grouping count as updates), no picture hash stored, no aggregates refreshed, and no album cover, disc
art or artist image path changed. Otherwise, and whenever the scan returned an error, it is `scan`. The event is sent
in both cases because lyrics files and folder listings are read from disk on request and libraries show their last scan
time.

Disc art is an image named `disc`, `disk` or `cd`, optionally followed by a disc number (`disc.jpg`, `cd2.png`,
`Disc 1.webp`, `disk-03.jpeg`; case-insensitive, jpg/jpeg/png/webp). A numbered image names its disc wherever it
is; a numberless one belongs to the lowest disc of the tracks in its folder (in the parent of per-disc folders, the
album's lowest disc) and counts only when no numbered image claims that disc, one in a folder of the disc's tracks
before one in the parent. Within a folder names are tried alphabetically; discs the album's tracks do not reach are
ignored. An album with tracks in an unavailable library keeps its cover path and disc art. The disc art is also kept when a
folder of the album cannot be listed, the cover path when that folder comes before the first match.

An artist image is first an image in `<library root>/.artists/` (skipped by the walk like every hidden folder) whose
name without extension equals one of the artist's track_artists names (any role) after `artistNameKey`
(`util.NormalizeSearch`, then stripping a leading ignored article; a name of punctuation alone compares lower-cased),
an exact name before the alphabetically first other match; the libraries the artist has present tracks in are tried,
most tracks first. A missing `.artists` holds nothing; one that cannot be listed keeps the current image; one that
resolves outside the root is ignored. Without such an image it is an `artist.*` file in a folder the artist owns. The
candidate folders of an artist are, for every album it is an album artist of (track_artists), the parent of the album
folder and then the album folder itself (one level up from per-disc folders; never a library root), the folders of its
biggest albums first. A folder holds the albums whose album folder is it or directly inside it (an album folder
deeper down counts for its own parent only); its owners are the album artists of those albums whose name equals the
folder's name after `artistNameKey`, else the one album artist of more than half of those albums, else nobody.
`image_path` is the first match (or `''`). A full scan recomputes every artist. A rescan recomputes every artist of the
touched albums and, of the folders around them (their candidate folders), every artist whose image is in one of them
and every album artist that owns one holding an `artist.*` other than its image; the other artists there keep their
image, as nothing of theirs changed. An artist with tracks in an unavailable library keeps its image. Under a folder-level library scope a `.artists` image is outside the
readable folders, so artwork falls back to the album cover.

Offline protection: a library whose root is missing or unreadable, or holds no audio file while the library has live
tracks, is skipped with `ErrLibraryUnavailable` (a rescan of a missing or unreadable root fails with it too); tracks in
sub-directories that cannot be read are neither marked missing nor candidates for a moved file; a directory that
is completely empty but held ≥ 20 live tracks in it and below it is treated like an unreadable one (offline bind mount or NAS
share), so its tracks stay until the directory itself is deleted or anything is put in it, with a logged warning.

Segments: the sidecar `<basename>.cue` of an audio file (else the first `.cue` whose name matches it
case-insensitively, as manage finds it) marks the songs inside it. Scans and `RescanFiles` (also for a `.cue` path,
like `.lrc`) compare the sheet's size and mtime and the file's duration with `tracks.segments_sig` and, when they
differ, re-index `track_segments` with `store.SetSegments` (an unreadable sheet keeps the indexed segments; a
removed one clears them). The sheet is the source of truth; package `internal/cue` parses it:
```go
const cue.MaxTracks = 99; const cue.FramesPerSecond = 75
type cue.Segment struct { StartMs, EndMs int64 /*-1: end of the file*/; Title, Performer string }
type cue.Sheet struct { Files int; Title, Performer string; Segments []cue.Segment }
func cue.Parse(text string) cue.Sheet           // unknown commands ignored; tracks without INDEX 01 left out; in time order
func cue.Format(filename string, segs []cue.Segment, durationMs int64) string
func cue.Update(old, filename string, segs []cue.Segment, durationMs int64) string // Format keeping old's other lines
func cue.Retarget(text, oldName, newName string) (string, bool) // the FILE entry of a renamed audio file gets its new stem and
    // keeps its own extension (`Album.wav` for `Album.flac`); the rest, and an entry naming another file, unchanged
func cue.ParseTime(s string) (int64, bool); func cue.FormatTime(ms int64) string // mm:ss:ff ↔ ms
const scanner.MaxCueSize = 256 << 10
func scanner.ReadCue(p string) (string, error)  // ≤ MaxCueSize, decoded with lyrics.DecodeText
func scanner.SheetSegments(sh cue.Sheet, durationSec float64) []model.Segment
func scanner.CuePath(audioAbs string) string
```
Only a sheet with exactly one `FILE` describes segments (the file name in it is not compared). A track starts at its
`INDEX 01` and ends at `REM RAINY END` inside it, else at the next track's `INDEX 00` (the gap before the next
song), else at the next track's `INDEX 01`, else at the end of the file; ends past the file are cut there, empty
segments and tracks that do not start after the one before them dropped, at most 99 kept; times are `mm:ss:ff` in
frames of 1/75 s (minutes may pass 99), so what is written is rounded to a frame; a file of unknown duration gets no segments until its duration is known. `TITLE` and `PERFORMER` of a track become its title and artist (the sheet's
`PERFORMER` when a track has none; an empty `PERFORMER ""` keeps it empty). `cue.Update` rewrites a sheet with new
segments and keeps the rest of it: the lines outside tracks (album `TITLE` and `PERFORMER`, `REM DATE`, `CATALOG`, …),
the `FILE` type, and the other lines (`ISRC`, `FLAGS`, `PREGAP`, `POSTGAP`, `REM` …) of every track whose `INDEX 01`
is unchanged.

### 5.9 artwork
```go
var ErrNotFound = errors.New("artwork not found")
const MaxCacheBytes int64 = 1 << 30; const MinSize, MaxSize = 16, 2048
type Image struct { Data []byte; ContentType string; ModTime time.Time }
type Service struct{...}
func New(st *store.Store, cacheDir string) *Service
func (s *Service) Get(ctx context.Context, coverArtID string, size int) (*Image, error)
    // kinds: "al" (cover_path → embedded of cover_track_id → disc art of its lowest disc), "tr" (embedded → its album),
    // "ar" (image_path → latest album it is the only album artist of: a collaboration's cover often shows someone else),
    // "pl" (2x2 mosaic of the first 4 distinct albums with a cover, each cut to a square; with fewer the first one's cover),
    // "dc" (one disc's art, no fallback), "" (try track, album, artist, playlist ids).
    // A "tr" id whose version no longer names the track's picture (store.CoverVersionMatches) is served from
    // TrackIDByCoverVersion, else ErrNotFound: a shared id never serves a different picture under its URL.
    // An unusable candidate (file gone, corrupt image, a file over 64 MiB, more than 64 megapixels) falls back to the next
    // one; a mosaic tile without any stays plain grey.
    // size>0 → fit within size×size (clamped to MinSize..MaxSize, never upscaled), JPEG q85 with transparency on white, cached
    // on disk; a JPEG or PNG that already fits is not encoded again. size=0 → original bytes (a playlist mosaic renders at 600px).
type Oklch struct { L, C, H float64 }                          // json l c h
type Colors struct { Main Oklch; Vivid *Oklch; Glow []Oklch }  // json main vivid glow
func (s *Service) Colors(ctx context.Context, coverArtID string) (*Image, error) // Data: the JSON of Colors, `null` when nothing of
    // the cover can be seen; ErrNotFound and ModTime as in Get
func (s *Service) Placeholder(size int) *Image // neutral gradient image with a music-note glyph (for Subsonic clients), 16–1024px,
    // 512 for size ≤ 0; snapped up to one of eight sizes, each rendered once and kept in memory
func (s *Service) ClearCache() (freed int64, err error)
func (s *Service) CacheSize() (int64, error)
func FindFolderImage(root, dir string, patterns []string) string // first match by pattern priority, case-insensitive;
    // jpg/jpeg/png/webp; a linked image counts only when it resolves inside the library root
func MatchFolderImage(names []string, patterns []string) string // glob patterns; names of one pattern alphabetically, dot files skipped
func EncodeJPEG(img image.Image, quality int) ([]byte, error) // q85 for the cache; manage writes covers at q90
```
The disk cache (`<cacheDir>/<k[0:2]>/<k>.img`) is keyed by the identity of the source image (file path + mtime +
size, or track id + `updated_at` + mtime + `cover_hash` for embedded pictures) and the size, so edited covers never serve stale bytes and
a mosaic follows its albums' versions. Once it is larger than `MaxCacheBytes` it is pruned in the background to 90 % of
that, least recently used first (a file counts as used at most once a day). Folder and
artist images outside every library root are refused.

A cover's colors are an entry of the same cache, keyed like a size, so they follow the picture and are pruned and cleared
with it; simultaneous requests for one entry share its computation. They are those of the cover as clients show it: its
64px thumbnail (transparency on white, except in a PNG that already fits), scaled to 48×48 whatever its shape. Pixels less
than half opaque do not count.
- **Main**: the pixels fall into buckets of 4 bits per channel, those on the outer eighth with double weight, so that a page
  in this color continues the artwork. From the heaviest bucket on (equal weights by bucket key), a bucket's mean color joins
  the first cluster less than 0.09 away in OKLab, or starts one. `Main` is the heaviest cluster.
- **Vivid**: among the clusters with at least 2% of the weight and a chroma of at least 0.05, the one with the highest
  `chroma² × √share × (1 + 4 × distance from Main)`; none for a grey cover.
- **Glow**: 16 colors, a 4×4 grid row by row, each the OKLab mean of its cell; a cell with nothing to see has `Main`.

`l` and `c` are rounded to 4 decimals and `h` to 2, and a color whose `c` is 0 has the hue 0.

### 5.10 transcode & lyrics
Both packages serve the native API and Subsonic alike.
```go
// transcode
const FormatMP3, FormatOpus, FormatAAC, FormatRaw = "mp3", "opus", "aac", "raw"
const MinBitRate, DefaultBitRate = 32, 192          // encoder maxima: mp3 320, aac 320, opus 256
var ErrUnavailable, ErrBusy, ErrUnsupportedFormat error // ErrBusy: every slot (4 per CPU, 16–64) stayed taken for 5 s
type Service struct{...}; func New(ffmpegPath string) *Service // a path or a name looked up in PATH; "" = "ffmpeg"
func (s *Service) Available() bool; func (s *Service) Version() string; func (s *Service) Path() string
    // the binary is looked up at most once a minute, so ffmpeg installed while the server runs is found without a restart
type Options struct { Format string /*mp3|opus|aac*/; BitRate int /*kbps; ≤ 0 = DefaultBitRate*/; Offset float64 /*seconds*/ }
func (s *Service) Stream(ctx context.Context, w io.Writer, inputPath string, o Options) error // input as an absolute file: URL; the first
    // audio stream, without tags or pictures; ffmpeg is stopped when ctx ends or w fails. A stream keeps its slot while the client reads
func Args(inputPath string, o Options) ([]string, error)   // fixed ffmpeg argument list
type Loudness struct { Integrated float64 /*LUFS, ≥ SilenceLUFS*/; Peak float64 /*true peak, 1 = full scale*/; Sound model.SoundSpan }
const SilenceLUFS = -70
func (s *Service) Loudness(ctx context.Context, inputPath string) (Loudness, error) // one ffmpeg ebur128 pass over the first audio stream; takes no transcoding slot
func LoudnessArgs(inputPath string) []string               // fixed ffmpeg argument list; the momentary loudness of each 100 ms goes to stdout
    // Sound comes from the momentary loudness (400 ms windows): silence is more than 40 LU below Integrated (or below -70 LUFS), the
    // opening and closing levels are the loudest moments of the first and last 10 s of sound (short enough that a quiet ending is
    // not taken for a fade-out of the loud part before it), and Rise and Fall lie 10 LU below them, about half as loud.
    // Accurate to about 0.2 s; sound within the first 0.3 s starts at 0
func IsFormat(f string) bool; func Formats() []string; func ClampBitRate(format string, kbps int) int
func ContentType(format string) string   // mp3→audio/mpeg, opus→audio/ogg, aac→audio/aac
func Suffix(format string) string        // mp3, opus, aac
func Decide(t *model.Track, requestedFormat string, maxBitRate int, defFormat string, defBitRate int) (format string, bitRate int, transcode bool)
```
`Decide`: `"raw"` → never transcode; a supported format → transcode to it at `maxBitRate` (or `defBitRate`), unless the
file already is in that format within the cap; otherwise `maxBitRate > 0` and (`util.IsLossless` or above the cap) → transcode
to `defFormat` (mp3 when invalid) at `maxBitRate`; else no transcode, returned as `("raw", 0, false)`. Bit rates are
clamped to the encoder's range.

```go
// lyrics
type Line struct { Start int64 /*ms; -1 when unsynced*/; Text string; Words []Word }
type Word struct { Start, End int64 /*ms; End -1 = unknown, a line's last word only*/; Text string } // json camelCase; the texts joined are Line.Text
type Lyrics struct { Synced bool; Lines []Line; Source string /*"lrc"|"embedded"|"none"*/; Raw string; Offset int64; Lang string }
func Parse(text string) *Lyrics      // LRC or plain text; Source "embedded", or "none" without lines
func LrcPath(audioAbsPath string) string
func Load(t *model.Track, audioAbsPath string) (*Lyrics, error) // default priority ("lrc"): sidecar .lrc then .LRC (≤ 1 MiB), then embedded t.Lyrics; Source "none" + empty Lines if neither
func LoadWithPriority(t *model.Track, audioAbsPath, priority string) (*Lyrics, error) // "lrc" or "embedded" (defaults to "lrc"); falls back to the other source when empty
func (l *Lyrics) Segment(startMs, endMs int64) *Lyrics // the lines of one segment, timed from its start; l is unchanged
func (l *Lyrics) Display() *Display  // the lines as the native API returns them, each original with its translations
type Display struct { Synced bool; Lines []DisplayLine; Source, Raw string; Offset int64; Lang string } // json camelCase; all but Lines as in Lyrics
type DisplayLine struct { Start int64; Text, Lang string; Translations []Translation /*never nil*/; Words []Word /*omitempty*/ } // json camelCase
type Translation struct { Text, Lang string } // json camelCase
func DecodeText(b []byte) string     // UTF-8 (BOM stripped), UTF-16 with a BOM, else the legacy CJK encoding (GB18030, Big5,
                                     // Shift-JIS) that decodes with the fewest errors; text with kana that is valid Shift-JIS is Shift-JIS
```
LRC time tags are `[mm:ss]`, `[mm:ss.x]` to `[mm:ss.xxx]` and `[mm:ss:xx]`; a line can have up to 64 of them, one per time
it is sung, and a line whose tags are all invalid (`[00:61.00]`) is dropped. Metadata tags (`[ti:]`, `[ar:]`, `[al:]`,
`[by:]`, `[length:]`, …) are left out of the lines; `[la:]`, `[lang:]` or `[language:]` sets `Lang`. Text without any time
tag is plain text: blank lines around it are dropped and runs of them become one. At most 10,000 lines are kept.
`[offset:]` is already applied to the times of lines and words (`Offset` is informational only); a positive one makes
them earlier. In synced lyrics,
untimed lines following a timed line take its time (translations), unless that line has no text (a break).
A `.lrc` file that is itself a link is ignored, wherever it leads: it is not read, does not set `Track.hasLrc`, and is
not part of an album download.

Word stamps inside a timed line, `<mm:ss.xx>` or bracketed `[mm:ss.xx]` (with a fraction, else it is text), leave the
text and become `Line.Words`. A stamp times the text up to the next one, text before the first starts with the line,
and a stamp without text after it ends the word before. A line has no words when a stamp is invalid or goes back in
time, or when it is sung at several times (`[…][…]text`). No line has any unless one has at least two: stamps that
only end the lines are not word timing.

`Display` finds the translations; Subsonic gets the lines as `Parse` returns them. In synced lyrics, a line with the start
of the line before it is a translation of that line, unless that line has no text; a text the line already has is dropped. Lines that only
share the start 0 because a segment or a positive `[offset:]` holds them there are not translations of each other. Then a line
without a translation that holds an original and its Chinese translation is split: at the last run of Chinese words
(`Hold my hand 牵着我的手`), at Chinese in brackets that ends the line (`待ってよ「等一下」`), or, for an original without Han and
kana, where the Chinese begins (`사랑해我爱你`). This needs at least 2 lines that split, and 60 % of the candidates: the lines with
as many other letters as Han characters, or with kana or Hangul, that are not credits (`作词：…`). `Lang` of a line and
of a translation is `ja` with kana, `ko` with Hangul, `zh` with more Han characters than other letters, else empty.
`Words` are those that spell the original, the last one cut to it, or none when they do not spell it.

`Segment` keeps the synced lines that start within the segment or up to 2 s before it; a time before its start becomes 0.
`Raw` is empty. Unsynced lyrics and a segment without lines give empty lyrics with source `none`. The lines of a
segment are cut before they are grouped, so the thresholds count that song only.

### 5.11 manage
```go
func New(st *store.Store, sc *scanner.Scanner, art *artwork.Service, bus *events.Bus, cfg *config.Config) *manage.Service
```
`(*Service).SetDownloader(d manage.Downloader)` enables link downloads (app passes `*ytdlp.Service`;
`Downloader` = `Ready(ctx) error` + `Download(ctx, ytdlp.Request, progress) ([]ytdlp.Item, error)`), and
`CloseDownloads()` cancels running jobs (called by `App.Close`). Download jobs: `StartDownload`, `DownloadJobs`,
`RemoveDownload` behind §7.6 `/manage/downloads`. `(*Service).SetOnlineSource(o manage.OnlineSource)` (app passes
`*lxmusic.Service`) enables `StartOnlineDownload` (§7.6 `/manage/online/downloads`); online jobs share the job list
(`DownloadJob.Kind` `link` | `online`) but have their own three workers. Jobs started with review hand their prepared
files to the staging area (`ListStaged`, `CountStaged`, `UpdateStaged`, `StagedPicture`, `ImportStaged`, `DiscardStaged`
behind §7.6 `/manage/staging`) instead of `place`. Folder previews: `StatFolderImage` checks an image without reading it
(conditional requests are answered from its size and mtime) and `FolderImageFile.Read` reads and sniffs it; `FolderText`.
The service's other exported methods back the §7.6 endpoints one to one; the HTTP contract is the public surface.
Rules: every file operation goes through `util.SafeJoin` and `util.EnsureWithinRoot`, holds the scanner's library lock
(waiting at most 90 s, then `409 conflict`), calls `scanner.RescanFiles` afterwards where files stay in the library, writes
an `edit_log` row, and publishes a `library` event; the steps, their exceptions and what a failure leaves behind are in
[Rules for every file operation](library-management.md#rules-for-every-file-operation). A library folder that is not
accessible is `409 conflict`. Read-only mounts and files the server may not write fail with `manage.ReadonlyError`,
which the API answers as `409 readonly` with a message that explains the volume mount and `PUID` / `PGID`.

Trash restoration checks the original destinations of the file and its sidecars before moving any of them
([Trash](library-management.md#trash)). Conflicts are reported per entry and leave it available for retry.

Relinking (`RelinkCandidates`, `Relink`) changes no file: under the library lock, `store.AdoptFile` lets a missing,
untrashed track take over the file of a live one (it keeps its id and user data, merged with the other track's, whose
row goes away), `RescanFiles` re-reads that file (album grouping, covers), a removed library left without songs is deleted
(`DeleteEmptyRemovedLibraries`), an edit-log row `relink` is written and a `library` event published.
The doctor's checks, counts and lists cover only the tracks and albums readable in ctx (`TracksFrom`, `AlbumsFrom`).
The doctor checks only in `CheckIssues(ctx) (*IssueReport, error)`, which runs the checks in parallel, keeps the result
in memory per library scope (at most 16 scopes, oldest dropped; none survive a restart) and joins a check already
running in that scope; the check is detached from ctx (bounded by 15 minutes and service shutdown). `IssueReport(ctx)`
returns the kept result without checking, and `Issues` pages it: before the first check it returns no issues, and it
checks the issues of the requested page again, dropping fixed ones from the report (an issue may also shrink or split).
Issues about one track come in path order, those about an album by album sort name, `duplicates` by artist and title.
That re-check runs without holding the report's lock, so the summary and other pages never wait on it; when two pages of
one list are checked at once, the list the first one stored is kept.
The encoding check looks at the indexed text of every live track and, while `settings.fixEncodingOnScan` is on (scans
then repair that text), at the raw tags of the files with non-ASCII text in a format that can hold ID3 tags (`mp3`, `mp2`,
`aif`, `aiff`, `wav`, `ape`, `wv`, `mpc`, `tta`; the others store UTF-8 by specification).
It reads raw tags only of files whose size or mtime changed since its last read (cache keyed by path;
`EnsureWithinRoot` before each read), and a check over every library drops the cache entries of files no track uses.
The doctor's `missing_tags` issues are the tracks with a scanner fallback (§5.8: a title equal to the file name,
`[Unknown Artist]`, `[Unknown Album]`) or without a track number, its `no_cover` issues the albums without folder image,
embedded picture and disc art.
The doctor's missing-file issues carry `hasUserData` (`store.TracksWithUserData`). Its `duplicates` issues group live
tracks with the same normalized artist and title within 2 s of each other (sorted by duration, each within 2 s of the
next); its `album_duplicates` issues group the
live tracks of one album that share a normalized title within 2 s or a disc and track number (> 0), whatever their
artists, carry that album, and leave out a set that one `duplicates` group already holds. An issue's `message` is
English; `fields`, `encoding` and `shared` (§8) carry what it says as codes, from which the web app words every issue in
the user's language (`features/manage/lib/issues.ts`).

### 5.12 app & server
```go
// app
type App struct {
    Cfg *config.Config; DB *db.DB; Store *store.Store; Auth *auth.Service; Bus *events.Bus
    NowPlaying *nowplaying.Tracker; Scanner *scanner.Scanner; Artwork *artwork.Service
    Transcoder *transcode.Service; Loudness *loudness.Service; Manage *manage.Service; Metadata *metasearch.Service; Ytdlp *ytdlp.Service
    Online *lxmusic.Service; Listening *listening.Service; Recommend *recommend.Service; Scrobble *scrobble.Service
    StartedAt time.Time
    ServerID string // random, made at the first start and kept in the database (ValueServerID), so it moves with a copy of it
    DevUserID string // the RAINY_MODE=development account; "" in production
    DemoUserID string // the RAINY_MODE=demo account (Auth.EnsureDemoUser); "" otherwise
    DemoCredits *demo.Credits // <data>/credits.json in demo mode (demo.LoadCredits, §5.21); nil otherwise
    BeforePurge func(ctx context.Context) (string, error) // backup.BeforePurge in the data dir (§5.19); replaceable in tests
    UsersMu sync.Mutex    // held by /api and /rest while they change a user, so concurrent requests cannot remove the last
                          // administrator, and an administrator's save cannot bring back a profile the user changed meanwhile
    SettingsMu sync.Mutex // held while a settings update is read, merged and stored: the store writes every field
}
func New(ctx context.Context, cfg *config.Config) (*App, error) // EnsureDirs, open DB, Migrate, Optimize and Store.RefreshSearch (errors only logged:
                                                                 // they cost speed or search hits until the next start), key, tags.SetFFmpeg, services,
                                                                 // in demo mode the library from RAINY_MUSIC_DIR when no library exists (not even a removed one) and the path passes library boundary checks;
                                                                 // Auth.BeginSetup when no user exists after the development or demo account is made, writing the code
                                                                 // to Cfg.SetupCodePath (0600, temp file + rename; a failed write is only logged); with users, a leftover file is removed.
                                                                 // `rainy serve` logs Auth.SetupCode after "Rainy is listening" as WARN with a setupCode field
                                                                 // (and file, when written), whatever RAINY_LOG_LEVEL is
func (a *App) EndSetup() // Auth.EndSetup and removes Cfg.SetupCodePath; POST /api/v1/auth/setup calls it once the administrator exists
func Migrate(ctx context.Context, cfg *config.Config, d *db.DB) error // backup.BeforeMigrate when cfg.BackupOnUpgrade (§5.19), then d.Migrate
func (a *App) DefaultSettings() model.Settings                  // model.DefaultSettings(cfg.ScanInterval) with ScanOnStart from cfg.ScanOnStart
func (a *App) Settings(ctx context.Context) model.Settings       // store.GetSettings with defaults (errors logged → defaults);
                                                                 // DemoSettings applied in demo mode
func DemoSettings(s model.Settings) model.Settings              // enableDownloads, onlineMetadata(+ChinaIp), ytdlpEnabled(+BilibiliRefresh),
                                                                 // lxSourcesEnabled, lastfmEnabled, listenBrainzEnabled off
func (a *App) Close() error // stops scans, downloads, background rescans, the scrobble sender, source scripts and a running yt-dlp install, then closes the DB

// server
func New(a *app.App) *http.Server
func Handler(a *app.App) http.Handler // the router alone (tests)
func Serve(ctx, srv, shutdownTimeout) error; func ServeListener(ctx, srv, ln, shutdownTimeout) error
```
Router (`realIP` first when `RAINY_TRUST_PROXY` is on, then request logging and panic recovery; in development mode
then `devHostGuard`, which answers every path `403 forbidden` unless the `Host` name, port aside, is `localhost`,
ends in `.localhost`, is an IP literal or is in `Config.DevHosts` — DNS rebinding cannot produce those names):
```
/rest/*          subsonic.New(app).Routes()       (CORS: allow any origin)
/api/*           api.New(app).Routes()            (auth middleware; JSON; RAINY_DEV_CORS origin when set)
/api/health      {"status":"ok"} (public; docker healthcheck)
/*               SPA from embedded web/dist (GET/HEAD; a page that says how to build it when it is missing): exact file if it exists; a missing file under assets/ or with a
                 static extension → 404; any other path → index.html.
                 Cache-Control: /assets/* → public, max-age=31536000, immutable;
                 index.html, sw.js, registerSW.js, manifest.webmanifest → no-cache; other files → public, max-age=3600
```
gzip applies on all three to compressible types (JSON, XML, JavaScript, CSS, HTML, SVG, manifest, plain text) —
never audio, images or `text/event-stream`; HEAD, 204, 206 and 304 responses and those that declare less than 1 KiB pass
through, and a compressed response has a weak `ETag`. `/rest` allows any origin because it signs in with request
parameters, never with a cookie. With
`RAINY_TRUST_PROXY`, the last `X-Forwarded-For` hop is trusted, else `X-Real-IP` (normalized; `X-Forwarded-Proto` counts only then). On shutdown, request contexts
are cancelled 3 s after `Shutdown` starts, which ends SSE streams and long downloads.

Every request logs one line: method, path, status, bytes, duration and client address, never the query string, which holds
the credentials of Subsonic clients. `GET` and `HEAD` log at debug, other methods and 4xx answers except 401 and 404 at info,
5xx at error. A panic is logged with its stack and answers `500 internal` when the response has not started.

`api` package layout: `api.go` (New, Routes: public `/health`, `/v1`, the old paths, `/manage` behind `RequireManager`,
`/admin` behind `RequireAdmin`), `v1.go`, `params.go`, `helpers.go`, and per-area files. Those of v1 define
`func (a *API) routesX(r routes)`, which `routesShared` runs once for `/api/v1` and once for the old `/api` (§7.10), so both
have the same handlers. Each route declares what it takes: query parameters (`text`, `flag`, `integer`, `number`, `oneOf`,
`oneOfAnyCase`, `list`, `timeZone`, `period`; `need()` for a required one) and its JSON body (`takes[T]()`; the tag
`v1:"required"` marks the pointer and list fields that v1 needs: an empty list counts as given, `null` does not). Only v1
checks the declarations, after the guards and before the handler: a bad value never reaches a handler, an undeclared parameter is hidden from it, and a body of another type than
the declared one fails. The declarations are also what `internal/api/testdata/v1.txt` is compared with
([Compatibility](native-api.md#compatibility)). A handler asks `isV1(r)` only where the two differ otherwise. An endpoint
for v1 alone is registered in `routesV1`, one for the old path alone in `routesOld`. The areas of `/manage` and `/admin`
take a `chi.Router` and must not call `r.Use` on a shared one (wrap single routes with `r.With`). `helpers.go` provides `writeJSON`, `writeError`, `writeErr(w, r, err)` (maps
errors via `errorFrom`, logs 5xx), `writeNoContent`, `decodeJSON` (≤ 1 MiB; an empty body is not an error),
`decodeJSONLimit`, `pageParams`, `queryBool/Int/Int64/List`, `userFrom`, `writePage[T]`, `nonNil[T]`, and the error
type `*api.Error` with `newError`, `badRequest`, `forbidden`, `notFound`. `errorFrom` keeps an `*api.Error` as it is; a store or
artwork not-found becomes `404`; a store conflict or a running scan `409 conflict`; a read-only file system or a denied
permission `409 readonly`; `store.ErrInvalid`, `auth.ErrValidation` and an unsafe path `400`; `auth.ErrInvalidCredentials` `401`;
`auth.ErrRateLimited` `429`; `errors.ErrUnsupported` `501 not_implemented`; a cancelled or timed-out request `503`; anything else
`500` with a fixed message.

### 5.13 metasearch
Online metadata lookup. It is used only by the §7.6 `/manage/metadata/*` and
`/manage/artists/{id}/members/musicbrainz` endpoints, which refuse with `403 forbidden` unless
`settings.onlineMetadata` is on, and it never writes files or the database: results fill the tag
editor's draft or the members dialog and are saved through the normal endpoints.
```go
func New(httpClient *http.Client) *metasearch.Service // nil → 15 s timeout, HTTPS_PROXY/HTTP_PROXY honoured; the
                                                      // redirect policy below replaces httpClient's own
func (s *Service) Providers() []ProviderInfo                // netease, qq, kugou, kuwo, itunes (display order)
func (s *Service) Search(ctx, provider, query string, limit int, region string, opts Options) ([]Result, error)
func (s *Service) Lyrics(ctx, provider, id string, opts Options) (*Lyrics, error) // ErrNotFound when none
type Options struct { ChinaIP bool } // from settings.onlineMetadataChinaIp
func (s *Service) Cover(ctx, url string) ([]byte, string, error)      // provider image hosts only, fetched over HTTPS
func CoverAllowed(url string) bool
type ProviderInfo struct { ID string; Lyrics bool; Regions []string }  // json: id lyrics regions
type Result struct { Provider, ID, Title string; Artists []string; Album, AlbumArtist string
    TrackNumber, TrackTotal, DiscNumber, DiscTotal int; Date, Genre string; Duration float64
    CoverURL, ThumbURL string }                                        // json camelCase (coverUrl, thumbUrl)
type Lyrics struct { Text, Translation string }                        // json: text translation
var ErrUnknownProvider, ErrInvalid, ErrNotFound, ErrUpstream error
func CleanText(s string) string; func CleanList(list []string) []string // unescape HTML, collapse spaces; drop empty and repeats
func SplitArtists(s, seps string) []string // split a display string on any rune in seps (shared with §5.15)
func (s *Service) GroupMembers(ctx, name, mbid string) ([]GroupCandidate, error) // MusicBrainz, ≤ 3 candidates
func (s *Service) SetMusicBrainzInterval(d time.Duration) // spacing of MusicBrainz requests (1 s); tests shorten it
type GroupCandidate struct { MBID, Name, Type, Disambiguation, Country string; Members []GroupMember } // json camelCase
type GroupMember struct { MBID, Name string; Former bool }             // json: mbid name former
```
In a `Result` an unknown number is 0 and unknown text empty. Only iTunes gives track and disc totals, genres and
album artists; it has no lyrics, and its `region` is a store: `us` (the default), `cn`, `hk`, `tw`, `jp`, `kr`, `gb`,
`de` or `fr`, any other being `ErrInvalid`. Kugou and Kuwo give no track numbers or dates. A lyrics translation that
has only empty timed lines is dropped.

`GroupMembers` looks up `mbid` (a lowercase UUID, the artist's `MbzArtistID`) and uses it when the artist found there
is named `name` or has it as an alias (ignoring case), since a track of several artists may carry another one's id.
Otherwise, also when MusicBrainz answers 404 for `mbid`, it searches `musicbrainz.org/ws/2/artist` for `name` by name
and alias; it keeps non-person artists named so, at most three, and loads each one's "member of band" relations
(current members first; a member is former when every one of its relations has ended), leaving out a candidate whose
lookup answers 404. No match is an empty list. MusicBrainz requests carry the
`Rainy/<version> ( https://github.com/yexca/rainy )` user agent and are spaced at least one second apart across the
service; a caller waiting for its turn returns as soon as its context ends. A request MusicBrainz answers with 503
or 429 (it sheds load when busy) is tried again up to twice after its `Retry-After` in seconds (one second without
one); a `Retry-After` over five seconds or a third busy answer fails with `ErrUpstream`. Every `Retry-After` holds back the
service's next request, and a request whose turn is more than five seconds away fails with `ErrUpstream` unsent.
Rules: fixed endpoint URLs; the query is one encoded parameter (or a JSON value), ≤ 200 characters;
provider ids are validated per provider before any request; responses are capped (4 MiB JSON,
20 MiB images); covers come only from `music.126.net`, `y.gtimg.cn`, `y.qq.com`, `kugou.com`,
`kuwo.cn`, `mzstatic.com`, and `migu.cn` (for §5.15; host or subdomain, default port, no userinfo), redirects stay on
the same host (≤ 3) and never leave HTTPS once a request reached it (a plain-HTTP API URL such as Kugou's search may
stay on HTTP; covers are always fetched over HTTPS), and only JPEG/PNG/GIF/WebP bytes are returned. Errors never include the query.
QQ Music falls back to its older mobile search (no track or disc numbers) when the desktop search refuses, which it
does to a caller for a while.
With `Options.ChinaIP`, requests to the NetEase, QQ Music, Kugou, and Kuwo APIs, which hide some songs from
callers outside China, carry an `X-Real-IP` header with a random address from a few China Telecom and China Unicom
/16 blocks (a new one per lookup); iTunes and cover downloads never do.
Kugou's search endpoint is plain HTTP only; everything else uses HTTPS.

### 5.14 ytdlp
Downloads audio from YouTube, bilibili and SoundCloud with the external `yt-dlp` program and manages its binary and
sign-in cookies. Used only by the §7.6 `/manage/downloads` and §7.7 `/admin/ytdlp` endpoints, which refuse
every action that contacts another service (start a download, check for an update, install) with
`403 forbidden` unless `settings.ytdlpEnabled` is on. It never writes into a library: manage imports the
files like uploads.
```go
func New(o Options) *ytdlp.Service // removes stale <tmp>/ytdlp-* work dirs and partial installs
type Options struct { Dir, TmpDir, BinaryPath, FFmpegPath string; Cipher Cipher /* *auth.Crypto */; Client *http.Client; UserAgent string
    BilibiliRefresh func(ctx) bool /* background renewal allowed; nil = never */; BilibiliClient *http.Client /* nil = no redirects, proxy from env */ }
func (s *Service) Close()
func (s *Service) Managed() bool                       // BinaryPath == "" (RAINY_YTDLP_PATH unset)
func (s *Service) Status(ctx) Status                    // runs "yt-dlp --version" when the binary changed (cached)
func (s *Service) Ready(ctx) error                      // ErrNotInstalled | "yt-dlp cannot run: …" | ErrNoFFmpeg
func (s *Service) CheckLatest(ctx) (string, error)      // GitHub releases/latest tag, remembered for Status
func (s *Service) StartInstall() error                  // async; ErrUnmanaged, ErrBusy, ErrUnsupportedPlatform
func (s *Service) SetCookies(site, text string) (CookieSaveResult, error)
func (s *Service) DeleteCookies(site string) error
func (s *Service) Cookies() []CookieInfo; func (s *Service) HasCookies(site string) bool
func (s *Service) StartBilibiliQR(ctx) (QRState, error)  // opens a QR sign-in (or returns the open one); ErrUpstream
func (s *Service) BilibiliQR() QRState; func (s *Service) CancelBilibiliQR() QRState
func (s *Service) RefreshBilibili(ctx) error             // one renewal check of the QR sign-in; no-op without one
func (s *Service) Download(ctx, req Request, progress func(Progress)) ([]Item, error) // partial results + error for playlists;
                                                        // ErrPlaylist: without req.Playlist, a link to a playlist itself
func ParseURL(text string) (Target, error)              // ErrInvalid; Target{Site, URL}
var Sites = []string{"youtube", "bilibili", "soundcloud"}; func ValidSite(id string) bool; func ValidFormat(f string) bool
type Request struct { Target Target; Format string /*best|m4a|mp3|opus*/; Playlist bool; Dir string /*caller-owned work dir*/ }
type Item struct { Path, Thumbnail, ID, Title string; Artists []string; Album string; AlbumArtists []string
    TrackNumber int; Date, WebpageURL, PlaylistTitle string; PlaylistIndex int }
func (it Item) Tags() map[string][]string               // TITLE ARTIST ALBUM ALBUMARTIST DATE TRACKNUMBER COMMENT(=source URL)
type Progress struct { Phase string /*downloading|processing*/; Item, Items int; Title string; Fraction, Speed float64; ETA int }
                                                        // of the current entry; unknown: Fraction and ETA -1, the rest 0
type Status struct { Managed, Installed bool; Version, Error, Latest string; CheckedAt int64; Asset, JSRuntime string
    FFmpeg bool; Install InstallState }                 // json camelCase; jsRuntime deno|node|quickjs|""
type InstallState struct { Running bool; Error string; FinishedAt int64 }
type CookieInfo struct { Site string; Configured bool; Count int; SignedIn bool; ExpiresAt, UpdatedAt int64
    Via string /* file|qr|"" */; Refreshable bool; CheckedAt, RefreshedAt int64; RefreshError string /* expired|failed|"" */ }
type CookieSaveResult struct { CookieInfo; Dropped int }
type QRState struct { State /* ""|waiting|scanned|signed_in|expired|failed */, Error string; ExpiresAt int64; QR *qrsvg.Picture }
                                                        // json: state error expiresAt qr; qr only while waiting or scanned
var ErrInvalid, ErrNotInstalled, ErrUnmanaged, ErrBusy, ErrUpstream, ErrUnsupportedPlatform, ErrNoFFmpeg, ErrPlaylist error
```
Rules:
- **Links**: only the exact hosts `youtube.com`, `www.`/`m.`/`music.youtube.com`, `youtu.be`, `bilibili.com`,
  `www.`/`m.`/`space.bilibili.com`, `b23.tv`, `soundcloud.com`, `www.`/`m.soundcloud.com` and `on.soundcloud.com`;
  http(s) only (a missing `https://` is added), no user info, no port but 80 or 443, ≤ 2048 bytes; the first URL in
  pasted share text is used. Every link is passed on as https, without its port and fragment. YouTube and
  bilibili `m.` hosts are rewritten to `www.`, SoundCloud `www.` and `m.` to `soundcloud.com`, and SoundCloud's share
  parameters (`si`, `utm_*`), which name the share and not the track, are dropped. A `b23.tv` or
  `on.soundcloud.com` share link is resolved by one redirect that must lead to a non-share link of the same site
  (yt-dlp has no extractor for them).
- **Invocation** (fixed argument list, no shell): `--ignore-config --no-plugin-dirs --use-extractors default,-generic`
  (no configuration file or plugin adds options, and only the supported sites are read), `--no-color --newline
  --progress --progress-delta 0.5 --no-simulate --no-mtime`, `--match-filters !is_live`, `--max-filesize 2G` (the
  upload limit), `-f bestaudio/best -x` (`--audio-format <f> --audio-quality 0` unless `best`), `--write-thumbnail
  --convert-thumbnails jpg`, `--no-playlist --playlist-items 1` (or `--yes-playlist --playlist-items 1:100`),
  `--paths <dir>/out -o %(id)s.%(ext)s`, `--cache-dir <data>/ytdlp/cache`,
  `--ffmpeg-location <abs ffmpeg>`, `--js-runtimes <deno|node|quickjs>:<path>` for the first runtime found on
  PATH (YouTube needs one; Deno comes first because it runs the site's scripts in a sandbox), `--cookies
  <dir>/cookies.txt` only when cookies are stored for the site, and the link last after `--`.
  Progress and results come from `--progress-template` / `--print` marker lines; reported files must be regular
  audio files inside `<dir>/out`. Fragmented (DASH) MP4 results, which bilibili serves and TagLib reads no
  duration from, are remuxed with `ffmpeg -nostdin -hide_banner -loglevel error -y -i file:<in> -map 0:a:0 -c copy
  -map_metadata 0 -movflags +faststart file:<out>` (≤ 10 minutes; when it fails, the file stays as it is).
- **Process**: of the server's environment, yt-dlp gets only `PATH`, `HOME`, `USERPROFILE`, `SYSTEMROOT`, `COMSPEC`,
  `PATHEXT`, `WINDIR`, `LANG`, `LC_*`, `XDG_*`, `SSL_CERT_FILE`, `SSL_CERT_DIR`, `REQUESTS_CA_BUNDLE`, `CURL_CA_BUNDLE`,
  `HTTP_PROXY`, `HTTPS_PROXY`, `ALL_PROXY` and `NO_PROXY` (in any case), so no secret in it reaches yt-dlp or a site's
  scripts; `TMPDIR`, `TMP` and `TEMP` point into the work dir, and `PYTHONIOENCODING` is `utf-8`. It runs in its own
  process group: a cancel sends the group SIGTERM and, 10 s later, SIGKILL, and what is left of the group when yt-dlp
  exits is killed. On Windows (development only) a cancel kills yt-dlp itself and not its children.
- **Metadata** of an `Item`: the title is the track name, else the entry's title, else its id; the artists are the
  track's artists, else its creators, else the uploader or channel without YouTube's ` - Topic` ending; the date is the
  release date, else the release year, else the upload date.
- **Playlist links**: `--no-playlist` only picks the video of a video-in-playlist link. Without `Playlist`, a run whose
  first entry reports a playlist index and a playlist count other than 1 (a link to a playlist or album itself) is
  stopped at that entry's `before_dl` marker, before anything is downloaded, and `Download` returns `ErrPlaylist`.
- **Binary**: managed installs download the platform asset (`yt-dlp_musllinux[_aarch64]` on Alpine, `yt-dlp_linux
  [_aarch64]`, `yt-dlp_macos`, `yt-dlp[_arm64].exe`) from `https://github.com/yt-dlp/yt-dlp/releases/download/<tag>/`,
  where `<tag>` comes from the GitHub releases API and must match `YYYY.MM.DD[.N]` (URLs in the API answer are
  never followed); the file must match the release's `SHA2-256SUMS` and report `<tag>` from `--ignore-config
  --no-plugin-dirs --version` before it atomically replaces `<data>/ytdlp/yt-dlp`. Redirects (≤ 5) stay on `github.com`,
  `api.github.com` and `*.githubusercontent.com`, HTTPS only; sizes are capped (2 MiB JSON, 64 KiB checksums, 256 MiB
  binary), and an install takes at most 15 minutes. `Status.Error` says why an existing binary cannot be used; it and
  `Install.Error` name a failed file operation without its path. With `RAINY_YTDLP_PATH`, Rainy never installs or updates.
- **Cookies** are credentials: a Netscape `cookies.txt` (≤ 512 KiB, ≤ 2000 cookies) is filtered to the site's own
  domain (`youtube.com` / `bilibili.com` / `soundcloud.com` and subdomains), encrypted with `secret.key` (AES-GCM, like passwords) and
  written 0600 to `<data>/ytdlp/cookies/<site>.enc`. No endpoint returns them, logs and errors never quote them, and a
  run gets a private plain-text copy in its work dir, which yt-dlp may rewrite, that is deleted with it. Undecryptable
  files are ignored. `SignedIn` means that one of the site's sign-in cookies is stored and has not expired, `ExpiresAt`
  is the earliest expiry of those (0: unknown or a session cookie), and `Dropped` counts the cookies of other domains.
- **bilibili QR sign-in**: `StartBilibiliQR` asks `passport.bilibili.com/x/passport-login/web/qrcode/generate` for a
  code (its URL must be https on `passport.` or `account.bilibili.com`; the key 32 letters and digits) and draws it as
  a `qrsvg.Picture`. One sign-in runs per process; the server polls `…/qrcode/poll` every 2 s for at most 180 s
  (86101 waiting, 86090 scanned, 86038 expired, 0 confirmed). On confirmation it keeps only the account cookies
  (`SESSDATA`, `bili_jct`, `DedeUserID`, `DedeUserID__ckMd5`, `sid`; printable values ≤ 1000 bytes), read from the
  sign-in address in the answer when the answer sets none, and stores them like pasted cookies, plus the refresh token
  in `<data>/ytdlp/cookies/bilibili.login.enc` (encrypted JSON, 0600). Pasting or removing bilibili cookies deletes that
  file. Without `SESSDATA` and `bili_jct` the sign-in is `failed`, with the reason in `Error`. A cancelled sign-in is
  `expired`; a confirmation that arrives after that stores nothing.
- **bilibili renewal**: while `Options.BilibiliRefresh` allows it (`ytdlpEnabled` and `ytdlpBilibiliRefresh`), a loop
  checks the QR sign-in 2 minutes after start and then hourly whether 12 h passed since its last check. A check asks
  `…/web/cookie/info`; when bilibili wants a refresh it reads `refresh_csrf` from
  `www.bilibili.com/correspond/1/<hex RSA-OAEP(SHA-256) of "refresh_<ms>">`, posts `…/web/cookie/refresh`, stores the
  new cookies and token, then posts `…/web/confirm/refresh` with the old token, which ends the old cookies' session.
  When that fails, the next check tries it again, until it succeeds or bilibili refuses it for another reason than risk
  control (codes -352 and -412; trying on would block every later renewal); the old session then lasts until bilibili
  ends it. Cookies pasted or removed during a renewal win over it. No browser holds a QR sign-in, so only the server
  renews it. Code -101 or 86095 marks the sign-in `expired` (no more checks until a new sign-in); any other failure
  `failed`. Every request goes only to those two hosts with the stored cookies, follows no redirect, reads at most 1 MiB
  within 20 s, and the refresh token, QR key and cookie values are never logged or returned.

### 5.15 lxmusic
Online music in the style of lx-music: song search in the five catalogues lx-music knows, and lx-music *custom source*
scripts that turn a search result into a download link. Used only by the §7.6 `/manage/online*` and §7.7 `/admin/sources*`
endpoints, which refuse every action that contacts another service (search, cover proxy, download, starting a script,
importing from a link) with `403 forbidden` unless `settings.lxSourcesEnabled` is on. It never writes into a library:
manage imports downloaded files like uploads.
```go
func New(o Options) *lxmusic.Service // starts the idle-unload loop; Close stops every script
type Options struct { Store *store.Store; Metadata *metasearch.Service /*lyrics, covers*/; AllowPrivate bool /*tests*/ }
var Platforms = []string{"kw", "kg", "tx", "wy", "mg"}      // Kuwo, Kugou, QQ Music, NetEase Cloud Music, Migu
var Qualities = []string{"128k", "320k", "flac", "flac24bit"} // lowest first
func (s *Service) Search(ctx, platform, query string, page, limit int) (*SearchResult, error) // limit ≤ 50 (default 30), page ≤ 100
func (s *Service) List(ctx) ([]SourceInfo, error); Get(ctx, id) (*SourceInfo, error)
func (s *Service) Import(ctx, script, sourceURL string, start bool) (*SourceInfo, error) // ErrInvalid, store.ErrConflict (duplicate)
func (s *Service) FetchScript(ctx, url string) (string, error); Refresh(ctx, id string, start bool) (*SourceInfo, error)
func (s *Service) Update(ctx, id string, enabled, allowUpdateAlert *bool) (*SourceInfo, error); Delete(ctx, id) error
func (s *Service) Reorder(ctx, ids []string) error; Reload(ctx, id) (*SourceInfo, error) // a failed start is Status "error", not an error
type Selection struct { Mode, SourceID string }         // from settings.lxSourceMode / lxSourceId
func (s *Service) Candidates(ctx, platform string, sel Selection) ([]Candidate, error) // Candidate{ID, Name}, in order
func (s *Service) Usable(ctx, sel Selection) (int, error); Available(ctx, sel Selection) (map[string][]string, error)
func (s *Service) MusicURL(ctx, sourceID string, song Song, want string) (link, quality string, err error)
func (s *Service) Download(ctx, link string, w io.Writer, limit int64, progress func(done, total int64)) (int64, error)
                                                             // total -1: unknown
func (s *Service) Lyrics(ctx, song Song) (text, translation string, err error); Cover(ctx, song Song) ([]byte, error)
type Song struct { Platform, ID /*lx songmid*/, Title string; Artists []string; Album, AlbumID string; Duration float64
    CoverURL string; Qualities []Quality; Extra map[string]string; PageURL string }   // json camelCase
type Quality struct { Type, Size, Hash string }          // json: type size hash(omitempty; Kugou file hash)
func (s Song) Validate() error; (s *Song) Normalize() error; (s Song) MusicInfo() map[string]any
type SearchResult struct { Items []Song; Total, Page, Limit int }
type SourceInfo struct { ID, Name, Description, Version, Author, Homepage, SourceURL string; Size int; Enabled bool
    Position int; AllowUpdateAlert bool; Platforms []PlatformQualities; Status /*idle|loading|ready|error*/, Error string
    UpdateAlert *UpdateAlert; LoadedAt, CreatedAt, UpdatedAt int64 }                 // json camelCase
type PlatformQualities struct { Platform string; Qualities []string }; type UpdateAlert struct { Log, URL string; At int64 }
var ErrInvalid, ErrNotFound, ErrUpstream, ErrUnavailable, ErrScript, ErrBlocked, ErrClosed error
```
Rules:
- **Search** follows lx-music's own search code: Kuwo `search.kuwo.cn/r.s`, Kugou `songsearch.kugou.com/song_search_v2`
  (falling back to the plain-HTTP `mobilecdn.kugou.com/api/v3/search/song`, which lacks Hi-Res, when it fails or finds
  nothing — it answers empty for a while after many searches from one address),
  QQ Music `u.y.qq.com/cgi-bin/musics.fcg` signed with the desktop client's `zzc` signature, NetEase Cloud Music
  `music.163.com/api/cloudsearch/pc`, Migu `jadeite.migu.cn/music_search/v3/search/searchAll` signed like the Android
  client. Fixed URLs, the query as one encoded parameter (≤ 200 characters), 4 MiB responses. Results carry the ids
  source scripts need in `Extra` (Kugou `hash`, `albumAudioId`; QQ `strMediaMid`, `albumMid`, `songId`; Migu
  `copyrightId`, `lrcUrl`, `mrcUrl`, `trcUrl`) and the qualities the catalogue lists. Songs sent back by clients are
  validated (`Normalize`): known platform, per-platform id and `Extra` formats, bounded text, covers on the metasearch
  image hosts; `PageURL` is recomputed. `MusicInfo` builds lx-music's old-format musicInfo (`toOldMusicInfo`).
- **Scripts** are stored in `lx_sources` (≤ 9,000,000 bytes, UTF-8, must open with the lx-music `/** @name … */` header;
  name 24, description 36, author 56, version 36, homepage 1024 characters, a longer value cut and ended with `...`,
  homepages only `http(s)`; a script without a name is called `Source`; sha256 dedupe).
  A script starts on first use (or on reload) in its own goja runtime driven by one event-loop goroutine; it gets the
  lx-music desktop API `window.lx` (`EVENT_NAMES`, `on('request')`, `send('inited' | 'updateAlert')`, `request`,
  `utils.crypto.{aesEncrypt, rsaEncrypt, randomBytes, md5}` (AES-128/192/256 in ECB, CBC and CTR mode; RSA with
  1024-bit keys and no padding), `utils.buffer.{from, bufToString}`, `utils.zlib`, `currentScriptInfo`, `version`
  `2.0.0`, `env` `desktop`) plus `window`/`self`, `setTimeout`/`setInterval`, `queueMicrotask`, `console` (debug log, 60
  lines a minute), `atob`/`btoa`, `TextEncoder`/`TextDecoder`, `URLSearchParams`, `navigator`; nothing else (no
  `require`, file system, processes or `fetch`). Buffers are plain `Uint8Array`s, as they reach scripts through
  Electron's bridge.
  The start succeeds when `inited` lists at least one of the five platforms with valid qualities (20 s); an uncaught
  error or unhandled rejection before that fails it, and a later one is only logged. The platforms and qualities, or the
  error, are saved in the row; a failed start is retried after 2 minutes (or on reload); idle scripts stop after 15 minutes.
- **Limits**: every run of script code stops after 10 s (the runtime is then discarded at once, its waiting calls fail,
  and the next use starts a new one, even while a built-in function that ignores the interrupt still runs), a request
  event must answer within 20 s with an `http(s)` link ≤ 2048 bytes, ≤ 10,000 call stack frames (deeper recursion fails
  the running start, call or callback with `maximum call stack size exceeded`, which scripts cannot catch; the script
  keeps running), a regular expression match that needs lookahead or backreferences (goja runs those on regexp2) gives
  up after 1 s and counts as no match, ≤ 1000 timers (delays ≤ 24 h, intervals ≥ 10 ms), ≤ 10,000 queued callbacks (more stop the
  script), ≤ 8 concurrent and 32 pending `lx.request`s, request URLs ≤ 8192 bytes, bodies ≤ 4 MiB, responses ≤ 10 MiB,
  request timeout ≤ 60 s, `randomBytes` ≤ 64 KiB, inflated data ≤ 32 MiB, error texts and update notices cut at 1024
  bytes, a notice's link dropped when longer. Other built-in functions are not interrupted: `JSON.stringify` and `join`
  of very deeply nested values run to completion. `lx.request` follows needle's behaviour: redirects are not followed but returned to the script,
  bodies from `body`/`form`/`formData` (objects as query strings, JSON only with a JSON content type; for GET and HEAD
  the query string joins the URL), JSON responses parsed, and raw non-ASCII characters in the URL escaped. Like
  lx-music's V8 preload, a missing options object throws `TypeError: Cannot read properties of undefined (reading
  'method')` at once and a missing callback only fails when the response arrives (scripts probe both).
  Memory is not bounded.
- **Network guard** for scripts, script links, catalogue searches and audio downloads: `http(s)` only, no user info, no
  `localhost` or `*.localhost`, and every address must be public. An address in the URL is checked before the request,
  and the one dialled again after DNS, so a public name that resolves to a private address is refused. Refused are
  unspecified, loopback, private, link-local and multicast addresses, IPv6 addresses with a zone, and `0/8` (this
  network), `100.64/10` (CGNAT), `192.0.0/24` (protocol assignments), `192.0.2.0/24`, `198.51.100.0/24` and
  `203.0.113.0/24` (documentation), `198.18/15` (benchmarking), `240/4` (reserved), `64:ff9b:1::/48` (local NAT64),
  `100::/64` (discard), `2001:db8::/32` (documentation), `::/96` (IPv4-compatible), `::ffff:0:0:0/96`
  (IPv4-translated), `2002::/16` (6to4), `2001::/32` (Teredo) and `fec0::/10` (site-local); an IPv4-mapped or NAT64
  (`64:ff9b::/96`) address counts as the IPv4 address in it. A configured `HTTP(S)_PROXY` may have a private address,
  only for requests that go through it; as the proxy dials the target, the target's name is resolved first and refused
  when any of its addresses is not public. A request whose `Host` header names another host or port than its URL (case
  and default port aside) is refused as `ErrBlocked`, since a proxy fetches the host that header names. Script links and
  audio downloads follow ≤ 5 redirects, never from HTTPS back to plain HTTP, each target checked by the guard before it is
  requested; a script link redirected to a refused URL is `ErrInvalid` (400) naming the reason, too many redirects or
  one back to plain HTTP `ErrUpstream`.
- **Downloads** (manage): `Candidates` lists enabled sources by priority (fixed mode: only the chosen one), skipping
  sources known not to provide the platform. `MusicURL` picks the best quality up to the requested one that both the
  song and the source list (else the lowest above it); a song that lists none takes the source's. `Download` reports an
  HTTP error status as `*LinkError`; `LinkExpired(err)` is true for 401, 403 and 410 and for hosts that do not resolve
  (lx-music's "refresh the link" cases). Lyrics come from metasearch (Kuwo, Kugou by hash, QQ Music, NetEase) or Migu's `lrcUrl`/`trcUrl`; covers from the metasearch image hosts.

### 5.16 scrobble
Sends plays, "now playing" and loved tracks to the users' linked Last.fm and ListenBrainz accounts. Nothing is sent for a
service while its admin setting (`lastfmEnabled`, `listenBrainzEnabled`, both off by default) is off; Last.fm also needs
the administrator's API key and shared secret. Every play goes through `Report` (native `POST /api/v1/plays`) or `Played`
(native `POST /api/scrobble` and Subsonic `scrobble` with `submission=true`), "now playing" through `NowPlaying`, and starring / unstarring tracks
(native `POST /api/v1/star` type `track`, Subsonic `star`/`unstar` song ids) through `Loved`.
```go
func New(o Options) *scrobble.Service // starts the sender (unless o.NoWorker)
type Options struct { Store *store.Store; Cipher Cipher /* *auth.Crypto */; Settings func(ctx) model.Settings; Client *http.Client
    UserAgent, LastfmAPI, LastfmAuthURL, ListenBrainzAPI string /*tests*/; NoWorker bool }
func (s *Service) Close(); Wake(); Flush(ctx)                // Close waits for requests in flight; Flush: send every due queued play
                                                             // (the sender calls it)
func (s *Service) Report(ctx, userID, client string, p model.PlayReport) (result string, err error) // store.ReportPlay, then queue a new play
                                                             // like Played, also when ctx ends in between; an unknown track is the result notFound
func (s *Service) Played(ctx, userID, trackID string, startedAt int64, client, origin string) error // store.RecordPlay, with a startedAt > 0
                                                             // store.RecordPlayOnce, then queue a new play for enabled accounts (without
                                                             // origin); a queueing problem is logged only, the play stays recorded
func (s *Service) NowPlaying(userID, trackID string)          // background, best effort
func (s *Service) Loved(userID string, trackIDs []string, loved bool) // Last.fm track.love / unlove; background, ≤ 50 tracks
func (s *Service) Status(ctx, userID) ([]AccountStatus, error) // every service, in Services order
func (s *Service) LastfmAuthURL(ctx, userID, callback string) (string, error)
func (s *Service) LinkLastfm(ctx, userID, token, state string) (*AccountStatus, error)
func (s *Service) LinkListenBrainz(ctx, userID, token string) (*AccountStatus, error)
func (s *Service) SetEnabled(ctx, userID, service string, enabled bool) (*AccountStatus, error); Unlink(ctx, userID, service) error
func (s *Service) AdminInfo(ctx) (*AdminInfo, error); SetLastfmCredentials(ctx, apiKey, secret *string) error // nil = keep, "" = remove
var Services = []string{"lastfm", "listenbrainz"}; func ValidService(id string) bool; const MaxAge = 14 * 24h; MinDuration = 30
type AccountStatus struct { Service string; Available /*turned on and configured*/, Linked, NeedsRelink bool; Username string
    Enabled bool /*not paused*/; Queued int /*plays waiting*/
    LastError string; LastErrorAt, LastSentAt, LinkedAt int64 }                            // json camelCase
type AdminInfo struct { Lastfm LastfmAdmin; ListenBrainz ListenBrainzAdmin }             // json: lastfm listenBrainz
type LastfmAdmin struct { Enabled bool; APIKey string; HasSecret, Configured bool; Users int } // json: enabled apiKey hasSecret configured users
type ListenBrainzAdmin struct { Enabled bool; Users int }
type Error struct { Service string; Code int; Message string }; func (e *Error) Retryable() bool // a service's refusal or outage
var ErrInvalid, ErrDisabled, ErrNotConfigured, ErrNotLinked, ErrExpired error
```
Rules:
- **Play reports**: a player says how long it played a song and how that ended; `model.PlayResult` decides what it was:
  *played* once at least half of the song or 240 s were heard, whichever is less (240 s when its duration is unknown),
  however and whether or not it ended; *skipped* when the listener moved on (`end` `next`) before half of it or 30 s,
  whichever is less (30 s when unknown); *none* otherwise, and for a program episode in place of skipped. A play is
  recorded with `listened`, a skip in `track_skips`, both with the time the song started; ≤ 0 or a time in the future is now.
  Reports with the id of an earlier one of the user belong to the same play: the largest `listened` counts, *none* may
  become *played* or *skipped*, and those two are final, so an answer that got lost is repeated without counting twice.
  Track and start are those of the first report.
- **Repeated plays without an id**: `Played` with a start time counts a song once per user and start in ms, and answers a
  repeat like the first; without a start time every call counts.
- **Queue**: `Report` and `Played` queue a snapshot (title, artist, album, album artist, track number, duration, MusicBrainz id,
  time) for each enabled, linked account of an active service, skipping tracks without a real title and artist
  (`[Unknown Artist]`) and, for Last.fm, tracks of 30 s or less (an unknown length is sent); `[Unknown Album]` is sent
  without an album. Program episodes (`Track.Program`) are never queued, reported as now playing or loved; their plays
  stay in the local history. The sender runs every minute and when woken, drops plays older than `MaxAge` for every
  service (Last.fm refuses them), and sends each user's due plays oldest first in batches (Last.fm `track.scrobble` 50,
  its maximum; ListenBrainz `submit-listens` 100: `single` for one listen, `import` otherwise). Outcomes: accepted →
  removed (`last_sent_at`); an outage (Last.fm 8, 11, 16), rate limit (29), redirect or network error → the batch waits
  1, 2, 4 … minutes (≤ 6 h) and the account shows the error; a revoked credential (Last.fm error 9, ListenBrainz 401) →
  the credential is cleared (`needsRelink`) and the plays wait until the user links again; a wrong or suspended API key
  or a wrong signature (Last.fm 10, 13, 26) → kept and retried; any other refusal → the batch is dropped. Plays Last.fm
  ignores are dropped. Pausing an account drops its queue; unlinking deletes the account and its queue.
- **Now playing and loves** are not queued: at most 4 such jobs run at once, for 10 s each, and more are dropped. A revoked
  credential or a wrong API key shows on the account, any other failure is only logged.
- **Last.fm** (`https://ws.audioscrobbler.com/2.0/`, signed POSTs: `api_sig` = MD5 of the sorted `name`+`value` pairs
  without `format`/`callback`, followed by the shared secret). Web authentication: `LastfmAuthURL` accepts an absolute
  `http(s)` callback (≤ 1024 bytes, no user info or fragment), adds a random `state` bound to the user for 15 minutes
  (in memory), and returns Last.fm's web authentication page (`https://www.last.fm/api/auth/` with the API key and
  `cb`); the browser opens it, Last.fm sends it back with `token`, and `LinkLastfm` requires the same user's `state`
  before exchanging the token (`auth.getSession`). The API key and shared secret must be 32 hex characters; the secret
  is encrypted with `secret.key` and never returned.
- **ListenBrainz** (`https://api.listenbrainz.org`, `Authorization: Token <user token>`): `LinkListenBrainz` checks the
  token with `/1/validate-token` first. Listens carry `submission_client` "Rainy" and its version.
- **Credentials** (session keys, user tokens, the shared secret) are encrypted with `secret.key`, never returned, logged or
  put in an error message. Requests use fixed URLs, a 15 s timeout, no redirects, 1 MiB responses, `HTTPS_PROXY` /
  `HTTP_PROXY`; the services' messages are stored clipped (200 characters) and shown as plain text.

### 5.17 listening
Builds a user's listening report from `play_history`; a user only ever sees their own.
```go
func New(st *store.Store) *listening.Service
type Query struct { Period string /*a named period below; From and To are then not read*/
    From, To int64 /*unix ms; From 0 = since the first play, To 0 = now*/; Loc *time.Location; Limit int /*≤ 50, default 10*/ }
func (s *Service) Bounds(q Query) (from, to int64, err error)         // of the period or the free range, 0 as in Query; ErrInvalid: unknown Period, To <= From
func (s *Service) Report(ctx, userID string, q Query) (*Report, error) // ErrInvalid as Bounds
func ParseLocation(name string) (*time.Location, error)               // IANA name, also without zoneinfo on the host; "Local" is none
func LoadLocation(name string) *time.Location                        // the same; "" / unknown → UTC
func BucketFor(from, to int64) string                                // hour ≤ 3 days, day ≤ 93 days, week ≤ 731 days, else month
func Timeline(times []store.PlayTime, from, to int64, bucket string, loc *time.Location) []Bucket // times sorted by At; empty buckets
                                                                     // included, at most about 5000
func Clock(times []store.PlayTime, loc *time.Location) [7][24]int    // weekday 0 = Monday
func ActiveDays(times []store.PlayTime, loc *time.Location) (days, longest int)
type Report struct { Period string; From, To int64; Days int; TZ, Bucket string; FirstPlayAt int64; Totals store.ListeningTotals
    Previous *store.ListeningTotals; Change Change; NewTracks, NewArtists, ActiveDays int; LongestRun int /*json longestStreak*/
    Timeline []Bucket; Clock [7][24]int; Busiest *Busiest; TopArtists, TopAlbums []TopEntry; TopTracks []TopTrack; TopGenres, Clients []TopEntry }  // json camelCase
type Change struct { Plays, Duration *int }
type Busiest struct { Weekday, Hour int }
type Bucket struct { Start int64; Plays int; Duration float64 }
type TopEntry struct { ID, Name, Artist string; Plays int; Duration float64; CoverArt string; Available bool }
type TopTrack struct { TopEntry; Track *model.Track }
```
Named periods, in the viewer's time zone (`tz`):

| Period | From | To |
|---|---|---|
| `7d`, `30d`, `90d` | the start of the day 6, 29 or 89 days before today | now |
| `12m` | the start of the month 11 months before this one | now |
| `all` | the first play | now |
| `YYYY` (from 1970), `YYYY-MM` | the start of the year or month | the start of the next one, also while that is in the future |

A day starts at its first moment, also where a clock change skips midnight or repeats it; timeline buckets start by the
same rule.

Rules: in a report `To` is capped at now + 1 ms; for all time `From` becomes the first play (without any play, 24 hours
ago). `Days` counts the calendar days from `From` to the last moment before `To`, so a running month or year counts up
to today. `Limit` counts the artists, albums and tracks; genres and clients are always the top 10. `Previous` covers the
period of the same length in milliseconds right before `From` (`nil` for all time): a running period is compared with
the same time before its start (on 10 September at noon, the 9½ days before 1 September), and a past September with the
30 days before it, not with the calendar month August. `Change` is the change from `Previous` in whole percent, rounded
to the nearest with halves up (-12.5 → -12); each value is `nil` without a `Previous` or when that is 0. `Busiest` is
the weekday with the most plays and, on its own, the hour with the most plays over all days; the earlier of equals, and
`nil` without plays. Buckets, the clock and active days use the viewer's time zone; weeks start on Monday. Durations are
the sum of the played tracks' lengths. Top artists / albums / tracks carry the live library items (`Available`, cover
art, the live track) and fall back to the snapshot names when an item no longer exists.

### 5.18 recommend
Picks songs for a user from their own library, plays, stars and ratings; nothing leaves the server. Subsonic's
`getSimilarSongs(2)` and `getArtistInfo(2)` keep their own rules but share `store.SimilarArtistIDs`.
```go
func New(st *store.Store) *recommend.Service
func (s *Service) KeepMixesInMemory()                                               // demo mode: daily/weekly mixes in memory, not the database
const DefaultMixSize, MaxMixSize, MaxSeeds, MaxExclude, DailySize, WeeklySize, PicksSize = 10, 50, 10, 1000, 30, 50, 12
type MixQuery struct { Seeds, Exclude []string; Limit int; Similar bool }
func (s *Service) Mix(ctx, userID string, q MixQuery) ([]model.Track, error)       // ErrInvalid beyond the limits
const MaxQueue, MaxFilterMinutes = 500, 600
type QueueEntry struct { TrackID, Origin string; Listened *float64 /*seconds, nil = unknown*/; End string }
type NextQuery struct { Queue []QueueEntry; Current int /*-1: empty queue*/; SimilarTo string; Limit int /*as Mix*/
    NoInstrumentals bool; Minutes int /*songs shorter than that only; 0 = any*/ }
func (s *Service) Next(ctx, userID string, q NextQuery) ([]model.Track, error)     // ErrInvalid beyond the limits
type DailyMix struct { Date string /*local YYYY-MM-DD*/; CreatedAt int64; Tracks []model.Track } // json date createdAt tracks
func (s *Service) Daily(ctx, userID string, loc *time.Location) (*DailyMix, error)  // loc nil = UTC
type WeeklyMix struct { Week string /*local YYYY-MM-DD of the week's Monday*/; CreatedAt int64; Tracks []model.Track } // json week createdAt tracks
func (s *Service) Weekly(ctx, userID string, loc *time.Location) (*WeeklyMix, error) // loc nil = UTC
type PickReason struct { Kind, Name string }                                        // json kind name; Name: the genre of a genre reason
const ReasonNewArtist, ReasonRareArtist, ReasonNewGenre, ReasonRareGenre = "newArtist", "rareArtist", "newGenre", "rareGenre"
type SongPicks struct { Quick, TryNew, OnRepeat, Rediscover []model.Track; Reasons map[string]PickReason } // json quick tryNew
                                     // onRepeat rediscover reasons; never nil; Reasons by track id, one for every TryNew song
func (s *Service) Picks(ctx, userID string) (*SongPicks, error)
```
Rules:
- **Scoring** (all but **Picks**' `Rediscover` and `TryNew`, which score their own): source weight + 0.35 starred +
  0.15 × (rating − 3) when rated + 0.08 × min(ln(1 + plays), 3) + the liking of its artist (see **Artist liking**) + a random part in [0, 0.4); −1 when played within
  the recent window (mix and picks: 1 day; daily: 3 days; weekly: 7 days), −0.25 within 7 days; less for a skipped
  song (see **Skips**); daily only, less for a song recent daily mixes offered (see **Daily**). Songs rated one star
  and excluded ids are never picked. Picking takes the best scores with at most two songs per artist (weekly: three;
  track artist, else album artist, as the album artist of a compilation would group unrelated songs), lifting the cap only when the library cannot fill the request, then moves songs so
  one artist doesn't play twice in a row when another can go between.
- **Similar artists** (`store.SimilarArtistIDs`): the sum, over the given artists and the genres of their tracks, of
  √(share of the given artist's tracks with the genre × share of the other album artist's tracks with it) × (ln(N / n) + 0.1),
  for a genre that n of the N album artists have. A rare genre therefore outweighs one that everybody has, a library tagged
  with one genre still gives an answer, and an artist's number of tracks is no advantage. Artists with equal sums come in
  an order that depends on the given artists only. Tracks, artists and shares are counted in the caller's library scope,
  without missing tracks.
- **Favorite artists and genres** ("top" below) are the user's most played ones by `store.ListeningFavorites`: a play of
  a song Rainy suggested counts half, so that suggestions do not confirm themselves. Plays of unknown origin count in full:
  they include everything played in Subsonic clients and before origins were recorded. The listening report (§5.17), play counts and `OnRepeat` count every play once.
- **Skips**: a song the user skipped (`track_skips`) loses 0.1 per skip, halved every 30 days, at most 0.5 in all. Skips before the user's
  last play of the song don't count. One skip thus weighs less than a rating of two stars, and any number of them less than a
  recent play or yesterday's daily mix. **Try new** subtracts the same; **Rediscover** multiplies its score by 1 − it.
- **Artist liking** (`taste.go`): an artist's net liking adds up the user's opinion of them (`store.ArtistOpinions`) and the
  skips of their songs: per song + 1 starred, −2 / −1 / 0 / + 0.5 / + 1 for one to five stars, −0.2 per skip (halved every
  30 days, at most −1 a song), plus 0.3 × min(ln(1 + plays), 3) for all plays of songs not rated one or two stars, plus three
  times the song's value for a star or rating of the artist itself. A song of several artists is divided among them.
  `[Unknown Artist]` has none. A net liking n changes the score by 0.15 × (1 − e^(−n/2)), or −0.3 × (1 − e^(n/2)) when it is
  negative: a liked artist gains less than a song offered four days ago loses, and a disliked one loses less than a song
  played or offered yesterday. The per-artist caps stay. An artist is **disliked** from −1.5: one song rated one star is
  enough when nothing else is known, one rated two stars is not, and neither is one bad song of an artist the user likes.
  It is the liking of the track artist, else the album artist, except in **Try new**; **Rediscover** goes by the song alone.
- **Program episodes** are never seeds and never returned, not even from a stored mix older than the marking of their folder.
- **Preferences** (`store.GetPreferences`): the daily and weekly mix, `Quick`, `TryNew` and `Rediscover` leave out songs of at
  least `LongTrackMinutes` while `SkipLongTracks` is on, and instrumental versions (§5.3) while `SkipInstrumentals` is on; both
  are on by default. The rule applies to every source before its limit (`store.CandidateFilter`), so the mixes and shelves are
  as full as without it while the library has enough other songs. When it has not, the daily and weekly mix and `Quick` are
  filled up with songs left out, after all others. `TryNew` and `Rediscover` offer songs left out only when they would
  be empty without them, whichever of their rules the other songs fail. `OnRepeat` shows what the user played, whatever it is. A stored mix keeps its songs when the preferences
  change. **Mix** and **Next** go by their query alone.
- **Mix**: seeds are the given tracks that exist and aren't missing (the user's top artists of 90 days without any).
  Sources: tracks by the seeds' artists and album artists (1.0), by `SimilarArtistIDs` of them (0.8, 10 artists), songs
  played together with the seeds (0.6–0.9, only with seeds, see below), with the
  seeds' genres (0.55), and a random fill (0.25); seeds and `Exclude` are never picked. With `Similar` the random fill
  comes only after every song of the other sources, whatever its score, to fill a mix that these leave short.
- **Next** continues a queue: a mix whose seeds are chosen from what happened to the queued songs, and which never picks a
  queued song. The seeds are the last 5 distinct songs, in queue order, among
  - the ones listened to (`model.Heard`), however far back;
  - the current one and later ones that the user queued (any origin but `auto`) and has not skipped (the rule of §5.16);
  - the ones whose `Listened` is unknown, unless their origin is `auto`: a queue restored from the server.
  A suggestion (`auto`) is a seed only once it was listened to. Missing songs and program episodes never are. Without seeds
  the mix goes by the user's top artists. With `SimilarTo` the seeds are that song and the last 2 of the above that follow it
  in the queue (its last place up to the current entry), and the mix is `Similar`. `NoInstrumentals` and `Minutes` apply to every
  source before its limit (`store.CandidateFilter`), like the exclusion of queued songs, so the answer has `Limit`
  songs while the library has them.
- **Played together** (`store.PlayedTogether`; the mixes of a day or week don't use it): computed on request from
  `play_history` and the playlists, nothing is stored. Only plays the user chose count, of the last two years: origin `user`,
  or unknown from another client than the web player. A web play of unknown origin (all of them before origins were
  recorded) may be a suggestion and does not count, as Rainy would learn its own order from it.
  An occasion is a stretch of 30 minutes before to 30 minutes after a play of the seed (its latest 100), overlapping ones
  joined; a song is played with the seed once per occasion, however often it repeats. A playlist of 2 to 500 songs
  holding both counts 2 × min(1, √(50 / its songs)) times, whoever owns it when it is public (≤ 300 playlists, the user's own first).
  Fewer than two times is a coincidence. From the times, those chance explains are taken off: the song's share of all the
  user's chosen plays × the plays in the seed's occasions; less than one left is nothing. Strength: what is left ÷ √(the
  seed's occasions and playlists × the song's plays and playlists), added up over the seeds, at most 1. The source weight is
  0.6 + 0.3 × min(2 × strength, 1). The seeds' artists and albums are left out and an artist has at most two songs, so albums
  played from start to end don't fill it.
- **Daily**: the local day of `loc`; the first request of a day makes the mix and stores it (`daily_mixes`), later requests
  (any device) return the stored ids as live tracks without missing ones; when fewer than half of the stored ids are still
  playable, the request makes the mix again and replaces it with `ReplaceDailyMix` (the first replacement wins, so every device
  gets the same one, with a new `createdAt`); mixes older than 30 days are pruned. Sources and
  quotas: artists similar to the user's top artists of 30 days (all time without plays then) — 9; favorites (starred or
  ≥ 2 plays) not played for 30 days — 8; never played tracks of the top genres of 90 days — 7; the top artists' tracks
  and starred tracks — 6; then the best of everything (including a random fill) up to 30. The sources are interleaved.
  A song the user's daily mix of one of the four local days before offered, played or not, scores 0.8, 0.6, 0.4 or 0.2
  less, from the day before to four days before (its latest day counts). That is a penalty like the one for a recent play
  and adds to it: quotas, the artist cap and the size stay, so a small library or source repeats songs, those offered
  longest ago first. Yesterday's 0.8 puts a song of the best source behind a random one but stays below the 1 of a recent
  play, so of the songs that repeat, those not heard come first. The mix a day's new one replaces does not count.
  `Service.KeepMixesInMemory` (demo mode, called by `app.New`) keeps daily and weekly mixes in memory with the same rules
  instead of `daily_mixes` and `weekly_mixes`; they are made again after a restart.
- **Weekly**: the local week of `loc`, Monday to Sunday, keyed by its Monday's date; made and stored on the first request
  of the week (`weekly_mixes`), returned and made again like the daily mix afterwards; mixes older than 12 weeks are pruned. Same sources
  as the daily mix with samples scaled to the size, in this order and with these quotas: never played tracks of the top
  genres — 16; similar artists — 14; favorites not played for 30 days — 12; the top artists' and starred tracks — 8; then
  the best of everything up to 50.
- **Picks** (home song shelves, at most 12 each, a song on one shelf only): `OnRepeat` — the tracks played at least twice
  in the last 30 days, most plays first, without missing ones; `Rediscover` — see **Rediscover**; `TryNew` — see
  **Try new**; `Quick` — a **Mix** without seeds that excludes the songs of the others. Every shelf but `OnRepeat`
  differs on every call; nothing is stored.
- **Rediscover**: from a sample of 300 favorites (starred or ≥ 2 plays) not played for 30 days, never tracks rated one
  star. Score: liking × time unheard × a random factor in [0.75, 1.25). Liking: 1 + 0.5 × min(ln(1 + plays), 3), + 1
  starred, + 0.5 × (rating − 3) when rated, at least 0.1. Time unheard: 0.5 + min(ln(1 + d / 30) / ln(1 + 365 / 30), 1)
  for d days since the last play. Picking and spreading follow **Scoring**, with at most two songs per artist.
- **Try new**: empty while `ListeningExposure.Plays` < 20. Otherwise from a sample of 360 never played tracks
  (`PlayedNever`), leaving out tracks rated one star and tracks with a disliked track artist (**Artist liking**). Novelty of an artist or genre heard
  p times, when the most heard one of its kind was heard top times: 1 − ln(1 + p) / ln(1 + top) (1 when never heard; for
  artists, top is the most heard track artist other than `[Unknown Artist]`). A
  track's novelty is 0.6 × the mean over its track artists (`[Unknown Artist]` ignored) + 0.4 × the mean over its genres;
  with only one side it is that side's and the score loses 0.25, and a track with neither is never picked, nor one below
  0.4. It aims at 0.75 as the most novel songs are often badly tagged rather than new to the user. Score: 1 − |novelty − 0.75| + the mean liking of its track artists − its skips + a random part in [0, 0.3); the best scores are taken with one song per artist (track
  artist, else album artist) and per album. Reason: the track's least played genre (`newGenre` when never played, else
  `rareGenre`, with its name) when it is at least as novel as the artists' mean, else `newArtist` when none of its artists
  was played, else `rareArtist`.

### 5.19 backup

`internal/backup` serves the maintenance CLI, the server's snapshot scheduler,
and the snapshots before migrations and library purges, and depends on `auth`, `db`, and `util`; it
does not start the application services.

```go
type File struct { Size int64; SHA256 string } // json size, sha256
type Manifest struct {
    Format int; CreatedAt int64; Version string; Migrations []string; Files map[string]File
} // json format, createdAt, version, migrations, files
func Create(ctx context.Context, dataDir, name, version string) (*Manifest, error)
func Verify(ctx context.Context, dataDir, name string) (*Manifest, error)

type ScheduleOptions struct { DataDir, Version string; Interval time.Duration; Keep int }
func Schedule(ctx context.Context, opt ScheduleOptions)
func RunDue(ctx context.Context, dataDir, version string, interval time.Duration, keep int, now time.Time) (name string, pruned int, err error)
func Prune(dataDir string, keep int) (int, error)
func BeforeMigrate(ctx context.Context, dataDir, version string, now time.Time) (name string, pruned int, err error)
func BeforePurge(ctx context.Context, dataDir, version string, now time.Time) (name string, err error)
```

Names match `[A-Za-z0-9][A-Za-z0-9._-]{0,63}`; Create rejects names that start
with `auto-` in any case, which are reserved for automatic snapshots: scheduled
ones named `auto-<UTC yyyymmdd-hhmmss>`, pre-migration ones named
`auto-pre-<NNNN>-<UTC yyyymmdd-hhmmss>`, and pre-purge ones named
`auto-pre-purge-<UTC yyyymmdd-hhmmss>`. Every path stays inside the
data directory through `SafeJoin` and `EnsureWithinRoot`; inputs are regular
files. Create exclusively makes `backups/<name>/` (0700), snapshots an existing
database using read-only-source `VACUUM INTO`, and copies its existing 32-byte
key. Output files use 0600; a changed or mismatched key fails the operation.
The format-1 manifest is written last after verification, and failures remove
only the newly created snapshot directory. Existing snapshots are not overwritten.

Verification checks sizes and SHA-256 hashes, SQLite integrity and foreign keys,
an applied migration chain that is a nonempty prefix of the embedded chain,
and decryption of nonempty stored passwords, scrobbling credentials and the
Last.fm secret. The manifest's migrations must equal the snapshot's migrations.
It rejects snapshot journals and never applies migrations or restores files.
Database files are capped at 16 GiB, manifests at 64 KiB, and CLI operations at
ten minutes with signal cancellation. Music, trash, caches and yt-dlp files
are outside the snapshot; see [backup and restore](../operations/database.md#backups).

`serve` runs Schedule until shutdown and waits for it before closing the
database. Interval 0 returns at once. The first check runs five minutes after
startup, past the startup scan, then every quarter interval clamped to one minute through one hour.
RunDue snapshots when no complete scheduled snapshot (one with a manifest) lies
within one interval of `now` in either direction, then calls Prune. A snapshot
from the future, left after the clock was set back, therefore holds scheduling
up for at most one interval. Prune keeps the newest `max(keep, 1)` complete
scheduled snapshots by timestamp and removes the other scheduled directories,
including ones without a manifest; it never reads or removes other names, and it
skips entries that are not plain directories. A failed check is logged and
retried at the next one.

`app.Migrate(ctx, cfg, d)` is the only production path to `db.Migrate`; both
`app.New` and the `rainy user` commands call it. With `cfg.BackupOnUpgrade` it
first calls BeforeMigrate, and a BeforeMigrate error stops it before any
migration runs. BeforeMigrate reads `schema_migrations` read-only. It returns
`""` without a snapshot when `rainy.db` or the table is missing, nothing is
applied, nothing is pending, or the applied chain is not a known prefix (Migrate
then reports that). Otherwise it creates `auto-pre-<number of the first pending
migration>-<now>` through the same checks as Create. It then keeps the newest
three complete pre-migration snapshots and removes the other pre-migration
directories; a pruning failure is only logged.

`POST /api/admin/libraries/{id}/purge` calls `App.BeforePurge`, which runs
BeforePurge, before it deletes anything (§7.7). BeforePurge creates
`auto-pre-purge-<now>` through the same checks as Create (when that name is
taken by a purge in the same second, the next free second, up to a minute
ahead), keeps the newest three
complete pre-purge snapshots and removes the other pre-purge directories (a
pruning failure is only logged). Purges take turns, so that one cannot remove
the unfinished snapshot of another. A failed snapshot returns an error, and the
library is not purged. The three automatic kinds never prune each other.

### 5.20 outbound

`internal/outbound` builds every outbound HTTP client and imports only the standard library.

```go
type Redirects struct { Max int; HTTPSOnly bool; NoDowngrade bool /*no plain http once a hop used https*/
    Allow func(target, first *url.URL) bool }                          // zero value: follow none
func (r Redirects) Check(req *http.Request, via []*http.Request) error // CheckRedirect; refuses userinfo and non-http(s)
func SameHost(target, first *url.URL) bool
type TransportOptions struct { DialTimeout, ResponseHeaderTimeout time.Duration
    DialContext func(ctx, network, addr string) (net.Conn, error); Proxy func(*http.Request) (*url.URL, error) }
func NewTransport(o TransportOptions) *http.Transport // defaults: 10 s dial, 30 s headers, 1 MiB headers, env proxy
type Options struct { Timeout time.Duration; Transport http.RoundTripper; Redirects Redirects }
func NewClient(o Options) *http.Client
func ReadAll(r io.Reader, limit int64) ([]byte, error) // ErrTooLarge past limit
var ErrRedirect, ErrTooLarge error
```
A client with the zero `Redirects` returns the 3xx response itself. A nil `Allow` accepts any host, so only a client
whose transport checks every hop leaves it out. `Timeout` covers the whole exchange with the body; 0 leaves it to the
request's context, for long downloads. A custom `DialContext` replaces the dialer together with `DialTimeout`.
Refused redirects name only the target host. A guard test fails on any other `http.Client` construction and on
`http.DefaultClient`, `http.DefaultTransport`, `http.Get`, `http.Head`, `http.Post`, or `http.PostForm` in
production code.

### 5.21 demo

`internal/demo` reads the music credits a demo server shows ([Music credits](../operations/configuration.md#music-credits)).

```go
const CreditsFile = "credits.json"
type Link struct { Name, URL string }    // json name, url; License uses the same shape
type License struct { Name, URL string } // URL may be ""
type Album struct { Title, Artist string; Year /*0 = unknown*/, Tracks /*0 = not given*/ int; License License; Sources []Link; Note string }
type Image struct { Subject, Author string; License License; Sources []Link; Note string }
type Credits struct { Changes string; Albums []Album; Images []Image } // json: lower camel case
func LoadCredits(dataDir string) (*Credits, error) // <dataDir>/credits.json, at most 1 MiB; a missing file is an error
func ParseCredits(b []byte) (*Credits, error)
```
Decoding refuses unknown fields, so that a misspelt one is not dropped unnoticed, and trailing data. Strings are
trimmed; `albums` is not empty; each album needs `title`, `artist` and `license.name`, each image `subject` and
`license.name`; `year` is 0 or four digits; names are at most 500 characters, notes 2000, `changes` 4000; at most 20
sources per entry and 5000 albums and images together. Every link is an absolute `http(s)` URL without userinfo, at most
2048 bytes (the web app renders them as links). Errors name the field (`albums[3].license.url: …`). Lists in the result
are never nil.

### 5.22 loudness

`internal/loudness` measures how loud a track's file is and where its sound starts, fades and ends, for players of files
without ReplayGain tags and for the smart crossfade (§9.4).

```go
const ReferenceLUFS = -18 // ReplayGain 2.0
var ErrUnavailable, ErrBusy error // no ffmpeg, a failed measurement or a read-only service; the slot stayed taken for 30 s
type Options struct { Store *store.Store; Transcoder *transcode.Service; ReadOnly bool /*demo mode: stored measurements only*/ }
func New(o Options) *Service
func (s *Service) CanMeasure() bool // ffmpeg is there and the service is not read-only
func (s *Service) Track(ctx context.Context, t *model.Track, abs string, sound bool) (model.Loudness, error) // missing file → fs.ErrNotExist
```
`Track` answers the stored measurement of the file version on disk (size and mtime), else measures it with
`transcode.Loudness` (at most 5 minutes, stopped with `ctx`) and stores it. One file is measured at a time. A failed or
timed-out measurement is not repeated for an hour while the file stays the same; a file that changes meanwhile is not
stored. Measurements older than migration 0025 lack the sound span. They are answered as they are, unless `sound` asks for
the span: then the file is measured again, and the stored measurement stands when that is not possible.

## 6. Subsonic / OpenSubsonic (`/rest`)

- Routes: `/rest/{method}` and `/rest/{method}.view`, GET, HEAD and POST (`application/x-www-form-urlencoded`,
  ≤ 4 MiB, merged with query; OpenSubsonic `formPost`). Unknown methods answer error 70 with HTTP 404,
  other HTTP methods error 0 with 405.
- Response: `f=xml` (default), `json`, `jsonp` (`callback`; plain JSON when it is not a script name of at most 128
  characters). Envelope attributes: `status`,
  `version="1.16.1"`, `type="rainy"`, `serverVersion=buildinfo.Version`, `openSubsonic=true`.
  XML namespace `http://subsonic.org/restapi`. Model response structs with both `xml` and `json` tags
  (scalars → XML attributes, lists → repeated elements and JSON arrays, text → JSON `value`). Empty optional fields are
  left out, but most OpenSubsonic fields (`bpm`, `sortName`, `genres`, …) are sent in JSON even when empty, as its
  specification asks. Failures are HTTP 200 with a failed envelope. The golden files in `internal/subsonic/testdata` pin the
  exact shapes.
- Parameters: a value that does not parse is error 0. Booleans are `true`/`1`/`yes`/`on` and `false`/`0`/`no`/`off`. A count
  above the maximum is lowered to it: `search2` and `search3` 10000 of each kind (default 20, large pages for a full
  synchronization), `getArtistInfo(2)` 100 artists, other lists 500.
- Auth: `u` + (`p` plain or `enc:<hex>`) | (`t`=md5(password+`s`), `s`) | `apiKey` (OpenSubsonic).
  For a user with two-factor sign-in on, `p` and `t` check the app password (§5.5) and the account password answers
  40. The account methods `createUser`, `updateUser`, `deleteUser` and `changePassword` need password
  authentication (`u` + `p`): signed in with `t`+`s` or `apiKey`, values clients put in stream URLs, they answer
  error 42, and signed in with the app password they answer error 50, as their changes are made in the web app.
  Every other method accepts every mechanism. A new password set through `updateUser` or `changePassword` signs the
  user out everywhere and revokes their API key and app password.
  Error codes: 0 generic, 10 missing parameter, 40 wrong credentials, 42 authentication mechanism not supported (the
  account methods), 43 multiple conflicting auth (`apiKey` with another credential, `p` with `t`), 44 invalid API key,
  50 not authorized, 70 not found; 41 is never returned. Failed authentications are rate limited: 20 failures within 10
  minutes per IP or per username lock that key for 5 minutes. `getOpenSubsonicExtensions` is public. The client name `c`
  (default `subsonic`, ≤ 128 bytes) names the player. Requests update the user's last-seen time at most once a minute.
  Each method is registered as a read (`rd`) or a write (`wr`, anything that changes state). In demo mode a write
  answers error 50 before authentication, `u=demo` (any case) signs in as `Auth.DemoUser` with any password or token,
  other usernames answer 40 and `apiKey` answers 44, `download` is refused, last-seen is not recorded, and user
  responses leave out `email`.
- IDs: same ids as the native API. Folder browsing is **simulated**: `getIndexes` lists album artists
  (grouped `A`–`Z`, then `#`; empty with `ifModifiedSince` when no artist changed and no library was scanned since),
  `getMusicDirectory(artistId)` → albums as directories, `getMusicDirectory(albumId)` → songs.
  `getMusicFolders` → the libraries the user may read.
- Implemented: `ping getLicense getOpenSubsonicExtensions tokenInfo getScanStatus startScan getMusicFolders getIndexes
  getMusicDirectory getGenres getArtists getArtist getAlbum getSong getArtistInfo getArtistInfo2 getAlbumInfo
  getAlbumInfo2 getSimilarSongs getSimilarSongs2 getTopSongs getAlbumList getAlbumList2 getRandomSongs getSongsByGenre
  getNowPlaying getStarred getStarred2 search search2 search3 getPlaylists getPlaylist createPlaylist
  updatePlaylist deletePlaylist stream download getCoverArt getLyrics getLyricsBySongId getAvatar star
  unstar setRating scrobble getBookmarks createBookmark deleteBookmark getPlayQueue savePlayQueue
  getPlayQueueByIndex savePlayQueueByIndex getUser getUsers createUser updateUser deleteUser changePassword
  getInternetRadioStations createInternetRadioStation updateInternetRadioStation deleteInternetRadioStation`.
  Stubs: `getPodcasts`, `getNewestPodcasts`, `getShares`, `getChatMessages` and `getVideos` return empty lists;
  `getPodcastEpisode` and `getVideoInfo` answer error 70; podcast, share and chat mutations and `jukeboxControl` answer
  error 0 "… is not supported by this server".
- Permissions: `startScan`, radio station writes, `getUsers` and changes to other users are admin-only (`getUser`
  and `changePassword` work on your own account); admins may pass another `username` to `getPlaylists` for that user's own playlists,
  private ones included; a `username` matches whatever its case, as at sign-in; only the owner or an admin modifies a playlist (error 50, or 70 when it is not visible to the
  caller). `download` needs download permission (admin or `canDownload`) while
  `settings.enableDownloads` is on, which applies to everyone, administrators included (`User.MayDownload`, §7.5);
  the `downloadRole` of `getUser(s)` reports that same decision for the user. While `settings.enableDownloads` is off
  that is `false` for everyone, so `updateUser` can grant `canDownload` but ignores `downloadRole=false`.
  `uploadRole` and `coverArtRole` of `getUser(s)` both report whether the user manages the library (admin or
  `canManage`). In `createUser` and `updateUser` only `uploadRole` sets `canManage`; `coverArtRole` is ignored, because
  managers also change files and read every library. `settingsRole`, `playlistRole` and `streamRole` are always true, the
  roles not named here (except `adminRole`) false. `createUser` grants downloads unless `downloadRole=false`.
  `updateUser` checks every value before it changes anything. Admins cannot take their own admin role away or delete
  themselves, and one administrator always remains (error 0).
- `startScan` starts a quick scan of every library (`fullScan=true`: a full one) and answers the scan status, also while a
  scan runs. `count` is the number of files seen so far during a scan, else of the songs the user may read.
- Library access: a user limited to some libraries or folders (§5.4 library scope) sees only them through every
  method: ids of unreadable items and `musicFolderId` values of other libraries answer error 70 (`getCoverArt` answers
  its placeholder). `getUser(s)` `folder` and `getMusicFolders` list the libraries readable at least in part. `createUser`
  and `updateUser` accept repeated `musicFolderId`: naming every library grants all libraries (including later ones),
  a subset limits the user to those whole libraries. `updateUser` with exactly the `folder` list `getUser` reports
  keeps a user's folder grants. Administrators and managers read every library.
- OpenSubsonic extensions advertised: `apiKeyAuthentication`, `formPost`, `indexBasedQueue`, `songLyrics` (versions 1
  and 2), `transcodeOffset`.
- `getLyricsBySongId` answers as version 1 unless `enhanced=true`, which adds `kind: "main"`, a `cueLine` for each line
  with timed words (§5.10 `Line.Words`), and that line's `end`. `byteStart` and `byteEnd` (inclusive) are UTF-8 offsets
  in the cue line's `value`. When the end of a line's last word is unknown, the line, its cue line and all its cues go
  without `end`. A paired translation stays a line of the same entry: nothing in the file tells it from a romanization.
  `agents` is not sent. Times include the file's `[offset:]` (§5.10), and `lang` is `xxx` when unknown.
- `getLyrics` finds a song by its exact title and artist or album artist (any case), one with lyrics first, and answers its
  lines as text; without a match `lyrics` is empty. Both methods follow `settings.lyricsPriority`; lyrics that cannot be
  read count as none.
- `search3` with `query=""` (or `""` quoted) returns everything, paged — required by Symfonium & co.
  Quotes around a query and a trailing `*` (Lucene syntax some clients send) are ignored. `search` joins `any`, `artist`,
  `album` and `title` into one query for songs and ignores `newerThan`.
- `getAlbumList2` types: random, newest, highest, frequent, recent, alphabeticalByName,
  alphabeticalByArtist, starred, byYear (fromYear>toYear → the same range, descending; 0 works as either
  bound), byGenre. `highest` lists only albums the user rated, `frequent` and `recent` only played ones.
- Program episodes and shows (§5.4 program folders) are left out of `getRandomSongs`, every `getAlbumList(2)` type,
  `getSimilarSongs(2)` and `getTopSongs`; search, starred items, folder browsing, playlists, bookmarks and lookups by
  id include them.
- `getSimilarSongs(2)`, `getTopSongs` and `getArtistInfo(2)` are computed from the local library (similar artists via
  `store.SimilarArtistIDs` and `SimilarArtists`); nothing is fetched from other services. `getArtistInfo(2)` and
  `getSimilarSongs(2)` take an artist, album or song id, `getAlbumInfo(2)` an album or song id. Similar songs are random
  songs by that artist and up to 10 similar ones; top songs are ordered by the plays of all users. An artist without albums of
  their own lists the albums they appear on (`getArtist`, artist directories). An artist id or name (`getTopSongs`) of a
  merged alias (`artist_aliases`) answers for the artist it is merged into. `getAvatar` answers error 70, so clients
  show a picture of their own.
- `stream`: `maxBitRate`, `format` (`raw` = original), `timeOffset`, `estimateContentLength`; raw files via
  `http.ServeContent` (Range support). Transcoding via `transcode.Decide`/`Stream`. With ffmpeg available, ape, wma,
  dsf, dff, wv, mpc and tta files are transcoded to the default format unless `format=raw`, and their songs carry
  `transcodedContentType` / `transcodedSuffix`. Only a transcode starts at `timeOffset`: an offset above 0 transcodes
  a file that would otherwise be sent as it is, in the requested format (the default format when none or an unknown
  one is named) at the file's bit rate (at least the default bit rate, at most `maxBitRate`); `format=raw` sends the
  original from the start. Without ffmpeg every request gets the original file. With `estimateContentLength=true` a
  transcode declares bit rate × remaining duration plus 2 % and 16 KiB as its length and always sends that many bytes: a
  shorter output is padded with zeros, which decoders ignore, and a longer one is cut, which costs the tail of the song.
  A transcode that fails before its first byte answers an error; later the stream just ends.
- `getCoverArt` takes a cover-art id (§5.3) or the bare id of an album, song, artist or playlist. `size` is snapped up to
  64/128/256/384/512/768/1024/2048 (0 = original), so that odd sizes cannot flood the artwork cache. Without art, or when the
  image cannot be read, it answers a placeholder, so that clients always have a picture; another user's private playlist
  is error 70.
- `download` sends the original file of a song, or an uncompressed zip of an album's or playlist's songs (at most
  500 songs and 4 GiB; larger answer error 0). Zip entry names are unique, compared case-insensitively: a clash gets
  ` (2)`, ` (3)`, … before the extension. Songs of a playlist are numbered (`001 - …`), those of an album with several discs
  are in `Disc N/` folders, and a song whose file cannot be opened is left out. `stream` answers error 0 when every
  transcoding slot stays taken for 5 s (§5.10).
- `getPlayQueueByIndex` / `savePlayQueueByIndex` use `play_queues.current_index`, shared with the web player. A client saves
  at most 5000 songs (error 0). Unknown and missing songs are left out of the answers, and `currentIndex` counts without
  them; when the current song is gone, the first remaining one, from its start, takes its place, so `current` is always
  among the entries. `savePlayQueue` without `current` takes the first song, and saving no ids empties the queue;
  `savePlayQueueByIndex` answers error 10 when `currentIndex` is not a position in the ids.
- `scrobble`: `submission=false` → now playing, the last `id` (+ `scrobble.NowPlaying`); `true` → `scrobble.Played`
  (`store.RecordPlay` plus the Last.fm / ListenBrainz queue, §5.16; at most 1000 ids per submission, enough for an
  offline backlog without keeping other writes waiting). Each `time` (ms) pairs with the `id` at its position; a blank
  or missing `time` means now and a future one is clamped to now. A song counts once per user and `time`: a client
  that sends a submission again gets ok, and nothing is added. Every `time` is checked before anything is recorded,
  so an invalid one fails the whole submission with error 0. Songs that are unknown, purged or outside the user's
  libraries are skipped and logged, the others are recorded and the answer is ok, so an offline backlog that names a
  deleted song is not failed and re-sent with its other plays counted again. A database error stops the submission; the
  plays recorded before it stay. `submission=false` with an unknown song answers error 70. `star`/`unstar` take at most
  500 ids: `id` is a song, album or artist, `albumId` and `artistId` name the type, and an unknown one is error 70;
  `star`/`unstar` of songs → `scrobble.Loved`. `setRating` rates the same items 1–5, 0 removes the rating.
  `createPlaylist` with `playlistId` replaces the songs of that playlist, and its name when one is given;
  `updatePlaylist` changes the metadata, removes `songIndexToRemove` (positions in the list before the call), then
  appends `songIdToAdd`. A playlist holds at most 10000 songs (`store.MaxPlaylistTracks`, shared with `/api`);
  `createPlaylist` / `updatePlaylist` names are at most 200 characters and comments 2000.
- Song (`Child`) fields: id, parent (albumId), isDir=false, title, album, artist, track, year, genre,
  coverArt, size, contentType, suffix, transcodedContentType/transcodedSuffix when relevant, duration,
  bitRate, bitDepth, samplingRate, channelCount, path, playCount, played, discNumber, created, albumId,
  artistId, type="music", mediaType="song", starred, userRating, bpm, comment, sortName, musicBrainzId,
  genres[{name}], artists[{id,name}] (every artist, `Track.Artists`), displayArtist (the joined `artist`),
  albumArtists[{id,name}] (`Track.AlbumArtists`), displayAlbumArtist,
  displayComposer, replayGain{trackGain,albumGain,trackPeak,albumPeak} (the tags; without a gain tag, the stored
  measured loudness as trackGain and trackPeak, §5.22).
- Album (`AlbumID3`) `releaseDate{year,month,day}` holds the known parts of `Album.ReleaseDate`, or the year alone
  when the album has no release date; it is left out when the year is unknown too. `discTitles` holds the disc subtitles
  of the songs, in `getAlbum` only.
- Radio station addresses are absolute `http(s)` URLs.

## 7. Native API (`/api`) — JSON contract

- Auth: session cookie `rainy_session` (set by login/setup) or `Authorization: Bearer <session token or API key>`. A request
  with a `Bearer` header uses only that token: an invalid one is an unauthenticated request (`401` on protected endpoints),
  also when a valid cookie comes with it, and signing out, ending other sessions and re-checking an event stream act on the
  session of the token. Another scheme, such as the `Basic` header a reverse proxy may pass on, is ignored.
  `SameSite=Lax` cookie; all state-changing endpoints are non-GET and refuse
  cross-origin requests ([Secure development](../development/security.md#authentication-and-authorization)).
- JSON responses are `Cache-Control: no-store`.
- Errors: HTTP status + `{"error":{"code":"<code>","message":"<human text>"}}`, codes:
  `bad_request 400, unauthorized 401, forbidden 403, not_found 404, method_not_allowed 405, conflict 409,
  outdated 409, demo_read_only 403, readonly 409, rate_limited 429, internal 500, not_implemented 501, unavailable 503,
  totp_required 401, totp_invalid 401 at sign-in and 400 elsewhere, setup_code_invalid 401`.
  Every `429` has `Retry-After` in whole seconds, rounded up and at least 1: the longest remaining lock that applies, or 1
  when only attempts in flight fill the limit (`writeErr` sets it from `Error.RetryAfter` or `auth.RetryError`).
  In demo mode `demoReadOnly` (`internal/api/demo.go`) answers `403 demo_read_only` before routing for every method
  but GET, HEAD and OPTIONS, except the read-only POSTs `/recommend/next`, `/playlists/import/preview` (both with and
  without `/v1`), `/recommend/mix`, `/manage/rename/preview` and `/admin/settings/{rename,split}-preview`, and for the outbound GETs `/manage/metadata/{search,lyrics,cover}` and
  `/manage/online/{search,cover}`; `/admin/system`, `/admin/libraries`, `/admin/users`, `/admin/sources`,
  `/admin/scrobbling` and `/admin/scan` leave out host paths, email addresses, source links, the Last.fm API key and
  the scan's `lastError` (`errors` still counts it, and `failures` keeps its library-relative entries), and `writable` of a
  library is always false there, since testing it writes a file. A body over its limit is
  `413` with code `bad_request`; a cancelled request is `503 unavailable`. `bad_request` and `conflict` messages
  say what went wrong or what to do (the web UI shows them as they are); `internal` messages are fixed. Per-item,
  staged-item and job errors (`ItemError.error`, `StagedItem.error`, `StagedError.error`, `DownloadJob.error`) never
  carry host paths or raw filesystem errors: those become fixed messages and are logged in full.
- JSON bodies: at most 1 MiB unless an endpoint says otherwise; an empty body counts as `{}`.
- Paths: `/api/v1` (§7.1–§7.5, §7.8, §7.9) serves every client and only grows
  ([Compatibility](native-api.md#compatibility)). `/api/manage` (§7.6) and `/api/admin` (§7.7) serve the web app of the
  same version and may change with every release. `/api/health` answers monitoring. The v1 endpoints also answer without
  `/v1`, more leniently (§7.10).
- Values: v1 refuses what it would have to guess. A parameter or field of the endpoint with a value of another type,
  outside its range or not among its values is `400 bad_request`, with a message that says what is allowed, and nothing is
  read or changed. Numbers are whole unless noted. `limit` starts at 1 and is refused above the endpoint's maximum;
  `offset` starts at 0, `libraryId` at 1, and years go from 1 to 9999. `tz` is a name of the IANA time zone database.
  `order` and `format` ignore case; `sort`, `programs` and `missing` do not. A malformed query string and a parameter given
  twice (except a list) are `400` as well. An empty parameter and a JSON `null` count as not given. Names that the
  endpoint does not know are ignored, so a newer client gets an answer from an older server. An id, genre or folder that
  the library does not have is no error: the list is empty.
- Lists: `?offset=0&limit=50&sort=<field>&order=asc|desc` → `{"items":[...],"total":N}` (`Page<T>`).
  limit default 50, max 1000. The `sort` fields of each list are the `Sort` values of its query in §5.4. With `sort=random` (albums, artists, tracks), `seed=<integer from 1 to 4294967295>` fixes
  the order, so the pages of one seed hold every item once; without it each request draws its own order, whose pages
  overlap. Any other `seed` is `400 bad_request`.
- Booleans in query strings: `1|true|yes|on` and `0|false|no|off`. Lists in query strings are comma-separated, repeated, or both.
- Creating endpoints answer `201` (setup, playlists, radio stations, admin users, libraries, sources); work started
  in the background answers `202`.

### 7.1 Auth & me
| Method | Path | Body | Response |
|---|---|---|---|
| GET | `/api/v1/auth/status` (public) | | `{initialized:boolean, user:User|null, serverId:string, version:string, apiRevision:number, demo:boolean, mayDownload:boolean, transcodeFormats:string[], loudness:boolean}` (`serverId`: the same at every address of this server, [Compatibility](native-api.md#compatibility); `apiRevision`: what v1 can do, [Compatibility](native-api.md#compatibility); `transcodeFormats`: the `format` values this server can convert to, `[]` without ffmpeg; `loudness`: files are measured on request, false without ffmpeg and in demo mode, where only stored measurements are answered (§5.22); both `[]` and false without a user; `demo`: RAINY_MODE=demo; `mayDownload`: §7.5 downloads are served to this user now, false without a user; the web app shows download actions only then, while `user.canDownload` is the stored role) |
| GET | `/api/v1/demo` | | `DemoInfo` `{contact, credits}` (`RAINY_DEMO_CONTACT`, `App.DemoCredits`); `404 not_found` unless RAINY_MODE=demo |
| POST | `/api/v1/auth/setup` (public, only when 0 users) | `{username,password,setupCode}` | 201 `User` (+cookie) — creates admin and ends the setup code, deleting its file (App.EndSetup, §5.12); 400 invalid username or password (checked first, so it spends no attempt); 403 once set up; 401 `setup_code_invalid` for a missing or wrong code; 429 `rate_limited` after too many wrong codes from the client IP |
| POST | `/api/v1/auth/login` (public) | `{username,password,code?}` | `User` (+cookie); 401 wrong credentials, 429 locked (§5.5). `code` is ignored without two-factor sign-in; with it on: 401 `totp_required` for a correct password without `code`, 401 `totp_invalid` for a wrong or reused code, 429 `rate_limited` while the user's wrong-code budget is spent (§5.5) |
| POST | `/api/v1/auth/token` (public) | `{username,password,code?,device}` | 201 `TokenSignIn` `{token, expiresAt, user}`: sign-in for apps, which send the token as `Authorization: Bearer`. It never sets a cookie; the web sign-in and setup return only the cookie, never the token. `device` is the name shown in the device list: 1–100 characters after trimming, no control characters, else 400 before a sign-in attempt is spent. Everything else, errors and limits included, is `/api/v1/auth/login`, whose limit it shares |
| POST | `/api/v1/auth/logout` (public, so an expired session can clear its cookie) | | 204; ends the session the request uses (§7) and clears the cookie unless the request has a `Bearer` header |
| GET | `/api/v1/me` | | `User` |
| PUT | `/api/v1/me` | `{displayName? (≤ 100), email? (≤ 254, valid address)}` | `User`, read after the save. Only the given fields are written (`SetUserProfile`, under `App.UsersMu`), so a save never changes the user's roles or library access, even one an administrator changed meanwhile |
| PUT | `/api/v1/me/password` | `{currentPassword,newPassword}` | 204 (ends the user's other sessions and revokes the API key and the app password); 403 wrong current password (not 401, so the client stays signed in), 429 after too many wrong passwords |
| GET | `/api/v1/me/preferences` | | `Preferences`: what the user wants left out of queues, which clients see to, and of recommendations (§5.18), on every device; the defaults with `updatedAt` 0 until the user saves one |
| PUT | `/api/v1/me/preferences` | `{skipLongTracks?, longTrackMinutes? (1–600), skipInstrumentals?}` | `Preferences`, as stored. Only the given fields change; 400 for minutes out of range |
| GET | `/api/v1/me/sessions` | | `SessionInfo[]`: the user's signed-in devices, last used first, without expired ones; `[]` in demo mode. `name` and `id`: §5.5; `ip` is the address at sign-in; `current` marks the session of the request, none with an API key |
| DELETE | `/api/v1/me/sessions` | | 204: ends every session but the current one; all of them with an API key |
| DELETE | `/api/v1/me/sessions/{id}` | | 204; 404 for an unknown, ended or expired session and for another user's. Ending the current one is signing out: it clears the cookie unless the request has a `Bearer` header |
| POST | `/api/v1/me/apikey` | | `{apiKey:string}` (shown once) |
| DELETE | `/api/v1/me/apikey` | | 204 |
| POST | `/api/v1/me/totp/setup` | | `TotpSetup` (a new secret held 10 min, replacing an open setup; no other response carries it); 409 while two-factor sign-in is on |
| DELETE | `/api/v1/me/totp/setup` | | 204 (ends the open setup) |
| PUT | `/api/v1/me/totp` | `{password,code}` | `{appPassword}` (shown once): turns two-factor sign-in on with the open setup and ends the user's other sessions; 403 wrong password, 400 `totp_invalid`, 409 no open setup (expired, or ended after 5 wrong codes), 429 after too many wrong attempts |
| DELETE | `/api/v1/me/totp` | `{password,code}` | `User`: turns it off and removes the app password; 403, 400 `totp_invalid`, 409 when off, 429 as above or while the wrong-code budget is spent (§5.5) |
| POST | `/api/v1/me/app-password` | | `{appPassword}` (shown once; the old one stops working); 409 while two-factor sign-in is off |

### 7.2 Library
| Method | Path | Query | Response |
|---|---|---|---|
| GET | `/api/v1/home` | `reshuffle` | `Home` |
| GET | `/api/v1/albums` | `q, sort, seed, order, offset, limit, artistId, genre, fromYear, toYear, starred, libraryId, programs(include|only)` | `Page<Album>` |
| GET | `/api/v1/albums/{id}` | | `AlbumDetail` (`Album & {tracks: Track[], discs: number[], discArt: DiscArt[], coverIsDisc: boolean, episodesByDate: boolean, bookmarks: Bookmark[]}`): `tracks` in album order, those of a program show in playing order (`store.OrderEpisodes`, §5.4), `episodesByDate` when that is by date (false for other albums), `bookmarks` this user's bookmarks of a show's episodes (as `/api/v1/bookmarks`, unordered; `[]` for other albums), `discArt` by disc number (`{disc, coverArt}`, a `dc-` cover-art id), `coverIsDisc` when the album has no folder image or embedded picture, so its cover is its lowest disc's art |
| GET | `/api/v1/artists` | `q, sort, seed, order, offset, limit, all (include non-album artists), starred, libraryId, programs(include)` | `Page<Artist>` |
| GET | `/api/v1/artists/index` | `q, order, all, starred, libraryId, programs(include)` (as `/api/v1/artists`) | `ArtistLetter[]`: the letters of `/api/v1/artists?sort=name` with the same filters, in list order, each with its count and the offset of its first artist (`ArtistIndex`) |
| GET | `/api/v1/artists/{id}` | | `ArtistDetail` (`Artist & {albums: Album[], appearsOn: Album[], programs: Album[], topTracks: Track[]}`; albums, appears-on and top tracks leave program shows and episodes out, `topTracks` holds up to 10 songs, the ones this user played most first, then random others; `programs` lists the artist's shows, most recent first, then the shows it appears in, so the page of an artist with nothing else is not empty; `albumCount` and `songCount` count music only, `ArtistMusicCounts`; `members: ArtistMember[]` lists a group's members in the manager's order and `memberOf: ArtistMember[]` the groups the artist is a member of, by name, `ArtistMembers`; `names: ArtistAliases | null` the artist's names when other names are merged into it (an alias id answers with that artist); `groupAlbums: Album[]` the albums of those groups that are in neither `albums` nor `appearsOn`, newest first, `GroupAlbums`) |
| GET | `/api/v1/artists/{id}/similar` | `limit=12` (1–50) | `Artist[]`: the artists sharing genres with this one (`store.SimilarArtists`, §5.18), best first; empty without any. A request of its own, so the artist page does not wait for it |
| GET | `/api/v1/tracks` | `q, sort, seed, order, offset, limit, albumId, artistId, genre, starred, fromYear, toYear, libraryId, dir, dirPrefix, missing(include|only), ids(comma), programs(include|only)` | `Page<Track>` |
| GET | `/api/v1/tracks/{id}` | | `Track` |
| GET | `/api/v1/tracks/{id}/segments` | | `TrackSegment[]` (the songs inside a readable track's file, from its `.cue` sheet; `[]` without one) |
| GET | `/api/v1/genres` | | `Genre[]` |
| GET | `/api/v1/years` | | `Year[]` (`{year, songCount, albumCount}`): the years from 1900 to 2099 that `fromYear` / `toYear` find songs or albums of, newest first; program episodes and shows count, either count may be 0 (`store.ListYears`, §5.4) |
| GET | `/api/v1/search` | `q, artists=6, albums=12, tracks=30 (each 0–500), libraryId` | `SearchResult` (empty lists for a blank `q`) |
| GET | `/api/v1/starred` | | `{artists: Artist[], albums: Album[], tracks: Track[]}` |
| GET | `/api/v1/random` | `size=50 (1–500), genre, fromYear, toYear` | `Track[]` |
| GET | `/api/v1/recent-tracks` | `limit=50 (1–500)` | `Track[]` (this user's play history, newest first, distinct) |
| GET | `/api/v1/programs` | | `ProgramShow[]`: readable program shows with this user's progress, most recent activity first |
| GET | `/api/v1/bookmarks` | `trackIds?` (comma, ≤ 1000) | `Bookmark[]`: this user's bookmarks of those readable tracks, unordered; without `trackIds` those of every readable track, the latest change first (`store.ReadableBookmarks`) |
| PUT | `/api/v1/bookmarks/{trackId}` | body `{positionMs ≥ 0, ageMs ≥ 0}` | `Bookmark` (keeps the comment); 404 for a track the user cannot read; 409 `outdated` when a later position or deletion is stored (§7.4) |
| DELETE | `/api/v1/bookmarks/{trackId}` | `ageMs` (≥ 0) | 204, also when there is none; 404 for a track the user cannot read; 409 `outdated` when a later position or deletion is stored (§7.4) |

`Home` = `{recentlyAdded: Album[12], recentlyPlayed: Album[12], random: Album[12], stats: {tracks,albums,artists}}`; program shows and episodes stay out of the shelves and totals. `recentlyAdded` holds the newest albums whose `createdAt` lies within the last 14 days (none when nothing was added in that time); `stats.albums` counts every album. `random` (Discover) is a random pick the server keeps in memory per user for an hour (`discoverTTL`) and reads again on each request, so stars and names are current; it picks again when the hour is up, with `reshuffle=1`, when an album of the pick is gone or no longer readable, when a pick shorter than 12 no longer covers every album, and after a restart.
Tracks in `/api/v1/tracks` include missing ones only when requested with `missing`, which is `403` for a listener who is
no manager. `ids` takes at most 1000 ids; without `sort` the result keeps their order.

Program episodes and shows (`program: true`, §5.4) are left out of the home shelves and totals, `/api/v1/random`, an
artist's albums and top songs, recommendations (§7.9), and `/api/v1/albums`, `/api/v1/artists` and `/api/v1/tracks`
unless the request asks with `programs=include` (or `only`, for albums and tracks) or narrows the list: `ids`,
`albumId`, `dir`, `dirPrefix` or `starred` include them. A given `programs` decides also for a narrowed or random list.
Bookmarks are shared with Subsonic `getBookmarks`.

### 7.3 Annotations
| Method | Path | Body | Response |
|---|---|---|---|
| POST | `/api/v1/star` | `{type:'track'|'album'|'artist', ids:string[], starred:boolean, ageMs ≥ 0}` | 204; 409 `outdated` when the star of one of the items was changed later (§7.4) |
| POST | `/api/v1/rating` | `{type, id, rating:0-5, ageMs ≥ 0}` | 204; 409 `outdated` when the rating was changed later (§7.4) |
| POST | `/api/v1/plays` | `{player: string (1–64 bytes), plays: PlayReport[] (1–100)}` | `PlayResults`, in the order of `plays`: what each was, `played`, `skipped`, `none`, or `notFound` for a song that is gone or outside the user's libraries (`scrobble.Report`, §5.16). A player gives every play an `id` (1–64 characters) of its own and may report it again, with the same `id`, when it gets no answer or the song went on. `startedAt` 0 or in the future = now; `end` absent = it goes on or nobody knows; 400, with nothing recorded, for a missing or negative `listened`, a negative `startedAt`, a missing `trackId` or `id`, and unknown `end` or `origin` values |
| POST | `/api/v1/now-playing` | `{trackId, player: string (1–64 bytes)}` | 204 (now playing + `scrobble.NowPlaying`; 404 unknown track) |

Star and rating requests need every field, so one without `starred` or `rating` is `400` instead of taking a star or a
rating away, and answer `404` for an unknown item id. A refused request leaves annotations unchanged, those of the other
`ids` included: a client that sends changes late sends one per item, or repeats them one by one after `outdated`.
`starredAt` is when the star was set, not when the request arrived, and starring again keeps it.

### 7.4 Playlists & queue & radio
| Method | Path | Body | Response |
|---|---|---|---|
| GET | `/api/v1/playlists` | | `Playlist[]` (own + public) |
| POST | `/api/v1/playlists` | `{name (≤ 200), comment? (≤ 2000), public?, trackIds? (≤ 10000)}` | 201 `SavedPlaylist` (`Playlist & {version: string}`) |
| POST | `/api/v1/playlists/import/preview` | `{text, baseDir?, libraryId?}` | `PlaylistImportPreview`; reads the index without creating a playlist |
| GET | `/api/v1/playlists/{id}/export` | | UTF-8 M3U8 attachment; same visibility as the playlist |
| GET | `/api/v1/playlists/{id}` | | `PlaylistDetail` (`SavedPlaylist & {tracks: Track[], readonly: boolean}`) |
| PUT | `/api/v1/playlists/{id}` | `{name?, comment?, public?}` (a field left out keeps what is stored) | `SavedPlaylist` |
| DELETE | `/api/v1/playlists/{id}` | | 204 |
| POST | `/api/v1/playlists/{id}/tracks` | `{trackIds}` (append) | `SavedPlaylist`; `400` when the playlist would exceed 10000 entries (`store.MaxPlaylistTracks`; create and replace too, except a replace that does not grow a larger playlist) |
| PUT | `/api/v1/playlists/{id}/tracks` | `{trackIds, ifVersion}` (replace the visible order, `store.SetPlaylistTracks`) | `SavedPlaylist`; 409 `outdated` when the version differs |
| DELETE | `/api/v1/playlists/{id}/tracks` | `{positions:number[], ifVersion}` (indexes into the visible list) | `SavedPlaylist`; 409 `outdated` when the version differs, else 400 for a position that the list does not have |
| GET | `/api/v1/queue` | | `{trackIds, segments, currentId, currentIndex, positionMs, changedBy, updatedAt, tracks: Track[]}` (`tracks` without missing ones; `segments` and `currentIndex` index the unfiltered `trackIds`, −1 when absent; `positionMs` is the position in the current track's file, also when it plays a segment) |
| PUT | `/api/v1/queue` | `{trackIds (≤ 10000), currentId, positionMs (≥ 0), currentIndex?, segments?, ageMs (≥ 0), player? (≤ 64 bytes)}` (`currentIndex` picks which copy of a song queued twice is current, −1 = none, else an index into `trackIds`; `segments` holds one segment position per id, 0 = the whole track, else `400`; `positionMs` is a position in the file, so Subsonic clients resume the right place; `player` names the device or app for `changedBy`, `web` when it is left out or blank; `currentId` `""` = no current song) | `{updatedAt}`: the time stored with this queue, which `GET /api/v1/queue` shows until another change is stored, so a device recognizes its own queue; 409 `outdated` when a later change is stored |
| GET | `/api/v1/radios` | | `RadioStation[]` |
| POST/PUT/DELETE | `/api/v1/radios`, `/api/v1/radios/{id}` (admin) | `{name (≤ 200), streamUrl, homepageUrl?}` (absolute `http(s)` links, ≤ 2048 bytes) | 201 / 200 `RadioStation`, 204 |

Only the owner (or an admin) may modify a playlist; others get 403. Someone else's private playlist, its cover included, is 404 for
everyone but an admin.

Writes to the queue and to the songs of a playlist need every field shown without `?`. A list that is left out is `400` and
changes nothing; `[]` empties the queue or the playlist.

**The last change wins** for the queue, for each bookmark, and for the star and the rating of each item, which count
apart. `ageMs` tells how many milliseconds before the request the user made the change (played, moved, edited the
queue), so that a client which was offline or in the background does not overwrite what another did since; the server's
clock decides, and the clocks of the clients play no part. The change is dated `ageMs` before the request arrived, which
is also the stored `updatedAt` or `starredAt`. When something later is stored, the request is answered `409 outdated`
and changes nothing; a change of the same time or later is stored. For a bookmark the latest deletion counts too, also
one made while there was none, and so does a star or a rating taken away. `ageMs` 0 means just now and is always stored,
as is every Subsonic write. A stored time in the future (the server's clock was set back) counts as now. A negative or
fractional `ageMs` is `400`. A client works out `ageMs` when it sends, so a retry reports the same moment.

**Playlist versions**: `version` is an opaque string for the tracks a user sees in a playlist and their order. Another
order, an added or removed song, and a file that goes missing or comes back change it; the name, comment and visibility
do not. `GET /api/v1/playlists/{id}` and every write that answers with the playlist carry it, the list of playlists does
not. A write with `ifVersion` is refused with `409 outdated`, and changes nothing, unless the playlist still has that
version, so positions never hit another song and a new order never drops one added since. An empty `ifVersion` is no
list's version. After a replace or removal, the answered `version` belongs to the list the client made. An
answer to an append or to new details may include changes that the client has not seen, so its `version` must not be
paired with an older list. An `outdated` answer does not carry the latest content; the client reads it again.

Playlist files contain at most 10,000 entries and 512 KiB of UTF-8 text. Import accepts
M3U/M3U8, a BOM, CRLF, comments, and either path separator. Paths are library-relative,
case-sensitive exact matches against non-missing indexed tracks, with an optional
library-relative `baseDir` for a playlist stored in a subfolder. URLs (`scheme:/…`),
drive letters, absolute paths, parent traversal and control characters are invalid
entries; any other colon is part of a file name (`Re:ZERO/01.flac`). Importing never reads
media or sends network requests. Omitted `libraryId` (or 0) searches every library;
an unknown nonzero library is an error. Entries retain file line numbers, order and
duplicates and report `matched`, `missing`, `ambiguous`, or `invalid`, with an empty
`trackId` unless matched. The preview includes library ids and names, never host paths.
The web app requires a fresh preview and explicit acknowledgement of skipped entries
before creating a private playlist through the existing create endpoint.

Export includes playable entries in order, with duplicates, `#EXTINF` metadata and
`./`-prefixed library-relative paths. A `#RAINY-TRACK:<id>` comment disambiguates a
path across libraries when that id still has the same path within the selected scope;
otherwise import matches by path. Other players ignore the comment. Export contains
no audio, stream URLs or credentials and requires playlist visibility, not the audio
download permission. Paths that cannot be represented safely in M3U cause an error.

### 7.5 Media
| Method | Path | Query | Response |
|---|---|---|---|
| GET, HEAD | `/api/v1/stream/{trackId}` | `format=raw|mp3|opus|aac, bitrate` (32–320, a ceiling; Opus stops at 256)`, offset` (seconds, may have decimals) | audio. raw → `http.ServeContent` (Range); transcode → chunked with `X-Content-Duration`; `503` with `Retry-After` when `transcode.ErrBusy`; `503 unavailable` when the asked `format` needs a transcode and there is no ffmpeg |
| GET, HEAD | `/api/v1/download/{trackId}` | | file (attachment) |
| GET | `/api/v1/download/album/{albumId}` | | streamed, uncompressed zip: an `Artist - Album/` folder with the tracks, their `.lrc` sidecars, the `.cue` sheets of tracks with segments, the folder image and the disc art (at its place among the tracks); names are made safe as in the rename pattern (§7.6), a name used twice gets ` (2)`, and files not on disk are left out (`404` when none is there) |
| GET | `/api/v1/cover/{coverArtId}` | `size` (snapped up to 64/128/256/512/1024/2048; 0 = original) | image. `Cache-Control: private, max-age=31536000, immutable` when id has `_<version>`, else `private, no-cache`; ETag; `nosniff` and a sandbox CSP; `404` when none |
| GET | `/api/v1/cover/{coverArtId}/colors` | | `CoverColors` (§5.9), or `null` for a cover with nothing to see (fully transparent). Access, `Cache-Control`, validators and `404` as for the cover |
| GET | `/api/v1/lyrics/{trackId}` | `segment` (position from 1, as in `/api/v1/tracks/{id}/segments`): only the lines of that segment, timed from its start | `Lyrics` (§5.10), with source `none` when there are none; `400` for a malformed position, `404` for one the track does not have |
| GET | `/api/v1/loudness/{trackId}` | `sound=true`: also measure a file whose stored loudness has no `sound` | `Loudness` of the track's file, measured on the first request (§5.22); `503` when it is unavailable or (with `Retry-After`) another file is being measured |
| GET | `/api/v1/events` | | `text/event-stream`: `retry: 5000`, then `event: scan|library|nowPlaying` + `data: <json>` blocks, starting with the current now-playing list; `scan` goes to administrators only (without `lastError` in demo mode); `: ping` every 25 s, when the session or API key is checked again (also before an event once the last check is 5 s old) and a revoked one ends the stream, as does a client that reads nothing for 30 s; `nowPlaying` leaves out tracks the user cannot read; at most 16 streams per user (per IP in demo mode) and 128 in all, `429` with `Retry-After: 30` beyond |

Streaming uses `transcode.Decide` with the server's transcode settings; a requested format the file already has is
still transcoded when `offset > 0` (only a transcode can start at an offset). Without ffmpeg, a request that names no
`format`, `raw` or a format that the file already has gets the original file, whatever its `bitrate`. Downloads (single files and album zips) need download permission (admin or `canDownload`) while
`settings.enableDownloads` is on, which applies to everyone, administrators included (`User.MayDownload`, which
`/auth/status` reports as `mayDownload`); otherwise 403.

### 7.6 Manage (requires `canManage` or admin)
| Method | Path | Body / Query | Response |
|---|---|---|---|
| GET | `/api/manage/tracks/{id}/tags` | | `TrackTags` |
| POST | `/api/manage/tags` | `{edits: TagEdit[]}` | `BatchResult` |
| POST | `/api/manage/tags/rebuild` | `{trackIds: string[]}` | `BatchResult` |
| GET | `/api/manage/tracks/{id}/picture` | | embedded picture bytes (404 if none; raster image types only, else `application/octet-stream`; sandbox CSP) |
| POST | `/api/manage/cover` | multipart: `file` (≤ 32 MiB, else `413`; ≤ 100 megapixels), `trackIds` (comma list) **or** `albumId`, `embed` (default true), `saveToFolder` (default false) | `BatchResult` |
| DELETE | `/api/manage/cover` | `{trackIds?, albumId?, removeFolderImage?:boolean}` | `BatchResult` |
| PUT | `/api/manage/tracks/{id}/lyrics` | `{text, target:'embedded'|'lrc'}` (empty text removes) | `Track` |
| PUT | `/api/manage/tracks/{id}/segments` | `{segments: {startMs, endMs, title, artist}[]}` (≤ 99, in time order, ≥ 1 s each, not overlapping, within the track — an end ≤ 1 s past it is its end; `title` and `artist` one line of ≤ 500 bytes, with a `"` written as `'`, which cue sheets cannot hold; else `400`; `[]` removes the sheet) | `Track` — writes the sidecar `<basename>.cue` (UTF-8 with BOM, without which Windows cue tools assume a legacy code page; gaps as the next track's `INDEX 00`, an early end of the last song as `REM RAINY END`; the rest of an existing sheet is kept, `cue.Update`); `409` when the existing sheet describes several files |
| POST | `/api/manage/rename/preview` | `{trackIds, pattern}` | `{items: RenamePlan[]}` |
| POST | `/api/manage/rename` | `{trackIds, pattern}` | `BatchResult` |
| GET | `/api/manage/placement` | | `Placement` (`settings.organizeByTags`, `renamePattern` and `reviewDownloads`, for managers who cannot read the settings) |
| GET | `/api/manage/libraries` | | `LibraryInfo[]`: the active libraries, by id, with `path` empty (host paths stay in `/api/admin/libraries`); the upload, download and folder targets of managers, who read every library; `[]` until an admin adds one |
| POST | `/api/manage/upload` | multipart: `files` (repeated; ≤ 1000 files, else `400`; ≤ 2 GiB each, else an item error; ≤ 32 GiB per request, else `413`), `libraryId`, `dir?`, `organize?` | `BatchResult` (with `untagged`) |
| POST | `/api/manage/delete` | `{trackIds}` | `BatchResult` (files moved to trash) |
| GET | `/api/manage/trash` | | `TrashEntry[]` (newest first) |
| POST | `/api/manage/trash/restore` | `{ids}` | `BatchResult` |
| POST | `/api/manage/trash/purge` | `{ids?}` (omit = empty trash) | `{purged:number}` |
| POST | `/api/manage/missing/purge` | `{trackIds?}` (omit = all missing) | `{purged:number}` (missing files only: never trashed tracks or the songs of a removed library, §7.7) |
| GET | `/api/manage/tracks/{id}/relink-candidates` | | `RelinkCandidate[]` for a missing track (§5.4 `RelinkCandidates`): 404 unknown, 409 when the track is not missing or is in the trash |
| POST | `/api/manage/tracks/{id}/relink` | `{fileTrackId}` | `Track`: the missing track `{id}` keeps its id, stars, ratings, plays, bookmarks, playlist entries and history (merged with those of `fileTrackId`) and takes over the file of the live track `fileTrackId`, whose row goes away (§5.11). 400 without `fileTrackId` or when both ids are the same, 404 for an unknown track, 409 when `{id}` is not missing or is in the trash or `fileTrackId`'s file is missing |
| PUT | `/api/manage/artists/{id}/members` | `{members: string[]}` (names in order; `[]` removes them all) | `{members: ArtistMember[]}` after replacing the group's members (`SetArtistMembers`): 404 for an artist without readable songs, 400 for the group's own name, a name over 200 characters or over 50 members; publishes `library` with reason `artists` |
| DELETE | `/api/manage/artists/{id}/members` | | 204 after removing the group's members (`DeleteArtistMembers`), also for a group without readable songs; 404 when it has none; publishes `library` with reason `artists` |
| GET | `/api/manage/artist-groups` | | `ArtistGroup[]`: every group with members, by name, each with its members in list order (`ArtistGroups`) |
| PUT | `/api/manage/artists/{id}/aliases` | `{aliases: string[], display: string}` (other names in order, `[]` splits them all off; `display` `""` or its own name, else an alias) | `{artist: Artist, names: ArtistAliases \| null}` after merging (`SetArtistAliases` with the name its id comes from); the id of an alias names its artist; 400 for an invalid list; publishes a `library` event |
| DELETE | `/api/manage/artists/{id}/aliases` | | 204 after splitting every alias off (`DeleteArtistAliases`), also for an artist without readable songs; 404 when it has none; publishes a `library` event |
| GET | `/api/manage/merged-artists` | | `MergedArtist[]`: every artist with aliases, by shown name, with its names (`ListMergedArtists`) |
| GET | `/api/manage/artists/{id}/members/musicbrainz` | | `{candidates: GroupCandidate[]}`: MusicBrainz groups named like the artist, with their members (§5.13 `GroupMembers`); changes nothing. 403 while `settings.onlineMetadata` is off, 404 for an artist without readable songs, 503 when MusicBrainz fails |
| GET | `/api/manage/program-folders` | | `Programs` (`{libraries: number[], folders: ProgramFolder[]}`: program library ids and program folders) |
| PUT, DELETE | `/api/manage/program-folders` | `{libraryId, path}` (library-relative folder, never the root) | `Programs` after marking (idempotent) or unmarking (404 when not marked); publishes `library` with reason `programs` |
| GET | `/api/manage/folders` | `libraryId, dir` | `FolderListing` (hidden and system entries left out; folders and files in natural order, `2` before `10`, ignoring case) |
| GET | `/api/manage/folders/file` | `libraryId, path, v?` | raster image bytes (≤ 32 MiB and an image by its content, else `400`; `nosniff`, sandbox CSP, weak `ETag` from size and mtime; a matching `If-None-Match` gets `304` without the file being read) |
| GET | `/api/manage/folders/text` | `libraryId, path` | `FolderTextPreview` (`.lrc/.txt/.cue/.log/.md/.nfo/.m3u/.m3u8`, cut at 256 KiB with `truncated: true`, decoded via `lyrics.DecodeText`; `400` for binary content) |
| POST | `/api/manage/folders/rescan` | `{libraryId, dir}` | 202 `{"status":"accepted"}`; a quick scan of the folder runs in the background, holding the library lock, and publishes `library` |
| GET | `/api/manage/issues/summary` | | `IssueReport`: the last check of the caller's library scope, never a new one (`checkedAt` and `counts` `null` before the first check; `running` while one runs) |
| POST | `/api/manage/issues/check` | | `IssueReport` after running every check (joins one already running in that scope; it goes on if the request ends) |
| GET | `/api/manage/issues` | `type, offset, limit` (default 50, ≤ 200) | `Page<Issue>` of the last check (empty before the first); the issues on the page are checked again and the fixed ones leave the report (`total` and the counts shrink) |
| POST | `/api/manage/encoding` | `{trackIds?, apply:boolean}` (omitted `trackIds` = every issue of the last check, or of a fresh scan before the first) | `{items: EncodingFix[], result?: BatchResult}` |
| GET | `/api/manage/log` | `trackId?, offset, limit` (default 50, ≤ 1000) | `Page<EditLogEntry>` (newest first) |
| GET | `/api/manage/metadata` | | `MetadataStatus` |
| GET | `/api/manage/metadata/search` | `provider, q, limit? (≤30, default 20), region?` | `{items: MetadataResult[]}` |
| GET | `/api/manage/metadata/lyrics` | `provider, id` | `MetadataLyrics` (404 when the provider has none) |
| GET | `/api/manage/metadata/cover` | `url` (a result's `coverUrl`/`thumbUrl`) | image bytes (raster type, `nosniff`, sandbox CSP) |
| GET | `/api/manage/downloads` | | `DownloadsStatus` (jobs newest first) |
| POST | `/api/manage/downloads` | `{url, libraryId, dir?, organize?, review?, format?: 'best'|'m4a'|'mp3'|'opus' (default best), playlist?}` | 202 `DownloadJob` |
| DELETE | `/api/manage/downloads/{id}` | | 204 (cancels a queued/running job; removes a finished one) |
| GET | `/api/manage/online` | | `OnlineStatus` |
| GET | `/api/manage/online/search` | `platform, q, page? (≥1), limit? (≤50, default 30)` | `OnlineSearchResult` |
| GET | `/api/manage/online/cover` | `url` (a result's `coverUrl`) | image bytes (raster type, `nosniff`, sandbox CSP) |
| POST | `/api/manage/online/downloads` | `{songs: OnlineSong[] (1–50), quality?: '128k'|'320k'|'flac'|'flac24bit' (default flac), libraryId, dir?, organize?, review?, lyrics?, cover?}` | 202 `{jobs: DownloadJob[]}` |
| GET | `/api/manage/staging` | | `{items: StagedItem[]}` (newest first) |
| GET | `/api/manage/staging/count` | | `{count:number}` (complete items; reads no tags and checks no duplicates) |
| PATCH | `/api/manage/staging/{id}` | `{tags?: TagMap, libraryId?, dir?, organize?}` | `StagedItem` (404 for an unknown id) |
| GET | `/api/manage/staging/{id}/picture` | | embedded picture bytes (404 if none; same headers as `/tracks/{id}/picture`) |
| POST | `/api/manage/staging/import` | `{ids (1–500), onConflict?: 'keep'|'skip'}` (default keep) | `StagedImportResult` |
| POST | `/api/manage/staging/discard` | `{ids (1–500)}` | `{discarded:number}` |

Batch endpoints answer 200 with per-item errors; they answer `409 readonly` only when every item failed because the
library is read-only. They take at most 5000 items, else `400`. An id list that may be omitted to mean all selects
nothing when it is empty; the limit does not apply when it is omitted. Waiting for the library lock gives up after 90 s with `409 conflict`. Deleting moves files to
`<data>/trash/<libraryId>/<path>` and marks the tracks missing; `removeFolderImage` moves the images matching
`settings.coverArtFiles` to the trash too, and `saveToFolder` every `cover.*` image it replaces (a trash entry with an
empty `trackId`; an identical one is overwritten instead, and a `cover.*` that is a link is deleted, never followed).
Sidecar `.lrc` and `.cue` files, found whatever the case of their names, move with
their track to the trash and back; one shared by audio files of the same name (`Song.mp3`, `Song.flac`) stays with the
file that remains. Management never follows a sidecar that is a link: it stays where it is, and saving lyrics or songs
replaces it with a file. Edit-log `details` per action: `tags` / `lyrics` / `encoding`
`{"changes":{KEY:{old,new}}}` (+ `target` for lyrics, `encoding` for encoding), `segments` `{segments, changes:{CUE:{old,new}}}` (the texts of `lyrics` and `segments` are cut after 8 KiB), `tag_rebuild` `{source}`, `rename`
`{from,to}`, `restore` `{trashId,from,to}`, `delete` `{trashId,trashPath}` (+ `replacedBy` for replaced folder images),
`cover` `{op,embedded,folderImage?}`, `upload` `{name,size}`, `download` (below; `reviewed: true` when imported from
the staging area), `purge` `{trashId}` or
`{missing:true}`, `relink` `{from,oldPath,oldLibraryId}` (on the kept track, with the adopted file's path).

**Imports** (`/upload`, `/downloads`, `/online/downloads`) share one placement rule. `organize` is optional: when a
request leaves it out, `settings.organizeByTags` (default on) decides, so every way of adding music files it the same
way; an explicit `true` / `false` overrides the setting for that request (a job keeps the value it started with, and a
retry sends it again). Organized files go where `settings.renamePattern` puts them, under `dir`; otherwise they keep
their names (and an upload's relative sub-directories) in `dir`. Existing files are never overwritten: a name that is
taken, compared case-insensitively on every file system, gets ` (n)`. An uploaded file that is empty, hidden, or not audio
by its extension or content is an item error, and the others are imported. A file without tags is still imported — organized, under the scanner's fallback names
(`[Unknown Artist]/[Unknown Album]/…`, §5.8), where a file for which the pattern gives no name goes too. Tracks imported without an artist or album tag are listed by id in
`BatchResult.untagged` (uploads; omitted when empty) and `DownloadJob.untagged` so the web app can ask for the missing
tags.

A `dir` or `path` with a hidden or system part (`util.IsHiddenOrSystem`: `.rainy`, `@eaDir`, `#recycle`, …) is `400`
wherever an import or `/folders` takes one: scans skip those folders, and they may hold data that is not the
library's. `/folders`, its files and its rescan use the first library when `libraryId` is 0 or left out.

Tag, lyrics and song edits that change nothing write and log nothing. `embedded` lyrics are the `LYRICS` tag; removing
them clears `UNSYNCEDLYRICS` too. `lrc` is a UTF-8 file named like the audio file (`TrackTags.lrc` reads one in another
encoding with `lyrics.DecodeText`, as playback does, and a changed text is written as UTF-8). Lyrics and songs of a track whose file is missing are `409`, so no sidecar is left without its audio file.

The `/metadata/search`, `/lyrics`, and `/cover` endpoints answer `403 forbidden` while
`settings.onlineMetadata` is off (the default) and send nothing outside the server; invalid input
is `400`, a provider failure `503 unavailable` (§5.13).

`POST /downloads` answers `403 forbidden` while `settings.ytdlpEnabled` is off, `400` for a link that is not a
supported YouTube / bilibili / SoundCloud link or a bad target, and `409 conflict` when yt-dlp is not installed or cannot run,
ffmpeg is missing, or 20 link downloads are unfinished (waiting or running). Jobs live in memory (the newest 200 finished ones are kept; a
restart cancels running jobs), run two at a time for at most 3 hours, and re-check the setting when they start.
A link to a playlist itself started without `playlist` downloads nothing and fails with `needsPlaylist` (§5.14).
A job downloads into `<data>/tmp/ytdlp-job-<id>/`, writes the tags of `ytdlp.Item.Tags()` and a centre-cropped square
JPEG cover from the thumbnail through TagLib, and then imports the files exactly like an upload (not organized:
`<dir>/<title>.<ext>`, playlists `<dir>/<playlist>/<NN> <title>.<ext>`; organized: the rename pattern): library lock,
rescan, one `download` edit-log row per file (`{title, source, size}`), and a `library` event. A job of either kind that
imported or staged a file finishes `done`, with `error` and `errors` saying what failed besides it; when tags, lyrics or a
cover cannot be fetched or written, that is logged and the file is imported as it is.

`GET /downloads` lists both kinds of jobs (`kind` `link` | `online`). `/online/search`, `/online/cover` and
`POST /online/downloads` answer `403 forbidden` while `settings.lxSourcesEnabled` is off, `400` for invalid input (unknown
platform, a song that does not validate, a bad target), `409 conflict` when the songs would make more than 100 online jobs unfinished, and
`503 unavailable` when a catalogue fails. An online job (three run at a time, at most 3 hours) re-checks the setting when
it starts, asks the `Candidates` in order for a link, and downloads it into `<data>/tmp/online-job-<id>/` (≤ 1 GiB); a
source error, an HTTP error or a file that is not audio (judged by its content, which also gives it its extension, as links can carry a wrong name or
return a web page: FLAC, MP3, M4A, Ogg/Opus, WAV, APE,
WavPack) moves on to the next source — except that an expired link (`lxmusic.LinkExpired`) first makes the job ask the
same source for a new link once, like lx-music — and the job fails with every source's reason when none delivers. It then writes
`TITLE`, `ARTIST` (one value per artist), `ALBUM`, optionally `LYRICS` (the catalogue's LRC with the translation paired
as same-timestamp lines; a translated line without an original at its time is dropped) and the catalogue cover through TagLib, and imports the file like an upload (not organized:
`<dir>/<title> - <artists>.<ext>`, artists joined with `、`; organized: the rename pattern) with one `download` edit-log row
(`{title, source: the song's catalogue page, quality, via: the source name, size}`).

**Staging** (downloads held for review). `review` is optional like `organize`: when a download request leaves it out,
`settings.reviewDownloads` (default on) decides; the job keeps the value (`DownloadJob.review`) and a retry sends it
again. A job with review does not import: each prepared file moves into `<data>/staging/<id>/` (assembled under a
hidden `.new-<id>` name and renamed, so listed items are complete; leftovers are removed at startup) with an `item.json`
manifest (destination, source, the reported title, who started it, the edit-log details), and the job finishes `done`
with `stagedIds` (and no `trackIds`). Ids are `util.NewID` values; any other id is unknown (404). `StagedItem.tags` are
the file's raw tags without `LYRICS`; `target` is where an import would place the file now (the same rule as imports,
for that one file); `error` says why it cannot be decided (library gone, unreadable file). `conflict.exists` means the
target name is taken (case-insensitive); `sameSource` lists tracks still in a library that a `download` edit-log row
with the same `details.source` imported; `similar` lists tracks with the Library Doctor's duplicate key (normalized
artist + title, duration within 2 s); both at most 5. `PATCH` validates tags like `POST /tags` (`[]` deletes) and writes
only keys whose values change, through TagLib, and validates a new destination like a download request. `import`
groups the items by library, folder and `organize` and places each group like an upload (library lock, rescan, one
`download` edit-log row per file, a `library` event); imported items leave the staging area. With `skip`, an item
whose target is taken stays staged and is listed in `skipped`; with `keep`, ` (n)` is appended. Failures (unknown id,
missing library, read-only library) leave the item staged and are listed in `errors` with the staged id. Staged
items are not part of any library, are visible to every manager, and survive restarts.

Tag keys are TagLib property names, upper-case (`TITLE, ARTIST, ALBUM, ALBUMARTIST, TRACKNUMBER,
DISCNUMBER, DATE, GENRE, COMPOSER, COMMENT, LYRICS, BPM, COMPILATION, DISCSUBTITLE, …`). `[]` deletes. A key is at most
64 letters, digits, spaces and `_-.:/`, starting with a letter or digit; `PICTURE`, `METADATA_BLOCK_PICTURE`, `COVERART`
and `COVERARTMIME` are refused (covers have their own endpoints). One edit holds at most 200 keys, a key 100 values, and
a value 256 KiB of UTF-8 without control characters other than tabs and line breaks. Values are trimmed, except those of
`LYRICS`, `UNSYNCEDLYRICS` and `COMMENT`, and empty ones dropped. An invalid key or value, or a track edited twice,
refuses the whole request with `400`.
Rename pattern tokens: `{title} {artist} {album} {albumartist} {track} {track:N} {disc} {disc:N}
{year} {genre} {composer}`; `/` separates directories; `[...]` is an optional segment dropped if every
token inside is empty; the original extension is always appended; illegal characters (`<>:"/\|?*`
and control chars) → `_`, also a `/` in a tag value, which never makes a folder; leading spaces and trailing dots/spaces
trimmed; a Windows device name (`con`, `nul`, `com1`, …) gets a `_` after it, and a name scans would skip (`.x`,
`@eaDir`) one before it; each component ≤ 200 bytes with its extension (file systems allow 255, which leaves room for
suffixes); empty directory levels are
dropped. A pattern has at most 1024 bytes, at least one token, widths of 1–9 and no nested `[...]`, else `400`. `{genre}`
is the first genre. `{disc}` is empty for single-disc albums, so the default pattern's `[{disc}-]` disappears; an album has
several discs when its tracks or the files of the import say so, or when a tag gives a disc total above 1. A plan is a
`conflict` when several tracks of the batch would get one name, when a file already exists at the target (so names
cannot be swapped within one batch), or when the path belongs to another (missing) track; names are compared
case-insensitively, but changing only the case of a name is allowed. It is `invalid` when the track is unknown, its file
is missing, or the pattern gives no file name. Sidecar `.lrc` and `.cue` files move
with their track (a moved `.cue` of one file gets its `FILE` entry renamed, `cue.Retarget`, so that other players still
find the audio; if it was in another encoding, it becomes UTF-8 with a BOM), and one whose new name is taken stays; folder images move only when every audio file of a leaf folder moves to the same new folder (never
from the library root or a folder whose sub-folders still hold audio or cannot be read), and an image whose name is
taken there stays. Directories left empty — or holding only
`.DS_Store`, `Thumbs.db`, `ehthumbs.db`, `desktop.ini`, `._*` files and `@eaDir` / `.@__thumb` directories — are
removed (never the library root).

### 7.7 Admin (requires admin)
| Method | Path | Body | Response |
|---|---|---|---|
| GET | `/api/admin/users` | | `User[]` |
| POST | `/api/admin/users` | `{username,password,displayName?,email?,isAdmin?,canManage?,canDownload?,restrictLibraries?,libraryIds?,libraryFolders?}` | 201 `User` (400 for an unknown library or an invalid folder; `libraryFolders` are `{libraryId, path}` with library-relative paths, browsed with `GET /api/manage/folders`; admins and managers are never restricted) |
| PUT | `/api/admin/users/{id}` | same fields optional + `password?` | `User` (403 when removing your own admin role or setting your own `password`, which needs the current one through `PUT /api/v1/me/password`; another user's new password revokes their app password and API key and signs them out everywhere) |
| DELETE | `/api/admin/users/{id}` | | 204 (403 for your own account) |
| DELETE | `/api/admin/users/{id}/totp` | | `User`: turns another user's two-factor sign-in off and removes their app password (recovery for a lost authenticator); 403 for your own account, which needs `DELETE /api/v1/me/totp` (or `rainy user reset-totp` on the host) |
| GET | `/api/admin/libraries` | | `LibraryInfo[]` (active and removed libraries, by id; `removedAt` tells them apart) |
| POST | `/api/admin/libraries` | `{name, path, program?}` | 201 `LibraryInfo` (path must be an existing dir; 400 when it overlaps the data dir, 409 when it overlaps another active library; `program` makes it a program library, §5.4) and a quick scan of it, which is skipped while another scan runs. Overlaps are compared with symbolic links resolved, and in any letter case on Windows. The path of a removed library restores that library instead: 200 `LibraryInfo` with the same id, the submitted name and program flag, and a scan |
| PUT | `/api/admin/libraries/{id}` | `{name?, path?, program?}` | `LibraryInfo` (same path rules; an omitted field keeps its value; 409 for a removed library) |
| DELETE | `/api/admin/libraries/{id}` | | 204: removes the library (`Scanner.RemoveLibrary`, §5.8): its songs become missing tracks that keep their user data, program folders and grants, until the folder is added again, the files appear in another library, or a purge; never touches files. 409 for a removed library |
| POST | `/api/admin/libraries/{id}/restore` | | `LibraryInfo`: a removed library becomes active again and is scanned (400 when its folder no longer exists, 409 when it overlaps an active library or the library is not removed) |
| POST | `/api/admin/libraries/{id}/purge` | | `LibraryPurge` `{backup}`: permanently deletes a removed library's songs with their stars, ratings, play counts and bookmarks (`store.PurgeLibrary`) after a database snapshot (§5.19); 500 without deleting anything when the snapshot fails, 409 for an active library |
| GET | `/api/admin/scan` | | `ScanStatus` |
| POST | `/api/admin/scan` | `{full?:boolean, libraryId?:number}` | 202 `ScanStatus` (409 if running) |
| GET | `/api/admin/settings` | | `Settings` |
| PUT | `/api/admin/settings` | partial `Settings` | `Settings` (400 for unknown keys or wrong types; `scanInterval` is `0` or ≥ `1m`, stored normalized; updates apply one at a time, each merged over the settings the previous one stored) |
| POST | `/api/admin/settings/rename-preview` | `{pattern, sample: RenameSample}` | `{path}`: where the pattern puts the sample as track 1 of 2024 in FLAC, `''` for an invalid pattern |
| POST | `/api/admin/settings/split-preview` | `SplitSample` | `{artists: string[]}`: the names that scans make of the value with these settings (§5.8) |
| GET | `/api/admin/stats` | | `LibraryStats` |
| GET | `/api/admin/system` | | `SystemInfo` |
| POST | `/api/admin/cache/clear` | | `{freed:number}` |
| GET | `/api/admin/ytdlp` | | `YtdlpInfo` |
| POST | `/api/admin/ytdlp/check` | | `YtdlpInfo` (asks GitHub for the latest release; 403 while `ytdlpEnabled` is off, 503 when unreachable) |
| POST | `/api/admin/ytdlp/install` | | 202 `YtdlpInfo` (background install/update; 403 while off, 409 when `RAINY_YTDLP_PATH` is set or an install runs) |
| PUT | `/api/admin/ytdlp/cookies/{site}` | `{text}` (Netscape cookies.txt) | `CookieSaveResult` (stored encrypted; never returned) |
| DELETE | `/api/admin/ytdlp/cookies/{site}` | | 204 |
| GET | `/api/admin/ytdlp/bilibili/qr` | | `BilibiliQRState` (the current or last QR sign-in) |
| POST | `/api/admin/ytdlp/bilibili/qr` | | `BilibiliQRState`: opens a QR sign-in, or answers the open one; 403 while `ytdlpEnabled` is off, 503 when bilibili refuses or is unreachable |
| DELETE | `/api/admin/ytdlp/bilibili/qr` | | `BilibiliQRState` (ends the open sign-in) |
| GET | `/api/admin/sources` | | `LxSourcesInfo` |
| POST | `/api/admin/sources` | `{script}` or `{url}` (body ≤ ~19 MiB) | 201 `LxSource` (started right away while `lxSourcesEnabled` is on; `{url}` is 403 while off; 409 when the script is already imported) |
| PUT | `/api/admin/sources/order` | `{ids}` (every source once) | `LxSourcesInfo` |
| PUT | `/api/admin/sources/{id}` | `{enabled?, allowUpdateAlert?}` | `LxSource` (disabling stops the script) |
| DELETE | `/api/admin/sources/{id}` | | 204 |
| POST | `/api/admin/sources/{id}/reload` | | `LxSource` ((re)starts the script; 403 while `lxSourcesEnabled` is off) |
| POST | `/api/admin/sources/{id}/refresh` | | `LxSource` (downloads the script again from `sourceUrl`; 400 for a file import; 403 while off) |
| GET | `/api/admin/scrobbling` | | `ScrobblingAdmin` |
| PUT | `/api/admin/scrobbling/lastfm` | `{apiKey?, secret?}` (omitted = unchanged, `""` = remove; 32 hex characters) | `ScrobblingAdmin` (the secret is stored encrypted and never returned) |

Changing a library's path and removing, restoring and purging a library take the scanner's library lock: `409 conflict` while a scan runs or
when the lock is not free within 15 s.

Automatic fallback or one fixed source is chosen with `PUT /api/admin/settings` (`lxSourceMode` `auto` | `fixed`,
`lxSourceId`); no endpoint returns a script. Last.fm and ListenBrainz are turned on with `PUT /api/admin/settings`
(`lastfmEnabled`, `listenBrainzEnabled`).

### 7.8 Listening & scrobbling (any user; only their own data)
| Method | Path | Body / Query | Response |
|---|---|---|---|
| GET | `/api/v1/listening/report` | `period?` (`7d`, `30d`, `90d`, `12m`, `all`, `YYYY`, `YYYY-MM`; §5.17) or `from?, to?` (unix ms; 0 = since the first play / now), `tz?` (IANA; else UTC), `limit?` (1–50, default 10) | `ListeningReport` (400 for an unknown `period`, `period` with `from` or `to`, or `to <= from`) |
| GET | `/api/v1/listening/history` | `period?` or `from?, to?`, `tz?` (as above; `tz` matters only with `period`), `offset, limit` (default 50, 1–500) | `Page<Play>` (newest first; 400 as above) |
| GET | `/api/v1/me/scrobbling` | | `ScrobbleAccount[]` (Last.fm, ListenBrainz) |
| POST | `/api/v1/me/scrobbling/lastfm/auth` | `{callback}` (absolute http(s) link Last.fm sends the browser back to, on the `Origin` of the request when it names one) | `{url}` to open (403 while `lastfmEnabled` is off, 409 without an API account, 400 bad callback) |
| POST | `/api/v1/me/scrobbling/lastfm` | `{token, state}` (from the callback) | `ScrobbleAccount` (400 unknown / expired state or a token Last.fm refuses, 503 unreachable) |
| POST | `/api/v1/me/scrobbling/listenbrainz` | `{token}` | `ScrobbleAccount` (403 while off, 400 invalid token, 503 unreachable) |
| PUT | `/api/v1/me/scrobbling/{service}` | `{enabled}` (pausing drops the waiting plays) | `ScrobbleAccount` (404 not linked) |
| DELETE | `/api/v1/me/scrobbling/{service}` | | 204 (forgets the account and its waiting plays) |

### 7.9 Recommendations (any user; only their own data)
| Method | Path | Body / Query | Response |
|---|---|---|---|
| POST | `/api/v1/recommend/next` | `NextInput`: the queue (≤ 500, in playing order; `listened` absent = unknown, 0 for songs passed over), `current` (index of the current song, −1 for an empty queue), `similarTo` ("Play similar songs"), `limit` (1–50, default 10), `filter` (`skipLongTracks?`, `longTrackMinutes?`, `skipInstrumentals?`: the fields of `Preferences` (§7.1) with the same meaning, so a client can pass what it got there; nothing is left out without them, and `skipLongTracks: true` needs `longTrackMinutes`) | `{tracks: Track[]}` (`recommend.Next`, §5.18; stores nothing; 400 beyond the limits and for unknown `end` or `origin` values) |
| GET | `/api/v1/recommend/daily` | `tz?` (IANA; the day the mix belongs to) | `DailyMix` (made and stored on the first request of the day) |
| GET | `/api/v1/recommend/weekly` | `tz?` (IANA; the week, Monday to Sunday, the mix belongs to) | `WeeklyMix` (made and stored on the first request of the week) |
| GET | `/api/v1/recommend/picks` | | `SongPicks` (§5.18; every shelf but `onRepeat` is picked anew on every request) |

### 7.10 `/api` without a version
The endpoints of §7.1–§7.5, §7.8 and §7.9, except `/auth/token`, `/me/sessions` and `/me/preferences`, also answer under `/api/…`, with the
same handlers, so that a page or an installed web app from before v1 works through an update. New clients use v1; a later
release drops these paths (`routesOld` in `internal/api/v1.go`). They forgive what v1 refuses:

- An unknown value counts as not given, and a number outside its range as the default or the nearest allowed one.
  `limit` above the maximum is lowered to it, and of a parameter given twice the first counts. `bitrate` is a ceiling of
  any height. An unknown `tz` is UTC. Only an unknown `period` and an invalid `seed` are `400` here too.
- `ageMs` left out is 0, and without `ifVersion` nothing is checked. Of the other fields that v1 requires for stars,
  ratings, the queue and the songs of a playlist, a list left out is empty, `starred` false, `currentId` `""`, and `rating`
  and `positionMs` 0.
- `PUT /queue` answers `204` without a body.
- `PUT /queue` takes a negative `positionMs` or segment as 0 and ignores a `currentIndex` outside the list. Removing from
  a playlist skips positions that it does not have. A negative `startedAt` is now, and `limit` 0 of `/recommend/next` 10.
- `programs` does nothing on a narrowed or random list, and `missing` nothing for a listener.
- An empty `ids` is an empty list, and `/bookmarks` without `trackIds` answers `[]`.
- `/stream` answers with the original file when there is no ffmpeg, whatever `format` was asked for.

These endpoints exist only here:

| Method | Path | Body | Response |
|---|---|---|---|
| POST | `/api/scrobble` | `{trackId, submission:boolean, time?:number /*ms, 0 = now*/, player?:string /*default "web"*/, origin?:PlayOrigin}` | 204 (`origin` of a completed play is stored with it, a missing or unknown one as unknown; submission → `scrobble.Played`, else now playing + `scrobble.NowPlaying`; starring tracks → `scrobble.Loved`, §5.16) |
| POST | `/api/skip` | `{trackId}` | 204 (`store.RecordSkip`: a client that judges skips itself; no play, never sent to a scrobbling service; ignored for program episodes) |
| POST | `/api/recommend/mix` | `{seeds: string[] (≤ 10, newest last), exclude?: string[] (≤ 1000), limit?: number (≤ 50, default 10), similar?: boolean (songs like the seeds only, while there are any)}` | `Track[]` (§5.18; 400 beyond the limits) |

## 8. TypeScript contract (`web/src/lib/api/types.ts`)

```ts
export interface Page<T> { items: T[]; total: number }
export interface ApiErrorBody { error: { code: string; message: string } }

export interface User {
  id: string; username: string; displayName: string; email: string
  isAdmin: boolean; canManage: boolean; canDownload: boolean; hasApiKey: boolean
  twoFactor: boolean; hasAppPassword: boolean
  restrictLibraries: boolean; libraryIds: number[]; libraryFolders: LibraryFolder[]
  createdAt: number; updatedAt: number; lastLoginAt: number; lastSeenAt: number
}
export interface LibraryFolder { libraryId: number; path: string } // path: never the root
/** `updatedAt` is 0 until the user saves one of them. */
export interface Preferences { skipLongTracks: boolean; longTrackMinutes: number; skipInstrumentals: boolean; updatedAt: number }
export interface AuthStatus {
  initialized: boolean; user: User | null; serverId: string; version: string; apiRevision: number; demo: boolean; mayDownload: boolean
  transcodeFormats: string[]; loudness: boolean
}
export interface TokenSignIn { token: string; expiresAt: number; user: User } // POST /api/v1/auth/token
export interface SessionInfo { id: string; name: string /*'' unknown*/; ip: string; createdAt: number; lastSeenAt: number; expiresAt: number; current: boolean }
export interface DemoLink { name: string; url: string } // license url may be ''
export interface DemoAlbumCredit { title: string; artist: string; year: number; tracks: number; license: DemoLink; sources: DemoLink[]; note: string }
export interface DemoImageCredit { subject: string; author: string; license: DemoLink; sources: DemoLink[]; note: string }
export interface DemoCredits { changes: string; albums: DemoAlbumCredit[]; images: DemoImageCredit[] }
export interface DemoInfo { contact: string; credits: DemoCredits } // GET /api/v1/demo

export interface Track {
  id: string; libraryId: number; path: string; dir: string; filename: string; suffix: string
  size: number; mtime: number
  title: string; album: string; artist: string; albumArtist: string
  albumId: string; artistId: string; albumArtistId: string
  trackNumber: number; trackTotal: number; discNumber: number; discTotal: number; discSubtitle: string
  /** `date` is the raw tag; `releaseDate` is `''`, `YYYY`, `YYYY-MM` or `YYYY-MM-DD`, from `date`, else from `year`. */
  year: number; date: string; releaseDate: string; originalYear: number
  genre: string; genres: string[]; composer: string; comment: string
  hasLrc: boolean; hasLyrics: boolean; bpm: number; compilation: boolean
  duration: number; bitrate: number; sampleRate: number; bitDepth: number; channels: number
  codec: string; lossless: boolean; /** By the title; never for a program episode. */ instrumental: boolean; hasCover: boolean
  rgTrackGain: number | null; rgTrackPeak: number | null; rgAlbumGain: number | null; rgAlbumPeak: number | null
  mbzTrackId: string; mbzAlbumId: string; mbzArtistId: string; mbzAlbumArtistId: string
  sortTitle: string; sortAlbum: string; sortArtist: string; sortAlbumArtist: string
  missing: boolean; createdAt: number; updatedAt: number
  starred: boolean; starredAt: number | null; rating: number; playCount: number; playedAt: number
  coverArt: string; contentType: string
  /** In a program folder (computed by the server): a spoken-word episode, kept out of mixes and random picks. */
  program: boolean
  /** Songs the sidecar `.cue` sheet marks inside the file (`GET /api/v1/tracks/{id}/segments`). */
  segmentCount: number
  /** Every artist of the multi-valued ARTIST tag in order (`artist` joins them for display); `artistId` is the first. */
  artists: ArtistRef[]
  /** Every album artist in order (`albumArtist` joins them); `albumArtistId` is the first. */
  albumArtists: ArtistRef[]
}
/** One artist of a track or album. */
export interface ArtistRef { id: string; name: string }
/** A song inside a track's file, in milliseconds from the start of the file (`position` is 1-based). */
export interface TrackSegment { position: number; startMs: number; endMs: number; title: string; artist: string; /** By its own title. */ instrumental: boolean }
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
/** As in CSS `oklch()`: `l` 0–1, `h` in degrees from 0 up to 360. */
export interface Oklch { l: number; c: number; h: number }
/** `GET /api/v1/cover/{coverArtId}/colors`; `vivid` is `null` for a grey cover, `glow` a 4 × 4 grid row by row. */
export interface CoverColors { main: Oklch; vivid: Oklch | null; glow: Oklch[] }
export interface AlbumDetail extends Album {
  /** In album order; a program show's in playing order. */
  tracks: Track[]; discs: number[]
  /** By disc number; discs without a picture are left out. */
  discArt: DiscArt[]
  /** No folder image or embedded picture: `coverArt` shows the lowest disc's art. */
  coverIsDisc: boolean
  /** A program show whose `tracks` go by `releaseDate`; false when they are in album order, and for other albums. */
  episodesByDate: boolean
  /** The user's saved positions in a program show's episodes; `[]` for other albums. */
  bookmarks: Bookmark[]
}
/** GET /api/v1/programs: a program show with the user's progress; `played` excludes bookmarked episodes. */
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
export interface ArtistLetter { key: string; count: number; offset: number } // GET /api/v1/artists/index
export interface ArtistMember extends Artist { hasPage: boolean } // without hasPage only id and name are set
export interface ArtistGroup extends ArtistMember { members: ArtistMember[] } // GET /api/manage/artist-groups
export interface ArtistAliases { name: string; aliases: string[]; display: string }
export interface MergedArtist extends ArtistMember { names: ArtistAliases } // GET /api/manage/merged-artists
export interface ArtistDetail extends Artist {
  albums: Album[]; appearsOn: Album[]; groupAlbums: Album[]; programs: Album[]; topTracks: Track[]
  members: ArtistMember[]; memberOf: ArtistMember[]; names: ArtistAliases | null
}
export interface Genre { id: string; name: string; songCount: number; albumCount: number }
/** GET /api/v1/years: songs by their own year, albums by the album's; either count may be 0. */
export interface Year { year: number; songCount: number; albumCount: number }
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
/** What the writes answer; `version` is that of the tracks the user sees (§7.4). */
export interface SavedPlaylist extends Playlist { version: string }
export interface PlaylistDetail extends SavedPlaylist { tracks: Track[]; readonly: boolean }
export interface PlaylistImportEntry { line: number; path: string; status: 'matched' | 'missing' | 'ambiguous' | 'invalid'; trackId: string }
export interface PlaylistImportPreview { entries: PlaylistImportEntry[]; libraries: { id: number; name: string }[] }
export interface PlayQueue { trackIds: string[]; /** Segment position of each entry (0 = the whole track). */ segments: number[]; currentId: string; currentIndex: number; positionMs: number; /** Client name of the last writer. */ changedBy: string; updatedAt: number; tracks: Track[] }
export interface RadioStation { id: string; name: string; streamUrl: string; homepageUrl: string; createdAt: number; updatedAt: number }
export interface LyricsWord { start: number; end: number; text: string }   // ms; end -1 = unknown (a line's last word only)
/** `words`: the timed words, whose texts joined are `text`; absent when only the line is timed. */
export type LyricsLang = 'ja' | 'ko' | 'zh' | ''
export interface LyricsTranslation { text: string; lang: LyricsLang }
export interface LyricsLine { start: number; text: string; lang: LyricsLang; translations: LyricsTranslation[]; words?: LyricsWord[] }   // start ms, -1 unsynced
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
export interface BatchResult { updated: Track[]; errors: ItemError[]; untagged?: string[] /*imports: new tracks without an artist or album tag*/ }
export interface Placement { organize: boolean; renamePattern: string; review: boolean /*settings.reviewDownloads*/ }
export interface RenameSample { title: string; artist: string; album: string; genre: string; composer: string }
export interface SplitSample { value: string; artistSeparators: string; artistSplitExceptions: string }
export interface RenamePlan { trackId: string; from: string; to: string; status: 'ok' | 'unchanged' | 'conflict' | 'invalid'; message?: string }
export interface FolderEntry { name: string; path: string; trackCount: number; hasSubfolders: boolean }
export interface FileEntry { name: string; path: string; size: number; mtime: number; isAudio: boolean; isImage: boolean; trackId: string | null; track: Track | null }
export interface FolderListing { libraryId: number; dir: string; parent: string | null; writable: boolean; folders: FolderEntry[]; files: FileEntry[] }
export interface FolderTextPreview { name: string; path: string; size: number; mtime: number; content: string; truncated: boolean }
export type IssueType = 'missing_tags' | 'no_cover' | 'duplicates' | 'album_duplicates' | 'missing_files' | 'encoding'
export interface IssueReport { checkedAt: number | null; counts: Record<IssueType, number> | null; running: boolean }
export interface Issue { key: string; type: IssueType; message: string /*English; clients word it from the codes below*/; tracks: Track[]; album?: Album
  hasUserData?: boolean                      // missing files whose track someone used
  fields?: string[]                          // tag keys: the missing ones (missing_tags: TITLE, ARTIST, ALBUM, TRACKNUMBER) or the garbled ones (encoding)
  encoding?: string                          // character set of the garbled tags (encoding)
  shared?: 'title' | 'number' | 'either' }   // what every track of the group has in common; either: a title or a number, not the same for all (album_duplicates)
export interface RelinkCandidate { track: Track; libraryName: string; sameAlbum: boolean }
export interface EncodingFix { trackId: string; path: string; encoding: string; changes: Record<string, { old: string[]; new: string[] }> }
export interface EditLogEntry { id: number; userId: string; username: string; action: string; trackId: string; path: string; details: unknown; createdAt: number }
export type MetadataProviderId = 'netease' | 'qq' | 'kugou' | 'kuwo' | 'itunes'
export interface MetadataProvider { id: MetadataProviderId; lyrics: boolean; regions: string[] }
export interface MetadataStatus { enabled: boolean; providers: MetadataProvider[] }
export interface GroupMember { mbid: string; name: string; former: boolean }
export interface GroupCandidate {
  mbid: string; name: string; type: string; disambiguation: string; country: string; members: GroupMember[] // '' = unknown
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
  id: string; kind: DownloadJobKind; url: string /*online: the song's catalogue page*/; site: '' | DownloadSite; title: string; status: DownloadJobStatus
  phase: '' | 'downloading' | 'processing'; progress: number /*0…1, -1 unknown*/; item: number; items: number /*current playlist entry (1-based) and their number, 0 unknown*/
  speed: number /*bytes/s*/; eta: number /*seconds, -1 unknown*/; error: string /*the failure, or what failed for some entries of a done job*/
  libraryId: number; dir: string; organize: boolean; review: boolean
  format: '' | DownloadFormat; playlist: boolean /*both for links only*/; needsPlaylist: boolean /*error: a playlist link without playlist*/; trackIds: string[]; untagged: string[] /*the trackIds without an artist or album tag*/
  stagedIds: string[] /*review: the staged items*/; errors: ItemError[]
  createdBy: string; createdAt: number; startedAt: number; finishedAt: number
  online: OnlineJob | null // null for links
}
export type OnlinePlatform = 'kw' | 'kg' | 'tx' | 'wy' | 'mg'
export type OnlineQualityType = '128k' | '320k' | 'flac' | 'flac24bit'
export interface OnlineQuality { type: OnlineQualityType; size: string /*as shown, '' unknown*/; hash?: string }
export interface OnlineSong {
  platform: OnlinePlatform; id: string; title: string; artists: string[]; album: string; albumId: string
  duration: number; coverUrl: string; qualities: OnlineQuality[] /*lowest first*/
  extra: Record<string, string> /*ids the source scripts need, sent back as they are*/; pageUrl: string
}
export interface OnlineSearchResult { items: OnlineSong[]; total: number; page: number; limit: number }
export interface OnlineStatus {
  enabled: boolean; sources: number // the enabled sources, in fixed mode only the chosen one
  platforms: { id: OnlinePlatform; qualities: OnlineQualityType[] }[] // what those sources offered when they last started
}
export interface OnlineJob {
  song: OnlineSong; quality: OnlineQualityType /*the best wanted*/; got: '' | OnlineQualityType /*the one asked for*/
  source: string /*name of the source that answered*/; lyrics: boolean; cover: boolean
}
export interface DownloadsStatus {
  enabled: boolean; ready: boolean // yt-dlp is installed and runs, and ffmpeg is there
  sites: { id: DownloadSite; cookies: boolean }[]; jobs: DownloadJob[] // newest first
}
export interface StagedItem {
  id: string; kind: DownloadJobKind; source: string /*the link or the song's catalogue page*/; site: '' | DownloadSite
  title: string /*as the site or catalogue gave it*/; name: string /*library-relative name when not organized*/
  format: string /*extension without dot*/; size: number; duration: number; libraryId: number; dir: string; organize: boolean
  createdBy: string; createdAt: number; tags: TagMap /*without LYRICS*/; hasCover: boolean
  target: string /*'' with error*/; error: string; conflict: StagedConflict
}
export interface StagedConflict { exists: boolean; sameSource: StagedMatch[]; similar: StagedMatch[] }
export interface StagedMatch { trackId: string; libraryId: number; path: string }
export type StagedConflictPolicy = 'keep' | 'skip'
export interface StagedImportResult { imported: string[]; skipped: string[]; errors: { id: string; error: string }[]; updated: Track[]; untagged: string[] }
export interface TrashEntry { id: string; libraryId: number; originalPath: string; trashPath: string; size: number; title: string; artist: string; album: string; trackId: string; deletedBy: string; deletedAt: number }

// ---- admin
/** `program`: a program library, whose every track is a program episode. */
export interface Library { id: number; name: string; path: string; program: boolean; createdAt: number; updatedAt: number; lastScanAt: number; removedAt: number }
/** A folder whose tracks, in it and below it, are program episodes; `path` is library-relative (never the root). */
export interface ProgramFolder { libraryId: number; path: string; createdAt: number }
/** GET /api/manage/program-folders: program libraries (ids) and program folders. */
export interface Programs { libraries: number[]; folders: ProgramFolder[] }
export interface LibraryInfo extends Library { trackCount: number; exists: boolean; writable: boolean } // trackCount: playable songs; of a removed library, the songs it keeps
export interface LibraryPurge { backup: string }
export interface ScanStatus {
  scanning: boolean; full: boolean; libraryId: number
  phase: 'idle' | 'walking' | 'reading' | 'refreshing' | 'done' | 'error'
  filesSeen: number; added: number; updated: number; removed: number; moved: number; errors: number
  startedAt: number; finishedAt: number; lastError: string
  failures: ScanFailure[] // the first 50; errors counts every one
}
export interface ScanFailure {
  libraryId: number; path: string // library-relative; '' for a skipped library
  reason: 'unsupported' | 'wrongExtension' | 'permission' | 'missing' | 'unreadable' | 'saveFailed' | 'library'
  format: string // wrongExtension: the extension the content needs, such as 'flac'; '' otherwise
}
export interface Settings {
  scanInterval: string; scanOnStart: boolean; genreSeparators: string; ignoredArticles: string; coverArtFiles: string
  lyricsPriority: LyricsPriority
  artistSeparators: string; artistSplitExceptions: string
  transcodeFormat: 'mp3' | 'opus' | 'aac'; transcodeBitrate: number; renamePattern: string; organizeByTags: boolean
  reviewDownloads: boolean; fixEncodingOnScan: boolean; enableDownloads: boolean; onlineMetadata: boolean; onlineMetadataChinaIp: boolean
  ytdlpEnabled: boolean; ytdlpBilibiliRefresh: boolean; lxSourcesEnabled: boolean; lxSourceMode: LxSourceMode; lxSourceId: string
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
export interface CookieInfo { site: DownloadSite; configured: boolean; count: number; signedIn: boolean; expiresAt: number /*first sign-in cookie to expire, 0 unknown or a session*/; updatedAt: number
  via: '' | 'file' | 'qr'; refreshable: boolean /*a QR sign-in the server can renew*/; checkedAt: number; refreshedAt: number; refreshError: '' | 'expired' | 'failed' }
export interface CookieSaveResult extends CookieInfo { dropped: number }
export interface QRPicture { size: number; path: string }   // one SVG path over a size × size module square, quiet zone included
export type BilibiliQRStatus = '' | 'waiting' | 'scanned' | 'signed_in' | 'expired' | 'failed'
export interface BilibiliQRState { state: BilibiliQRStatus; error: string; expiresAt: number; qr: QRPicture | null } // expiresAt (else 0) and qr while waiting or scanned
export interface TotpSetup { secret: string /*base32*/; uri: string /*otpauth://*/; qr: QRPicture; expiresAt: number }
export interface AppPassword { appPassword: string }
export interface YtdlpInstallState { running: boolean; error: string; finishedAt: number }
export interface YtdlpInfo {
  enabled: boolean; bilibiliRefresh: boolean; managed: boolean; installed: boolean; version: string; error: string; latest: string; checkedAt: number
  asset: string; jsRuntime: '' | 'deno' | 'node' | 'quickjs'; ffmpeg: boolean; install: YtdlpInstallState; cookies: CookieInfo[]
}
export type LxSourceMode = 'auto' | 'fixed'
export type LxSourceStatus = 'idle' | 'loading' | 'ready' | 'error'
export interface LxSourceUpdateAlert { log: string; url: string; at: number }
export interface LxSource {
  id: string; name: string; description: string; version: string; author: string; homepage: string
  sourceUrl: string // the link it came from, '' for a file
  size: number; enabled: boolean; position: number; allowUpdateAlert: boolean
  platforms: { platform: OnlinePlatform; qualities: OnlineQualityType[] }[] /*from its last successful start*/; status: LxSourceStatus; error: string
  updateAlert: LxSourceUpdateAlert | null; loadedAt: number; createdAt: number; updatedAt: number
}
export interface LxSourcesInfo { enabled: boolean; mode: LxSourceMode; sourceId: string; sources: LxSource[] }
export interface NowPlayingEntry { userId: string; username: string; trackId: string; player: string; since: number }
export interface ServerEvent { type: 'scan' | 'library' | 'nowPlaying'; data: unknown }

// ---- listening & scrobbling
export type PlayOrigin = 'user' | 'auto' | 'mix' | 'picks' // omitted when unknown
export type PlayEnd = 'finished' | 'next' /* the listener moved on */ | 'other'
export interface PlayReport {
  id: string; trackId: string; startedAt: number /*ms*/; listened: number /*seconds of the recording*/; end?: PlayEnd; origin?: PlayOrigin
}
export interface PlayResults { results: { id: string; result: 'played' | 'skipped' | 'none' | 'notFound' }[] }
export interface Play {
  id: number; trackId: string; playedAt: number; client: string
  title: string; artist: string; album: string; albumArtist: string; artistId: string; albumId: string; duration: number
  track: Track | null   // null when purged or missing
}
export interface ListeningTotals { plays: number; duration: number; tracks: number; artists: number; albums: number }
export type ListeningBucket = 'hour' | 'day' | 'week' | 'month'
export interface ListeningTimelineBucket { start: number; plays: number; duration: number }
export interface ListeningTopEntry { id: string; name: string; artist: string; plays: number; duration: number; coverArt: string; available: boolean }
export interface ListeningTopTrack extends ListeningTopEntry { track: Track | null }
export interface ListeningReport {
  period: string /* as asked, '' for from / to */; from: number; to: number; days: number /* calendar days in tz, ≥ 1 */
  tz: string; bucket: ListeningBucket; firstPlayAt: number
  totals: ListeningTotals; previous: ListeningTotals | null
  change: { plays: number | null; duration: number | null } // whole percent against previous (§5.17)
  newTracks: number; newArtists: number; activeDays: number; longestStreak: number
  timeline: ListeningTimelineBucket[]; clock: number[][] /*[weekday 0 = Monday][hour]*/
  busiest: { weekday: number /* 0 = Monday */; hour: number } | null // null without plays
  topArtists: ListeningTopEntry[]; topAlbums: ListeningTopEntry[]; topTracks: ListeningTopTrack[]
  topGenres: ListeningTopEntry[]; clients: ListeningTopEntry[]
}
export interface NextInput {
  queue: { trackId: string; origin?: PlayOrigin; listened?: number; end?: PlayEnd }[]
  current: number; similarTo?: string | null; limit?: number
  filter?: Partial<Omit<Preferences, 'updatedAt'>>
}
export interface DailyMix { date: string; createdAt: number; tracks: Track[] }
export interface WeeklyMix { week: string /* the Monday, local YYYY-MM-DD */; createdAt: number; tracks: Track[] }
export interface PickReason { kind: 'newArtist' | 'rareArtist' | 'newGenre' | 'rareGenre'; name: string /*of the genre, '' for an artist reason*/ }
export interface SongPicks { quick: Track[]; tryNew: Track[]; onRepeat: Track[]; rediscover: Track[]; reasons: Record<string, PickReason> }
export type ScrobbleService = 'lastfm' | 'listenbrainz'
export interface ScrobbleAccount {
  service: ScrobbleService; available: boolean /*turned on, and Last.fm configured*/; linked: boolean; needsRelink: boolean /*the service revoked access*/
  username: string; enabled: boolean; queued: number; lastError: string; lastErrorAt: number; lastSentAt: number; linkedAt: number
}
export interface ScrobblingAdmin {
  lastfm: { enabled: boolean; apiKey: string; hasSecret: boolean; configured: boolean; users: number }
  listenBrainz: { enabled: boolean; users: number }
}
```

## 9. Frontend architecture (`web/`)

```
web/src/
├── main.tsx, app.tsx (providers), router.tsx, index.css
├── components/ui/*            shadcn components (generated; edit only to theme)
├── components/                shared: cover-art, artist-links, page, page-header, empty-state, error-state, status-pages, spinner,
│                              mascot, app-toaster, theme-provider, logo, auth-card, multi-value-input
├── layouts/                   root-layout, guards, app-shell (app header / sidebar / mobile tab bar / player slots),
│                              app-header, app-sidebar, header-actions, quick-actions, user-menu, mobile-tab-bar,
│                              nav + section-tabs, navigation-progress, auth-layout
├── lib/api/{client,types,endpoints}.ts   fetch wrapper, contract types, one typed function per endpoint
├── lib/{utils,format,multi-value,artist-parts,cover,cover-theme,placeholder-art,errors,navigation,i18n,query-client,query-keys,platform,recent-searches,theme,theme-styles,demo}.ts
├── lib/lyrics/bilingual.ts    bilingual analysis and split of a tag editor draft, by the rules of §5.10 (no imports; unit-tested in web/tests)
├── stores/ui.ts               global UI state: tag-editor + add-to-playlist openers, header title, sidebar, mascot switches
├── hooks/                     use-media-query, use-auth, use-server-events, use-theme, use-mascot-art
├── features/auth/             login + first-run setup pages
├── features/library/          browsing pages + track list + album/artist cards + context menus + add-to-playlist,
│                              listening report, mixes, immersive cover theme
├── features/player/           audio engine, queue store, player bar / window, mini player, now-playing sheet,
│                              lyrics, picture-in-picture lyrics, queue, auto-stop timer, mascot companion, PWA glue
├── features/settings/         user settings, Last.fm callback and About pages
├── features/manage/           library manager, tag editor, rename, upload, links, online music, doctor, trash, history
├── features/admin/            users, libraries & scan, server settings (general, yt-dlp, sources, scrobbling, system)
├── features/demo/             demo welcome notice (/welcome), About this demo (/demo), music credits
└── locales/{en,zh,ja}/{common,auth,library,player,settings,manage,admin,demo}.json, collected per language by locales/{en,zh,ja}.ts
```

### 9.1 Routes
| Path | Page | Feature |
|---|---|---|
| `/login`, `/setup` | auth pages (no shell). Sign-in shows the code field only once the server answers `totp_required`, then sends username, password and code together and returns to the page that asked for it (`redirectTarget` in `@/lib/navigation`: a path of this site only, else Home); setup goes to `/login` when someone else finished it first | auth |
| `/welcome` | Demo welcome notice (no shell, `AuthLayout` + `AuthCard`): software not a service, openly licensed music, read-only, the copyright contact; Music credits dialog; Enter the demo (disabled while `GET /api/v1/demo` loads) → `acceptDemoNotice()` and back to the page asked for; when `/api/v1/demo` failed the notice shows an error with retry and entering is `acceptDemoNotice(false)` (this page load only, not stored). Demo servers only (`DemoOnly`) | demo |
| `/demo` | About this demo: the notice, Subsonic sign-in (`demo`, any password), privacy, and the music credits (`GET /api/v1/demo`); in the account menu on demo servers only (`DemoOnly`), in place of Log out | demo |
| `/` | Home | library |
| `/search` | Search | library |
| `/library` | Mobile library hub (list of sections; below 768px Radio is left out while it has a tab, see §9.3 Layout) | library |
| `/albums`, `/albums/:id` | Albums grid (`?sort`, `?seed` with `?sort=random`, `?order`, `?starred=1`, `?genre`, filter text `?q`), album detail (a `program` album redirects to `/radio/programs/:id`) | library |
| `/artists`, `/artists/:id` | Artists (`?sort`, `?order`, `?all=1`, filter text `?q`; letter sections and the A–Z rail only when sorted by name without filter text), artist detail | library |
| `/songs` | Songs, virtualized (`?sort`, `?order`, `?starred=1`, `?genre`, filter text `?q`); Play queues the list in its order and Shuffle shuffles it, up to the queue limit, except that Shuffle with no filter, only the favorites or only a genre plays the library or that collection | library |
| `/genres`, `/genres/:name` | Redirects to `/albums` and `/albums?genre=<name>` (`GenreRedirect`) | library |
| `/favorites` | Starred | library |
| `/playlists`, `/playlists/:id` | Playlists, playlist detail | library |
| `/radio`, `/radio?tab=stations` | Program shows; internet radio stations | library |
| `/radio/programs/:id` | A program show's album page, under Radio in the sidebar; an album that is not a `program` redirects to `/albums/:id`, and `/radio/programs` to `/radio` | library |
| `/listening` | Listening report (overview + history; `?range=7d|30d|90d|12m|all|m<YYYY-MM>|y<year>&tab=history`) | library |
| `/daily` | Daily mix (today's songs, play / shuffle) | library |
| `/weekly` | Weekly mix (this week's songs, play / shuffle) | library |
| `/settings`, `/settings/:tab` | User settings as route tabs: Account (`/settings`: profile, password, two-factor sign-in, signed-in devices, log out), `appearance` (+ mascot), `playback` (+ skipped songs, keyboard shortcuts, except on touch-only devices), `apps` (Subsonic apps; install app: the browser's prompt or the iOS steps, absent where neither applies or once installed), `scrobbling`. A demo server leaves out the profile form, password, two-factor sign-in, signed-in devices, log out and API keys. `/settings/:tab#<section>` scrolls to the section, `/settings#<section>` redirects to the section's tab, `#about` to `/about`, an unknown tab to `/settings` | settings |
| `/settings/lastfm` | Last.fm sign-in callback (links the account, then back to `/settings/scrobbling`) | settings |
| `/about` | About Rainy as an album page: version, links to the release notes, source code, and issue tracker; the version ranges as a track list, newest first, with the AI models used in each as featured artists; credits (reference projects, technologies with **Show all**, Subsonic compatibility); usage notice and license (linked from the sidebar footer and the account menu) | settings |
| `/manage/sections` | Manage list (`MANAGE_HOME`): the manager sections the role can see, opened by the phone Manage tab | manage |
| `/manage` | Tracks, list view (track table + tag editor) | manage |
| `/manage/folders` | Tracks, folders view (folder browser) | manage |
| `/manage/upload` | Add › Upload (files and folders from this device) | manage |
| `/manage/links` | Add › Links (YouTube / bilibili / SoundCloud downloads with yt-dlp); `?settings=1` opens its settings sheet (administrators only; ignored otherwise) | manage |
| `/manage/online` | Add › Online (online music search + downloads); `?settings=1` opens its settings sheet (administrators only; ignored otherwise) | manage |
| `/manage/review` | Add › Review (downloads waiting for review) | manage |
| `/manage/groups` | Maintenance › Groups (groups and their members) | manage |
| `/manage/names` | Maintenance › Names (artists with other names merged into them) | manage |
| `/manage/doctor` | Maintenance › Doctor | manage |
| `/manage/trash` | Maintenance › Trash | manage |
| `/manage/history` | Maintenance › History (edit log) | manage |
| `/admin`, `/admin/libraries`, `/admin/users` | Admin › Libraries (`/admin` redirects there; `?add=1` opens the add dialog, linked from the home page while an administrator's server has no library), Admin › Users | admin |
| `/admin/settings`, `/admin/settings/:tab` | Admin › Settings, one page: Metadata, Streaming & downloads, Organizing files and Scrobbling (`#metadata`, `#streaming`, `#organize`, `#scrobbling` scroll to a group). Old links redirect, as `/admin/settings/<part>` or `?tab=<part>`: `general` to `/admin/settings`, `ytdlp` to `/manage/links?settings=1`, `sources` to `/manage/online?settings=1`, `scrobbling` to `/admin/settings#scrobbling`, `system` to `/admin/status`, anything else to `/admin/settings` | admin |
| `/admin/status` | Admin › Status (versions, ffmpeg, sizes, clear cache) | admin |

Every page module lives at `web/src/features/<area>/pages/<name>-page.tsx` and default-exports its
component; `router.tsx` lazy-loads them. Manage routes are guarded (canManage/admin), admin routes
guarded (isAdmin); unauthenticated users are redirected to `/login` (or `/setup` when not initialized), and on a demo
server `RequireAuth` sends a visitor to `/welcome` until `demoNoticeAccepted()` (`@/lib/demo`: localStorage
`rainy.demoNotice` equals the notice version, kept in memory too when storage is refused; bump the version when the
notice says something new). `/login` and `/setup` send a signed-in user on the same way, lead to each other by
`initialized`, and still render, with a notice, while the server cannot be reached; elsewhere the offline screen with
a retry takes their place. `DemoOnly` pages lead Home on any other server. A page that fails to render or load shows its error
inside the shell, so the player keeps going; any other path shows the not-found page.

### 9.2 Cross-feature contracts
A feature imports another feature only through the `@/features/…` modules listed in this section (player store, types,
dock and settings API, and track actions). Shared code (`components`, `hooks`, `lib`, `stores`, `layouts`) imports
features only through the player store, types and dock and the shell slots listed here; `src/router.tsx` composes pages.
`web/eslint.config.js` enforces both lists.
- `@/lib/api/endpoints` — `api.albums.list(params)`, `api.albums.get(id)`, … one function per endpoint in §7.
  Errors throw `ApiError { status, code, message, retryAfter }` (`retryAfter`: seconds from a `Retry-After` header);
  a request that gets no answer throws status 0 with code `network`, a success answer with broken JSON code `parse`, and an
  aborted one rejects with the browser's `AbortError`. `401` from any call (except auth endpoints)
  invalidates the `['auth']` query so the router redirects to `/login`, after `clearUserSessionState()` (`@/lib/query-client`;
  also on sign-out, even when that request fails, and when another user signs in) has dropped what the user left in this browser: cached queries, the queue,
  recent searches, and whatever a module registered with `registerSessionReset` (`@/lib/session-reset`). What still needs the
  session goes to `registerBeforeSignOut` of the same module: signing out waits for it. A query is fresh for
  30 s, is not refetched on window focus, and is retried once unless the answer was a 4xx.
- `@/lib/cover` — `coverUrl(coverArt: string, size: number): string` snaps size to 64/128/256/512/1024 (device-pixel aware), returns `''` for empty ids.
- `@/lib/format` — `formatDuration(sec)`, `formatDurationLong(sec)`, `formatBytes(n)`, `formatDate(ms)`, `formatRelative(ms)`, `formatBitrate`; 0 shows as "—" for dates and as "Never" for a relative time, bytes use binary multiples.
- `@/stores/ui` — `useUI` zustand store: `tagEditor: {open: boolean, trackIds: string[]}`, `openTagEditor(ids)`, `closeTagEditor()`, `addToPlaylist: {open, trackIds}`, `openAddToPlaylist(ids)`, `closeAddToPlaylist()`, `segments: {open, track: Track | null}`, `openSegments(track)`, `closeSegments()`; `headerTitle: {title: string, shown: boolean, back?: {to?: string, fallback?: string}} | null`, `setHeaderTitle(v)` (the title a page without a top bar of its own hands to the app header, and on phones its back button's target, see §9.3); `miniPlayerHidden`/`setMiniPlayerHidden(b)` (phones: a page bar covers the tab bar, so the shell hides the mini player; the manager's selection bar sets it while mounted); persisted as `rainy.ui`: `sidebarOpen`/`setSidebarOpen(b)`, `mascotArt`/`setMascotArt(b)` (mascot illustrations, default on), `mascotCompanion`/`setMascotCompanion(b)` (corner companion, default on), `radioTab`/`setRadioTab(b)` (whether Radio last had something to show, for `useRadioAvailable` before its lists load, default off).
  The shell mounts `<TagEditorHost/>` (from `@/features/manage/tag-editor-host`; the editor is a chunk of its own, loaded when the sheet first opens, with a spinner and then, if it cannot be loaded, Try again and Reload in the sheet) and `<AddToPlaylistHost/>` (from `@/features/library/components/add-to-playlist-host`), which also mounts `<SegmentsHost/>`: the songs of one track's file, with Play songs (all in order) and Add to queue; and `<ActionSheetHost/>`: the one phone action sheet that every "…" menu (`ActionMenu`) opens through `useActionSheet` (`features/library/lib/action-sheet.ts`), so a sheet stays open when the row that opened it unmounts.
- `@/features/player/store` — `usePlayer` zustand store (persisted as `rainy.player`: `volume`, `muted`, `repeat`, `infinite`, `nowPlayingLyrics`, `stageTurntable`):
  ```ts
  type RepeatMode = 'off' | 'all' | 'one'
  type PlayerPanel = 'none' | 'queue' | 'lyrics'
  interface PlayerState {
    queue: PlayableTrack[]; index: number     // -1 = nothing loaded
    isPlaying: boolean; shuffle: boolean; repeat: RepeatMode; volume: number /*0..1*/; muted: boolean
    infinite: boolean                         // infinite mode
    similarTo: SimilarTo | null               // { id, title } of the song similar songs are played for
    awaitingMore: boolean                     // the queue ended while more songs are to follow; appendAuto continues playback
    nowPlayingOpen: boolean; panel: PlayerPanel
    nowPlayingLyrics: { sheet: boolean; stage: boolean } // Now Playing opens on the lyrics; default sheet off, stage on
    stageTurntable: boolean                   // the stage and the phone sheet show the turntable in place of the large cover; default off
    originalQueue: PlayableTrack[] | null     // unshuffled order while shuffle is on
    playTracks(tracks: readonly PlayableTrack[], startIndex?: number, opts?: QueueOptions & { shuffle?: boolean }): void
    playSimilar(track: PlayableTrack): void   // the track, then songs like it, in place of the queue; the current song plays on
    playNext(tracks: readonly PlayableTrack[], opts?: QueueOptions): number; addToQueue(tracks: readonly PlayableTrack[], opts?: QueueOptions): number // songs queued; addToQueue: before the upcoming autoAdded entries
    appendAuto(tracks: readonly PlayableTrack[]): void; clearAuto(): void; toggleInfinite(): void       // toggling off runs stopSimilar
    stopSimilar(): void                       // similarTo = null, and clearAuto
    play(): void; pause(): void; togglePlay(): void
    next(): void                              // by the user; ignores repeat-one; at the end wraps with repeat-all, else stops on the last track, rewound
    prev(): void                              // restarts the track after 3 s, else the previous one (wraps with repeat-all)
    jumpTo(index: number): void; removeAt(index: number): void; move(from: number, to: number): void
    clearQueue(): void; clearUpcoming(): void; onTrackEnded(stop?: boolean): void // stop: the auto-stop timer ends here, the next entry loads paused
    onTrackFailed(): void                     // the engine moves on from an entry that can't be played: next() without a skip
    setVolume(v: number): void; toggleMute(): void; toggleShuffle(): void; cycleRepeat(): void
    setNowPlayingOpen(open: boolean): void    // opening shows the lyrics when the surface's nowPlayingLyrics is on, else drops a lyrics panel (radio keeps its panel); closing restores the previous panel while it is still lyrics
    setPanel(p: PlayerPanel): void            // while Now Playing is open, also sets the surface's nowPlayingLyrics to p === 'lyrics'
    setStageTurntable(on: boolean): void
    restoreQueue(snapshot: QueueSnapshot): void            // startup restore, without playing
    patchTrack(trackId: string, patch: Partial<Track>): void // e.g. after starring
  }
  export const usePlayer: UseBoundStore<StoreApi<PlayerState>>
  export const useCurrentTrack: () => PlayableTrack | undefined
  ```
  Queue entries are `PlayableTrack` (`Track & {streamUrlOverride?, isRadio?, autoAdded?, segment?, from?, fromName?, origin?}`); `autoAdded` marks songs infinite
  mode or `playSimilar` added. Each entry is a copy of its track, so a song can be queued twice; `entryKey(entry)` tells
  entries apart and survives `patchTrack`. `playNext` and `addToQueue` start playback when nothing is loaded. Shuffling
  (`opts.shuffle` overrides the current mode) puts the current or picked song first, else a random one, and the rest in
  random order after it; turning it off restores `originalQueue` at the current song.
  A radio station is an entry with `isRadio` and its stream URL as `streamUrlOverride`, which the engine plays as it is:
  it has no duration, seeking, preload, scrobbles or server queue, and the UI shows a "Live" badge in place of the scrubber.
  `from` is the in-app path an entry was played from and `fromName` that page's name when it was queued
  (`QueueOptions { from?: string | null; fromName?: string; origin?: PlayOrigin }`: `from` omitted, the page open now —
  `location.pathname + location.search`, named by `document.title` less " · Rainy"; `null`, none). `usePlayCollection`
  passes the collection's page and `CollectionSource.name` (`collectionPath` in `lib/collection-source.ts`, unit-tested:
  album, artist, playlist; a genre, the favorites and a library shuffle, started from the Songs page, keep the page open
  now), the Daily and Weekly Mix cards their
  pages and titles, and a song picked in Search & quick actions `/search?q=`. `appendAuto` entries and queues restored
  from ids have none.
  `origin` is who chose the song: `user` unless the caller says otherwise (`mix`: the mix cards and pages; `picks`: the home
  page's song shelf). `playOrigin(entry)` (`lib/play-source.ts`, unit-tested) reads it, `auto` for an `autoAdded` entry
  without one, `undefined` for one restored from ids or the server.
  Infinite mode (`engine/infinite.ts`, pure helpers in `lib/infinite.ts`, started by `<AudioEngine/>`): with
  `infinite` on, `repeat` off and a current entry that is neither radio nor a program episode (`program`), when two or
  fewer entries follow the current one it posts `/recommend/next` (`nextInput`: the last 500 songs of the queue with their
  play facts, no stations; limit 10; `filter` from the queue filters below) and calls `appendAuto` (duplicates of queued songs dropped);
  a request that failed or added nothing is not repeated until the queue changes or moves on (`refillKey`: length, index and
  the ids around the current entry, not what was skipped), and results for a replaced queue are dropped.
  "Play similar songs" (`playSimilar`) sets `similarTo` and `repeat` off, and its queue is refilled the same way whatever
  `infinite` says (`keepsGoing`). When the song is the current entry (not as a segment), only what
  follows it is replaced. `similarTo` ends with `playTracks`, `clearQueue`, `clearUpcoming`, `stopSimilar` and with infinite mode
  turned off; the local queue keeps it, the server's does not. While it is set the queue names the song in its header,
  in place of the counts (`player:queue.similarTo`), and the ∞ button is on; without `infinite` it runs `stopSimilar`.
  Play facts (`lib/play-facts.ts`, unit-tested) are what the player keeps in memory of each queue entry, for the server to
  judge: `listened`, the seconds heard in the pass that went furthest (seeks left out), and `end`, the strongest of `finished`
  (played to its end), `next` (the user moved forward: `next()`, `jumpTo` a later entry) and `other`: going back, a playback
  failure (`onTrackFailed`), the auto-stop timer, a new or changed queue, and any move while `overlap` is on (`usePlayback`), as the
  song before has been listened to by then and the current one has hardly been heard. Entries passed over have 0 and no `end`.
  After a restore, `listened` is unknown for the entries before the current one, and the current one has its saved position.
  Play reports (`engine/play-reporter.ts`): every pass of an entry that sounds, except stations and segment entries, and
  all of them in demo mode, is a play of its own with a random `id`; repeat-one starts another. When a pass starts
  sounding the player posts `/now-playing`, and when it ends `/plays`. `end` is `next` at most once per entry, and only when no other
  pass went further and the entry wasn't played before the page loaded; else it is `other`. When the page is hidden or closed the
  pass is reported as far as it got, with keepalive and without `end`, and later once more with the same `id`.
  The outbox (`engine/play-outbox.ts`, unit-tested) stores each report under a `localStorage` key of its own, `rainy.plays.<user id>.<id>`,
  until the server answered it: also the pass that goes on, once a second, in case the page dies. What is waiting is sent when
  the player starts and with every ended pass, oldest first, 100 at a time, for the signed-in user only. An answer, or a
  refusal with a 4xx other than 401 and 429, settles a report; at most 200 wait, the newest. Before signing out the
  player pauses, sends what is left for at most 3 s, and then deletes the user's reports.
  Queue filters (`lib/queue-filter.ts` `withoutSkipped`, rules in order): long songs (`lib/long-tracks.ts`, while the
  playback pref `skipLongTracks` is on; default on; `longTrackMinutes`, whole minutes 1–600, default 10: `duration` at
  least the limit), then instrumental versions (`instrumental` of the entry, while `skipInstrumentals` is on; default on:
  the server goes by the title, §5.3). All prefs live in `usePlaybackPrefs`, persisted as
  `rainy.playback`; radio and program episodes never match. The three prefs of these filters (`SkipPrefs`) belong to the account
  (`/me/preferences`, §7.1), and the persisted ones are a copy: `engine/skip-prefs.ts` (unit-tested) replaces it with the
  account's when the player starts and when the page gets the focus back after a minute or more, and `saveSkipPrefs(patch)`
  applies a change at once, sends changes one at a time, marks the home page's song picks as outdated, and puts back what the
  account has when it could not be changed, or what the browser had until the account answers. An answer requested before a
  change was saved never replaces it. Sign-out resets the copy to the defaults. Prefs of version 1 of `rainy.playback`,
  which were the browser's alone, wait as `unsaved` when they differ from the defaults, and are saved to the first account
  signed in here that never saved any. While there are some, every change first asks the account whether it has saved any
  (`updatedAt`), and sends nothing when it does not answer; an account that has keeps its own and `unsaved` is dropped. In demo mode the prefs stay in the browser. `playTracks`, `playNext` and `addToQueue` leave out what the
  rules match and toast how many (`player:skipped.long`, `.instrumental`, or `.both`) with an undo icon button
  (`components/skipped-toast.tsx`) that puts them back (`withSkippedBack`: after the entry each followed in the list,
  in both orders, but none before the current entry: those go right after it; nothing when the queue no longer holds
  the list). The song at an explicit
  `startIndex` always stays (callers playing a whole list pass `undefined`); a rule the picked song matches, or one that
  would leave no song, leaves nothing out, so an album of long pieces or of instrumental versions plays through.
  `appendAuto` drops matching suggestions silently. `restoreQueue` never filters.
  Segment entries (`segmentEntry`): one song inside a track's file, built from a `TrackSegment`. The entry keeps the
  track's id and fields but carries the song's title (else the fallback "Song n"), its artist (else the track's), its
  length as `duration`, its `instrumental`, `program: false` (no bookmarks) and `segment: {position, start, end, track}` (seconds in the
  file). The engine plays only `start`–`end`, publishes times relative to `start` (`fileTime` maps back), seeks the
  loaded element instead of reloading for the next song of the same file (or lets it play on when that song starts within
  0.3 s of the position), never preloads a segment, and does not
  scrobble it. Lyrics of a segment entry are those of its position (`segment` in §7.5).
  The local and server queues keep each entry's segment position (§7.4; the server position is in the file, `entryTime` maps it back); a restored position whose segment is gone
  drops that entry; segments that cannot be loaded (offline, a server error) fail the restore, so the saved queue is
  kept for the next start.
  Playback position lives in a separate high-frequency store `usePlayback` (`currentTime, duration, buffered,
  buffering, overlap, seek(t)`, `overlap` while the song before still plays on under the current one, §9.4; the engine publishes with `update` and registers its seek handler) so lists don't re-render.
  The seek handler schedules a debounced server save even while paused. Queue saves run one at a time. A flush
  requested during a save uses the latest queue and position once the active request finishes. A waiting page-hide
  flush retains its keepalive flag. While playing, the position is saved there about every 30 s; nothing is sent while a
  radio station is the current entry, in demo mode, or when neither the queue nor the position (to 5 s, exact after a seek) changed.
  The local queue (`rainy.queue`) holds whole entries, or, when they exceed the storage quota, only track ids and segment
  positions without radio (*compact*); the position is kept apart (`rainy.queue.position`, every second while playing).
  A saved entry without `lossless` or `instrumental` counts as neither.
  Both are deleted on sign-out. At startup the queue saved here by the signed-in user is restored, else the server's.
  With a compact local queue, the saved queue tracks the current occurrence's index
  after omitting radio entries and uses its original index to find the saved position.
- `@/features/player/types` — `PlayableTrack`, `EntrySegment`, `segmentEntry(track, segment, fallbackTitle)`, `fileTime(entry, t)`, `RepeatMode`, `PlayerPanel`, `isLive(track)`, and the stream quality,
  transcode format and ReplayGain mode lists and types.
- Shell slots imported from the player feature: `<PlayerDock/>` (tablet/desktop: bottom bar or floating window; positions itself), `<MiniPlayer/>` (mobile, above tab bar), `<NowPlayingSheet/>`, `<AudioEngine/>` (headless), `<MascotCompanion/>` (tablet/desktop while `mascotCompanion` is on; positions itself above the player chrome).
- Other shell slots: `<ImmersiveTheme/>` and `<CoverGlow/>` (from `@/features/library/components/immersive-theme`) and the header's
  appearance controls `StylePicker` and `AccentPicker` (from `@/features/settings/components/appearance-section`).
- `@/features/player/settings-api` — what the settings pages read and change in the player: `usePlaybackPrefs`, `saveSkipPrefs`,
  `clampLongTrackMinutes`, `MIN_LONG_TRACK_MINUTES`/`MAX_LONG_TRACK_MINUTES`, `useStopTimer` and `idleOptions` ("When you're away", §9.4 *Auto-stop timer*), `useInstallPrompt`/`promptInstall`, and
  `canControlVolume()`/`canPlayFormat(format)`.
- `@/features/player/dock` — `usePlayerDock` zustand store (persisted as `rainy.player-dock`): `mode: 'window' | 'bar'` (unknown values, including the retired `compact`, fall back to `bar`), `barAutoHide: boolean` (the bar is unpinned), `barLyrics: boolean` (§9.4 *Lyrics in the bar*), `setMode(mode)`, `setBarAutoHide(b)`, `setBarLyrics(b)`. `<PlayerDock/>` mirrors it to `<html data-player-dock="bar|collapsed|window|idle">`, which `index.css` maps to `--player-reserve` (full-width bottom space: sidebar, side panel; none for the floating bar), `--player-clearance` (`.page-pad`, sticky footers) and `--player-toast-bottom/right`.
- `@/components/artist-links` — `<ArtistLinks display artists fallbackId>` shows the display artist string with each of its
  artists linked to their page; with one artist, or when the string does not name them all in order, the whole string links
  to `fallbackId`, and is plain text when that is empty.
- `@/lib/query-keys` — `queryKeys` and `LIBRARY_QUERY_ROOTS`: every query showing library data starts with one of these
  roots so `library` server events refresh it; `random` (`['random', …]`, e.g. the home song picks) is deliberately not a
  root so shuffled lists don't reshuffle under the user. `libraryEventAffects(reason, key)` (unit-tested) picks the queries
  a `library` event refreshes: `scan_unchanged` → the `lyrics`, `manage` and `admin` roots; `lyrics`, `segments` → all but
  `home`, `genres`, `programs` and the album and artist lists; `cover`, `programs` → all but `genres`,
  `lyrics`, `segments`; `artists` → all but `lyrics`, `segments`; any other or unknown reason,
  and a reconnected event stream → every root. Inside the library feature, `lib/star.ts` (`useToggleStar`,
  `patchStarred`) patches starred state into cached queries and the queue at once, and puts it back with an error toast when the request fails; the player has its own `hooks/use-toggle-star.ts`.
- `@/lib/admin-queries` — `adminKeys` and the admin `queryOptions` (`librariesQuery`, `settingsQuery`, …) plus
  `DEFAULT_RENAME_PATTERN`; `@/hooks/use-libraries` — `useLibraries()` (the active libraries: administrators'
  from `/admin/libraries`, other managers' from `/manage/libraries`; empty until one is added), `useOptionalSettings()`, `useDefaultRenamePattern()`; `@/hooks/use-start-scan` —
  `useStartScan()` (`POST /admin/scan`, a toast, 409 → "already running"), used by Admin › Libraries and by
  `FullScanButton` (`@/components/full-scan-button`). Shared by the admin and manage areas.
- `@/lib/radio-queries` — `radiosQuery()` (`['radios']`) and `programsQuery()` (`['programs']`); `@/hooks/use-radio-available` —
  `useRadioAvailable(enabled = true)` (a station or a program show exists, `radioAvailable` in `@/lib/radio-available`,
  unit-tested; until both lists have loaded, or when they fail, the last answer seen in this browser, `useUI.radioTab`;
  `false` when disabled). Shared by the Radio page and the phone tab bar (§9.3 Layout).
- `@/features/library/components/track-actions` — `<TrackActionsMenu tracks={Track[]} context?:{playlistId?:string, position?:number} trigger?>` renders a "…" button (DropdownMenu on desktop, Drawer action sheet on mobile) with: Play next, Add to queue, Play similar songs (a single track, neither a program episode nor a segment entry), Add to playlist, Go to album, Go to artist (one "Go to {name}" entry per artist when the tracks have several, `goToArtistItems`; tracks by different artists offer only a first artist they share; the page that is open has no entry), Star/Unstar, Songs… (a single track with `segmentCount > 0` → `openSegments`), Download, Edit tags (managers → `openTagEditor`), Remove from playlist (when in playlist context).
- `@/features/library/components/artist-members-dialog` — `<ArtistMembersDialog open onOpenChange artist={{id, name, members: {name}[]}} onSaved?>` edits a group's members (a `MultiValueInput` of names in order: `,` `，` `、` `;` or Enter adds one, a pasted list splits; MusicBrainz suggestions while online metadata is on) and saves them with `PUT /api/manage/artists/{id}/members`; the artist page's **Edit members** and Maintenance › Groups open it.

### 9.3 Design system
- Aesthetic: calm, modern, Apple-Music-inspired minimalism. Lots of whitespace, big artwork, restrained colour; the accent is used sparingly (play buttons, active nav, progress).
- shadcn style `new-york`, CSS variables. Light + dark (follows system, user override). Style presets (`lib/theme-styles.ts` `STYLES`, `<html data-style>`, persisted as `rainy.style`, default `apple`): `anthropic` (base tokens in `index.css`: warm paper surfaces, terracotta `--primary`, radius `0.625rem`, Segoe UI / system Latin faces, serif `h1`), `openai` (neutral, an ink `--primary` — near-black in light, near-white in dark —, `0.5rem`, Inter Variable; `[data-slot="button"]` is a pill), `apple` (cool grey, blue, `0.875rem`, system font), `google-md` (blue-tinted, Material blue, `0.875rem`, Roboto when installed); each sets `--background`…`--ring` (taken from the style's design source, see [Design](../development/design.md#theme)), `--radius`, `--app-font-latin` (CJK fallbacks follow in `--app-font` = Tailwind `font-sans`) and `--app-font-heading` for light and dark; the sidebar tokens follow `--card`/`--accent`/`--border`. `useTheme()` exposes `style`/`setStyle`; a theme, style or colour changed in one tab applies in the others; `STYLE_PREVIEWS` holds each style's page backgrounds (`<meta name="theme-color">`, mirrored in the `index.html` pre-paint script and `pwa.config.ts` for the default). A style is also a layout and a starting colour: `STYLE_CHROME` maps it to a chrome layout (`header` | `sidebar`, `<html data-chrome>`, set by `applyTheme`; `apple` and `openai` → `sidebar`), `STYLE_QUICK_ACTIONS` to how Spotlight search shows in the chrome (`icon` | `field` | `none`; `openai` and `google-md` → `field`, `apple` → `none`) and `STYLE_RAIL` to the collapsed sidebar (`icons` | `labels`; `google-md` → `labels`), see Layout below; `STYLE_DEFAULT_ACCENT` the colour it starts with (`cover`, immersive mode, for `apple`; `original` elsewhere). Colours selectable in settings (`ACCENTS` = `cover` (immersive mode, below), `original` (the style's own accent), `blue`, `green`, `purple`, `pink`, `orange`; CSS vars `--primary`/`--primary-foreground`/`--ring`; persisted as `rainy.accent` and read by `storedAccent(saved, legacy, style, current)`: `parseAccent` reads the values `RETIRED_ACCENTS` lists as their hue, and unset or unknown values take `STYLE_DEFAULT_ACCENT[style]`; `storeAccent` also writes `rainy.accent.model` = `'2'` (`current`) and removes the legacy `rainy.immersive` key. Without the marker a saved colour is read the old way once and stored again (`accentNeedsMigration`): while `rainy.immersive` is set, `'1'` reads as `cover` and `'0'` keeps the saved highlight (`original` for none); unset, a colour saved under a style that starts with `cover` (`apple`, immersive by default then) reads as `cover`; `setStyle` also sets the colour to `accentForStyle(saved, from, to)`: the old style's starting colour becomes the new style's, a colour the user picked against it stays): each style offers the hues of its design source, `STYLE_ACCENTS[style]` holding their light and dark `primary`/`foreground` (`styleAccents(style)`: `anthropic` original, blue, green; `openai` original, blue, purple, orange; `apple` original, purple, pink, orange; `google-md` original, green, purple, orange), matching the `:root[data-style][data-accent]` / `:root.dark[data-style][data-accent]` rules in `index.css` (sources in `theme-styles.ts`). `useTheme().accent` carries `resolveAccent(saved, style)`: a hue the style lacks shows as `original` while the saved value stays (`useTheme().savedAccent`; the style cards preview `accentForStyle(saved, current, card)` resolved for each style), and `cover` stays `cover`; `<html data-accent>` carries `accentAttribute` of it, `original` for `cover` (the cover's tokens replace it once applied; the `index.html` pre-paint script mirrors the offered lists, the retired mapping and that old-colour reading, and paints `original` for anything else). An `@media (prefers-contrast: more)` block in `index.css` swaps in higher-contrast values for `apple`, `openai` and `anthropic` (light rules `:root:not(.dark)[…]`). Pickers (`AccentPicker`, labelled `accent.label`) list `accentChoices(style)` — `cover`, a thin divider, then `styleAccents(style)` — and draw each swatch as an `accent-swatch` utility from `swatchStyle(accentSwatch(accent, style), wheel)`, so it shows the current theme's colour and its check mark the on-colour; `cover` is a colour wheel (`IMMERSIVE_SWATCH`, labelled `accent.cover`), and Settings → Appearance shows `appearance.immersiveHint` under the label while it is chosen (`appearance.accentHint` otherwise).
- The artist page (`pages/artist-page.tsx`) shows, each only when it has something: top songs, releases, members, groups, programs and, last, a `HorizontalShelf` of similar artists. Below 1024px it shows 5 top songs until Show all, above all of them in two or three columns read downwards. The releases are one grid, newest first (undated ones last in their year), filtered by pills (`lib/artist-releases.ts`, unit-tested; kept in `?releases=`): All, Albums (chosen by default), Group albums, Appears on and Compilations, each only when it has releases, and All only next to two others; the artist's own and group albums stay under theirs when tagged as compilations, such as a best-of. The counts leave program shows out; an artist with nothing else shows their number. A member or group without songs the user can see is no link. The address of a name merged into another artist (§7.2) changes to that artist's. The shelf has its own query (`similarArtistsQuery`, `['artists', id, 'similar']`), so the page does not wait for it, and stays away when it fails.
- Cover colours (`lib/cover-theme.ts`): one pipeline for everything a cover colours. Its seeds are the `main` and `vivid` colours of the cover, which the server extracts (`GET /api/v1/cover/{coverArtId}/colors`, §5.9; `coverSeedsQuery` / `useCoverSeeds` in `hooks/use-cover-seeds.ts`, cached per cover under `['cover-seeds', coverArt]`); the web app reads no pixels. A cover whose colours fail to load (an item without artwork) caches `null` seeds like a cover with nothing to see, so the colours on screen stay instead of an earlier cover's; since the request may also have failed on a passing network error, `null` seeds and the neutral Now Playing palette made from them are stale after a minute (`MISSING_COVER_STALE_TIME`) and requested again when next used. The player takes its tone from them (`playerTone`: the main colour, or the vivid one for a mostly grey cover that has one): `nowPlayingPalette(seeds)` is the Now Playing gradient (top at OKLCH lightness 0.36–0.5, chroma ≤ 0.16 and kept at ≥ 4.5:1 against white text; bottom at 0.55× that lightness) and `nowPlayingTint(seeds)` the phone mini player tint (below). Immersive mode (below) uses them through `coverTheme(seeds, siteDark)`, which derives the tokens (`--background`, `--foreground`, `--card`, `--popover`, `--secondary`, `--muted(-foreground)`, `--accent`, `--border`, `--input`, and `--primary`/`--primary-foreground`/`--ring` unless the cover is greyscale), whether the app renders dark, and the backdrop fields. A dark app theme always gets a deep page; a light theme gets a pale tint, or a deep page for dark covers. Text tokens keep ≥ 4.5:1 contrast. With any colour but `cover` the app takes nothing from a cover (the player still does): album, playlist and artist pages (`<Page {...useCoverTheme(coverArt)}>`, which then only sets the page's classes) keep the style's own tokens like every other page, and there is no separate album colours setting.
- Immersive mode (the `cover` colour; `useTheme().immersive` = `accent === 'cover'`, `useImmersive()`; chosen with `setAccent`, on by default for `apple`, see above): the whole app takes on the cover colours, the highlight (`--primary`/`--primary-foreground`/`--ring`) included (the style's `original` without a cover or for a greyscale one). Cover pages publish their cover (`useCoverTheme(coverArt, loading)` sets `usePageCover`; while the page query is pending the cover on screen stays, and a page that unmounts lets go of its cover after the commit, so the next cover page takes over without the colours passing through the playing track's or the user's theme; album cards prefetch `coverSeedsQuery(coverArt)` with the album on hover or press); `<ImmersiveTheme/>` (`features/library/components/immersive-theme.tsx`, mounted in the app shell) takes that cover, else the playing track's (`useCurrentTrack`), and hands `coverTheme(seeds, resolvedTheme === 'dark')` to `useTheme().setOverride`, which `applyTheme` sets inline on `<html>` (tokens, `.dark`, colour scheme, background, `<meta name="theme-color">`) and removes again when there is no cover or the mode is off; the previous cover's colours stay while the next one's load. When one override replaces another, `applyTheme` glides the tokens (`morphColors` in `lib/theme-morph.ts`): the override's properties are registered as inherited `<color>` custom properties (`CSS.registerProperty`, when an override is first painted), `<html>` transitions them inline (700ms, `cubic-bezier(0.4, 0, 0.2, 1)`) while a temporary rule holds every other element's transitions (except elements that only move or fade: `data-chrome-motion`, vaul drawers and overlays, sonner toasts, and the `transition-transform` and `transition-opacity` utilities, so drawers, toasts and press effects keep animating), and `<html>`'s background is `var(--background)`, so it follows; nothing is captured, so the page keeps scrolling, loading and taking presses during the change, and a next override retargets the running glide. Turning the mode on or off, a style change, a background tab, reduced motion or a browser without `CSS.registerProperty` changes the colours at once. `resolvedTheme` stays the user's choice. The picture-in-picture lyrics window copies the inline style. Backdrop: `coverTheme` also returns `backdrop`, three hex colour fields (the main colour's hue, the vivid one's — a neighbouring hue without one — and one on the other side, a step lighter than the page in a deep theme and darker in a pale one); `--muted-foreground` and `--primary` are checked (≥ 4.5:1) against the hardest of the page and the fields, and `--card`, `--secondary`, `--muted` and `--accent` are translucent veils (`--popover` stays opaque). `<ImmersiveTheme/>` adds them to the override as `--immersive-field-0`…`2` and renders them as `fixed inset-0 -z-10` radial gradients of those properties (no blur filters; `animate-blob` from 768px while `isPlaying`, never with reduced motion), so `applyTheme` changes the fields and the tokens in one step. `applyTheme` marks `<html data-immersive>` while an override is applied, and `index.css` then makes the app see-through over the fields: `body` and the `SidebarInset` are transparent, `--sidebar` is `transparent` (the sidebar), and the app header (`.chrome-bar`, normally `--sidebar`) is glass (45% `--background`, 24px backdrop blur) because pages scroll under it. On phones (< 768px) `<PhoneChromeSky/>` (below) repaints the fields behind the header, the mini player and the tab bar with the `sky-fields` utility (the three fields as radial-gradient backgrounds placed like `<Backdrop>`'s, from an element's top edge `--sky-y`; keep `FIELD_CLASSES` and the utility in sync), and the manager's phone selection bar does the same from its top edge (`sky-bottom-bar`, `--sky-y: calc(100dvh - var(--sky-bar-h))`), so the phone chrome shows the backdrop without a backdrop filter. Cover pages paint no background in immersive mode. `ArtworkBackdrop` (the blurred artwork glow behind a cover page's hero) renders in immersive mode only (`useImmersive()`) and fades out through a `mask-image` over the see-through page; from 768px it scrolls with the hero (`className` sizes it). Below 768px it draws nothing in the page and publishes its cover instead (`usePhoneCoverGlow(coverArt, phoneHeight)` sets `useCoverGlow` in `lib/use-cover-theme.ts`; a page that unmounts lets go after the commit, like `usePageCover`), and `<CoverGlow/>` (from `immersive-theme.tsx`) draws it fixed to the viewport's top edge down to `phoneHeight` below the app header (`.cover-glow`: the same mask, `--glow-h`) twice — in the app shell at `-z-[5]`, over the fields and under the page, and inside `<PhoneChromeSky/>` —, so the chrome surface repaints the glow behind the header exactly as the backdrop shows it, whatever the cover; both copies fade in together once the image loads (`loaded`) and, where `animation-timeline: scroll()` is supported, fade out on the root scroll timeline over the first `--glow-h` of scrolling; elsewhere `usePhoneCoverGlow` gives the same linear fade by setting `--cover-glow-fade` (the copies' opacity) on `<html>` from the scroll position, at most once a frame. With the mode off no cover image is drawn behind the hero, which sits on the style's plain page.
- Font: `var(--app-font-latin), "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", "Noto Sans CJK SC", system-ui, sans-serif` (Latin faces per style, see above); tabular numbers for times (`tabular-nums`).
- Type scale: page title `text-3xl font-bold tracking-tight` (mobile large title 34px/41px bold; from 768px the title collapses into the page's top bar on scroll, which shows the 14px semibold title with the 12px muted subtitle beside it — `PageHeader` handles it; album, artist and playlist pages use `DetailNavBar`, a nav bar that collapses over their hero, instead; `PageHeader bar={false}` (Home, whose title is a greeting) has no top bar of its own: the title keeps its place, and once it has scrolled away the app header shows it after the logo, behind a divider (`useUI.headerTitle`, 14px semibold, truncated) — the sidebar chrome, which has no app header, shows none; below 768px no `PageHeader` and no `DetailNavBar` draws a bar, so phones show one header: an empty band keeps the title or hero in place and, once the title has scrolled away, the app header shows it after the logo as for Home; with `back` (and on every `DetailNavBar`) the app header's `BackButton` (`components/back-button.tsx`, 44px chevron in `--primary`) replaces the logo, and once the title has scrolled away the title follows it (17px semibold, truncated, no divider); `PageHeader`'s `navActions` sit beside the large title, and the hero's `leading` (favorite, or a playlist's reorder button) and `trailing` ("…") controls flank the stretched Play/Shuffle buttons. A `PageHeader` `back` string always opens that page; other back buttons go back through history or, without any, to Home, or to a `DetailNavBar`'s `parent` (`/albums`, `/radio` for program shows, `/artists`, `/playlists`)), section title `text-xl font-semibold`, body `text-sm`, secondary `text-muted-foreground`.
- Artwork: `rounded-lg` (≥ 160px) / `rounded-md` (thumbnails), subtle `shadow-sm` and 1px `ring-black/5 dark:ring-white/10`; artists are circles. Always square (`aspect-square object-cover`), lazy loaded, fade-in. Missing or failed art (`CoverArt`) shows `placeholderArt(kind, alt)` from `@/lib/placeholder-art` (384 px WebP mascot art; `kind` = `placeholder` prop, else `artist` for circles, `playlist`/`radio` for the `ListMusic`/`Radio` icons, else `cover`, one of three variants hashed from `alt`) while `useUI.mascotArt` is on, otherwise a gradient with the `icon` glyph; a cover still loading sits on the plain gradient. `@/lib/loaded-covers` remembers which sizes of each cover the page has loaded (by `src` and `srcset`, up to 500 covers, a failed size forgotten): a `<CoverArt/>` whose cover is among them shows it at once on mount, without the fade-in (a player surface opened or re-laid out), and one whose size is not yet loaded first shows the largest other loaded size of the same cover (`coverStandIn`; slightly blurred and scaled 105% when smaller), and the new size fades in over it. With `keepPrevious` (player artwork) the last loaded cover stays underneath while a new one loads and until the new one has faded in over it (300ms cross-fade, one keyed `<img>` list so the old image keeps its DOM node); a failed cover drops both for the placeholder. Media Session uses the same placeholder (`cover` seeded by album or title, `radio` for stations) for tracks without a cover.
- Glass surfaces (`.glass`: player bar, side panel, floating action bars): opaque `bg-background` on phones (including landscape viewports up to 540px high); larger screens use 75% translucent backgrounds with 24px backdrop blur and 150% saturation. Never animate backdrop filters.
- Phone chrome surface (< 768px, `layouts/phone-chrome-sky.tsx`, `.chrome-sky`): the app header and the tab bar draw no background or hairline. One `fixed inset-0 z-[15]` layer (`pointer-events: none`, `aria-hidden`; over the page, under its sticky bars, `z-20` floating bars and the chrome at `z-40`) paints `--background` — and in immersive mode the colour fields (`sky-fields`) and a cover page's glow (`<CoverGlow/>`, above) — behind them, masked to two bands: the top one opaque down to 6px above the header's bottom edge, fading out 10px below it; the bottom one opaque from the bottom edge up to the tab bar plus the safe area (plus the mini player and its 8px gap while a track is loaded, `data-mini`), fading out over 1.5rem above that into the `.page-pad` clearance. Content dissolves into the chrome as it scrolls under it, and with the fields painted at the same viewport positions the chrome reads as the backdrop itself.
- Collapsed top bars (`.glass-bar` on `PageHeader`'s bar and `DetailNavBar`): a soft scroll edge with no hairline. The bar stays transparent; its `::before` layer reaches `--bar-fade` (1.5rem) below it and fades in over 200ms. Phones (< 768px) render neither bar (the app header takes the back button and the collapsed title). Windows no taller than 540px (same breakpoint as `.glass`) paint `--background` down to the fade, then fade it out; taller ones blur the layer (16px, 150% saturation) under a `--background` tint fading from 70% (25% in immersive mode) to transparent, masked from opaque at half its height to transparent.
- Layout: every width → a full-width app header (`layouts/app-header.tsx`, `--app-header-h` = 48px + safe area). ≥ 768px it uses the sidebar colours with a bottom border, the sidebar toggle and logo on the left and, on the right (`layouts/header-actions.tsx`), a bordered round tray of quick controls (Spotlight search, Appearance popover with theme, style, colour (immersive mode is its `cover` swatch), language and a link to `/settings/appearance`), a divider, and the account menu (`UserMenu variant="header"`: avatar, plus the display name and role from 1024px; its menu holds Settings, About and Log out); < 768px it draws no surface of its own (it sits on the phone chrome surface above), the logo (or a page's back button) on the left and, on the right, Spotlight search, the Appearance popover and the account menu (`UserMenu variant="avatar"`, same menu), 36px buttons set edge to edge, each stretched to a 44px-tall touch target by an `::after` layer — no tray outline or divider (managers get Manage before Spotlight search while Radio has a tab, see the tab bar below). Spotlight search (`layouts/quick-actions.tsx`) is a `Search` icon button (`QuickActions`: `aria-keyshortcuts`, tooltip with the shortcut; the chrome may render more than one) that, like Ctrl/⌘+K anywhere (toggles), opens the unified cmdk Spotlight palette (`QuickActionsHost`, mounted in the app shell): a centered `Dialog` ≥ 768px (max 672px, 768px from 1024px; list up to `min(36rem, 70dvh)`), a full-screen layer on phones (`MobileSearchLayer`: a `Dialog` sized to the visual viewport so the keyboard never hides the results, with a filled field and a Cancel button on top; the keyboard's Search key opens `/search?q=` instead of the first row, and rows show a press state instead of cmdk's selection). Idle screen (`layouts/spotlight-idle.tsx`): Recent searches (`@/lib/recent-searches`, all 10, as wrapping chips from `components/recent-search-chip.tsx`, shared with the Search page; the remove button is inline on coarse pointers and a hover corner badge on fine pointers), Playback (only with a queued track: one card with the cover, title, artist and previous / play-pause / next buttons that act without closing the palette; selecting the card opens Now Playing), Library (≥ 768px: a 4-column grid of tiles for `LIBRARY_NAV` plus `/playlists`), Playlists (≥ 768px: up to 6 of the user's, `queryKeys.playlists`, as a 3-column grid of cover cards); phones show only Recent searches and Playback. Every page and command (shuffle, new playlist, the manager, admin and settings pages, About) matches a query. The commands are built in `layouts/spotlight-actions.ts` (`useSpotlightActions`, `matchesText`). A non-empty query (`useImeValue` + `isImeKeyEvent` IME guard, `shouldFilter={false}`) debounces `api.search` (180ms; songs play from the result list, albums and artists navigate), filters playlists and page/playback actions client-side (`matchesText`: a substring, else cmdk's fuzzy score for abbreviations), and offers "See all results for …" → `/search?q=`. From 768px the sidebar and content sit below it, with Settings and About pinned in the sidebar footer (`FOOTER_NAV`; icons on the rail), and page top bars (`PageHeader`, `DetailNavBar`) and the player side panel stick at `top: var(--app-header-h)`; `PageHeader` renders its bar beside its `<header>`, directly in `<Page>`, so the bar stays pinned for the whole page, and the folder navigator's rail sticks below it from `calc(var(--app-header-h) + var(--page-bar-h))` (`--page-bar-h`: 44px, 48px from 768px). Sidebar chrome (`STYLE_CHROME[style] === 'sidebar'`: `apple`, `openai`; ≥ 768px only, phones keep the header): `:root[data-chrome="sidebar"]` sets `--app-header-h` to `--safe-top`, so the sidebar, the content and everything that sticks below the header move to the top; `AppHeader hidden` slides the bar up out of view (inert, only a strip over the safe area stays) and `AppSidebar standalone` shows the sidebar toggle and logo above its groups (`SidebarToggle`, `Brand`) and, in place of `FOOTER_NAV`, `SidebarActions` in its footer — the account row (`UserMenu variant="sidebar"`: avatar, name and role, menu opening upwards with Settings, About and Log out) with the Appearance popover (opening to the right) and, for the `icon` entry, Spotlight search beside it; on the icon rail they stack with the avatar at the bottom. Both layouts stay mounted and animate on a style switch (300ms: header `translate`, sidebar `top`, the sidebar blocks' `grid-template-rows`); the unused one is `inert` and `aria-hidden`. `applyTheme` suppresses transitions on every element except those marked `data-chrome-motion`, which must not transition colours. The Appearance popover has one open state shared by the header and sidebar buttons (`HeaderActions`/`SidebarActions` `active` says which chrome is in use): it stays open across style changes that keep the chrome, and closes when the chosen style changes the chrome (tablets and desktops). Spotlight entry (`STYLE_QUICK_ACTIONS`, passed as `quickActions` to `AppHeader`, `AppSidebar`, `HeaderActions` and `SidebarActions`; ≥ 768px, phones keep the icon): `none` puts no Spotlight button in the chrome; `field`: `QuickActionsField`, a rounded pill button with a search icon, placeholder and shortcut, replaces the icon button in chrome — centred in the header (max 28rem) or under the logo in a standalone sidebar (icon only on the rail). The field also renders in the top-right header actions of Home (`appearance="page"`) when the active style's entry is `none` (`apple`), opening the same palette. Rail with labels (`STYLE_RAIL` `labels`): `--sidebar-width-icon` is 5rem instead of 3.25rem and a collapsed menu item is its icon on a 48×32px pill (`--sidebar-accent` while active or hovered) with its label on a line below (11px, truncated; tooltips stay); the collapsed content scrolls. Desktop ≥ 1024px → left sidebar (208px, `--sidebar-width: 13rem`, shadcn Sidebar, collapsible to icons) + content + floating 56px bottom player bar. 768–1023px → collapsed icon sidebar, which can be opened until the next load (from 1024px the state is kept, `sidebarOpen`). Ctrl/⌘+B toggles the sidebar like its button. < 768px → no sidebar; bottom tab bar (`mobileTabs` in `layouts/nav.ts`: Home `/`, Library `/library`, Playlists `/playlists`, and Manage `/manage` for managers; once `useRadioAvailable()` (`hooks/use-radio-available.ts`: `radiosQuery` or `programsQuery` from `lib/radio-queries.ts` returns an item, queried on phones only) is true, Radio `/radio` follows Library, `/radio` pages leave the Library tab, and Manage becomes a wrench icon link first in the header's right-hand controls, `text-primary` on `/manage` and `/admin`) 49px + safe area, floating mini player (56px capsule, 8px side margins) above it.
- Navigation tiers (`layouts/nav.ts`): `LIBRARY_NAV` for listening (including the listening report `/listening`, which the
  phones' Library hub lists too); then the user's playlists with a New playlist button (one "All playlists" entry on the icon rail); `FOOTER_NAV` (Settings `/settings`, About `/about`) is pinned in the sidebar footer below the scrolling groups (the sidebar chrome shows the account row there instead; its menu has both); managers get the sections of `manageSections(isAdmin)` (`NavSection`: label, icon, route `tabs`) — `TRACKS_SECTION` ("Tracks": the list `/manage` and the folders `/manage/folders`, two views switched by an icon segmented control, `TracksViewSwitch`, in the page header's actions on desktop and beside the title on phones), `ADD_SECTION` ("Add": Upload, Links, Online, Review `REVIEW_PATH`), `MAINTENANCE_SECTION` ("Maintenance": groups, doctor, trash, history) and, for admins, `ADMIN_SECTION` ("Admin": libraries, users, settings `/admin/settings` and status `/admin/status`). Every tab is one page; Spotlight also lists, for administrators, the Links and Online settings sheets (`?settings=1`). Each is one sidebar item that links to its first tab and is active on every tab (`isSectionPath`); Add carries the number of downloads waiting for review (`stagingCountQuery` in `lib/admin-queries.ts`) as a `SidebarMenuBadge`. A section's pages are one row of horizontal route tabs (`SectionTabs` in `layouts/section-tabs.tsx`, links with `aria-current`, scrolling sideways on phones) in each page header; `useSectionHeader` (`layouts/use-section-header.ts`) gives every section page the section's name as its title, the open tab's name as its document title, and on phones a back button to `MANAGE_HOME`. On phones the "Manage" tab (`MANAGE_TAB`, active on every `/manage` and `/admin` path) opens `/manage/sections`: the sections as grouped rows (Tracks, Add, Maintenance; then Admin for administrators), Tracks with the track count (`trackCountQuery`, `/tracks?limit=1`) and Add with the number waiting. `useManageLink` (`layouts/use-mobile-nav.ts`) makes the tab, or the header button, lead back to the manager page last open on this page load from elsewhere and to the list from a manager page; it remembers only pages the role may open (`isManagePage`), without the `settings` parameter, and forgets the page on sign-out or an account switch (`registerSessionReset`).
- Page width (`components/page.tsx`): `<Page>` (`.page-x .page-pad`) holds `<PageHeader>` first. Pages are full width by default (library browsing, collections, detail pages, listening reports) or pass `centered` (`<Page centered>`, `.page-frame` + `.page-centered`, centered up to `--page-max-w` = `72rem` / 1152px from 768px up) for management (`Tracks`, `Add`, `Maintenance`), `Admin`, `Settings`, and `About`, so the header, subtitle, section tabs, and body share one centered column across every tab (`PageHeader`'s subtitle sits on the title's baseline to its right, wrapping to its own line when it does not fit, so on every page the header height does not change when a count loads or is absent) while `.bleed-x` sticky bars span the full content pane. Multi-section forms stack with `grid gap-8`. Pages do not add their own page-level `max-w-*`/`mx-auto` wrappers. Bars inside a page (the Tracks actions with the table's column headings, the trash and review selection bars) and the history day headings do not stick: they scroll with the page, with no background, and a `hairline-b` separates each from the rows below (the trash and review bars span the screen on phones like their rows).
- CSS vars in `index.css`: `--tabbar-h`, `--miniplayer-h`, `--playerbar-h`, `--playerbar-gap` (the floating bar's bottom margin, 1.25rem), `--player-window-w` (400px), `--player-reserve`, `--player-clearance`, `--mascot-right` (companion right offset; on the floating bar near its right end in `bar` mode, from `--playerbar-inset-right`, which `<PlayerDock/>` publishes on `<html>` as the pill's distance from its slot's right edge; beside the floating window in `window` mode), `--mascot-reserve` (0 by default; the companion's height plus 1rem — 8rem, 9rem from 1024px — while `<html data-mascot-companion>` is set; `.page-pad` adds `max(2rem, --mascot-reserve)` above `--player-clearance` from 768px, and the sticky admin-settings and Online action bars sit `max(1rem, --mascot-reserve)` above it), `--app-header-h` (app header height, safe area included), `--safe-top/right/bottom/left` (env(safe-area-inset-*)), `--player-toast-bottom/right` (toasts sit above the bar or beside the floating window, over it only where the viewport is too narrow for both; on phones they show at the top, 8px below the app header), `--player-panel-w` (set on `<html>` by script while the player side panel is open); pages use `.page-pad` bottom padding utility so content never hides behind player chrome. Never hard-code `--playerbar-h` for spacing: the bar may be hidden or replaced by a floating player.
- Motion: `motion/react` springs (`type:'spring', stiffness: 400, damping: 36`), `MotionConfig reducedMotion="user"`. Press feedback on mobile: `active:scale-[0.97]` transitions.
- Icons: lucide-react, `size-4`/`size-5`, `strokeWidth={1.75}`; transport controls use filled glyphs (`fill="currentColor"`).
- Density: desktop list rows 48px; mobile rows 60px with 44px artwork, iOS-style hairline separators inset from the artwork.
- Touch: `-webkit-tap-highlight-color: transparent`, `overscroll-behavior: none` on body, `touch-action: manipulation`; hit targets ≥ 44px on mobile.
- Accessibility: every icon button has `aria-label`; focus rings visible; colour contrast AA.
- Mascot (`@/components/mascot`): `<MascotArt pose className>` renders a decorative transparent WebP (`alt=""`, sized by a height class) from `web/src/assets/mascot/`; `MascotPose` = `lost | offline | forbidden | empty | welcome | settings | loading | scanning | happy | report` (full-body scenes) `| idle | listening | sleeping` (upper-body crops with a flat bottom edge). `useMascotArt()` (`@/hooks/use-mascot-art`) reads `useUI.mascotArt`. `<EmptyState art={pose}>` shows the pose instead of its icon at the default size when illustrations are on (compact keeps the icon); `ErrorState` uses `offline`, `NotFoundPage`/404 `lost`, `ForbiddenPage` `forbidden`, render errors `offline`, main library and history empties `empty`, no search results `lost`, empty trash and a clean doctor `happy` (the doctor's empty state is default-size only while illustrations are on), no plays in the listening report `report`; `FullscreenLoader` shows `loading` (swaying, motion-safe) instead of the pulsing logo, and `ServerUnavailable` drops its logo; the admin scan panel shows `scanning` with `admin:scan.mascot` while a scan runs, and so does the doctor while its first check runs; `AuthCard` shows `welcome` beside the card at ≥ 1024px; Settings › Mascot shows `settings` and the two switches. `<MascotCompanion/>` (`features/player/components/mascot-companion.tsx`) is fixed at `right: var(--mascot-right)` (+ `--player-panel-w` at xl), `bottom: var(--player-clearance)`, and sets `<html data-mascot-companion>` while mounted; her button takes clicks only inside her outline (`.mascot-hit`, a `clip-path` polygon over the three corner poses, dropped on keyboard focus so the ring shows whole). While the page rests with a control of `#main` at least half under her place she ducks behind the player chrome (`useMascotDuck`, `data-ducked`; clicks pass through, keyboard focus brings her up). Poses: `listening` while playing (`animate-mascot-sway`, motion-safe), `idle` when paused, `sleeping` after 2 min paused; click → a 4 s speech bubble (`common:mascot.lines.*`), × → `setMascotCompanion(false)` with a toast. Not shown on phones. The app icon (`<Logo>`, `src/assets/brand/rainy-icon.webp`, PWA icons) is the mascot listening to music on a rain-blue tile.

- Virtual track lists keep only loaded rows and section headers in memory; unloaded rows have implicit positions and keys. Pass stable `getItemKey` functions to the track and queue virtualizers so scrolling reuses measurements. Artist browsing loads 200 items per page. Non-name sorts load the next page near the end of the visible list. The name view lays out its letter headers, A–Z rail and rows from `/api/v1/artists/index` (`lib/artist-rows.ts`) and loads only the pages around the visible rows (`useArtistPages`), so a letter jump loads from that letter's offset; unloaded artists show placeholders.

### 9.4 iOS-style player
- **Mini player** (mobile): floating opaque capsule above the tab bar in the playing cover's colour: `color-mix(in oklab, var(--now-playing-tint, var(--primary)) 40%, var(--background))`, gliding over 700ms when it changes, no border, with a shadow. `<NowPlayingTint/>` (`features/library/components/immersive-theme.tsx`, mounted by the shell on phones, immersive mode on or off) sets `--now-playing-tint` on `<html>` to `nowPlayingTint(seeds)` of the playing track's cover (`useCoverSeeds`, the previous cover's while the next one's load): the main colour's hue — the vivid one's for a mostly grey cover that has one — at OKLCH lightness 0.55, chroma ≤ 0.16, so the title (`--foreground`) and the artist line (`--foreground` at 75%) keep ≥ 4.5:1 on the mix over a light or a dark page; without a cover it is unset and the accent shows. Artwork 40px circle, title/artist (one line each, ellipsis), play/pause + next; the elapsed part of the track is a `--foreground` 10% fill growing from the left behind the content (none for radio); tap → Now Playing; swipe up (24px or a flick) also opens. A sideways swipe (`onPan`, direction-locked against the vertical drag) moves the artwork and title with the finger: past 56px or a 400px/s flick, left plays the next entry (`next()`) and right the previous one (`jumpTo(index - 1)`, never restarting the song), both wrapping with repeat-all, and left also goes on at the end of the queue in infinite mode (not for radio), as the next button does; the content slides out on that side and in from the other (no slide under reduced motion). With nothing that way it only stretches and springs back. The click that ends a swipe (pointer moved > 8px since the press) is dropped.
- **Now Playing** (full-screen sheet, mobile; large centered modal/overlay on desktop): slides up with a spring, drag-down past 120px or with a 500px/s flick to dismiss (grabber at top). The sheet and the stage are modal: the page does not scroll, Escape closes them unless a menu or dialog is open on top, focus moves in and back out on close, and `<meta name="theme-color">` takes the backdrop's top colour; both close when the page changes or the queue is cleared. Background = static cover-colour gradients on phones (including landscape viewports up to 540px high); larger screens add one container-sized cover with 32px blur, drifting only during playback and without reduced motion. Cross-fade on cover changes only, once the new cover's palette (`useCoverPalette`: `nowPlayingPalette` of the cover's seeds, the ones immersive mode and the mini player use; it keeps the previous palette while the next one is extracted) and blurred image are ready; the old layer stays opaque underneath until the new one has faded in. Palette extraction otherwise updates the existing layer. Light text. Popups opened inside Now Playing and the floating window take its colours, in either theme and with immersive mode on or off: `NowPlayingPopups` (`now-playing-background.tsx`, around the sheet and stage in `NowPlayingSheet` and the window in `PlayerDock`) provides `useCoverPalette`'s palette as `PopupSurfaceContext` (`hooks/use-popup-surface.ts`, which crosses portals); `usePopupSurface` gives `DropdownMenuContent`/`SubContent`, `ContextMenuContent`/`SubContent`, `PopoverContent`, `SelectContent`, `HoverCardContent` and `DrawerContent` `data-surface="player"`, `.dark` and `--surface-top`/`--surface-bottom`, and `[data-surface="player"]` in `index.css` makes them glass (70% of the gradient's bottom mixed with its top, at 80% opacity, 24px backdrop blur) with white text, translucent white fills and borders, and a white `--primary`. Dialogs (`DialogContent`, `AlertDialogContent`, `SheetContent`, and on phones both `ResponsiveDialog`s, the shared one and the library feature's) reset the context and keep the page theme. Artwork large and rounded, **scales down with a spring when paused** and back up when playing (Apple Music behaviour). The album page shows disc art with `<DiscFace/>` (`components/disc-face.tsx`: `animate-disc-spin`, 8 s a turn, paused in place when it stops, still under reduced motion): the hero's disc (and a circular cover that is the disc) shows the disc in the player, stays out and turns while it plays, and the section heading of that disc turns with it. Title (semibold) + "artist · album" (each linked to its page, like the desktop bar's byline; scrolls as a marquee when too long) with a star button and "…" menu. Scrubber: thin track that thickens while dragging, elapsed / −remaining underneath in tabular nums; keys (`seekByKey`): arrows ±5 s, Page Up / Down ±30 s, Home / End. On it, as on the volume slider, the mouse and pen jump to the pointer, while a finger moves it relative to where it went down and a tap does nothing (`useSliderDrag`). Transport: prev / play-pause / next, large filled glyphs, press-scale feedback. Volume slider (hidden on iOS where `audio.volume` is read-only). Opens on the lyrics panel when the surface remembers it (`lib/now-playing-lyrics.ts`: the phone sheet — `MOBILE_QUERY` or `LANDSCAPE_PHONE_QUERY` — defaults to the artwork, the stage to the lyrics; toggling the lyrics inside Now Playing updates that surface's choice). Bottom row (phone sheet): lyrics toggle, then the translation toggle while the lyrics show or the turntable toggle while the artwork shows (not for radio), AirPlay button while Safari reports a device to play on (`webkitplaybacktargetavailabilitychanged`; opens `audio.webkitShowPlaybackTargetPicker()`), auto-stop timer, queue toggle; on phones lyrics and queue share one `panel` and replace the artwork. Stage (≥ 768px, header toggles): lyrics and queue are independent — lyrics (`panel === 'lyrics'`) fill a right column; the queue (stage-local state, open on entry only when `panel === 'queue'`) slides the artwork into an 80px thumbnail beside the title, moves the scrubber, transport and volume up (shared `layoutId` / `layout` springs) and rises below them as a rounded floating card (translucent black, backdrop blur, ring) in the left column. The turntable toggle (`Disc3`, "Turntable"; not for radio) flips `stageTurntable`: while it is on and the queue is closed, the large cover becomes the record on a turntable. Both are one element, `<StageArtwork/>` (`components/stage-artwork.tsx`; the platter and tonearm in `components/turntable.tsx`, geometry and timing in `lib/turntable.ts`), sized from its column's width and the viewport's height: the cover `min(column, viewport − 380px)` (at least 160px); the turntable, 112 × 100 units around a 92-unit record, as wide as the column at most and as tall as the cover less the lyric line's 68px (the full cover height with the lyrics column), so the controls do not move. Switching on, over 500 ms on the stage's curve, the cover shrinks, rounds into the record and slides onto the platter (its corner radius going to half its size), its picture fading to the song's disc art (`hooks/use-disc-art.ts` `useDiscArt`: `album.discArt` for `discNumber || 1`, read through the album page's `queryKeys.album` query; the cover stays on the record when there is none); the platter grows in under it from 120 ms, the grooves, sheen, spindle and arm base fade in from 220 ms, and the arm swings in from off the turntable to its rest from 300 ms and then, while the song plays, drops. Switching off, the arm swings away and the platter fades first, and from 80 ms the record turns back upright the shorter way while it becomes the cover again. Without the lyrics column `<CurrentLyricLineSlot/>` opens under the title as the record shrinks and the line fades in: the synced line being sung (by `barLyricIndex`) with its translation while translations show, at a fixed height, opening the lyrics on click. The artwork flight lands on the picture's box (`data-player-artwork-face`, round on the turntable), which does not turn: the record turns inside it (`data-player-artwork-spin`) and reports its angle to the flight (`registerArtworkAngle`). When playback starts the arm drops onto the record (700 ms) and the record speeds up after 550 ms to a turn every 3.6 s; on pause the record slows to a stop where it is and the arm lifts after 350 ms; the record turns by frames (eased speed, `hooks/use-record-spin.ts`), not a CSS animation. While down, the arm follows the song from the outer groove towards the centre (`tonearmAngle(currentTime / duration)`, the groove radius shrinking evenly), so a seek swings it there. The cover springs smaller while paused; the record does not. Under reduced motion the switch is a cross-fade, the record stands still and the arm moves without animation. The turntable is decorative (`aria-hidden`). The phone sheet's turntable toggle flips the same `stageTurntable`: `<SheetArtwork/>` (`stage-artwork.tsx`, the same element and transitions as the stage's, without the artwork flight or the double-click to the play source) centres the record in the artwork area rather than the whole turntable, so the tonearm sits to its right. `sheetRecordSize` (`lib/turntable.ts`) sizes the record: at most the area's content width, with the tonearm's base (`TURNTABLE_REACH`, 63/92 of the record right of its centre) 12px inside the area's padding box and the turntable inside the area's height; the cover is `min(width, height)` of the area's content box. In portrait, `<CurrentLyricLineSlot/>` opens under the title while the record still measures at least 200px beside it, its 68px taken from the artwork area (`hooks/use-sheet-area.ts` measures the area and the slot together, so the record's size does not follow the opening slot); landscape and shorter portrait sheets show the record alone. The lyrics and queue panels keep the cover thumbnail. Lyrics view: synced lines, active line bold/bright with others dimmed, auto-scroll with smooth centring (held for 3.5 s after the user scrolls), tap a line to seek there and play; plain lyrics scroll normally. In the line being sung, timed words (`LyricsLine.words`) light up one by one, each over its own length (400ms when its end is unknown), and those to come are at 45%; under reduced motion they switch at once (`SungText` in `components/sung-words.tsx`, also in the turntable's line and the document picture-in-picture window; the bottom bar and the Safari canvas show whole lines). `useActiveIndex` finds the line and the word: a timer counts on from the last published position, so they change on time. Bilingual lyrics (lines with `translations`, §5.10) render the translation beneath each line (~0.68em, dimmer), without timed words of its own; lines carry the `lang` the server sends (`ja`/`ko`/`zh`, with matching CJK font stacks in `index.css`). `TranslationToggle` (bottom action row on phones, stage header, side panel header; only while lyrics are open and have translations) flips the persisted playback pref `lyricsTranslation` (default on, also in Settings → Playback). Queue view: "Playing Next" list with drag handles (dnd-kit), shuffle / repeat / infinite (∞, `InfiniteButton`; also in the side panel header and Settings → Playback) toggles, clear; on touch devices a row swiped left past 96px or with an 800px/s flick is removed; `autoAdded` rows show ∞ before the artist and the header counts them ("3 suggested"); an empty queue in infinite mode says it is finding more songs.
- **Desktop player bar** (Apple Music web layout): a floating, fully rounded glass pill (`--playerbar-h` = 56px, at most 880px wide, border and shadow) centred over the content — its slot spans from the sidebar's edge (the measured width of `[data-slot="sidebar-gap"]`) to the side panel's (`--player-panel-w`) and pads it by `--playerbar-gap` (1.25rem) plus the safe areas, so the sidebar and side panel reach the bottom of the window and the page scrolls under the pill. Inside: transport (shuffle and repeat where the pill has 36rem of room, a container query, so a side panel can hide them; prev, play/pause, next) | the song | lyrics, queue, volume, options (`BarOptions`). Controls used now and then sit in the options menu so the title keeps the width. Volume: the mute toggle and, right of it, a 96px slider that never folds, so nothing in the bar moves under the pointer; a pill with less than 42rem of room hides it. The slider is a row of 14 bars (`VolumeBeats`) lit up to the level, which jump on a fixed pattern while playing (not measured from the audio), as high as the volume is loud (`--beat`), and lie down to dots when paused or muted; with reduced motion they stand still at that height. Options: a `Settings2` button ("Player options") whose menu holds the layout options (`DockModeItems`, as in *Player layouts*), then "Lyrics in the bar" (a checkbox item, see *Lyrics in the bar*; absent on devices without hover), picture-in-picture lyrics (a checkbox item; absent when `pipLyricsSupport()` is `null`) and "Auto-stop timer", which opens the timer panel above the options group once the menu has closed and returns focus to the options button. While picture-in-picture lyrics are open or a timer is on, a tinted button for each sits before the options button: picture-in-picture closes the window, the timer one (a moon and the minutes left while a sleep timer runs, see *Auto-stop timer*) toggles its panel. The song: a row of 34px artwork (click → full-screen Now Playing, expand icon on hover), the left-aligned title over "artist · album" (13px / 12px, marquee when too long; the live badge for radio; a click on the title or between the links → floating window layout; each artist and the album link to their pages, except the artist of a segment entry that differs from the file's; a hovered link pauses its marquee and a link with keyboard focus rewinds it), a star only while the song is starred and the pill has 36rem of room, and the track "…" menu (which also has Favorite). Elapsed / −remaining and, unless the starred star is showing, the star (24px) sit over the end of the title line rather than beside it: they fade in while the song area is hovered or something in it has keyboard focus, the title fades out under them (a mask as wide as they are, plus 1.25rem), and they take pointer input only while hovered, so touch never hits the hidden star; underneath, across the whole song area, the progress (not for radio): a 4px line that thickens to 6px on hover; the mouse seeks to the position under the pointer on press and while dragging (`pointerRatio`), hovering shows a lighter fill up to the pointer and a time bubble above it, touch drags stay relative; slider keys as on the scrubber (`seekByKey`). Idle: a music placeholder, the idle title / hint and an empty line. Side panel (right, 360px) for queue / lyrics (bar layout only): its header has the Queue / Lyrics switch at a fixed width on the left and the open view's buttons (translation, picture-in-picture) and Close on the right, so the switch keeps its size and place.
- **Auto-stop timer** (`useStopTimer` in `features/player/stop-timer.ts`, pure helpers in `lib/stop-timer.ts`, unit-tested;
  run by `StopTimerEngine`, `engine/stop-timer.ts`, started by `<AudioEngine/>`): `{sleep, idle, fade}`, two independent
  parts, either or both on; whichever is due first stops playback. *sleep* (`{kind: 'time', minutes, endsAt} | {kind:
  'track'} | null`, never persisted, since a reload restores playback paused): `sleepFor(minutes)` (`endsAt` = now + minutes,
  replacing a running one), `sleepAtTrackEnd()`, `extend(minutes)` (moves `endsAt` later, counting from now once it is
  past), `cancelSleep()`. *idle* ("When you're away", `{on, minutes, endsAt}`): `setIdle(on)`, `setIdleMinutes(minutes)`
  (a running count starts again from now); `touch()` moves `endsAt` to now + minutes (deadlines less than 5 s apart are
  kept) on `pointerdown`, `pointermove`, `keydown`, `wheel` and `touchstart` in the app window and the document
  picture-in-picture window, on Media Session previous / next / seek, and whenever playback starts; it stays on after
  stopping playback (`endsAt` is `null` until the next activity) and `{idle: {on, minutes}}` is persisted as
  `rainy.stop-timer` (version 2; `sanitizeTimer` also reads version 1's `{mode: 'idle', minutes}` as idle on).
  `StopTimerButton` (`sheet` before the queue toggle in `NowPlayingActions` — phone sheet and floating window —, `stage`
  first in the full-screen header; the bottom bar has its own button, see *Desktop player bar*) is tinted while either part
  is on and shows `TimerGlyph`: the time left on a time sleep timer (`player:timer.shortMinutes`, rounded up, then
  `shortSeconds` under a minute; ticking every second), a `Music` icon for the end of the song, otherwise the `Timer` icon.
  It opens a popover (`TimerPanelContent`, 288px): with no sleep timer, "Stop playback" and its options — "At the end of this
  song" (disabled where `endsOnItsOwn(track)` is false: nothing loaded, or radio, which never ends; a running one turns
  off when the current entry becomes such an entry), `SLEEP_MINUTES` (15, 30, 45, 60 min) and "Custom
  time", which turns into a − / minutes / + stepper (`stepMinutes`: 5 min steps up to an hour, then 15, from
  `CUSTOM_MIN_MINUTES` = 5 to `TIMER_MAX_MINUTES` = 1440, starting at 20) with "Start"; picking one starts it. With a sleep
  timer running, the panel leads with its status: a large countdown (for the end of the song, the song's time left) over
  "Stops at {clock time}" or "When “{title}” ends", "+10 min" (`EXTEND_MINUTES`, time only) and "Turn off", then a "Change
  time" disclosure that unfolds the options. Below a divider, always: "When you're away" with a select of `IDLE_MINUTES`
  (15–120 min, plus a saved time that is not one of them, `idleOptions`) and a switch; Settings → Playback has the same
  switch and time. Stopping: a due deadline (a timeout, re-checked on every `usePlayback` update because background tabs
  delay timers; the sleep timer is checked before idle) pauses playback and then calls `expire(part)`; "At the end of this
  song" is taken by the audio engine's `ended` handling (`stopsAtTrackEnd`), which calls `onTrackEnded(true)`: the next
  entry loads paused (repeat-one rewinds paused; at the end of the queue it stops as usual, without waiting for infinite
  mode). Over the last `FADE_SECONDS` (10) before a stop while playing, `fade` falls from 1 to 0 (`fadeFactor`, in 100 ms
  steps; the wake-up is set again on every `usePlayback` update; for the end of the song from the playback position, run
  on between updates but not across a pause or a wait for data, `songSecondsLeft`) and the engine multiplies the element
  volume by it (not where `canControlVolume()` is false); it is 1 again once playback is paused, and activity that restarts
  the idle count restores it. When something was playing, a toast (`components/stop-toast.tsx`, `announceStop`:
  `player:timer.stoppedSleep` / `stoppedIdle`) stays until it is closed or playback starts again; its ghost `Undo2` icon
  button ("Resume", as in the skipped-songs toast) resumes playback. Opening the panel dismisses it.
- **Picture-in-picture lyrics** (`features/player/pip/`, pure helpers in `lib/pip-lyrics.ts`, unit-tested): `PipLyricsButton`
  (`sheet` in `NowPlayingActions` — phone sheet and floating window —, `stage` in the full-screen header, `panel` beside the
  translation toggle while the side panel shows lyrics; the bottom bar has it in its options menu, see *Desktop player bar*;
  hidden when `pipLyricsSupport()` is `null`) calls `togglePipLyrics()` inside the click. `usePipLyrics` = `{mode: 'document' | 'video' | null, window}`.
  *document* (`documentPictureInPicture`, 440×220): the app's stylesheets are copied into the window, `<html>` class / lang /
  colour scheme / style / accent are kept in sync, and `<PipLyricsHost/>` (in `<AudioEngine/>`) portals `PipLyricsWindow` into it
  (cover backdrop, cover + title / artist + prev / play-pause / next, the current line — `pipLyricWindow` — with its first
  translation when `lyricsTranslation` is on, the next non-empty line dimmed; messages for no track, radio, loading, errors,
  no lyrics and unsynced lyrics); closing the window (`pagehide`) resets the store. When `requestWindow` fails (embedded
  browsers offer the API without windows) the video mode is tried and used from then on. *video* (`CanvasLyricsVideo`, Safari incl.
  iOS): a 640×320 canvas (×2) with the cover-colour gradient, cover, title, artist, the current line (`wrapText`, ≤ 2 lines),
  translation and next line streams (`captureStream`) into a muted, nearly invisible inline `<video>` that enters
  picture-in-picture (`requestPictureInPicture`, else `webkitSetPresentationMode`); redraws on line / track / translation /
  palette changes and every second, as the stream needs frames; the video's play / pause drive the player and follow it; leaving picture-in-picture
  stops it. Signing out closes either. Failures toast `player:pip.failed`, with `player:pip.tryAgain` after the switch to
  video, as the failed window may have used up the click.
- **Lyrics in the bar** (`usePlayerDock().barLyrics`, off by default; `useBarLyric` in `features/player/hooks/use-bar-lyric.ts`, `barLyricIndex`
  in `lib/bar-lyrics.ts`, unit-tested): while on, the bottom bar shows the line of synced lyrics being sung in place of the title
  and "artist · album": 13px over its first translation (12px, while `lyricsTranslation` is on), or alone at 14px, each cut
  to one line. The song shows instead for the first 4 s of a song, 2 s after pausing, before the first line, in a gap of
  more than 5 s between lines, 8 s after the last line starts, and without synced lyrics; also for radio, while the side panel shows lyrics,
  in full-screen Now Playing, while picture-in-picture lyrics are open, and on devices without hover. The song also returns at
  once while the song area is hovered or has its "…" menu open, or something in the hidden text has keyboard focus, and goes 400 ms after. Lines slide and
  fade; the swap with the song only fades. The line is hidden from screen readers; the song always stays in the document.
- **Player layouts** (≥ 768px, layout menu = the `PictureInPicture2` button in the window and the top of the bar's options menu, with three radio options top to bottom: full screen — opens Now Playing over the current layout, disabled while idle —, floating window, bottom bar; the last two are persisted in `usePlayerDock`): *bottom bar* (default; see *Desktop player bar*; a centred handle tab above it holds a chevron and a pin, shown on hover / focus while pinned and always while unpinned or on devices without hover; *unpinned* = auto-hide, NetEase style: the bar slides below the viewport leaving the handle; hovering the handle / bottom edge or keyboard focus peeks it until 500 ms after the pointer and focus leave and its menus close, and a press outside hides it at once (a touch at the edge or a mouse click in the bar does not peek it); the chevron hides the bar right away — unpinning a pinned bar — or shows a hidden one; the pin switches between pinned and auto-hide, and a bar that was just unpinned stays up until the pointer or focus leaves); *floating window* (bottom-right 400×min(640px, viewport − 3rem), artwork backdrop like Now Playing: play source and queue position, grabber → bottom bar, layout menu, full screen; artwork that scales down while paused — double-click → the page the song was played from, see *Play source* —, title/star/…, scrubber, shuffle/prev/play/next/repeat, volume, lyrics/translation/AirPlay/auto-stop timer/queue — lyrics and queue replace the artwork inside the window; not modal). The floating window renders nothing while idle and hides under full-screen Now Playing, which is available from every layout and returns to it on close. Transitions: switching between bar and window plays both sides at once (one `AnimatePresence` in `<PlayerDock/>`) — the bar slot sinks below the viewport while the window grows out of its bottom-right corner (scale 0.9 → 1), and the window shrinks back into the corner while the bar rises a beat later. The full-screen stage grows out of the docked player and collapses back into it: a `clip-path` inset from the bar's pill or the window (`[data-player-surface]`, measured when each animation starts against the box of a `fixed inset-0` probe — the viewport less the reserved scrollbar gutter, which `clientWidth` stops subtracting once scrolling is locked —, `insetClipPath` capping the radius at half the shorter side) to the whole window, fading out at the end of the close, while the stage's content (not its backdrop) zooms uniformly from 0.92 around the docked player's centre (`rectCentreIn`) and back; a window mounted under a closing stage starts in place. Meanwhile the cover flies between the dock's artwork and the stage's (`hooks/artwork-flight.ts`, `flyArtwork`, started in a layout effect on open and when the stage starts leaving): a copy of the larger loaded picture (the stage's `data-player-artwork-face`, else the `<CoverArt/>` with `data-slot="cover-art"`, inside `[data-player-artwork="bar" | "window" | "stage"]`) in a `z-60` layer above everything, following both ends' live rects each frame with the stage's duration and curve, its corner radius and shadow growing with its size, and a copy of the record turning from the record's angle to the other end's the shorter way, while both real covers are hidden; it lands where the zooming content puts the stage's cover, a new flight replaces one in progress, and it is skipped when either cover is off screen (a hidden auto-hide bar). A leaving stage or window keeps the layout it had (`useHeldWhileExiting`: the stage's lyrics column / queue card, the window's artwork), so the panel that opening or closing hands over does not re-lay it out. Without a docked surface (idle window) the stage slides 40px and fades; reduced motion only fades, with no zoom or flight. Phones keep the mini pill + sheet.
- **Play source** (`lib/play-source.ts` `playSource`, unit-tested; `hooks/use-play-source.ts` `usePlaySource`): the page the current entry was played from — its `from` when it is an in-app path, named by `fromName` (Home is named `nav.home` and `/search?q=` `player:source.search` with the query, in the current language), else its album's page (`albumPath`) named by the album; nothing for radio without `from` or a song without an album. `from` is not checked when shown: a deleted or no longer visible album, artist or playlist (the server answers 404 for both) shows its page's not-found state, and once that page's query (`queryKeys.album` / `artist` / `playlist`, `pageItem`) holds a 404 the source falls back to the song's album, or to nothing when that is gone too. Going there closes full-screen Now Playing and navigates unless that page is open. `PlaySourceLink` (`components/play-source-link.tsx`, labelled `player:source.label`; absent while the source has no name): in the floating window header the name alone before the queue position (11px, truncated; the header grid is `minmax(0,1fr) auto minmax(0,1fr)` so the grabber stays centred); on the phone sheet under the grabber (landscape: above the title) and centred in the stage header, "Playing from" (`player:source.playingFrom`, 10px caps) over the name (13px semibold), at least 44px tall. Double-clicking the artwork in the floating window or on the stage (large or beside the title; `NowPlayingArtwork opensSource`) does the same; a second click's mouse-down is cancelled so the title is not selected. The bar's artwork (a click opens full screen) and the phone sheet (drag to close) have no double-click.
- Audio engine: one `HTMLAudioElement` plays while a second one buffers the next track from ~20 s before the end (`preload="auto"`); on iOS one element does both, as WebKit requires a user gesture per element. An original file seeks by byte range; a converted stream seeks within what is buffered, else it is requested again with a new `offset` (while paused, on the next play). Pausing radio drops its stream, and playing again joins at the live edge. A pause from outside (headphones unplugged, a system interruption, AirPlay) pauses the player; the next entry's cover (`CoverPrefetch`, `engine/cover-prefetch.ts`, `nextCoverArt` in `lib/cover-prefetch.ts`, unit-tested, started by `<AudioEngine/>`) is fetched and decoded 1 s after each track change, which leaves the network to the current cover first, unless it is the cover on screen: the player bar size and the Now Playing palette always, the 512px artwork and the 128px backdrop while full-screen Now Playing or the desktop window is shown, independent of the preload setting; Media Session (metadata with artwork 128, 256 and 512, or the placeholder (§9.3); play/pause/prev/next, stop, which pauses and rewinds, and, except for radio, `seekto`; never `seekbackward` / `seekforward`, which iOS shows on the lock screen in place of previous / next; `setPositionState`); "now playing" on start and a report of every play (§9.2); queue persisted to localStorage immediately and to `/api/v1/queue` debounced (10 s) so the Subsonic clients can resume it; restore on load (paused). Streaming quality setting (original / 320 / 192 / 128 kbps + format) → stream URL params (`planStream` in `lib/stream.ts`): the original (`format=raw`), unless the browser cannot play it (`canPlayType`; converted at the limit, at 320 kbps without one) or there is a limit and the file is `lossless`, above the limit, or of unknown bit rate. A server whose `transcodeFormats` (§7.1) lack the format is always asked for the original. In place of a format the browser cannot play comes AAC on iOS, else MP3. A changed setting applies from the next stream loaded. The element's volume is the slider's position squared (a perceptual curve) × normalization × the auto-stop fade. ReplayGain option (track/album/off) applied via volume scaling (not on iOS), from the tags (a missing track or album gain is taken from the other; peaks limit the gain, which never amplifies) or, for a track without a gain tag, the measured loudness (`GET /api/v1/loudness/{id}`): while playing, `LoudnessLookup` (`lib/loudness.ts`, unit-tested) asks for the current track and then the next, one at a time (with ReplayGain on for those without a gain tag, with the smart crossfade on for all but program and segment entries; never on iOS, in demo mode, or for radio; while paused it starts nothing and stops a request for a track that is neither); with the smart crossfade on, it then asks with `sound=true`, once per track, for the sound spans missing from the answers; a `503` with `Retry-After` (another file is being measured) waits that long (1–60 s) and asks again for the track leading by then, while another failure is not repeated until a different track leads; a factor that changes mid-track moves over 400 ms. Keyboard (`engine/keyboard.ts`, decisions in `lib/shortcut-keys.ts`, unit-tested): space, ←/→ seek 5s, shift+←/→ prev/next, m mute, Esc blurs the focused element unless a dialog, menu or select's options are open (Ctrl/⌘+K, Spotlight search & quick actions, belongs to the app shell; Settings › Playback lists these, but not the sidebar's Ctrl/⌘+B, §9.3). None but Esc act while typing in a text field, and none with Ctrl/Alt/⌘ held; space, ←/→ and m also yield to an open modal dialog, menu or select's options (`MODAL_SELECTOR`; a click on a select leaves its option with pointer focus). Each focused element records its focus origin: a pointer press, or a navigation key (Tab, arrows, Home/End, Page Up/Down); focus restored by Escape or Enter closing a surface keeps the origin of the press that opened it, and focus that returns with the window keeps its origin. A control with keyboard focus keeps its keys: buttons, links and checkboxes/switches keep space, sliders, tabs, radios, options, selects and menu items keep space and ←/→ (a plain button never keeps the arrows); a component that handles a key and calls `preventDefault` keeps it too. A control with pointer focus gives space and ←/→ to the player in the capture phase, before it sees them, and loses focus. Segment entries play only their part of the file (§9.2). A failed preload is not repeated: that entry loads when its turn comes.
- **Gapless playback** (`preloadNext` preference, on by default; `engine/gapless.ts`, unit-tested with the engine): an
  element is heard some time after its `play()`, depending on the browser and the audio device, so the next entry starts
  that much before the current file ends. The old element plays to its end at its own volume, at most 0.5 s longer than
  its length says. The delay is measured whenever a buffered element starts at the start of its file (from the position
  0.5–2.5 s in; the median of the last 5, 80 ms until then), plus 10 ms, as it varies with the device's buffer: songs
  overlap by up to about 20 ms rather than leave a hole. The position is the median of the last 8 `timeupdate` readings,
  each of which is off by up to about 10 ms. The next entry starts when the file ends (`ended`) while it is not buffered, on
  iOS, for radio, program and segment entries, with repeat one, while "At the end of this song" is set, on AirPlay, and
  while the element's length is unknown (a converted stream that has not arrived completely) or more than 1 s off the
  library's, as an estimate could cut the song off. Where the smart crossfade has a point to start the next song, that one counts.
- **Smart crossfade** (`smartCrossfade` preference, off by default; `planTransition` in `lib/transition.ts` and the engine,
  unit-tested; `engine/crossfade.ts`): when both elements are in use (not on iOS) and the volume can be set, the next
  entry starts before the current file ends, from the sound spans `GET /api/v1/loudness/{id}` returns. The current song is
  never cut: the next one starts where its sound falls below its closing level (`fall`), or at its last sound (`end`) when
  it stops at full level. Under a fade-out lies also as much of the next song's own fade-in (`rise − start`, at most 3 s
  and at most the length of the fade-out). They overlap for at most 8 s and a quarter of either song. The next song starts
  0.1 s before its first sound (`start`), also when only it is measured and the current file plays to its end; a transcoded
  stream is requested from there (`offset`), as browsers seek only in what they buffered of one. While they
  overlap, the old element fades out along a quarter cosine and keeps its own normalization factor; the new one plays at
  full volume and is the current entry for the UI, Media Session, scrobbling and seeking. The preload starts 20 s before
  that point, also with `preloadNext` off. A next entry that is not buffered yet starts as soon as it is, at the latest
  when the file ends. Pausing, seeking, or changing the entry ends the old song at once. There is no crossfade between
  consecutive songs of an album (the next track number, or track 1 of the next disc; unnumbered songs count as
  consecutive), for radio, program and segment entries, with repeat one, while "At the end of this song" is set, on
  AirPlay (`webkitCurrentPlaybackTargetIsWireless`), which plays one element at a time, and while neither song is measured. Safari lets an element start
  without a click only once it was loaded during one, so every `play()` also calls `load()` on an empty spare element.
- **Playback failures** (`PlaybackRecovery`, `engine/recovery.ts`; decisions in `lib/connection-loss.ts`, unit-tested): a media
  error does not tell a bad file from a lost connection, so when the current entry fails while playing, the engine unloads
  it, keeps its position, and asks `GET /api/v1/me` (8 s timeout). No answer, a 5xx, or a reply that is not the user means the
  server is unreachable: the entry stays current with `isPlaying` and `buffering` on, the toast `player:errors.unreachable`
  stays up, and the question is repeated after 1 s, doubling to 15 s, less up to half at random, or at once on `online` and
  when the page becomes visible; there is never more than one question on its way. When the server answers, the entry loads
  at the position then shown (a seek counts; radio at the live edge, a transcoded stream with a new `offset`). A pause, the
  auto-stop timer, another entry, and `dispose()` cancel the recovery and its late answers. Refused autoplay leaves the
  entry paused. A 401 goes the usual way to the sign-in page. When the server answers at once, the entry is loaded again
  where it stopped, for a connection that was only interrupted; it is skipped with a toast when it fails again within 10 s
  of that position, and right away for `MEDIA_ERR_DECODE` and for radio. The third failed entry without playback in between pauses instead of being skipped.
  An entry that fails while paused is unloaded and loads again on the next play.
- **Program resume** (`engine/program-resume.ts`, pure helpers in `lib/program-resume.ts`, unit-tested): for an entry
  with `program` the engine starts the stream inside the user's gesture, like a song (iOS needs `play()` there): at the
  position this tab last saved or read for it, else from the `bookmarks` of its show's cached album
  (`startHint`), else at 0. It also reads the bookmark (`GET /api/v1/bookmarks`, at most 4 s, after any save of that episode
  still in flight has landed) and resumes at it when it lies more than 5 s in and more than 30 s before the end
  (`resumeAt`): when it differs from where the stream started, the position moves there while it is still within 5 s of
  that start. While paused, the bookmark only sets the position shown. When it could not be read and nothing
  has played yet, the next load reads it again. While the episode plays the position is
  saved with `PUT /api/v1/bookmarks/{id}` every 15 s, on pause, on seek, when the entry changes and on `pagehide`
  (keepalive); within the first 5 s or the last 30 s, and at the end, the bookmark is deleted instead. Unchanged saves
  are skipped. A successful one refreshes the `programs` query and puts the position into the cached album; a deleted
  bookmark, or an album that is stale or loading, refreshes the album instead. Each save and deletion carries the age of
  the position (`changeAge` in `lib/change-age.ts`): 0 while it plays, else the time since the position was reached, so a save
  that failed keeps that moment when it is sent again. When the server has a later one (`outdated`), the position is
  given up until playback or a seek moves it, playback goes on where it is, and the `programs` query and the album are read again.
  Seeking, play reports and queue sync are the same as for songs; plays of episodes stay local (§5.16), and the show's play
  counts are read again once the end of one was reported.
- **Queue sync** (`engine/queue-sync.ts`, unit-tested): `PUT /api/v1/queue` 10 s after a change of the queue, play, pause or
  seek, every 30 s during playback and on `pagehide` (keepalive), unless nothing changed. `ageMs` is 0 while it plays, else the
  time since it last played or the user last changed the queue or the position; songs added by infinite mode and
  refreshed track data are not changes of the user, and a queue that has not been touched since the page opened is not
  sent. A player that means to play but makes no sound for 5 s counts as stopped. A failed save is sent again with the
  same moment. After `outdated` the tab keeps its own queue and sends it only once it plays or is changed.
- **PWA**: `vite-plugin-pwa` (generateSW, `registerType: 'prompt'` with an "update available" toast; an open, online app checks for an update every hour, and a toast says once, after the first install, that the app works offline), manifest (name "Rainy", short_name "Rainy", `display: standalone`, launching it again focuses the open window, shortcuts to Search and Favorites, theme/background colours for light+dark, icons 64/192/512/maskable + apple-touch-icon 180 and `favicon.ico`, generated by `pnpm generate-pwa-assets` from `public/icon-source.png` (rounded tile) and `public/icon-source-maskable.png` (full bleed), which the precache ignores; `webp` is precached so the mascot art works offline), iOS meta tags (`apple-mobile-web-app-capable`, `apple-mobile-web-app-status-bar-style=black-translucent`, `viewport-fit=cover`), navigateFallback `index.html` with denylist `/api`, `/rest`. Runtime caching: `/api/v1/cover/*` and, for a page from before v1 that is still open, `/api/cover/*`, covers and their colours, CacheFirst (500 entries, 30 days); never cache streams, downloads and events.

### 9.5 Management UI
- **Add** (sidebar entry; page title "Add") has four route tabs (`AddTabs`): Upload, Links, Online, and Review. Review
  carries the number of staged downloads (`stagingCountQuery`, `/manage/staging/count`) as a badge while there are some
  (`SectionTabs` `badges`). Upload, Links and Online each start with `AddBar`, the destination chips:
  library (only with several, the first until another is chosen; with none, a notice under the bar and nothing is added), folder (a popover with the path
  input and a Browse button opening `FolderPicker`; a backslash counts as a slash; a path with a `.` or `..` part is invalid and turns the chip red with the error under the bar), organizing (a chip reading "By tags" / "As is" whose
  popover shows the pattern from `GET /manage/placement` and, for administrators, a link to `/admin/settings#organize`), and on
  Links and Online a "Review first" toggle. The destination (`useDestination`) is kept while switching pages; the
  server job list (`DownloadJobs`, links on Links, online music on Online; `useJobNotifications` toasts finished jobs
  and refreshes the library) sits below each page; Online shows no destination chips while it is unavailable. Organizing by tags is not chosen per page: the three send no
  `organize`, so `settings.organizeByTags` applies to all of them. "Review first" starts at `placement.review`, is
  changed for the session in `useDestination`, and download requests send it as `review` (until `placement` answers and
  without a choice here it is unknown: the toggle is disabled and requests omit `review`, so the setting decides); a job that staged
  files shows a "Review" button and `useJobNotifications` toasts with an action to open the Review tab. Tracks that arrive without an artist
  or album tag (`untagged`) are prompted for the same way everywhere (`promptUntagged`): a warning toast with a "Fill in
  tags" action when the batch or job finishes, and a "Fill in tags" button on the upload row / job row; both open the tag
  editor on those tracks.
- **Tracks** list `/manage`: virtualized track table (checkbox column, cover, title, artist, album, album artist, #, disc, year, genre, format, bitrate, length, size, path, changed; sortable but for cover, disc and genre; column visibility, remembered in the browser), of which only the pages of 100 rows around the visible ones are loaded (`lib/paged-tracks.ts`), search + filters (library/album/artist/genre/folder/missing) kept in the URL, so other pages can link to a filtered table (`/manage?albumId=…`), multi-select (click, shift-range, ctrl/cmd toggle, select all matching, also with Ctrl/Cmd+A, whose ids are asked for only when an action needs them; Esc clears; the tag editor takes at most 2,000 tracks, and Rescan of tracks in more than 20 folders scans their top-level folders). Desktop: one 48 px row holds the search bar (search, filters, then a columns menu and a rescan button for the filtered library, else the first library, narrowed to the folder filter when set) or, while something is selected, the selection bar (`SelectionBar`: clear, count, select all matching; Edit tags, Rename/Organize, Delete, and a More menu with Cover, Fix encoding, Rebuild tags, Rescan), so the rows never move; filter chips sit below it. Mobile: list with selection mode; its bottom action bar covers the tab bar and hides the mini player until selection mode ends.
- **Music-file confirmations**: the Cover action, rename, encoding repair, tag
  rebuild, delete-to-trash, and permanent trash purge (but not a save in the tag
  editor, whose footer reviews the changes) require two stages in the web app:
  review, then an explicit acknowledgement and final action. Canceling either
  stage sends no mutation request. Reopening starts at stage one; failed requests restart confirmation. API manager authorization and
  filesystem checks remain authoritative; API shapes are unchanged.
- **Tag editor** (`TagEditorHost`, opened via `useUI.openTagEditor(ids)`): right-side Sheet (desktop, ~560px) / full-screen Drawer (mobile); closing it with unsaved changes asks first, and it edits the tags as they were when it opened, whatever a scan changes meanwhile. Header (`EditorHeader`): the 88px cover is the cover control (`CoverControl`, a popover: choose image (also drop on the cover or paste into the menu), find cover online → `OnlineDialog`, remove (optionally moving the folder image to the trash), apply to the selected tracks / whole album, embed and/or save as folder image; a pending change shows a badge and can be undone), the draft's title and artist · album (wrapping, live), and one line of format · bitrate · sample rate · duration (several tracks: their formats, rates and total length). Tab row: *Tags*, *Lyrics*, *Songs*, *Raw tags* (several tracks: *Tags* and *Raw tags* only), with *Search online* and *Tools* as icon buttons. *Tags* (`TagsTab`; title, artist, then an Album group: album, album artist, track `n / total` and disc `n / total`, date | genre; the optional fields composer, disc subtitle, BPM, compilation, comment show only when they hold a value or are mixed/dirty, otherwise as "+ Field" chips; each field has an unsaved dot and a revert button; a total goes where the file keeps it, `n/total` in the number tag or a `TRACKTOTAL` / `DISCTOTAL` of its own (FLAC, Ogg and Opus files with neither get the latter), and any other total tag is removed; a changed date also changes the year of a `YEAR` tag the file has; with several tracks the form holds only shared fields — no title or track number, a track total instead — differing values show a "Multiple values" placeholder and are only written if edited (emptying the field again leaves the tracks alone; the Clear field tool and *Raw tags* remove a tag from all), and with at most five distinct values an "N values" menu (`fieldChoices`) lists each, the most common first, with its track count and writes the picked one to all; below, *Tracks* (`TrackList`) edits each track's number, title and disc in place, where tool results land; a collapsible *File info* closes the tab with read-only file info, including the embedded pictures; artist, album artist, composer and genre are `MultiValueInput` chips (`@/components/multi-value-input`) — `;` or Enter adds one (genres also `,` `，` `、`), a pasted list splits, clicking a chip takes it back into the text field and committing puts it back at its position, commas and all (`Artist, With Comma` stays one value), a value already there in any case is not added twice (`lib/multi-value.ts`), Backspace on an empty field removes the last one), *Lyrics* (textarea with LRC highlighting, "insert timestamp at current playback time" button that also restamps following lines sharing the old timestamps, target embedded / .lrc, opening on the one that plays; a save writes text to one before it empties the other, so a failure loses neither; `analyzeBilingual` runs on every edit and, when most non-Chinese lines (credit lines such as `词：…` excepted) are `original 中文` or `original「中文」`, shows a banner with a preview and "Split lines" → `toPairedLrc` rewrites timed lines as same-timestamp pairs, original first; nothing is applied without the user; a "Bilingual" badge marks already paired text), *Songs* (one track: the segments of its `.cue` sheet — paste a timeline (`lib/segments.ts` `parseTimeline`: one song per line, `03:21 Song / Original artist`, `1:02:03 - Song`, `03:21~07:45 Song`, list markers and lines without a time ignored; a song without an end runs to the next; at most 99 songs), then edit each song's title, original artist, start and end (`h:mm:ss`, `m:ss` or seconds, with `.fff`; shown in tenths, a time left as it is keeps its milliseconds), take a time from playback of the whole file ("Now") or play from 3 s before it; rows are checked like the server does and block saving while invalid; saved with `PUT /manage/tracks/{id}/segments`), *Raw tags* (compact key/value table incl. custom keys, without the lyrics tags; keys a Tags field edits (`FIELD_OF_KEY`) are read-only with an "Edit in Tags" link, the others are edited in place, removed (undoable before saving; shown on hover/focus) or added in the last row (letters, digits, spaces and `_:.-/`, at most 64 characters); emptying one the tracks disagree on leaves them alone). *Search online* (`OnlineDialog`, `lib/online.ts`): pick a catalogue, search (prefilled with title + artist, or album + album artist for several tracks, and run at once), a badge on each result says whether its length is within 3 s of the track's, within 10 s or further off, open a result to see current → new values with checkboxes (fields that would change are pre-selected; with several tracks only album-level fields are offered), plus the cover (proxied through `/manage/metadata/cover`) and, for one track, lyrics with an optional translation paired as same-timestamp lines (without empty and `//` lines and those that repeat the original); "Fill in editor" only changes the draft — the user saves as usual. When `onlineMetadata` is off the dialog explains how to enable it. Tools menu with preview-before-apply: auto-number tracks (by current order, file name or path, starting again for each album and, optionally, disc; optionally with the total), tags from filename pattern (the rename tokens and `{ignore}` for text to skip; folders with `/`; remembered), find & replace in a field (regex optional), case transforms (title case keeps acronyms, inner capitals and small words such as `of`), copy field to field (optionally only where it is empty), clear field. Footer (`SaveBar`): "N changes" expands a review (`reviewTagChanges`: field old → new, or "changed on N tracks"; raw keys; cover; lyrics; songs) with the number of files written, unknown for the cover of a whole album; Save ("Save to N tracks" for several; also Ctrl/Cmd+S) writes directly, without a confirmation dialog → `POST /api/manage/tags` with per-track diffs only; show per-track errors and keep the failed tracks' edits.
- **Rename / organize** dialog: pattern input with token chips + saved default from settings, live preview table (from → to, status badges), apply.
- **Upload** `/manage/upload` (`?libraryId=`, `?dir=` set the destination): drag & drop zone (files + folders; only audio files are taken, hidden ones left out), per-file progress (XHR upload progress), one request per file and two at a time, which go on while other pages are open (closing the tab asks first), target library + folder picker; files picked or dropped (folders included) are placed like every other import.
- **Links** `/manage/links` (`LinkDownload` below `AddBar`): YouTube / bilibili / SoundCloud link (share text accepted; `detectSite` shows a site chip), audio format
  (original / M4A / MP3 / Opus, remembered), "whole playlist", same destination; the job list polls
  `/manage/downloads` every second while a job is active (progress, entry n/m, speed, ETA, cancel / retry / remove, Edit tags
  when done; a job failed with `needsPlaylist` says so and offers Download playlist, which starts it again with `playlist`) and toasts + refreshes the library when a job this page saw finishes. While the feature is off, administrators get the
  `ytdlpEnabled` switch with its outbound note in place of the form (`LinkDownloadsSwitch`); while yt-dlp is not installed,
  the page says so and administrators get "Set up yt-dlp", which opens the settings sheet. Managers see only that it is
  off or not installed. Administrators open the page's settings (`YtdlpSettings`, below) with the gear in its header.
- **Online** `/manage/online`: while `lxSourcesEnabled` is off, administrators get its switch with its outbound note
  (`OnlineMusicSwitch`) and managers an empty state saying it is off; with no usable source, an empty state (for
  administrators with "Music sources", which opens the settings sheet). Administrators open the page's settings
  (`SourcesSettings`, below) with the gear in its header. Otherwise a collapsible "Download options" summary (quality — Hi-Res /
  FLAC / 320K / 128K, "a lower one is used when missing", embed lyrics, embed cover; quality, toggles and platform are
  remembered), a search form (platform select + query), and results as rows (checkbox, proxied cover, title, artists ·
  album, duration, the quality badge a download would ask for with all sizes in its title, catalogue page link, a
  download button); "Load more" pages through results, leaving out songs already listed (`useInfiniteQuery`, key `['online-search', platform, q]`, not a
  library root). A floating bar downloads the selection (sent in batches of 50).
- **Review** `/manage/review` (`stagingQuery`, key `['manage', 'staging']`): staged downloads as rows (checkbox, embedded
  cover from `/manage/staging/{id}/picture`, title — artists · album, the target path or the error, format · size ·
  duration · kind · age · who, conflict chips: file exists / downloaded before / n similar), a bar (select all and the
  conflict policy keep / skip, remembered; with a selection, the `SelectionBar` with Import and Discard with confirmation), and an edit dialog (`ReviewDialog`;
  title, artist, album, album artist, track, disc, year or date, genre; library, folder, organize; the current target;
  the conflicting paths). `lib/review.ts` turns the form into a tag patch that only touches the fields the user changed
  (track and disc accept `n` or `n/total`; without a typed total the file's total is kept; a changed date is written to
  the DATE and YEAR keys the file has, YEAR keeping only the year, or to DATE when it has neither);
  Save sends `PATCH` and shows the new target, "Save and import" saves first. Imports toast imported / skipped / failed
  counts and prompt for untagged tracks (`promptUntagged`).
- **Folders** view of Tracks `/manage/folders` (`lib/folder-explorer.ts`, unit-tested): top path breadcrumb bar (with optional multi-library selector; Upload here and an Actions menu with rescan, open in manager, mark / unmark as program folder (`lib/program-folders.ts`; not at the root, not inside a marked folder or a program library), and track actions for the checked tracks or, but for delete, for all of the folder's when none is checked; a "Program folder" badge on a marked folder and an "In a program folder" one below it, on the bar and on subfolder tiles, and a "Program library" badge on the bar anywhere in a program library; icon only on phones), progressive folder tree sidebar (collapsible rail on wide panels, drawer / popover picker on compact viewports), subfolder and per-track playback / actions, multi-select (click, shift-range; dropped when another folder opens) tag editing / cover / rename / delete, content grouped into folders, audio, images, lyrics & text, and other files (group headings appear only when a folder holds more than one kind; a `.lrc` named like an audio file, also with a language such as `.zh` before the extension, opens from a button on that file's row and is listed only on request), image thumbnail gallery and text / timed-LRC lightbox (`FolderPreviewDialog`; text keyed by path and mtime; timed LRC rows in time order, one per timestamp of a stacked line, an untimed line after the one before it, `[key:value]` header lines hidden; a text with fewer than two timed lines shows as it is).
- **Maintenance** (`MAINTENANCE_SECTION`): **Groups** `/manage/groups` (every group with members from `GET /manage/artist-groups`, filtered by group or member name; the group and each member link to their pages unless they have no readable songs, and a group without songs carries a "No songs" badge; **Add group** picks an artist from a search list inside the dialog and opens `ArtistMembersDialog`, which also edits a listed group; remove asks first and calls `DELETE /manage/artists/{id}/members`, the only way to clear a group without songs; administrators also get **Splitting rules** (`SplittingRules`): `artistSeparators` and `artistSplitExceptions` in one block with its own Discard / Save, which sends only the fields changed there, a live preview splitting a synthetic tag joined by the first three separators being edited, with the first name kept whole at its end (`splitSample` / `splitArtists` in `features/manage/lib/artist-split.ts`, following `util.SplitArtists`), and, after a save, a **Full scan** button (`FullScanButton`); managers see neither, since the settings endpoint is admin-only), **Names** `/manage/names` (every artist with other names from `GET /manage/merged-artists`, filtered by any of its names; the artist links to its page unless it has no readable songs, with its other names below; **Merge names** picks an artist from the same search list (`ArtistPicker`) and opens `ArtistNamesDialog` (`@/components/artist-names-dialog`, also on the artist page's "…" menu as **Other names** for managers): a `MultiValueInput` of the other names in order and a **Shown as** select over the artist's own name and them, saved with `PUT /manage/artists/{id}/aliases`, then every library query is refreshed; split asks first and calls `DELETE /manage/artists/{id}/aliases`), **Doctor** (shows the last check, 'Last checked …' in the subtitle; only **Refresh** or, before the first check, **Check library** runs one (`POST /issues/check`), and the summary is read again on every visit, marked `running` in the cache as soon as a check starts, and polled while `running`, so a check started before leaving the page shows on return, and a newer check, whoever ran it, reloads the lists; checks with issues as count cards, healthy checks as a row of chips; the first check with issues opens by default, `?type=` picks another; each issue card has one labelled fix (Edit tags, Cover, Fix encoding, or Relink) and its other actions (Edit tags, Remove) under a More menu, on phones on a line of their own under the text, and each listed page writes its `total` back into the cached summary counts; **Preview & fix all** of the encoding check covers every flagged track, not only the loaded pages; the preview is read once, when its dialog opens, and the chosen tracks are repaired in requests of at most 5000), **Trash** (restore / purge), **History** (edit log with readable diffs; other details as name and value, without the trash entry's id and path).
- **Admin**: users (table + dialog; roles: admin, manager, download; library access: an All / Selected segmented control; for a listener on Selected, one lazily loaded tree with each library as a tri-state root (checked = whole library, which replaces its folder grants; dash = some folders; a checked folder covers those below it, and the tree opens down to the granted ones), the selections listed as removable chips, the tree in a second pane of a widened dialog on tablets and desktops and on a page of its own in the phone sheet, which goes back to the account page when a field there is invalid (pure grant transitions in `features/admin/lib/library-grants.ts`, unit-tested); Cancel and Save sit in the sticky footer; the table shows library and folder count badges and a two-factor badge; the row menu and the dialog offer a password reset (saving the dialog never changes the password) and, for a user who has it on, "Turn off two-factor sign-in" with confirmation, never for your own account, whose password and two-factor sign-in are in Settings → Account), libraries (a scan panel with quick/full scan for all libraries, live progress via `/api/v1/events`, with a poll every 2 s while a scan runs in case the stream is down, and after a scan the file count with only the non-zero change counters, or "No changes"; a collapsed **Error details** list of `failures` (library-relative path, library name when there are several libraries, translated `admin:scan.failures.reason.*`, and how many more errors only the log has); below them **Automatic scan** (`scanInterval`) and **Scan when the server starts** (`scanOnStart`), each saved as soon as it changes (`ScanSettings`); cards with path, counts, writable badge, a "Programs" badge for a program library, and per-library quick/full scan only when there is more than one library; the add / edit dialog has a "Program library" switch), server settings (one page: the form with Metadata — `fixEncodingOnScan` included, since uploads and the Doctor read tags with it too — Streaming & downloads and Organizing files, sending only changed fields through a sticky Unsaved / Discard / Save bar, with edits kept when the settings are refetched; then Scrobbling. The controls carry the rules: `coverArtFiles` is a row of chips in priority order (`CoverFilesInput`: drag, or Space and the arrow keys, to reorder; × removes; Enter or a comma adds), `lyricsPriority` a `.lrc file | Embedded` segmented control, transcoding format and bitrate share one row, and the rename pattern shows the path it gives a synthetic track (`renderRenamePattern` in `features/admin/lib/rename-preview.ts`, following `internal/manage/pattern.go` but for its byte limits and reserved device names). After a save that changed a field read while scanning (`genreSeparators`, `ignoredArticles`, `fixEncodingOnScan`), the Metadata heading offers a **Full scan** button), and Status `/admin/status` (`SystemInfo`: versions, ffmpeg, sizes, clear cache; commit and build date only when the build has them). Page subtitles carry only counts (libraries, users).
  Feature settings sit beside their feature and save on their own, each sending only its own fields (`PUT /api/admin/settings` is a partial update), so no part overwrites one edited elsewhere. The Links and Online settings open in `SettingsSheet` (`components/settings-sheet.tsx`: a right-side sheet, a full-height drawer on phones; dialogs inside it pass `dialogOnly`) from `SettingsSheetButton`, the gear in `PageHeader`'s `navActions`; its open state is `?settings=1` (`useSettingsSheet` in `features/manage/lib/settings-sheet.ts`), and managers get neither the gear, the sheet nor its admin queries. Every switch that lets the server contact other services (online metadata lookup, link downloads, online music, Last.fm and ListenBrainz scrobbling, the bilibili sign-in renewal) is followed by `OutboundNotice` (`components/outbound-notice.tsx`): one line saying when the server makes contact and the services as chips, names in `common:outbound.services`. *Scrobbling* (`ScrobblingSettings`, the last group of Admin › Settings): the `lastfmEnabled` and
  `listenBrainzEnabled` switches (saved immediately), the Last.fm API key and write-only shared secret with a link to create an
  API account with its configured / missing status, the number of linked users under each switch, and one "Your account" card
  above the services showing, for each allowed (or still linked) service, whether the signed-in administrator connected their
  own account (the switches only allow a service; everyone links in Settings → Scrobbling), with one link to
  `/settings/scrobbling`. *Sources* (`SourcesSettings`): the `lxSourcesEnabled` switch, the mode
  (automatic fallback / always one source + a source select), and the sources in priority order (up / down buttons;
  name, version, status badge, description, author · file or link · size · last start, platform/best-quality chips, the
  start error, the script's update notice with its link and "Update from link"; an enable switch and a menu: test /
  restart, update from link, show / hide update notices, homepage, remove with confirmation). `SourceImportDialog`
  warns that scripts are third-party code running on the server, then imports a `.js` file (read in the browser) or a
  link (needs the setting on). *yt-dlp* (`YtdlpSettings`): the `ytdlpEnabled` switch (saved immediately), installed
  version, latest release, Check for updates / Install / Update to X (polls while installing and toasts the outcome), ffmpeg and JavaScript runtime
  status, and per-site sign-in cookies (count, signed in, expiry, updated, a "QR sign-in" badge and the last renewal or
  its failure; Add / Replace / Remove; for bilibili also "Sign in with QR code", which needs the setting on) and the
  `ytdlpBilibiliRefresh` switch. `BilibiliQrDialog` starts a sign-in when it opens, polls `GET …/bilibili/qr` every
  1.5 s while it waits, shows the code (`components/qr-code.tsx`, dark on white in both themes) and the scanned state,
  offers a new code once it expires or fails, closes with a toast when signed in, and cancels the sign-in when closed. `CookieDialog` first shows
  a warning that must be acknowledged (cookies are account credentials; a malicious program could impersonate the user;
  never share them; Rainy keeps them encrypted on the server and uploads them nowhere), then the export guide for the
  "Get cookies.txt LOCALLY" extension and a paste / file field (no spell check or autofill); the text is cleared on close.

### 9.5a Listening UI
- **Lists** (Albums, Artists, Songs; `components/list-toolbar.tsx`, `lib/queries.ts`): sort, order, filters and filter text live in
  the URL. Unless an order is given, a sort by year, time or count starts with the newest or most, any other is ascending.
  Filter text applies 250 ms after the last committed change and at once on Enter; Escape clears it. While the results of a
  new text load, the previous ones stay on screen, dimmed. A page holds 120 albums (full rows at 2 to 6 columns), 200 songs
  or 200 artists, and an item that shifts into a later page while paging shows once. From 768px the artists split into
  letter sections only from 24 artists on, as one-card rows under every letter look broken; the A–Z rail needs more than 20.
- **Playing a list** (`components/track-list.tsx`, `lib/play.ts`): from 768px a click selects a song's row and a double-click or
  Enter plays it; on phones a tap plays. A row plays the list it is in, as far as it is loaded, from that song; the top songs
  of an artist and the songs of a search count as a whole, also while only the first are shown. An album or a
  playlist is queued whole, an artist, the favorites and the Songs page with at most 1000 songs (`MAX_QUEUE`, the largest
  page of the API); shuffling the library or a genre plays 300 songs the server picks at random (`SHUFFLE_SIZE`). Songs
  filtered by text, or by favorites and genre together, are shuffled among themselves. An artist's songs play album by album.
- **Album page** (`pages/album-page.tsx`): the track list shows the track number in place of the artwork and leaves out an artist
  that equals the album's. The footer has the release date (else the year), the count and length, the quality of the album's
  most common format (bit depth and sample rate when `lossless`, else the average bitrate; FLAC is named by its codec in any
  file, and M4A files are named AAC or ALAC by theirs) and a ℗ line. The "More by" shelf shows albums of the first album artist and names only that artist. Album
  cards load an album's or artist's data ahead: 150 ms after the mouse enters the link, at once on a press.
- **Playlists**: Add to playlist lists the user's own playlists, the last changed first, with a filter field from 8 playlists
  on, and can create one with the songs. The edit mode of a playlist reorders songs by dragging (pointer, touch or keyboard)
  and removes them; nothing is sent before Done, which replaces the visible order in one request (§5.4, `SetPlaylistTracks`).
  It edits the list as it was when the edit began, whatever is read meanwhile. Done and **Remove from playlist** send the
  version of the list on screen (`lib/playlist-saves.ts`, unit-tested). A removed row goes at once, and a removal made
  before the answer waits for the version of the one before it; it is dropped when that one was not saved. On
  `outdated` the playlist is read again: when it already is what the user asked for the save counts as done, else the
  edit ends, the latest songs are shown and a toast says that the playlist was changed elsewhere. Editing the details
  sends only the fields that were changed.
- **Search** (`/search?q=`): shows the first 8 of up to 50 songs until Show all. A term is remembered as a recent search
  (`@/lib/recent-searches`, this browser only) once it is submitted or a result is clicked.
- **Albums in random order** (`/albums?sort=random`): the order comes from a seed in the URL (`lib/shuffle-seed.ts`,
  unit-tested) that every page request carries, so scrolling reaches each album once, and a refetch, filter text, Back or
  a reload keeps the order. The page puts a new seed in a URL without a valid one (the Discover shelf's link), and
  choosing Random in the sort menu always draws one. `albumsInfiniteQuery` and `tracksInfiniteQuery` stay idle for a
  random sort without a seed. Songs, artists and the Manage table do not offer random order; `?sort=random` gives their
  default sort.
- **Listening** `/listening` (`features/library/pages/listening-page.tsx`; pure helpers in `features/library/lib/listening.ts`,
  unit-tested): a period control (`components/listening-range-picker.tsx`, labels from `lib/range-label.ts`) whose button
  opens a popover (bottom sheet on phones) with chips for last 7 / 30 / 90 days, last 12 months and all time, then a year
  stepper with **Whole year** and a 4 × 3 month grid; months and years run from the first play's month to now
  (`calendarSpan`; others disabled, a selected month linked from elsewhere stays reachable). While a calendar month or
  year is shown, previous / next buttons flank the control (`stepRange`, disabled at either end). The page sends the range as
  the API's `period` (`rangePeriod`: `m2026-09` → `2026-09`, `y2026` → `2026`) with the browser's time zone as `tz`; the
  bounds, the changes, the busiest time and the number of days come from the report (§5.17). The days of rolling periods and
  all time (the report's `from` and `to`) form the page subtitle ("Nov 23 – 29", the year only when it is not the current
  one); calendar periods have none. The query keys hold the local day and the time zone from `lib/use-local-day.ts`, which
  checks both every minute and when the page is shown again, so an open page moves on with them; the history of all time or
  a calendar period keeps its loaded pages when the day changes. Tabs Overview / History. Overview: stat tiles
  (plays and listening time with the change against the previous period, artists and songs with the new ones, albums, days
  with music + longest streak, plays per day, first play), a one-hue bar timeline (plays or hours; 2px gaps; hover / touch /
  arrow-key tooltip; a hidden data table), top artists and albums shelves, top songs (tapping plays them as a queue; purged
  items are dimmed, without links), a weekday × hour heatmap (one hue, five steps on a square-root scale, legend; weeks start on the locale's first day), top genres
  and players as bar lists, and a link to the scrobbling settings. History: plays grouped by local day (Today, Yesterday,
  dates), 100 per page with "Load more"; each row plays its track and has the track menu. Query keys start with `listening`
  (a `LIBRARY_QUERY_ROOTS` root). Calendar months and years open the overview with `ListeningRecap`
  (`components/listening-recap.tsx`): eyebrow "<period> recap", listening time as the headline, plays · songs · artists, and
  facts — top artist and song (linked), new artists and songs, busiest weekday and hour, longest
  streak and active days, and the change in listening time against the period before (else the first play); the `report`
  mascot pose on ≥ 640px while illustrations are on.
- **Made for You** (home, `components/for-you.tsx`, above the shelves): a horizontal poster shelf (`HorizontalShelf` with
  `itemSize="poster"`, `16:10` editorial poster cards with scrim, top eyebrow + date/week badge, bottom title + frosted play
  button, and caption line underneath) holding the daily mix card (2×2 cover mosaic of the first distinct albums, date ·
  weekday badge, "Updated every day", stretched link to `/daily`), the weekly mix card (week range badge over its months,
  "Updated every Monday", linking to `/weekly`) and, during the first 7 days of a month (`recapMonth`), last month's recap
  card (report with `limit: 1`, shown only with plays) linking to `/listening?range=m<YYYY-MM>`. Hidden when none has content.
  The mix queries (`dailyMixQuery`, key `['recommend', 'daily', localDay, tz]`; `weeklyMixQuery`, key
  `['recommend', 'weekly', localMonday, tz]`, both periods from `lib/mix-period.ts`; `recommend` is a `LIBRARY_QUERY_ROOTS`
  root) are shared with `/daily` and `/weekly` (`pages/daily-page.tsx`, `pages/weekly-page.tsx` over `components/mix-view.tsx`:
  day or week · song count, play / shuffle, track list).
- **Home shelves** (`pages/home-page.tsx`, pick-mode helpers in `features/library/lib/home.ts`, unit-tested): below Made for You, one
  consolidated song shelf (**Picked for You**, `PickedSongs`) sits above the album shelves — **Discover** (`random`,
  kept by the server for an hour, with a refresh button that asks `api.home({ reshuffle: true })` and puts the answer in
  the `home` query, linking to `/albums?sort=random`), **Recently played** (`/albums?sort=played`), and **Recently
  added** (`Home.recentlyAdded`, which the server limits to albums added within 14 days; linking to `/albums?sort=recent`);
  any shelf without items is not rendered. `PickedSongs` renders a single song shelf
  (`components/song-shelf.tsx`, on `HorizontalShelf` with `itemSize="column"`) with inline `tablist` capsule pills beside the
  heading (`availablePickModes` / `resolvePickMode` over `Quick picks`, `Try new`, `On repeat`, `Rediscover`; when only one
  mode has tracks, the shelf uses that mode's label directly without pills) and a "show other songs" refresh button on every
  mode but `onRepeat` (it refetches every mode). Below 768px `SectionHeader` puts the pills of a header with actions
  on their own row under the title, so refresh and play stay beside the title. `Try new` rows add ` · ` and the translated `SongPicks.reasons` entry
  after the artist (`SongRow` `note`). Columns hold four rows (60px, 56px from 768px; 44px artwork, title, artist, the
  track menu, a context menu): one column and a peek of the next on phones, two from 640px, three side by side from 1024px. A row plays the active mode's
  list from that song (or toggles the current one) and shows the playing indicator over its artwork; the play button
  stretches over the row, and from 768px each artist name above it links to that artist's page (`<ArtistLinks/>` over
  `Track.artists`; on phones a tap on the names plays the row; Go to artist stays in the track menu). The header button plays from the top. The song modes come
  from one request (`songPicksQuery`, key `['random', 'picks']`, fresh for 30 minutes and outside `LIBRARY_QUERY_ROOTS` so
  library events don't reshuffle them; stars are patched through `STAR_ROOTS`); while it loads the shelf shows a skeleton,
  and a failed request hides the song shelf.
- **Programs** (`/radio`, the first tab of a Programs / Stations `SegmentedTabs` on the Radio page, Stations at
  `/radio?tab=stations`; `components/program-shows.tsx`): program shows from `GET /api/v1/programs` (`programsQuery`,
  key `['programs']`) as album cards whose caption gives the episodes and the user's progress ("12 episodes · 2 in
  progress", "All played"); an empty state tells managers where to mark folders. A show opens its album page at
  `/radio/programs/:id` (`albumPath` in `lib/paths.ts` picks the route from `program`; a link that only has a track's
  `program` as a hint lands on the right route through the album page's redirect), which for `program` albums says "Program", replaces Play / Shuffle with
  `ProgramPlayButton` ("Continue" from the first episode not played once the listener started the show — from the first one
  when all are played —, else "Play";
  the player resumes the episode at its bookmark, §9.4), counts episodes in the footer, and shows each episode's progress under
  its title (`TrackList` `progressOf`, `EpisodeProgressMark`; pure helpers in `lib/program-progress.ts`, unit-tested): a
  "Played" mark for an episode with plays and no bookmark (the player removes it at the end), or for a bookmarked episode a
  thin bar with the time left. The episodes come in playing order and the positions from `bookmarks`, both of the album
  detail, so a show played from a card or a menu follows the order of its page.
- **Album timeline** (album page; pure helpers in `lib/timeline.ts`, unit-tested): songs by date instead of by number.
  Dates are the tracks' `releaseDate`. A program
  show uses the timeline when it is `episodesByDate`, in the order it comes in; another album offers a layout menu (`LayoutMenu`: an "Album ▾"
  chip with Album / Timeline radio items, at the right of a heading row above the songs that carries their count and
  length) when `offersTimeline` holds (at least four in five songs carry a day, and more than half of those
  days differ), defaulting to Album; the choice is kept per album in this browser (`lib/album-layout.ts`
  `useAlbumLayout` over `lib/timeline-albums.ts`, unit-tested: held in memory and saved to localStorage
  `rainy.library.timelineAlbums`, the 500 most recent, so the switch works while storage is unavailable or full).
  The timeline lists the songs by date (`timelineOrder`:
  a year or month alone before the days within it, undated songs last, ties in album order), and its row, Play,
  Shuffle and Continue play in that order. It shows each song's month and day in place of its number (`TrackList`
  `numberOf`; a dash for a song without a month), groups songs under year headings instead of discs when they span
  years (undated songs under "No date", each heading once), shows the year range in the hero, and replaces the
  footer's release date and ℗ line with the first and last dates (`dateSpan`, preferring a full date over a year or
  month alone at either end).
- **Settings → Scrobbling** (`ScrobblingSection`, `/settings/scrobbling`): per service the linked account, a pause switch, the waiting
  plays, the last sent time and last error, "Connect again" when the service revoked access, and Disconnect with a
  confirmation. Last.fm "Connect" asks `/me/scrobbling/lastfm/auth` with the callback `<origin>/settings/lastfm` and navigates
  to the returned page; `lastfm-callback-page` posts `{token, state}` once and returns to `/settings/scrobbling`.
  ListenBrainz takes the user token in a password field. Services the administrator has not enabled say so.

### 9.6 i18n
- i18next with namespaces = files in `locales/<lng>/<ns>.json`; languages `zh` (简体中文), `en`, and `ja` (日本語); detection: saved choice → `navigator.language` (`zh*` → zh, `ja*` → ja) → en.
- `en` is the base locale and `fallbackLng`: a new string is written in `en` first and added to `zh` and `ja` in the same change. The backend stores and returns codes or English text, never localized display strings; the web app translates them.
- Errors: `errorMessage()` (`@/lib/errors`) words every failure. `bad_request` and `conflict` show the server's message, which says
  what to do; the other codes, `network` included, are translated (`common:errors.*`), and a code without a translation shows the
  server's message. A request that got no answer, a `502` and a `504` count as an unreachable server (`isNetworkError`).
  `reportBatch()` (`@/lib/batch`) toasts a batch: the count when all succeeded, else how many failed with the first three
  reasons, or that the music folder is read-only.
- Namespaces: `common` (navigation, shared actions, errors, mascot lines), `auth`, `library`, `player`, `settings`, `manage`, `admin`, `demo`; a feature keeps its strings in its own namespace and shares only through `common`. `defaultNS` and `fallbackNS` are `common`; the saved choice is `localStorage` `rainy.lang`, and `setLanguage()` switches and persists it. Only that choice is saved, so until then the app follows the browser's language. `<html lang>` and the `Intl` formatters use `zh-CN`, `en` and `ja`.
- Loading: `en` is in the main bundle; `zh` and `ja` are one chunk each (`locales/<lng>.ts`), loaded only when used. `main.tsx` renders after `i18nReady` (`@/lib/i18n`), so the first paint and every `i18n.t` call outside React have the detected language; when its chunk cannot be loaded the app starts in English and keeps the saved choice. `setLanguage()` loads the strings before it switches and saves (the latest pick wins); when they cannot be loaded the current language stays and a toast offers to reload.

## 10. Build, run, test

The [Makefile](../../Makefile) is the command source. Use `make help`,
[Local development](../development/local-dev.md), and
[Testing](../development/testing.md) for the current workflow. Docker is the
default app runtime; host-side test, lint, and CI frontend build targets remain
available. [CI and release automation](../development/ci.md) maps the targets
to Actions, including the lightweight documentation-only plan.

## Known limitations

- Renaming onto a path still owned by a *missing* track is refused as a conflict ("the path belongs to another
  (missing) track"); purge the missing track first (Doctor → missing files).
- An intentionally emptied folder that held ≥ 20 tracks keeps its tracks (not marked missing) until the folder itself
  is removed; the scanner logs a warning for it (§5.8).
- The service worker's `rainy-covers` cache survives logout on a shared device.
- WAV files whose only tags are LIST/INFO chunks with a wrongly declared encoding can read as lossy U+FFFD values,
  which `FixMojibake` cannot repair. A tag rebuild (`POST /api/manage/tags/rebuild`, §5.7) replaces such fields from
  readable indexed fallbacks and fails without touching the original when none exists; rewritten INFO text may be
  normalized to UTF-8. Formats TagLib cannot write return per-track errors.
