# Backend

The backend is a single Go module named `rainy`, built with `CGO_ENABLED=0`
(see [ADR-0001](../decisions/ADR-0001-pure-go-runtime.md)). The entry point is
`cmd/rainy`; everything else lives under `internal/`.

The precise package APIs are in [contract §5](contract.md#5-backend-contracts).
This page explains how the pieces fit together.

## Command Line

`cmd/rainy` starts the server by default and offers a few maintenance commands:

```text
rainy [serve]                                   start the server
rainy version                                   print version information
rainy backup create <name>                       snapshot database and secret.key
rainy backup verify <name>                       validate a snapshot before restore
rainy user list                                 list users
rainy user reset-password <username> <password> set a new password
rainy user reset-totp <username>                turn two-factor sign-in off
```

`reset-password` also signs the user out everywhere and revokes the user's API
key and app password. `reset-totp` turns two-factor sign-in off and removes the
app password, for a user (the only administrator included) who lost their
authenticator. Configuration comes only
from `RAINY_*` environment variables; see
[Configuration](../operations/configuration.md).

Backup commands operate inside the configured data directory without starting
services or applying migrations. Snapshot contents, limits, and recovery steps
are documented in [Database](../operations/database.md#backups).

## Packages

| Package | Responsibility |
| --- | --- |
| `buildinfo` | Version (`dev` by default), commit, and build date injected through `-ldflags`; without them, the commit (12 characters, `-dirty` for a modified tree) and date Go records from Git |
| `backup` | Application-state snapshots and restore checks for the maintenance CLI, plus the scheduled and pre-migration snapshots the server takes |
| `config` | Loads `RAINY_*` environment variables and derives data-directory paths |
| `db` | Opens SQLite, applies embedded migrations; `db/dbtest` gives tests a migrated temporary database |
| `model` | Shared structs whose JSON form is the native API shape |
| `util` | IDs, time, search normalization, the pinyin and romaji readings of names, cover-art IDs, MIME types, and the path guards `SafeJoin` and `EnsureWithinRoot`; `util/qrsvg` draws QR codes as SVG |
| `outbound` | The constructor for every outbound HTTP client: redirect policy, proxy, dial and header timeouts, and capped body reads |
| `store` | All shared SQL (the repository layer) |
| `auth` | Password encryption, sessions, API keys, two-factor sign-in (TOTP) and app passwords, middleware, and login rate limiting |
| `events`, `nowplaying` | In-process pub/sub for server-sent events, and the in-memory "now playing" list |
| `tags` | TagLib wrapper for reading and writing tags and pictures, the read-only ffprobe fallback, and mojibake repair |
| `scanner` | Library walks, scheduling, targeted rescans, and the library lock |
| `artwork` | Cover resolution, resizing, colors, and the disk cache |
| `transcode`, `lyrics` | ffmpeg streaming, loudness and sound-span measurement, LRC parsing, and bilingual lyrics lines |
| `loudness` | On-demand loudness and sound span of files, stored per file version |
| `manage` | Tag editing, covers, lyrics, rename, upload, trash, the library doctor, and the edit log |
| `metasearch` | Opt-in online metadata lookup for the tag editor, and the cover proxy for its providers' image hosts |
| `ytdlp` | Opt-in downloads from YouTube, bilibili, and SoundCloud: the yt-dlp binary (install, update), encrypted sign-in cookies, the bilibili QR sign-in and its renewal, and yt-dlp runs |
| `lxmusic` | Opt-in online music: song search in the five lx-music catalogues and lx-music custom source scripts run in a sandboxed goja interpreter |
| `listening` | Listening reports from the play history: totals, the timeline, the hour-of-week clock, and top lists |
| `recommend` | Songs picked from the user's own library and plays: infinite-mode mixes, the stored daily and weekly mixes, and the home page's song picks |
| `scrobble` | Opt-in scrobbling to Last.fm and ListenBrainz: account linking, "now playing", loves, and a retrying queue of plays sent in the background |
| `demo` | Reads and checks the music credits (`credits.json` in the data directory) that demo mode shows its visitors |
| `app` | The dependency container that wires every service |
| `api`, `subsonic` | The native `/api` (`/api/v1` for every client, management and administration for the web app) and the Subsonic `/rest` HTTP handlers |
| `server` | Router assembly, middleware, SPA serving, and graceful shutdown |

## Dependency Rules

Imports point downward through these layers; a package imports only packages
in lower layers:

```text
cmd/rainy
server
api, subsonic
app
manage, scrobble, backup
scanner
artwork, auth, listening, loudness, recommend, lxmusic
store, metasearch, transcode, lyrics, ytdlp, demo
db, model, util, config, buildinfo, events, nowplaying, tags, outbound
```

- `model`, `util`, `config`, `buildinfo`, `events`, `nowplaying`, `tags`,
  `outbound`, and `db` import nothing internal.
- `store` imports only `db`, `model`, and `util`.
- Services import `store` and lower services but never `api`, `subsonic`,
  `server`, or `app`.
- `app` is the dependency container that constructs and wires every service.
  The handler packages `api` and `subsonic` receive the `*app.App`, and
  `server` mounts them. `cmd/rainy` builds the `App` and the server, and opens
  the store directly for its maintenance commands.
- `depguard` in `scripts/golangci-lint.yml` enforces these rules in
  `make backend-lint`; each finding says where the code belongs instead.

The full conventions (IDs, timestamps, paths, logging, errors, context) are in
[contract §3](contract.md#3-conventions).

## Request Flow

The router in `server` mounts three areas:

- `/api/*`: the native API. The auth middleware resolves the session cookie or
  bearer token (session token or API key) into a user; per-route guards then
  require a user, a manager, or an administrator.
- `/rest/*`: the Subsonic API with its own authentication and error codes.
- `/*`: the embedded single-page app, with long-lived caching for hashed
  assets and `no-cache` for the shell, manifest, and service worker.

`GET /api/health` is public and used by the Docker health check. Compressible
responses are gzip-encoded; audio, images, and event streams never are.

## Database Access

`db.Open` returns two pools on the same SQLite file: a read-only reader pool and
a single-connection writer that begins transactions immediately. Funnelling all
writes through one connection avoids `SQLITE_BUSY` storms, and WAL mode lets
reads continue during writes. `app.Migrate` snapshots an existing database that
has pending migrations before applying them; see
[Snapshots before upgrades](../operations/database.md#snapshots-before-upgrades).
See [Database](../operations/database.md) for the
pragmas.

## Scanning and Background Work

The scanner walks each library with a worker pool that reads tags in parallel
and a single writer that upserts tracks in batches. After a scan it refreshes
album, artist, and genre aggregates (after a quick scan with few changes, only
those of the changed tracks), resolves folder covers, and publishes
`scan` and `library` events; the reason of the `library` event says whether the
scan changed the index. `Schedule` runs periodic quick scans using the
interval stored in settings.

A library lock serializes scans and file mutations. Management operations hold
it across the file change and the targeted rescan that follows, so a scan never
observes a half-finished rename. Details are in
[contract §5.8](contract.md#58-scanner).

Other background work stays in the process: link and online-music downloads
run as in-memory jobs in `manage`, `scrobble` sends queued plays from a
retrying background sender, `lxmusic` stops source scripts that stay idle, and
`backup.Schedule` snapshots the database and key on the interval from
`RAINY_BACKUP_INTERVAL` (see [Scheduled snapshots](../operations/database.md#scheduled-snapshots)).

## Shutdown

On `SIGINT` or `SIGTERM`, the server stops accepting connections, cancels
request contexts shortly after shutdown begins (ending event streams), and
stops the scan and snapshot schedulers, cancelling a running snapshot. It then
cancels running download jobs, stops the
scrobble sender, the source scripts, and any yt-dlp install in progress, and
closes the database last so the WAL is checkpointed.

## Related Docs

- [Frontend](frontend.md)
- [Data model](data-model.md)
- [Testing](../development/testing.md)
- [Backend guidelines](../development/backend-guidelines.md)
- [Secure development](../development/security.md)
