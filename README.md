<p align="center">
  <img src="docs/assets/rainy-readme-icon.png" width="112" height="112" alt="Rainy logo">
</p>

<h1 align="center">Rainy</h1>

<p align="center">
  <strong>Stream your music. Fix your library. All in the browser.</strong><br>
  A self-hosted music server for your NAS, with Subsonic support and built-in library management.
</p>

<p align="center">
  <a href="https://rainy.yexca.net"><strong>Try the demo</strong></a> ·
  <a href="#quick-start"><strong>Quick start</strong></a> ·
  <a href="docs/user/index.md"><strong>User guide</strong></a> ·
  <a href="docs/README.md"><strong>Docs</strong></a>
</p>

<p align="center">
  <a href="https://github.com/yexca/rainy/releases"><img alt="Latest release" src="https://img.shields.io/github/v/release/yexca/rainy"></a>
  <a href="https://hub.docker.com/r/yexca/rainy"><img alt="Docker image" src="https://img.shields.io/badge/docker-yexca%2Frainy-2496ed?logo=docker&amp;logoColor=white"></a>
  <a href="LICENSE"><img alt="License: AGPL-3.0" src="https://img.shields.io/github/license/yexca/rainy"></a>
</p>

<p align="center">
  <a href="README.md">English</a> ·
  <a href="docs/readme/README.zh-Hans.md">简体中文</a> ·
  <a href="docs/readme/README.ja.md">日本語</a>
</p>

<p align="center">
  <a href="https://rainy.yexca.net"><img src="docs/assets/readme-home.webp" width="1000" alt="Rainy home page with daily and weekly mixes, song picks, album covers, the player bar, and the mascot listening in the corner"></a>
</p>

Rainy turns the music folder on your NAS into a private streaming service, much
like [Navidrome](https://www.navidrome.org/). The difference is that library
management is a first-class feature: edit tags, replace covers, add lyrics,
rename files, upload, and find broken files in the browser, without a desktop
tagger. It ships as one Docker image for `linux/amd64` and `linux/arm64`.

## Live Demo

[**rainy.yexca.net**](https://rainy.yexca.net) needs no account and plays openly
licensed music. Every page is open, administration included, and nothing you
change is saved.

To try it from a Subsonic app, sign in with:

| Server | Username | Password |
| --- | --- | --- |
| `https://rainy.yexca.net` | `demo` | anything |

## Screenshots

<table>
  <tr>
    <td width="50%" valign="top"><img src="docs/assets/readme-mobile.webp" alt="Three phone screens: an album, the Now Playing screen, and synced lyrics"><br><strong>A player for your phone</strong>: installable, with synced lyrics</td>
    <td width="50%" valign="top"><img src="docs/assets/readme-tags.webp" alt="The tag editor open beside eight selected tracks of one album"><br><strong>Tag editor</strong>: one track or a whole album at once</td>
  </tr>
  <tr>
    <td width="50%" valign="top"><img src="docs/assets/readme-doctor.webp" alt="The library doctor listing two tracks with garbled GBK tags and a button to fix them"><br><strong>Library doctor</strong>: find garbled tags and duplicates</td>
    <td width="50%" valign="top"><img src="docs/assets/readme-listening.webp" alt="The listening report with totals for the last 30 days and a chart of plays per day"><br><strong>Listening report</strong>: your plays, kept on your server</td>
  </tr>
</table>

## Key Features

### Listen

- **Plays what you have:** MP3, FLAC, AAC, ALAC, Ogg Vorbis, Opus, WAV, AIFF,
  APE, WavPack, WMA, DSD, and more, with on-demand transcoding.
- **An installable player:** synced lyrics, a draggable queue, lock-screen
  controls, AirPlay on iOS, and light and dark themes in four styles.
- **Music picked for you:** daily and weekly mixes and an infinite mode,
  computed on your server from your own library.
- **Recorded shows:** program folders play in order and resume where you
  stopped.

### Manage

- **Edit in the browser:** tags one by one or in batches, covers, lyrics, and
  file names by pattern, with preview-before-apply tools.
- **Recover from mistakes:** a restorable trash and a complete edit history.
- **Made for CJK libraries:** garbled GBK, Big5, and Shift-JIS tags are repaired
  when read and can be written back as UTF-8.
- **Add music:** uploads and, when an administrator enables them, YouTube,
  bilibili, and SoundCloud links through yt-dlp and lx-music compatible music
  sources.

### Connect

- **Your Subsonic apps:** Subsonic API 1.16.1 with OpenSubsonic extensions, for
  Symfonium, Amperfy, play:Sub, Feishin, Tempo, DSub, and many other clients.
- **Your listening history:** a personal report with monthly and yearly recaps,
  and optional scrobbling to Last.fm and ListenBrainz.

### Share

- **Accounts for everyone:** administrator, manager, and listener roles, with
  downloads and libraries granted per user.
- **Personal by default:** favorites, ratings, playlists, and the play queue
  belong to each user and follow them between devices.
- **Three languages:** English, Simplified Chinese, and Japanese.

## Quick Start

You need a NAS or Linux host with Docker and the Compose plugin.

1. Download [`docker-compose.yml`](docker-compose.yml) into an empty directory:

   ```sh
   curl -O https://raw.githubusercontent.com/yexca/rainy/main/docker-compose.yml
   ```

2. Create a `.env` file beside it that points Rainy at your music:

   ```dotenv
   RAINY_MUSIC_PATH=/path/to/music
   PUID=0
   PGID=0
   TZ=Asia/Tokyo
   ```

3. Start Rainy:

   ```sh
   docker compose up -d --pull always
   ```

4. Read the one-time setup code from the data folder (or find `setupCode` in
   `docker compose logs rainy`):

   ```sh
   sudo cat config/setup-code.txt
   ```

5. Open `http://<host>:7650`, enter the code, create the administrator
   account, and add `/data` as a library from the home page. Rainy scans it
   right away.

To upgrade, run step 3 again. Rainy runs as root unless you set `PUID` and
`PGID`; the [NAS guides](docs/operations/docker.md#nas-guides) have values and
steps for Synology, QNAP, Unraid, TrueNAS SCALE, and OpenMediaVault.

> [!IMPORTANT]
> Rainy is under active development. Back up the data directory (`./config`,
> including `secret.key`) before an upgrade, and back up your music before
> editing it in Rainy. Port 7650 listens on every host interface: read the
> [deployment security guide](docs/operations/security.md) before exposing it
> outside your home network. Installing the web app needs
> [HTTPS](docs/operations/reverse-proxy.md).

## Documentation

| Goal | Start here |
| --- | --- |
| Take the first steps | [Getting Started](docs/user/getting-started.md) · [User Guide](docs/user/index.md) |
| Connect a Subsonic app | [Clients](docs/user/clients.md) |
| Deploy on a NAS | [Docker](docs/operations/docker.md) · [Reverse proxy](docs/operations/reverse-proxy.md) |
| Configure and back up | [Configuration](docs/operations/configuration.md) · [Database and backups](docs/operations/database.md) |
| Fix a problem | [Troubleshooting](docs/operations/troubleshooting.md) |
| Understand the system | [Architecture](docs/architecture/index.md) |
| Find every public document | [Documentation Index](docs/README.md) |

## Security and Privacy

Library data and media require sign-in, and file operations stay inside the
library roots and the data directory. Rainy sends no telemetry and contacts no
other service unless an administrator turns on an optional online feature; see
[Privacy](docs/privacy.md). Report vulnerabilities privately through
[SECURITY.md](.github/SECURITY.md).

## Contributing

Read [CONTRIBUTING.md](.github/CONTRIBUTING.md), then set up
[local development](docs/development/local-dev.md). The
[development guide](docs/development/index.md) covers testing, CI, and releases.

## Acknowledgements

Rainy builds on TagLib (through go-taglib, compiled to WebAssembly), FFmpeg,
SQLite (through modernc.org/sqlite), and, when enabled, yt-dlp. The Subsonic
and OpenSubsonic APIs make it work with the apps you already use, and
[Navidrome](https://www.navidrome.org/) showed how pleasant a self-hosted music
server can be.

## License

Copyright (C) 2026 yexca. Rainy is free software licensed under the
[GNU Affero General Public License v3.0](LICENSE) and comes without warranty.
