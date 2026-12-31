# Configuration

Rainy is configured in three layers:

1. **Compose variables** in a `.env` file beside `docker-compose.yml` choose the
   image, host paths, host port, and the environment passed to the container.
2. **Process environment variables** (`RAINY_*`, plus the container-only
   `PUID`, `PGID`, `UMASK`, and `TZ`) are read once at startup.
3. **Server settings** are edited in the web app, on **Admin → Settings** or
   beside the feature they control (see [Server Settings](#server-settings)),
   and stored in the database.

## Compose Variables

Copy [`.env.example`](../../.env.example) to `.env` and change what you need.
Compose reads `.env` automatically, and exported shell variables take
precedence.

| Variable | Default | Purpose |
| --- | --- | --- |
| `RAINY_IMAGE` | `yexca/rainy:latest` | Image to run; pin a release tag or digest for reproducible deployments |
| `RAINY_MUSIC_PATH` | `./data` | Host music folder, mounted at `/data` |
| `RAINY_DATA_PATH` | `./config` | Host application-state folder, mounted at `/config` |
| `RAINY_HOST_PORT` | `7650` | Host port published for the container's port 7650 |
| `PUID` | `0` | User ID that runs Rainy inside the container |
| `PGID` | `0` | Group ID that runs Rainy inside the container |
| `UMASK` | `022` | Permission mask for files Rainy creates |
| `TZ` | `Asia/Tokyo` | Time zone for logs |
| `RAINY_MEM_LIMIT` | `1g` | Container memory limit; see [Resource limits and logging](docker.md#resource-limits-and-logging) |
| `GOMEMLIMIT` | `700MiB` | Soft Go runtime memory limit, kept below `RAINY_MEM_LIMIT` |
| `RAINY_PIDS_LIMIT` | `1024` | Container process and thread cap; see [Resource limits and logging](docker.md#resource-limits-and-logging) |
| `RAINY_SCAN_INTERVAL` | `0` | Default for **Automatic scan**; `0` is off |
| `RAINY_SCAN_ON_START` | `false` | Default for **Scan when the server starts** |
| `RAINY_BACKUP_INTERVAL` | `1d` | Scheduled database snapshot interval |
| `RAINY_BACKUP_KEEP` | `7` | Scheduled snapshots kept |
| `RAINY_BACKUP_ON_UPGRADE` | `true` | Snapshot the database before an upgrade migrates it |
| `RAINY_LOG_LEVEL` | `info` | Log level |
| `RAINY_TRUST_PROXY` | `false` | Trust the client IP headers from a reverse proxy |
| `RAINY_SESSION_TTL` | `720h` | Web session lifetime |

A minimal `.env`:

```dotenv
RAINY_MUSIC_PATH=/path/to/music
PUID=0
PGID=0
```

After editing `.env`, validate and apply it. `docker compose restart` does not
apply changed variables.

```sh
docker compose config --quiet
docker compose up -d
```

## Process Environment Variables

All variables are optional. The Docker image sets the data and music paths and
JSON logging; everything else uses the program defaults.

| Variable | Default (binary) | Default (image) | Meaning |
| --- | --- | --- | --- |
| `RAINY_ADDRESS` | `0.0.0.0` (`127.0.0.1` with `RAINY_MODE=development`) | same | Listen address. Development mode listens on loopback unless this is set; the development Compose stack sets `0.0.0.0` inside the container and publishes the port on the host's loopback only |
| `RAINY_PORT` | `7650` | same | Listen port. The image's built-in health check follows it; the Compose health check always requests port 7650 |
| `RAINY_DATA_DIR` | `./config` | `/config` | Database, `secret.key`, the first-run setup code, caches, trash, upload staging, and downloads waiting for review |
| `RAINY_MUSIC_DIR` | `./data` | `/data` | Demo mode only: the library added on first start when no library exists and the path does not overlap the data directory. Other modes add no library; an administrator adds one under **Admin → Libraries** |
| `RAINY_SCAN_INTERVAL` | `0` | same | Default for the `scanInterval` setting (**Automatic scan**); `0` disables periodic scans |
| `RAINY_SCAN_ON_START` | `false` | same | Default for the `scanOnStart` setting (**Scan when the server starts**): a quick scan of every library at startup |
| `RAINY_BACKUP_INTERVAL` | `1d` | same | Snapshot the database and `secret.key` into `<data>/backups` once the newest scheduled snapshot is this old; `0` disables, otherwise at least `1h`. See [Scheduled snapshots](database.md#scheduled-snapshots) |
| `RAINY_BACKUP_KEEP` | `7` | same | Scheduled snapshots kept, from 1 to 100; older ones are removed |
| `RAINY_BACKUP_ON_UPGRADE` | `true` | same | Snapshot an existing database before pending migrations run, keeping the newest three; startup stops when that snapshot fails. See [Snapshots before upgrades](database.md#snapshots-before-upgrades) |
| `RAINY_FFMPEG_PATH` | `ffmpeg` | same (bundled) | ffmpeg binary used for transcoding, measuring songs for volume normalization and the smart crossfade, and tag fallbacks |
| `RAINY_YTDLP_PATH` | empty | empty | A yt-dlp binary you manage yourself. Empty: Rainy installs and updates yt-dlp in `<data>/ytdlp` when an administrator asks (useful when the data folder is mounted `noexec`) |
| `RAINY_LOG_LEVEL` | `info` | same | `debug`, `info`, `warn`, or `error`. The first-run setup code is logged at every level |
| `RAINY_LOG_FORMAT` | `text` | `json` | `text` or `json` |
| `RAINY_SESSION_TTL` | `720h` | same | Sliding web session lifetime (minimum `1m`) |
| `RAINY_TRUST_PROXY` | `false` | same | Honour the last `X-Forwarded-For` hop (else `X-Real-IP`) as the client address and `X-Forwarded-Proto` for the `Secure` cookie flag; enable only behind your own proxy |
| `RAINY_DEV_CORS` | empty | empty | One extra origin allowed to call `/api` with credentials, such as the Vite dev server at `http://localhost:5173`. It applies whenever it is set; leave it empty in production |
| `RAINY_MODE` | `production` | same | `production` requires signing in. `development` signs every web-app request without a valid session in as `RAINY_DEV_USER` and answers only requests addressed to `localhost`, a name under `.localhost`, an IP address, or a name in `RAINY_DEV_HOSTS`; for a local preview only (the development Compose stack), never on a reachable server. Subsonic clients still authenticate. `demo` is a public read-only showcase; see [Demo mode](#demo-mode). |
| `RAINY_DEV_USER` | `dev` | same | Account development mode signs requests in as; created as an administrator with a random password when it does not exist |
| `RAINY_DEV_HOSTS` | empty | same | Comma-separated host names, such as `devbox.example.com`, that development mode also answers. Any other name gets `403 forbidden`, so a web page cannot reach the signed-in preview by pointing its own name at this machine (DNS rebinding). Names only, without a scheme, port, or wildcard. Other modes ignore it, and the development Compose file does not pass it |
| `RAINY_DEMO_CONTACT` | empty | empty | Email address or http(s) link that demo mode shows visitors for copyright requests; see [Demo mode](#demo-mode). Other modes ignore it |
| `HTTPS_PROXY` / `HTTP_PROXY` / `NO_PROXY` | empty | empty | Proxy for the server's outbound requests: online metadata lookup, yt-dlp installs and downloads, online music, and scrobbling |

Durations accept Go syntax plus a day unit, for example `30m`, `12h`, `7d`, or
`1d12h`. Booleans accept `true`/`false`, `1`/`0`, `yes`/`no`, and `on`/`off`.
An invalid value stops startup with an error that names the variable.

### Container-Only Variables

| Variable | Default | Meaning |
| --- | --- | --- |
| `PUID` / `PGID` | `0` / `0` | Root by default. A nonzero PUID fixes `/config` ownership and drops privileges to this user/group. Music ownership is never changed. |
| `UMASK` | `022` | Use `002` to make new files group-writable |
| `TZ` | `UTC` in the image | Time zone for server logs; the web app always shows times in the browser's time zone |

If the container is started with an explicit `user:` (Compose) or `--user`,
the entrypoint runs Rainy as that user and ignores `PUID` and `PGID`; the data
folder must then already be writable by that user. See
[Docker](docker.md#permissions-puid-and-pgid).

## Server Settings

Administrators change these in **Admin → Settings**, except where the table
names the page beside the feature they belong to. They apply to every user and
are stored in the `settings` table.

| Setting | Default | Meaning |
| --- | --- | --- |
| Automatic scan | from `RAINY_SCAN_INTERVAL` (off) | On **Admin → Libraries**. Periodic quick scan that picks up music changed outside Rainy; `0` disables, otherwise at least `1m` |
| Scan when the server starts | from `RAINY_SCAN_ON_START` (off) | On **Admin → Libraries**. Quick scan of every library each time the server starts |
| Genre separators | `;/,` | Characters that split one genre tag into several genres (at most 16) |
| Artist separators | `/ 、 ; ； & feat. ft.` | Under **Splitting rules** on **Maintenance → Groups**. Space-separated texts that split one ARTIST or ALBUMARTIST value into several artists (at most 64 characters). A text with a letter or digit matches only as a whole word. Empty: only tags with several values split. Applies from the next full scan |
| Names kept whole | empty | Under **Splitting rules** on **Maintenance → Groups**. Artist names, one per line, that artist separators never split, such as a group named `Example & Band` (at most 4000 characters). A name matches case-insensitively where it fills a whole part of the value. Applies from the next full scan |
| Ignored articles | `The El La Los Las Le Les` | Leading words ignored when sorting and indexing artist and album names. Applies from the next scan |
| Cover image files | `cover.*,folder.*,front.*,album.*,albumart*.*` | Folder image name patterns, in priority order; at least one, file names only |
| Lyrics priority | `lrc` | Which lyrics play when a track has both a sidecar `.lrc` file and embedded lyrics (`lrc` or `embedded`) |
| Transcoding format | `mp3` | Default target when a client limits the bitrate (`mp3`, `opus`, or `aac`) |
| Transcoding bitrate | `192` | Default bitrate in kbps, from 32 to 320 |
| Default rename pattern | `{albumartist}/{album}/[{disc}-]{track:2} {title}` | Default pattern for rename and for music organized when it is added |
| Organize added music by tags | on | Place uploads, link downloads, and online music with the rename pattern, under the folder chosen when adding them. When off, files keep their names in that folder |
| Repair garbled tags when reading | on | Show GBK, Big5, and Shift-JIS tags correctly without modifying files |
| Allow downloads | on | Let users with the download permission save original files |
| Online metadata lookup | off | Let managers search NetEase Cloud Music, QQ Music, Kugou, Kuwo, and iTunes from the tag editor, and MusicBrainz for a group's members. The server contacts these services only when someone searches; see [Privacy](../privacy.md#online-metadata-lookup). |
| Allow downloads from YouTube, bilibili, and SoundCloud | off | On **Add → Links**, in the page's settings (the gear) or, while off, on the page itself. Let managers download audio from YouTube, bilibili, and SoundCloud links there. The server contacts those sites only when a download starts, and GitHub only when an administrator checks for or installs a yt-dlp update; see [Privacy](../privacy.md#downloads-from-links). |
| Allow online music and music sources | off | On **Add → Online**, in the page's settings (the gear) or, while off, on the page itself. Let managers search online catalogues there and download songs into a library through lx-music custom source scripts that an administrator imports. Scripts run on the server and contact the servers their authors chose; see [Privacy](../privacy.md#online-music-and-music-sources). The same settings choose automatic fallback between sources (by priority, the default) or one fixed source. |
| Allow scrobbling to Last.fm | off | In the **Scrobbling** group, together with the Last.fm API key and shared secret of an API account you create at Last.fm (the secret is stored encrypted and never shown again). Users then connect their Last.fm account in **Settings → Scrobbling**, and the server sends their plays, "now playing", and loved (starred) songs to Last.fm; see [Privacy](../privacy.md#scrobbling-to-lastfm-and-listenbrainz). |
| Allow scrobbling to ListenBrainz | off | In the **Scrobbling** group. Users paste their ListenBrainz user token in **Settings → Scrobbling**; no API account is needed. |
| Pretend to search from mainland China | off | With online lookup on, add an `X-Real-IP` header with a random mainland-China address to NetEase, QQ Music, Kugou, and Kuwo requests. Some songs are hidden from searches outside China; the spoofed header may or may not lift that. |

Saving server settings stores every setting, so after the first save the
stored scan settings take precedence over `RAINY_SCAN_INTERVAL` and
`RAINY_SCAN_ON_START`. Settings that were never saved follow the defaults
above.

## Demo Mode

`RAINY_MODE=demo` shows a library to anyone who opens the server, without
letting them change anything:

- A visitor first sees a welcome notice: Rainy is software and the site only
  demonstrates it, the music is in the public domain or under Creative Commons
  licenses and its artists do not endorse Rainy, nothing is saved, and, when
  `RAINY_DEMO_CONTACT` is set, whom to contact about copyright. It links to
  the [music credits](#music-credits). **Enter the demo** remembers the notice
  in that browser and opens the page the visitor asked for. It waits until
  the notice has loaded; if it cannot load, entering is not remembered, so
  the notice shows again on the next visit. The notice, the
  credits, and how to sign in from a Subsonic app stay at **About this demo**
  in the account menu.
- Every web-app request is the built-in `demo` account. Nobody signs in or
  out, and session cookies and API keys are ignored, so no other account can
  be used, and the account's password and profile cannot be edited. Subsonic
  apps sign in with the username `demo` and any password; other accounts and
  API keys are refused.
- The demo account opens every page, administration and library management
  included, and reads every library. The server refuses every change before it
  is made: native API requests other than reads answer `403 demo_read_only`,
  and Subsonic methods that change something answer error 50. Stars, ratings,
  playlists, plays, the play queue, and program positions are therefore not
  saved, and the web app shows **Read-only demo** as the account's role.
- Downloads, online metadata lookup, yt-dlp, online music and music sources,
  and scrobbling are off whatever the stored settings say, so a visitor never
  makes the server contact another service.
- Administration pages leave out the data directory, library and FFmpeg paths,
  email addresses, the Last.fm API key, the links music-source scripts were
  imported from, and the text of scan errors, which can name a library path;
  the scan panel still counts the errors and lists the files that failed.
- The server scans its libraries once at startup and makes no scheduled scans;
  restart it after changing the music. Daily and Weekly Mixes are kept in
  memory: they stay the same all day (week) and are made again after a
  restart. The caches for resized covers and transcodes are still written as
  usual.

Run demo mode on a data directory made for showing: its libraries,
playlists, radio stations, and the `demo` account's own favorites are what
visitors see. The account is created as a listener with a random password
when it does not exist, and its stored roles are never changed, so preparing
it in `production` mode first (sign in as `demo` after an administrator sets
its password, then star songs and make playlists) and switching the same data
directory to `demo` afterwards works. The read-only view is granted only while
the server runs in demo mode.

The Compose file does not pass `RAINY_MODE`. To run it as a demo, add a
`compose.override.yaml` beside it, which Compose reads automatically:

```yaml
services:
  rainy:
    environment:
      RAINY_MODE: demo
      RAINY_DEMO_CONTACT: copyright@example.com
```

### Music Credits

Demo mode does not start without `credits.json` in the data directory. It
credits the music the demo shows, which Creative Commons licenses require,
and the web app builds the credits page from it:

```json
{
  "changes": "Re-encoded to MP3 and re-tagged; no audio was edited.",
  "albums": [
    {
      "title": "Example Album",
      "artist": "Example Artist",
      "year": 2020,
      "tracks": 10,
      "license": { "name": "CC BY 4.0", "url": "https://licenses.example.org/by/4.0/" },
      "sources": [{ "name": "Example Archive", "url": "https://archive.example.org/example-album" }],
      "note": "Cover from the artist's site."
    }
  ],
  "images": [
    {
      "subject": "Example Artist",
      "author": "Example Photographer",
      "license": { "name": "CC BY-SA 4.0", "url": "https://licenses.example.org/by-sa/4.0/" },
      "sources": [{ "name": "Example Commons", "url": "https://commons.example.org/photo" }]
    }
  ]
}
```

- `albums` lists at least one album. Each needs `title`, `artist`, and
  `license.name`; `year` (four digits), `tracks`, `license.url`, `sources`,
  and `note` are optional.
- `images` credits pictures that are not album covers, such as artist photos.
  Each needs `subject` and `license.name`; the rest is optional.
- `changes` says how the files differ from their sources, which several
  licenses ask a reuser to state.
- Every link is an `http` or `https` URL without credentials. Unknown fields,
  a missing required field, or a file over 1 MiB stop the server with an
  error naming the field. The file is read at startup; restart the server
  after changing it. Its text is shown as written, not translated.

## Data Directory Layout

```text
/config/rainy.db (+ -wal, -shm)   SQLite database
/config/secret.key                encryption key for stored passwords (created on first start)
/config/setup-code.txt            first-run setup code (owner-only), deleted once the administrator exists
/config/cache/artwork/            resized covers and their colors (safe to delete)
/config/trash/<libraryId>/...     deleted files, restorable from Maintenance → Trash
/config/tmp/                      upload staging and running downloads (ytdlp-job-*, online-job-*)
/config/staging/<id>/             downloads waiting in Add → Review (audio file and item.json)
/config/ytdlp/                    yt-dlp installed by Rainy, its cache, and encrypted sign-in cookies
/config/backups/<name>/           database and secret.key snapshots (automatic ones are auto-*)
/config/credits.json              music credits, required in demo mode (Demo mode → Music credits)
```

See [Database](database.md) for backups.

## Related Docs

- [Docker](docker.md)
- [Reverse proxy](reverse-proxy.md)
- [Deployment security](security.md)
