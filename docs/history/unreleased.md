# Unreleased

Changes through v0.2.1 are summarized in [v0.2.1](v0.2.1.md).

> [!IMPORTANT]
> This release adds database migrations (`0010_album_artist_tag`,
> `0011_track_segments`, `0012_removed_libraries`, `0013_track_artists`,
> `0014_album_release_date`, `0015_album_discs`, and
> `0016_tracks_size_index`).
> Back up the application-state directory (`/config`) before upgrading. The
> first library scan after the upgrade merges albums that were split by artist
> and separates releases that share a name; favorites, ratings, and play counts
> move to the albums the songs end up in. Songs in existing cue sheets appear
> after the same scan. Run a **full scan** under **Admin → Libraries** once to
> split songs with several ARTIST or ALBUMARTIST values into their artists;
> until then they keep their combined artist. Favorites and ratings of a
> combined artist such as `Artist A / Artist B` do not move to the separate
> artists. Albums get their release dates from the dates already stored for
> their songs at the first scan after the upgrade (the startup scan, unless
> `RAINY_SCAN_ON_START=false`); no full scan is needed. Disc art already in
> album folders appears after the same scan.

<details>
<summary><strong>Library Browsing And Search</strong></summary>

- An artist's albums and the albums they appear on share one **Discography**
  grid, newest first, with **All**, **Albums**, **Appears on**, and
  **Compilations** filters. It opens on the artist's own albums, and going
  back to the page keeps the filter you chose.
- An album whose songs have no album artist tag and different artists is no
  longer split into one album per artist. It is filed under the artist every
  song starts with, else under **Various Artists**, and opening it from any of
  its artists shows every song.
- Each value of a multi-valued ARTIST or ALBUMARTIST tag is its own artist.
  A song by `Artist A` and `Artist B` is listed on both artists' pages, counts
  for both, and its album appears under **Appears on** on each of them when
  the album artist is a circle or someone else. The song still shows
  `Artist A / Artist B`, with each name linking to its artist, and Subsonic
  apps receive every artist in `artists` and `albumArtists`. **Admin →
  Settings → Artist separators** (empty by default) also splits one value
  such as `Artist A、Artist B` on the texts you list.
- Songs tagged with the same MusicBrainz album ID form one album wherever
  they are, even when their album artist tags are missing or differ. Two
  releases with the same name, such as an original and a deluxe edition, are
  separate albums.
- Albums of the same year are listed by their release date, taken from the
  DATE tag most of their songs carry (such as `2023-05-04`, `2023.05.04`, or
  `2023/5/4`), with undated albums last, on artist pages and wherever albums
  are sorted by year. The album page shows that date, and Subsonic apps
  receive it as `releaseDate`.
- Home and the album lists open quickly in large libraries, also when some
  folders are program folders, where each shelf could take tens of seconds.
- The **Artists** page sorted by name opens quickly in large libraries: it
  loads only the artists on screen, and tapping a letter of the A–Z rail
  loads that letter directly. Artists with Chinese names are listed under the
  initial of their pinyin, next to the other artists of that letter.
- Albums show **disc art**: an image named `disc`, `disk`, or `cd` next to
  the songs, such as `disc.jpg`, `cd2.png`, or `CD2/disc.jpg`. The first disc
  slides out from behind the cover on the album page, multi-disc albums show
  each disc next to its songs, and an album without any other cover uses its
  disc as its cover (round on the album page). Album downloads include disc
  art.

</details>

<details>
<summary><strong>Library Management</strong></summary>

- Removing a library under **Admin → Libraries** no longer deletes anything.
  Its songs keep their favorites, ratings, play counts, bookmarks, playlist
  entries, and play history, and come back with them when you add the folder
  again or when the same files appear in another library. Removed libraries
  are listed under **Removed libraries** with **Restore** and **Delete
  permanently**, which backs up the database to `/config/backups/auto-pre-purge-*`
  first.
- A song moved to another library keeps its ID and everything attached to it,
  whichever library is scanned first.
- Manage → Missing files leaves out the songs of removed libraries, and purging
  missing files never deletes them.
- Manage → Doctor → Missing files marks songs with listening data and can
  **Relink** a missing song to the file it now lives in: it keeps its ID,
  favorites, plays, and playlist entries, merged with the chosen song's.
- Manage → Doctor → **Repeated in album** lists songs that appear more than
  once on one album, by title and length or by disc and track number, even
  when their artists are spelled differently, as after two copies of a
  release are merged into one album.
- Manage → Doctor checks the library only when you choose **Check library**
  or **Refresh**, and opens on the last results with when they were found.
  Fixed problems drop out of the lists as you go. Checks are much faster,
  above all the encoding check on large libraries of MP3 files.
- The tag editor has a **Songs** tab: paste a timeline such as
  `03:21 Song / Original artist`, adjust each song's start and end against
  playback, and save it as the file's `.cue` sheet; editing an existing sheet
  keeps its album details. Existing cue sheets are read on the next scan, and
  `.cue` files move, go to the trash, and come back with their audio files like
  `.lrc` lyrics, follow a rename of their file, and come with album downloads.

</details>

<details>
<summary><strong>Playback And The Web Player</strong></summary>

- Hovering the song in the bottom bar no longer clips the corners of the
  title and artist text.
- The **Radio** page opens on **Programs**; **Stations** is the second tab.
- **Listening** picks its period from a panel instead of a long list: the
  recent periods as chips, then a year and its months, back to your first
  play rather than only the last 12 months. Arrows beside the period step to
  the month or year before or after it, and the dates a recent period covers
  appear beside the title.
- Songs inside a long file, such as a karaoke live stream, play on their own:
  a file with a cue sheet shows **N songs**, and **Play songs** plays them in
  order without the talk between them. The queue keeps the songs across
  reloads and devices.
- A daily or weekly mix whose songs are mostly gone, for example after a
  library was removed, is made again the next time it opens.
- Instrumental versions are skipped like long songs: songs whose title marks
  them as Instrumental, Off Vocal, Karaoke, 伴奏, and the like are left out
  when you play a list or add songs to the queue, and out of infinite mode.
  The song you tap always plays. This is on by default; turn it off under
  **Settings → Playback → Skip instrumental versions**.
- On phones the top bar and the tab bar no longer sit on solid strips: they
  show the page background, or the cover's colours in immersive mode, and
  content fades out as it scrolls under them. The mini player is a capsule in
  the colour of the playing song's cover, and the part of the song already
  played fills it from the left.

</details>

<details>
<summary><strong>Operations And Deployment</strong></summary>

- The server snapshots the database and `secret.key` into
  `/config/backups/auto-*` once a day and keeps the newest seven. Change this
  with `RAINY_BACKUP_INTERVAL` and `RAINY_BACKUP_KEEP`, or set
  `RAINY_BACKUP_INTERVAL=0` to turn it off. `rainy backup create` reserves
  names starting with `auto-`. See
  [Scheduled snapshots](../operations/database.md#scheduled-snapshots).
- Before an upgrade applies database migrations, Rainy snapshots the
  database and `secret.key` into `/config/backups/auto-pre-*` and keeps the
  newest three. If that snapshot fails, startup stops without migrating. Set
  `RAINY_BACKUP_ON_UPGRADE=false` to upgrade without it. See
  [Snapshots before upgrades](../operations/database.md#snapshots-before-upgrades).
- Backups, library purges, and upgrade snapshots work when a Last.fm shared
  secret is configured (its stored form failed the backup key check).
- Behind a reverse proxy, Rainy reads `X-Forwarded-Proto` only with
  `RAINY_TRUST_PROXY=true`. If your proxy terminates HTTPS, set it so the
  session cookie stays `Secure`. With it set, the last `X-Forwarded-For` hop
  wins over `X-Real-IP`. See
  [Reverse proxy](../operations/reverse-proxy.md#requirements-for-any-proxy).
- `RAINY_MODE=development` listens on `127.0.0.1` unless `RAINY_ADDRESS` is
  set.

</details>

<details>
<summary><strong>Security</strong></summary>

- Changing or resetting a password signs out the user's other sessions and
  revokes their API key, on the web, in Subsonic apps, and with
  `rainy user reset-password`. Subsonic `changePassword` refuses API-key
  sign-in.
- The web API refuses state-changing requests from other origins, including
  other ports and subdomains of the same site.
- Sign-in limits count parallel attempts, a successful sign-in no longer
  clears the address's failed attempts, and the limiters stay bounded in
  memory.
- Covers are sent with `Cache-Control: private`, and users limited to some
  folders see only the covers, disc art, and folder images inside them.
- Lyrics and cue sheets that are symbolic links are ignored, and huge lyrics
  files are parsed only up to a fixed number of lines.
- Limits: a playlist holds at most 10,000 songs; a Subsonic zip download
  holds at most 500 songs and 4 GiB; at most 1,000 songs per Subsonic
  scrobble and 500 items per star; each user may keep 16 live-update streams
  open; and transcoding answers "busy" (503) when every slot stays taken.
- Scan progress is sent to administrators only.

</details>

<details>
<summary><strong>Demo Mode</strong></summary>

- `RAINY_MODE=demo` runs a public, read-only showcase. Every visitor is the
  `demo` account and can browse, play, and open the administration and library
  management pages, while every change is refused with a "read-only demo"
  message. Subsonic apps sign in as `demo` with any password. Downloads and
  every feature that contacts another service are off, and administration
  pages leave out host paths, email addresses, and keys. See
  [Demo mode](../operations/configuration.md#demo-mode).

</details>
