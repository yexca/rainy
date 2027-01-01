# Unreleased

> [!IMPORTANT]
> This release adds eight database migrations (`0023_play_origin_and_skips`,
> `0024_search_readings`, `0025_track_sound_span`, `0026_play_reports`,
> `0027_bookmark_deletions`, `0028_session_device`, `0029_user_preferences`, and
> `0030_annotation_changes`). Back up the application-state directory
> (`/config`) before upgrading. Everyone stays signed in. The first start also
> prepares your library for pinyin and romaji search, which takes a few seconds
> for a large library. Earlier plays are kept, but they don't say whether you or
> Rainy chose the song: they count in full for your favorite artists and genres,
> and those from the web app don't count for songs that go together. They don't
> say how long you listened, either.
>
> The web app reads its live updates from `/api/v1/events` instead of
> `/api/events`. An nginx or Synology configuration keeps working as it is. If
> another reverse proxy has a rule against buffering `/api/events`, add
> `/api/v1/events` to it, or scan progress may stand still. See
> [Reverse Proxy](../operations/reverse-proxy.md).

Changes through v0.4.5 are summarized in [v0.4.5](v0.4.5.md).

<details>
<summary><strong>Playback And The Web Player</strong></summary>

- Infinite mode follows the songs you listened to: a song you skip within 30
  seconds, or a suggestion you haven't listened to yet, doesn't bring more
  like it.
- The Daily Mix changes more from day to day: songs it offered in the last
  four days come back late, even if you didn't play them.
- Similar artists fit better: sharing a rare genre counts more than sharing
  one that most of your library has, and an artist doesn't come first just for
  having many songs. This changes infinite mode, the mixes, and the similar
  artists and songs that Subsonic apps show.
- **Play similar songs** in a song's "…" menu plays the song and keeps adding
  songs like it. See
  [Play Similar Songs](../user/playback.md#play-similar-songs).
- Songs follow each other without the short pause between them, also when they
  are parts of one file. **Preload next song** in **Settings → Playback** is
  called **Gapless playback**; your choice is kept. See
  [Gapless Playback](../user/playback.md#gapless-playback).
- **Smart crossfade** in **Settings → Playback** starts the next song as the
  current one fades out and skips the silence between songs. A song that stops
  at once is never talked over, and consecutive songs of an album play
  unchanged. It is off by default and not available on iPhone and iPad. Songs
  whose loudness is already measured are measured once more when they are
  first played or next in the queue with it on; volume normalization keeps
  using the loudness it has. See
  [Smart crossfade](../user/playback.md#smart-crossfade).
- An artist's page ends with **Similar artists** from your library. They and
  the similar artists in Subsonic apps leave out "Various Artists" and songs
  without an artist.
- Lyrics that time each word light up word by word in the player, and Subsonic
  apps that support version 2 of the `songLyrics` extension get the word times.
  Times in square brackets between the words no longer show up in the text. See
  [Lyrics](../user/playback.md#lyrics).
- The lyrics of a song that is part of a larger file don't show the last line of
  the song before it as the translation of the first line. The same could
  happen with lyrics that have an `[offset:]`.
- Rainy remembers the songs you skip early in the web app and suggests them
  a little less until you play them through. Skips are stored on the server
  for 180 days and are not plays: your report, play counts, and scrobbles
  don't change. See
  [Skipped songs](../user/listening.md#skipped-songs).
- Plays in the web app are reported when a song ends, when you go to another
  one, or when you leave the page, instead of halfway through the song. Play
  counts, the history, and Last.fm and ListenBrainz change then. See
  [What Counts as a Play](../user/listening.md#what-counts-as-a-play).
- A play is no longer lost when the server can't be reached or the browser
  closes unexpectedly: the web app keeps it and sends it later, with the time
  you listened. A play that is sent twice counts once.
- Infinite mode and **Play similar songs** add a full set of songs when **Skip
  long songs** or **Skip instrumental versions** is on. They used to add fewer
  when some of the songs were left out.
- Your Daily Mix, Weekly Mix, and the songs picked for you on the home page
  leave out long songs and instrumental versions, like the queue does.
  **Skip long songs** and **Skip instrumental versions** in **Settings →
  Playback** turn this off. See
  [Songs left out](../user/listening.md#songs-left-out).
- **Skip long songs** and **Skip instrumental versions** are saved in your
  account and hold on all your devices. What you had changed in a browser is
  kept; when browsers differ, the first one you open after the update decides.
- Mixes and suggestions weigh what you like and dislike about an artist
  together: starred and rated songs, plays, skips, and the star or rating you
  gave the artist. **Try new** no longer drops an artist you like because of
  one low rating. See
  [Artists you like and dislike](../user/listening.md#artists-you-like-and-dislike).
- Infinite mode also plays songs you often listen to around the same time as
  the current ones or keep in a playlist with them. It learns from the songs
  you choose, not from its own suggestions, and only from your own plays and
  the playlists you can see.
- Recommendations follow the songs you choose more than the ones Rainy
  suggested to you.
- The **Listening** report moves on by itself when a day passes or your
  device's time zone changes while it is open. **Plays per day** counts
  calendar days, which can lower it a little for **All time** and raise it for
  periods in which the clocks go back.
- The listening report's chart no longer ends early in time zones where the
  clocks change at midnight, such as in Chile and Cuba.
- The **About** page is laid out like an album: the version and links on top,
  the versions and the AI models that helped build them as the track list, and
  short credits. **Report a problem** opens the issue tracker on GitHub.
- A program played or queued from its card or menu follows the order of its
  page. It used to follow the track numbers even when the page lists the
  episodes by date. See [Programs](../user/playback.md#programs).
- A tab left open or offline no longer replaces the queue or the place in a
  program that you reached later on another device. See
  [Queue](../user/playback.md#queue).
- Removing or reordering songs on a playlist page that is out of date no
  longer touches songs that were added or moved elsewhere: nothing is saved,
  and the page shows the latest list. Editing a playlist's details saves only
  what you changed. See
  [Editing Playlists](../user/library.md#editing-playlists).
- The keyboard focus stays inside an open dialog, side panel, or bottom sheet,
  and is back on the button or menu that opened it after it closes. It used to
  move to the page behind or get lost.

</details>

<details>
<summary><strong>Library Browsing And Search</strong></summary>

- Search, the text filters of the lists, and Subsonic apps find Chinese names
  by pinyin, with every reading of a character, and kana by romaji. Names with
  the typed letters themselves come first. See
  [Pinyin and romaji](../user/library.md#pinyin-and-romaji).
- Songs, albums, and artists are also found by their sort tags, which often
  spell Japanese names in Latin letters.
- FLAC in an Ogg file is labelled `FLAC` with its bit depth and sample rate,
  like any other FLAC file. It used to be labelled `OGG`. WMA Lossless files
  also show both instead of a bitrate.
- FLAC, Opus, AC-3, and E-AC-3 in an `.m4a` or `.mp4` file are labelled as what
  they are instead of `MP4`, and only FLAC counts as lossless. The next scan
  corrects songs that are already in the library.

</details>

<details>
<summary><strong>Library Management</strong></summary>

- **Preview & fix all** in **Maintenance → Doctor → Encoding** fixes every
  track with garbled tags. It used to say that there was nothing to fix. See
  [Fixing Garbled Tags](../user/library.md#fixing-garbled-tags).
- The tag editor reads `.lrc` files in Big5, Shift-JIS, and UTF-16 correctly.
  It used to show garbled text, and saving an edit replaced the lyrics with
  it. See [Lyrics](../user/management.md#lyrics).
- A `.lrc` file that is a symbolic link no longer marks a song as having
  lyrics that then can't be shown. Such files are also left out of album
  downloads. The next scan corrects songs that are already marked.
- The examples below the rename pattern in **Admin → Settings** and the artist
  splitting rules in **Maintenance → Groups** come from the server, so they show
  what a rename or a scan really does.

</details>

<details>
<summary><strong>Subsonic Clients</strong></summary>

- Apps that send your username in another case than your account has, such as
  `Alice` for `alice`, can list your playlists.
- A play that an app sends again with the same time, for example after a lost
  connection, counts once in play counts, the history, and Last.fm and
  ListenBrainz.
- Musepack files are converted also for an app that sets a bitrate limit they
  are within. Such an app used to get the original, which few can play.

</details>

<details>
<summary><strong>Users And Access</strong></summary>

- **Settings → Account** lists your **Signed-in devices** with the address and
  time of the sign-in and the last use. You can log out one of them, for
  example a lost phone, or all others at once. See
  [Getting started](../user/getting-started.md#4-add-people).
- Apps for Rainy's own API can sign in and get a session of their own, which
  shows up in that list under the name of the device.
- A request to Rainy's own API that sends an `Authorization: Bearer` token uses
  only that token. It used to be ignored when the browser was signed in. A
  reverse proxy must not add such a header; HTTP Basic is fine. See
  [Deployment security](../operations/security.md#sessions-and-rate-limiting).
- When too many attempts lock the sign-in, a password change, or two-factor
  sign-in, the server says how long to wait (`Retry-After`).

</details>

<details>
<summary><strong>API For Rainy Apps</strong></summary>

- `/api/v1` is a stable API for Rainy's apps: what it offers stays, and
  `apiRevision` in `GET /api/v1/auth/status` tells what a server can do. See
  [Compatibility](../architecture/native-api.md#compatibility).
- `serverId` in the same response is the same at every address of a server, so
  an app can tell that a home and a public address lead to the same one.
- The answers of every endpoint come as
  [samples](../architecture/native-api.md#samples) for the tests of apps.
- It refuses values that it doesn't understand instead of ignoring them, and
  asks for `ageMs` and `ifVersion` with changes to the queue, bookmarks,
  favorites, ratings, and the songs of a playlist, so that no device overwrites
  a later change. A request that lacks a field is refused too, so it never
  empties a list or takes a star away by mistake.
- The same paths without `/v1` keep working as before for pages and installed
  web apps that are still open during the update. A later version removes
  them. Scripts should use `/api/v1`, and see
  [what differs](../architecture/contract.md#710-api-without-a-version).
- On a server without ffmpeg, the web app plays the original file when a
  streaming quality limit is set. It used to ask for a converted one, get the
  original anyway, and lose the place when seeking.

</details>
