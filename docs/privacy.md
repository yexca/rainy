# Privacy and Data Handling

Rainy is self-hosted software. This document describes the data flows
implemented by the current repository so operators can make informed
deployment decisions. It does not cover the privacy practices of your NAS
vendor, reverse proxy, VPN, hosting provider, or third-party Subsonic apps.

## No Telemetry

Rainy does not include analytics, crash reporting, advertising, checks for
Rainy updates, or any other project-operated service. By default the server
makes no outbound network requests of its own: covers, lyrics, similar songs,
and artist information all come from your own files and database. All data
stays on your instance unless you, a user, or a client app sends it elsewhere.
The exceptions are the opt-in online metadata lookup, downloads from links
(YouTube, bilibili, and SoundCloud), online music through music sources, and
scrobbling to Last.fm and ListenBrainz, all described below. Each is an administrator setting that
is off by default. Their outbound requests honor the `HTTPS_PROXY`,
`HTTP_PROXY`, and `NO_PROXY` environment variables, and each service's own
privacy policy applies to the requests it receives.

With those features off, the only external connections happen in the browser:

- **Internet radio.** The browser connects directly to each station's stream
  URL, so the station sees the listener's IP address.
- **Links you open.** Links in the web app or documentation, such as to
  suggested client apps, open the linked site.

## Online Metadata Lookup

An administrator can turn on **Online metadata lookup** in **Admin →
Settings**. It is off by default. While it is on, managers can search online
music catalogues from the tag editor, and the Rainy server (not the browser)
contacts the chosen service:

| Service | Hosts contacted |
| --- | --- |
| NetEase Cloud Music | `music.163.com`, `*.music.126.net` (covers) |
| QQ Music | `u.y.qq.com`, `shc.y.qq.com`, `c.y.qq.com`, `y.gtimg.cn` (covers) |
| Kugou | `mobilecdn.kugou.com` (plain HTTP), `lyrics.kugou.com`, `imge.kugou.com` (covers) |
| Kuwo | `search.kuwo.cn`, `kuwo.cn`, `img*.kuwo.cn` (covers) |
| iTunes | `itunes.apple.com`, `*.mzstatic.com` (covers) |

A request is sent only when a manager searches or opens a result. It carries
the search terms typed into the dialog (prefilled from the track's title and
artist, or album and album artist), the selected result's id when lyrics are
fetched, and the server's IP address. Kugou's search endpoint only supports
plain HTTP, so those search terms travel unencrypted. If the administrator
also turns on **Pretend to search from mainland China** (off by default), the
requests to NetEase Cloud Music, QQ Music, Kugou, and Kuwo additionally carry
an `X-Real-IP` header with a random mainland-China address; it does not hide
the server's real address from these services. No account, cookie,
file, path, or listening data is sent. Results only fill the tag editor; files
change only when the manager saves. Rainy does not store search terms or
results on the server, and the logs record only the provider and error of a
failed lookup.

The same setting lets managers select **Find on MusicBrainz** in an artist's
**Edit members** dialog. Only then the server asks `musicbrainz.org` for
groups with that artist's name, or looks up the artist's MusicBrainz id when
the files carry one, and loads each match's member list. These requests carry
the artist name or id, the server's IP address, and a
`Rainy/<version> ( https://github.com/yexca/rainy )` user agent, which
MusicBrainz requires; Rainy sends at most one per second, and when
MusicBrainz is busy it repeats a request at most twice, after the wait
MusicBrainz asks for. The suggestions only
fill the dialog; members change only when the manager saves.

## Downloads from Links

An administrator can turn on **Allow downloads from YouTube, bilibili, and
SoundCloud** on **Add → Links** (in the page's settings while it is on). It is
off by default. While it is off, none of
the requests below are made.

- **Installing and updating yt-dlp.** Only when an administrator selects
  **Check for updates** or **Install**, the server asks `api.github.com` for
  the latest yt-dlp release and downloads it and its checksum file from
  `github.com` (served from `*.githubusercontent.com`). These requests carry
  the server's IP address and a `Rainy/<version>` user agent.
- **Downloading.** Only when a manager starts a download, the server runs
  yt-dlp, which contacts YouTube (`youtube.com`, `googlevideo.com`, and other
  Google hosts), bilibili (`bilibili.com`, its CDNs, and `b23.tv` for share
  links), or SoundCloud (`soundcloud.com`, its API and CDN hosts, and
  `on.soundcloud.com` for share links) to fetch the page, the audio, and the
  thumbnail. Rainy resolves share links itself by reading their redirect. The
  site sees the server's IP address and the requested video or track. Nothing
  about your library, users, or listening is sent.
- **Sign-in cookies (optional).** An administrator can paste cookies exported
  from their browser so downloads run as their account. Cookies are account
  credentials. Rainy keeps only the cookies of the site's own domain, stores
  them encrypted with `secret.key` in `ytdlp/cookies/` with owner-only
  permissions, never returns them through the API, never writes them to logs,
  and never uploads them to any external service. During a download, yt-dlp
  sends them only to the site they belong to, as a browser would. Removing
  them in the settings deletes the file; sign out in the browser to revoke the
  session itself.
- **bilibili QR sign-in (optional).** Only when an administrator selects
  **Sign in with QR code**, the server asks `passport.bilibili.com` for a
  sign-in code and checks it every 2 seconds for up to 3 minutes, or until the
  dialog closes. When the account owner confirms in the bilibili app, the
  server stores that account's sign-in cookies like pasted ones, together with
  the refresh token bilibili issues for renewing them, encrypted in
  `ytdlp/cookies/`. These requests carry the server's IP address and a
  desktop browser's user agent.
- **bilibili sign-in renewal (after a QR sign-in).** While downloads are allowed
  and **Renew the bilibili sign-in** (on by default) is on, the server checks a QR sign-in
  twice a day without anyone starting it: it asks `passport.bilibili.com`
  whether the cookies need renewing and, when they do, reads a page from
  `www.bilibili.com` and renews them. These requests carry the stored bilibili
  cookies, the refresh token, and the server's IP address, and go to no other
  host. Turn the setting off, or remove the cookies, to stop them. Pasted
  cookies are never renewed.

The edit history records who downloaded which file and its source link. Rainy
keeps the list of download jobs only in memory.

## Online Music and Music Sources

An administrator can turn on **Allow online music and music sources** on
**Add → Online** (in the page's settings while it is on). It is off by default. While it is off, none of
the requests below are made; a source script imported from a file is stored
but not run.

- **Searching.** Only when a manager searches in **Add → Online**, the
  server sends the search terms to the chosen catalogue and loads the result
  covers through itself, so the browser never contacts these hosts:

  | Catalogue | Hosts contacted |
  | --- | --- |
  | Kuwo | `search.kuwo.cn`, `img*.kuwo.cn` (covers) |
  | Kugou | `songsearch.kugou.com`, `mobilecdn.kugou.com` (plain HTTP, used when the first search fails or finds nothing), `imge.kugou.com` (covers) |
  | QQ Music | `u.y.qq.com`, `y.gtimg.cn` (covers) |
  | NetEase Cloud Music | `music.163.com`, `*.music.126.net` (covers) |
  | Migu | `jadeite.migu.cn`, `d.musicapp.migu.cn` (covers) |

  The requests carry the search terms and the server's IP address. The Kuwo,
  QQ Music, and Migu requests also carry the fixed client identifiers lx-music
  uses, which are the same for every installation.
- **Music sources.** A music source is an lx-music custom source script that
  an administrator imports, from a file or from a link the server downloads
  (again only when the administrator asks to update it). Rainy runs a script
  when it is imported or updated, when an administrator tests it, and when a
  download needs it; an idle script is stopped.
  **The script decides which servers it contacts**, usually its author's
  server, which then learns the server's IP address and the song being
  downloaded (its catalogue ids, title, artists, album, and the requested
  quality). Rainy cannot list these hosts in advance; it only lets scripts
  reach public internet addresses, never your local network. Scripts are
  stored in `rainy.db`. Import only scripts you trust.
- **Downloading.** Only when a manager starts a download, the server
  downloads the audio from the link the source returns (a catalogue's CDN or
  the source's own server). With the default options it also fetches the
  song's lyrics from the catalogue (`kuwo.cn`, `lyrics.kugou.com`,
  `c.y.qq.com`, `music.163.com`, or `d.musicapp.migu.cn`) and its cover from
  the image hosts above.

Nothing about your library, users, or listening is sent, except the song
being downloaded. The edit history records who downloaded which song, its
catalogue page, the quality, and the source that provided it. Rainy keeps the
list of download jobs only in memory. Only download what you have the right
to keep.

## Scrobbling to Last.fm and ListenBrainz

An administrator can allow scrobbling in **Admin → Settings → Scrobbling**,
separately for Last.fm and ListenBrainz. Both are off by default. While a
service is off, none of the requests below are made. Even when it is on, the
server contacts a service only for users who connect their own account there
in **Settings → Scrobbling**; nothing is sent for anyone else.

| Service | Hosts contacted |
| --- | --- |
| Last.fm | `ws.audioscrobbler.com` (API, from the server); `www.last.fm` (the sign-in page, opened by the user's browser) |
| ListenBrainz | `api.listenbrainz.org` (API, from the server) |

- **What is sent.** For each song a connected user plays (half of it or 4
  minutes), and for the song they start playing, the server sends the title,
  artist, album, album artist, track number, duration, MusicBrainz track id if
  the file has one, and the time it was played, together with the server's IP
  address. ListenBrainz also receives "Rainy" and its version as the
  submitting client. Starring or unstarring a song also loves or unloves it on
  Last.fm. No file names, paths, other users, or library contents are sent.
- **Credentials.** Last.fm needs an API account that the administrator creates
  at Last.fm; its shared secret is stored encrypted with `secret.key` and never
  shown again. Connecting Last.fm stores a session key, and connecting
  ListenBrainz stores the user's token; both are encrypted with `secret.key`,
  never returned by the API, and never written to logs. The Last.fm sign-in
  happens on Last.fm's own page; Rainy never sees the Last.fm password.
- **Waiting plays.** Plays wait in `rainy.db` until the service accepts them,
  and are dropped after 14 days. Pausing or disconnecting an account deletes
  the plays still waiting for it. Disconnecting does not delete anything
  already sent; manage that data, and Rainy's access, in your account at the
  service.

## Server-Side Data

The data folder (`/config` in Docker) contains:

| Location | Contents |
| --- | --- |
| `rainy.db` | Usernames, display names, email addresses (optional), roles, encrypted passwords, hashed API keys, encrypted two-factor secrets and app passwords, sessions (hashed token, user agent, the device name an app sent, IP address, timestamps), which songs to leave out of queues and recommendations, favorites, ratings, play counts, play history with the client name, whether the user or Rainy chose the song, how long the song was listened to in the web app, and a copy of each played song's title, artist, album, and duration, songs skipped early in the web app (song and time, kept 180 days), plays there that were too short to count (song, time, and how long it was listened to, kept 180 days), linked Last.fm and ListenBrainz accounts (account name and encrypted session key or token) and plays waiting to be sent to them, daily and weekly mixes, playlists, play queues (with the name of the player that saved them), bookmarks, when bookmarks were deleted (track and time, kept 180 days), radio stations, library names and paths, server settings (including the Last.fm API key and the encrypted shared secret), imported music source scripts, the library index, trash entries (with who deleted each file), and the edit history (who changed which file, when, and the old and new values) |
| `secret.key` | The key that encrypts stored passwords, two-factor secrets and app passwords, the Last.fm and ListenBrainz credentials, and the yt-dlp sign-in cookies and bilibili refresh token |
| `trash/` | Music files deleted through Rainy, until the trash is emptied |
| `cache/` | Resized cover images |
| `tmp/` | Uploads and downloads in progress |
| `staging/` | Downloads waiting for review: the audio file, its destination, the source link or catalogue page, and who started the download, until it is imported or discarded |
| `ytdlp/` | The yt-dlp program installed by an administrator, its cache, and the encrypted sign-in cookies and bilibili refresh token (`cookies/`) |

Passwords are encrypted rather than hashed because the Subsonic token protocol
needs the original password; app passwords are encrypted for the same reason.
Anyone who obtains both `rainy.db` and `secret.key` can recover every user's
password and app password. Session tokens and API keys
are stored only as SHA-256 hashes.

Rainy also keeps some data only in memory: the "now playing" list (who is
playing what, on which client, for up to 15 minutes), sign-in rate-limit
counters keyed by IP address and username, the lists of link and online-music
download jobs, and Last.fm sign-ins in progress (for 15 minutes). All are lost
on restart.

Each user's listening report and history are visible only to that user in the
app; administrators can read them only from the database itself. The same
applies to the daily mix (the songs picked for a user each day, kept for 30
days), the weekly mix (the songs picked each week, kept for 12 weeks), and to
the home page's song picks and infinite-mode suggestions, which Rainy computes
on the server from that user's own plays, skips, stars, and ratings and the
playlists they can see, without contacting any service. No page shows a user's skips to anyone, and Rainy never
sends them to a scrobbling service.

Rainy does not encrypt the database or your music at rest. Host permissions,
disk encryption, and backup controls protect them.

## What Other Users Can See

- Every signed-in user can browse the whole library, except a listener whose
  library access is limited to some libraries or folders.
- Public playlists, including their owner's name, are visible to all users.
- The "now playing" list shows every user's current track and client to other
  signed-in users.
- Administrators can see all accounts and their last sign-in times. Managers
  and administrators can see the edit history, including who made each change.

## Browser Data

The web app stores per-device preferences and state in the browser: theme,
accent color, language, playback settings, sidebar and column preferences,
recent searches, the current play queue, and plays the server has not confirmed
yet (song, time, and how long it was listened to), which are deleted when you
sign out. The installed app's service worker caches cover images, and that
cache survives sign-out. Use a private browser profile on shared devices.

## Subsonic Clients

Subsonic apps store the server address and your credentials or API key on the
device, and many send them in request URLs. Their own privacy practices are
outside Rainy's control. Use HTTPS outside your home network, and prefer an API
key that you can revoke.

## Logs, Diagnostics, and Support

Server logs may contain usernames, client IP addresses, library paths, file
names, and error details. The admin system page shows the data directory, the
library paths, and storage sizes.

Before sharing logs or screenshots, redact them. Do not post databases,
`secret.key`, passwords, session cookies, API keys, personal paths, or music
files in a public issue. Follow [SECURITY.md](../.github/SECURITY.md) for a suspected
vulnerability.

## Backup and Removal

Rainy's automatic snapshots and the `rainy backup` CLI write
database-and-key snapshots under the data
directory. These contain account data, sessions, personal listening state,
library paths and encrypted credentials; the accompanying key can decrypt
those credentials. Verification runs locally and sends nothing elsewhere.
Playlist import matches local indexed paths without fetching URLs; exported
M3U8 files contain song metadata, library-relative paths and track-id hints,
but no audio or authentication credentials.

Backups of the data folder carry the same sensitivity as the originals,
including recoverable passwords. Store them encrypted and access-controlled.

Deleting a user removes their sessions, preferences, favorites, ratings, play
history, skipped songs, plays too short to count, playlists, queue, bookmarks,
daily and weekly mixes, linked scrobbling accounts, and waiting plays through
database cascades. Plays already sent to Last.fm or ListenBrainz stay there.
Edit-history and trash entries keep the username that made each change.
Deleting a user, a database row, or the container does not remove copies in
backups, reverse-proxy logs, or client apps; operators are responsible for
those systems.

## Related Documentation

- [Security policy](../.github/SECURITY.md)
- [Deployment security](operations/security.md)
- [Database operations](operations/database.md)
- [Configuration](operations/configuration.md)
