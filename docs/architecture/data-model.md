# Data Model

Rainy stores its state in one SQLite database at `<data>/rainy.db`. The schema
is defined by the numbered SQL files in `internal/db/migrations/`, which are
part of the [contract](contract.md#51-database). The Go structs that mirror the
rows are in [contract §5.2](contract.md#52-models-internalmodel).

## Conventions

- Timestamps are `INTEGER` unix milliseconds (UTC). `0` means never or unknown.
- Durations are floating-point seconds.
- Booleans are `INTEGER` `0` or `1`.
- Paths are library-relative and use forward slashes. The exceptions are
  absolute OS paths the server resolved itself: the library root
  (`libraries.path`) and the scanner-found folder images (`albums.cover_path`,
  `album_discs.path`, `artists.image_path`). Trash paths (`trash.trash_path`)
  are relative to `<data>/trash`. Absolute paths for files are built at
  runtime with `util.SafeJoin`.
- Text columns are `NOT NULL DEFAULT ''` unless `NULL` carries meaning (for
  example, `starred_at` is `NULL` when an item is not starred).

## Identifiers

| Entity | ID form | Why |
| --- | --- | --- |
| Tracks, users, playlists, radio stations, trash entries, music sources | Random 22-character base62 (`util.NewID`) | Opaque and stable once assigned |
| Albums, artists, genres | Deterministic 22-character hash of trimmed, lower-cased names (`util.HashID`) | Survive a full rescan or a database rebuild without breaking favorites or playlists |
| Libraries | Integer | Small, operator-managed list |

A track keeps its ID when the scanner detects that a file was moved (a new
file matching a vanished track by size, duration within one second, and
title), also into another library or back after its library was removed, and
when Rainy itself renames the file. Favorites, ratings, playlists, and play history
therefore survive reorganizing a library or moving music between libraries
([contract §5.8](contract.md#58-scanner)).

A name a manager merged into an artist (`artist_aliases`) keeps its own
hash, but every song credited to it links to the merged artist's ID, so the
merged artist keeps its favorites while the alias's ID still finds it.
Splitting the name off links its songs back to its own ID
([contract §5.4](contract.md#54-store-internalstore)).

Cover-art IDs name the item whose picture they serve plus a version. Scans
store a hash of each embedded picture (`tracks.cover_hash`), and every track
whose picture has the same hash gets one cover-art ID, so the songs of an
album that all embed the same picture are fetched and cached once
([contract §5.2](contract.md#52-models-internalmodel)). A shared ID keeps
serving its picture from another track that still has it when the track it
is named after changes picture, and is not found once none does
([contract §5.9](contract.md#59-artwork)).

## Tables

| Area | Tables | Notes |
| --- | --- | --- |
| Library index | `libraries`, `tracks`, `track_segments`, `track_loudness`, `track_artists`, `albums`, `album_discs`, `artists`, `genres`, `track_genres` | `libraries` holds the roots an administrator configured, including removed ones (`removed_at`) that keep their songs until restored or purged; the other tables are rebuilt from files by the scanner. `track_segments` indexes the songs a track's sidecar `.cue` sheet marks inside its file; the sheet is the source of truth, and `tracks.segments_sig` tells the scanner which version it indexed. `track_loudness` (loudness, and where the sound starts, fades, and ends) is measured on demand rather than scanned, and is valid only for the file size and mtime it records |
| Library settings | `program_folders`, `libraries.program`, `artist_members`, `artist_aliases` | Folders a manager marked as holding program episodes (library-relative paths, never the root), deleted when their library is purged, libraries an administrator made program libraries, and the members a manager listed for each group and the other names merged into an artist, keyed by artist ids with the names kept so they outlive rescans and the artists' songs; not rebuilt by scans. `Track.program` and `Album.program` are computed from them in queries, never stored |
| Accounts | `users`, `sessions` | Passwords are stored encrypted (see below); `users.api_key_hash` and `sessions.token_hash` store SHA-256 hashes of the API key and session token. `sessions.device_name` is the name an app gave its device when it signed in, `''` for a web sign-in. Two-factor sign-in keeps the encrypted TOTP secret (`totp_secret_enc`, `''` when off), the time step of the last accepted code (`totp_last_step`, so each code works once), and the encrypted app password Subsonic clients use while it is on (`app_password_enc`) |
| Per-user state | `user_preferences`, `annotations`, `play_history`, `track_skips`, `play_reports`, `playlists`, `playlist_tracks`, `play_queues` (with the segment each entry plays), `bookmarks`, `bookmark_deletions` (when a bookmark was deleted, kept 180 days so that an older position arriving late does not bring it back), `scrobble_accounts`, `scrobble_queue`, `daily_mixes`, `weekly_mixes` | Cascade-deleted with the user. `annotations` also keeps when a star and a rating were last changed, so that an older change arriving late does not replace a newer one; `user_preferences` holds what the user wants left out of queues and recommendations, and has no row until they change it; `play_history` keeps a snapshot of each play's title, artist, album, ids, and duration so reports still show plays of purged tracks, and `origin`, who chose the song (the user, or a suggestion of Rainy; `''` unknown), how many seconds were heard, and `report_key`, which keeps a report sent twice from counting twice; `track_skips` the songs skipped early, which are no plays (kept 180 days, deleted with the track); `play_reports` the reported plays that did not count, so that a later report of the same play can still make them count (kept 180 days after the last report, deleted with the track); `scrobble_accounts` holds the encrypted Last.fm session key or ListenBrainz token, `scrobble_queue` the plays waiting to be sent, and `daily_mixes` the track ids of each local day's mix (kept 30 days), and `weekly_mixes` those of each local week's mix, keyed by its Monday (kept 12 weeks) |
| Server state | `settings`, `radio_stations`, `lx_sources` | Settings are key/value rows over `model.Settings` defaults, plus the Last.fm API key and encrypted shared secret (`lastfm.apiKey`, `lastfm.secretEnc`), the server's id (`server.id`), and the version of the search columns (`search.version`), which are not part of `model.Settings`; `lx_sources` holds imported lx-music source scripts, their priority, and what their last start reported |
| Management | `edit_log`, `trash` | The history of file changes and the restorable trash |
| Migrations | `schema_migrations` | One row per applied migration file |

## Derived Data

Album, artist, and genre rows are aggregates of their non-missing tracks.
`RefreshAlbums`, `RefreshArtists`, and `RefreshGenres` recompute names, counts,
durations, sizes, and cover references after every scan or file change, and
delete aggregates that no longer have tracks. Do not write aggregate columns
directly.

`tracks.date` keeps the raw DATE tag. An album's `release_date` is the most
common month- or day-precise date of its tracks after normalizing it to
`YYYY-MM` or `YYYY-MM-DD` (the earliest on a tie), and stays empty when there
is none or it falls outside the album's `year`. Album lists ordered by year
order the albums of a year by `release_date`, undated ones last, then by sort
name ([contract §5.4](contract.md#54-store-internalstore)).

`UpsertTracks` owns the derived track columns (`dir`, `filename`, `suffix`, the
joined `genre`, `search_text`, and `search_readings`) and the `track_genres` and
`track_artists` links; callers set the source fields only.

Tracks, albums, and artists each have two search columns. `search_text` holds
the normalized names and sort tags, and `search_readings` how their Chinese
characters and kana are read in Latin letters: every pinyin reading of a
character (乐 is both `le` and `yue`) and the common spellings of kana. A
search word matches a run of syllables, so no combination of readings is
written out. The rules have a version (`search.version` in `settings`); when
the server starts with other rules than the stored one, `RefreshSearch`
rewrites the columns of every row and leaves `updated_at`, which versions
cover-art IDs.

`track_artists` links a track to each artist of its ARTIST tag and of its
effective album artist, in tag order, so every value of a multi-valued tag is
its own artist. Artist aggregates, artist pages, artist filters, and
recommendations go through these links. `tracks.artist` and
`tracks.album_artist` keep the joined names for display, and `artist_id` and
`album_artist_id` hold the first artist of each.

A track's `album_artist` is the effective album artist and its `album_id` the
album it belongs to. The scanner settles both from the other tracks of the
album: tracks with the same MusicBrainz album ID form one album, and tracks
without ALBUMARTIST are grouped by album folder. `album_artist_tag` keeps the
raw tag so this can be redone when the album changes; the rules are in
[contract §5.8](contract.md#58-scanner). When grouping merges or splits
albums, `SetAlbumArtists` moves the album annotations of albums left without
tracks to the albums their tracks went to.

## Missing Tracks

A track whose file is no longer seen is marked `missing` instead of being
deleted, so a temporarily unavailable disk or share does not destroy user
state. Missing tracks are hidden from browsing and from playlists (playlist
entries keep their position and reappear if the file returns). Entries of
libraries or folders a listener may not read are hidden from that listener the same way. A manager can
purge them from the library doctor, except the songs of removed libraries.

Removing a library marks its tracks missing and keeps everything attached to
them. They come back with their IDs when the folder is added again (which
restores the library) or when the same files appear in another library; a
removed library whose songs all moved elsewhere is deleted. Only an
administrator's permanent delete of a removed library deletes its tracks and
their stars, ratings, play counts, and bookmarks, after an automatic database
snapshot. A stored daily or weekly mix with fewer than half of its songs still
playable is made again on the next request.

If a library root is missing, unreadable, or suddenly empty while the database
still holds tracks for it, the scanner aborts that library instead of marking
everything missing. Unreadable and suddenly empty folders inside a library
have their own guards; see [Reliability](../operations/reliability.md).

## Passwords and Keys

Subsonic token authentication sends `md5(password + salt)`, which requires the
server to know each plain password. Rainy therefore stores passwords encrypted
with AES-256-GCM using `<data>/secret.key`, not as one-way hashes. App
passwords are encrypted for the same reason, and TOTP secrets because the
server computes codes from them. Last.fm session keys, ListenBrainz tokens, and the Last.fm shared secret are encrypted
with the same key. API keys and session tokens are stored only as SHA-256
hashes. Protect the database and `secret.key` together; see [Database](../operations/database.md#backups).

## Related Docs

- [Migrations](../development/migrations.md)
- [Database operations](../operations/database.md)
- [ADR-0003: SQLite first](../decisions/ADR-0003-sqlite-first.md)
