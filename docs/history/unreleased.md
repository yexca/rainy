# Unreleased

Changes through v0.2.1 are summarized in [v0.2.1](v0.2.1.md).

> [!IMPORTANT]
> This release adds database migrations (`0010_album_artist_tag`,
> `0011_track_segments`, and `0012_removed_libraries`). Back up the
> application-state directory (`/config`) before upgrading. The first library
> scan after the upgrade merges albums that were split by artist and separates
> releases that share a name; favorites, ratings, and play counts move to the
> albums the songs end up in. Songs in existing cue sheets appear after the
> same scan.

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
- Songs tagged with the same MusicBrainz album ID form one album wherever
  they are, even when their album artist tags are missing or differ. Two
  releases with the same name, such as an original and a deluxe edition, are
  separate albums.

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
