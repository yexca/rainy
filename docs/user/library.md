# Library

Rainy organizes music by **tags**, not by folders. Clean tags give the best
browsing experience; the folder layout mainly helps Rainy find covers, artist
images, and lyrics files.

## Recommended Layout

Use one folder per album artist and one folder per album:

```text
/data
├── .artists/
│   └── Example Member.jpg          image of an artist without a folder (optional)
├── Example Artist/
│   ├── artist.jpg                  artist image, one level above album folders
│   └── 2003 - Example Album/
│       ├── cover.jpg               album cover
│       ├── disc.jpg                picture of the disc (optional)
│       ├── 01 First Song.flac
│       ├── 01 First Song.lrc       synced lyrics with the same name
│       └── 02 Second Song.flac
└── Various Artists/
    └── Example Compilation/
        ├── CD1/ ...
        └── CD2/ ...
```

The default rename pattern, `{albumartist}/{album}/[{disc}-]{track:2} {title}`,
produces this layout automatically; see
[Management](management.md#rename-and-organize).

## Tags That Matter

- **ALBUMARTIST** keeps an album together. Without it, Rainy looks at the
  other songs with the same album name in the folder (per-disc folders such as
  `CD1` count as one): when they have different artists, the album is filed
  under the artist every song starts with, such as the main artist of an album
  with guests, else under `Various Artists`. Songs in one folder that share an
  album name but also a disc and track number with different artists stay
  separate albums. For compilations, set `COMPILATION=1` (iTunes' compilation
  flag counts too); a compilation without ALBUMARTIST is filed under
  `Various Artists`. Set ALBUMARTIST when you want to choose the album artist
  yourself. An artist's page shows the albums filed under the artist in
  **Discography**, which opens on **Albums**; **Group albums** has the
  albums of the [groups](management.md#group-members) the artist is a member
  of, **Appears on** other artists' albums with the artist's songs, and
  **Compilations** the compilations they are on.
- **ARTIST** and **ALBUMARTIST** can hold several values, as taggers such as
  MusicBrainz Picard or foobar2000 write them. Each value is its own artist:
  a song tagged `Artist A` and `Artist B` is listed on both artists' pages,
  and when the album artist is someone else, such as a circle, the album
  appears under **Appears on** on each of them. The song shows the names
  joined, as in `Artist A / Artist B`, each linking to its artist. One value
  that names several artists is split too, at the **Artist separators**
  (under **Splitting rules** in **Maintenance → Groups**): by default `/`,
  `、`, `;`, `；`, `&`, `feat.` and `ft.`, so `Artist A、Artist B`,
  `Artist A/Artist B` and `Artist A feat. Artist B` each give two artists.
  `feat.` and `ft.` split only as words, and a bracket left open is dropped,
  so `Artist A (feat. Artist B)` gives the same two. A name that contains a
  separator, such as a group called `Example & Band` or `Up/Down`, stays one
  artist when it is listed in **Names kept whole**: `Artist A & Example & Band`
  then gives `Artist A` and `Example & Band`. Clear the separators to split
  only tags with several values. A change reaches the library with a full scan
  (see [What Gets Scanned](#what-gets-scanned)).
- **MUSICBRAINZ_ALBUMID**, written by taggers such as MusicBrainz Picard,
  keeps a release together wherever its songs are, even when their album
  artist tags are missing or differ; the album is filed under the album
  artist most of its songs name. Two releases with the same name, such as an
  original and a deluxe edition, stay separate albums. Rainy reads this tag
  from the files and does not contact MusicBrainz.
- **DISCNUMBER** (for example `1/2`) and **TRACKNUMBER** (for example `3/12`)
  order multi-disc albums.
- **DATE** or **YEAR** provide the year; **ORIGINALDATE** is also read. A
  full DATE such as `2023-05-04`, `2023.05.04`, `2023/5/4`, `20230504`, or
  `2023年5月4日` (or a month, such as `2023-05`) is also the album's release
  date: the date most of its songs carry, the earliest on a tie, as long as
  it falls in the album's year. Albums of the same year are listed by release
  date, with undated albums after the dated ones, so an artist's page shows
  the releases of one year in order. The album page shows the release date
  below the songs.
- When most songs of an album carry their own day, such as uploads collected
  into one album per year, a **Layout** menu above the songs, beside their
  count and length, offers **Album** and **Timeline**. **Timeline** lists and
  plays the songs by date, with undated songs last, shows each song's month
  and day instead of its number, groups the songs by year when they span
  several, and gives the first and last dates below them. Albums open as
  **Album** until you pick **Timeline**; the browser remembers the choice for
  each album.
- **GENRE** can hold several genres, such as `Pop; Rock`. The separators
  (default `;`, `/`, and `,`) are configurable in **Admin → Settings**.
  Genres also decide the **Similar artists** at the end of an artist's page:
  artists in your library that share genres with this one, where a rare genre
  counts more than a common one. Nothing is looked up online.
- **Sort tags** (`ARTISTSORT`, `ALBUMSORT`, `ALBUMARTISTSORT`, `TITLESORT`)
  and MusicBrainz IDs are used when present. Search finds names by their sort
  tags too.
- **ReplayGain** tags set the loudness for
  [volume normalization](playback.md#playback-settings); the server measures
  songs without them.

When a tag is missing, Rainy falls back to the file name for the title,
`[Unknown Album]`, and `[Unknown Artist]`.

Artist names are indexed by initial letter. Chinese names use the pinyin
initial (for example, a name starting with 周 is listed under Z), and leading
articles such as "The" and "La" are ignored when sorting; the list is
**Ignored articles** in **Admin → Settings**.

### Pinyin and Romaji

Search, the text filters of the lists, and Subsonic apps find Chinese and
Japanese names typed in Latin letters:

- **Chinese characters** by their pinyin without tones, with every reading of
  a character: 音乐 is found by `yinyue` and `yinle`. Type `v` or `u` for ü.
- **Hiragana and katakana** by romaji: すし is found by `sushi` and `susi`,
  とうきょう by `tokyo` and `toukyou`.
- **Kanji in Japanese names** by their pinyin only. Give such a name a sort
  tag in Latin letters or kana, such as `ARTISTSORT`, to find it by its
  Japanese reading.

The last syllable can be incomplete, so names show up while you type. Search
lists names that contain the typed letters themselves first.

## Covers and Lyrics

- **Album covers** come from the folder image first (`cover.*`, `folder.*`,
  `front.*`, `album.*`, `albumart*.*` in JPEG, PNG, or WebP), then from the
  embedded picture. For multi-disc albums, a cover one level above disc
  folders such as `CD1`, `Disc 2`, or `Vinyl 1` is found too. The file-name
  patterns are **Cover image files** in **Admin → Settings**, tried in the
  order of their chips (drag a chip to change it). An album
  without either uses its disc art as the cover, round on the album page.
- **Disc art**, a photo or scan of a disc's printed face, is an image named
  `disc`, `disk`, or `cd` in the album folder or a disc folder. A number
  picks the disc (`disc2.jpg`, `CD 2.png`); without one, the image belongs to
  the disc in its folder (`CD2/disc.jpg`), or to the first disc when it sits
  in the album folder. On the album page the first disc slides out from
  behind the cover, and multi-disc albums show each disc next to its songs.
  While a song from the album plays, its disc takes that place and spins, and
  its picture next to the songs spins too; pausing stops them where they are.
  An album whose cover is its disc spins its cover. Album downloads include
  disc art.
- **Artist images** come first from the `.artists` folder at the top of a
  library: an image named after an artist, such as
  `.artists/Example Member.jpg`, belongs to that artist wherever its songs
  are, which suits group members and guests without a folder of their own.
  Names match regardless of case, accents, full-width letters, punctuation,
  and a leading ignored article such as "The"; write a character a file name
  cannot hold, such as the `/` in `Day/Night`, as a space or `_`. Changes in
  `.artists` take effect at the next library scan. Otherwise an artist image
  is an `artist.*` file in the folder above the album folder, else in the
  album folder itself. Such an image belongs only to the artist the folder is
  for: the album artist whose name matches the folder name in the same way,
  or else the one album artist of most of the albums there. A group's album
  or a collaboration kept in an artist's folder does not take that artist's
  picture. An artist without an image shows the cover of its most recent
  album that has no other album artist; an artist that only has
  collaborations or appears only as a member or guest shows a placeholder.
- **Lyrics** come from a `.lrc` file with the same name as the audio file
  (UTF-8, UTF-16, GBK, Big5, or Shift-JIS; a symbolic link is ignored) and
  from the embedded `LYRICS` or `UNSYNCEDLYRICS` tag. When both exist, **Lyrics priority** in
  **Admin → Settings** decides which plays first (the `.lrc` file by default).
- **Songs inside a file**, such as the songs of a recorded live stream or the
  tracks of a CD kept as one file, come from a `.cue` sheet with the same name
  as the audio file that describes that one file; see
  [Playback](playback.md#songs-inside-a-file).

## Supported Formats

MP3, FLAC, AAC/M4A/M4B/ALAC, Ogg Vorbis, Opus, WAV, AIFF, APE, WavPack,
Musepack, TTA, WMA, Speex, and DSD (DSF/DFF). Other files are not indexed.
`.mp4` files are treated as videos and skipped; rename an audio-only `.mp4` to
`.m4a` to index it.
Formats that browsers cannot play are transcoded automatically when ffmpeg is
available.

## What Gets Scanned

Rainy scans a library when you add it and when you start a scan manually.
Music uploaded, downloaded, or edited through Rainy appears without a scan.
Two settings on **Admin → Libraries**, both off by default, add scans for
music changed outside Rainy:

- **Automatic scan** runs a quick scan of every library on an interval.
- **Scan when the server starts** runs a quick scan of every library each time
  the server starts.

- A **quick scan** reads only new files and files whose size or modification
  time changed.
- A **full scan** re-reads every file. Use it after changing settings that
  affect how tags are read, such as genre or artist separators, ignored
  articles, or encoding repair: saving one of them offers a **Full scan**
  button right beside it.

Start either one under **Admin → Libraries**, or rescan a single folder from
**Tracks → Folders**.

When a scan cannot read some files, the scan panel counts them under
**Errors**; **Error details** lists up to 50 of them with their path in the
library and the reason, such as an unsupported format or a corrupt file, a file
Rainy has no permission to read, or a whole library that was skipped. The
server log records every error with its full message.

A file whose extension does not match its content, such as a FLAC file named
`.mp3` or an M4A file named `.aac`, is listed with the extension it needs.
Rename it and scan again: Rainy and players choose how to read and play a file
by its extension.

Rainy skips:

- Hidden files and folders (names starting with `.`, such as `.@__thumb`).
- NAS and OS system folders: `@eaDir`, `#recycle`, `#snapshot`, `@Recycle`,
  `$RECYCLE.BIN`, `lost+found`, and `System Volume Information`.
- Any folder that contains a file named `.rainyignore`, including all of its
  subfolders. Create an empty file with that name to exclude a folder.

### Moved and Removed Files

When you move or rename files outside Rainy, the next scan recognizes a moved
file by its size, duration, and title, and keeps its favorites, ratings, play
counts, and playlist entries. Files that disappear are marked missing and
hidden; they return automatically if the files come back. Remove them under
**Missing files** in **Maintenance → Doctor** once they are gone for good.

If a whole library suddenly looks empty or unreadable (for example, an
unmounted disk or share), Rainy skips that library and logs a warning instead
of marking everything missing. The same applies inside a library to a folder
or link that cannot be read and to a folder that held 20 or more songs and is
now completely empty: its songs stay as they are until it comes back. To remove
such songs for good, delete the folder itself.

## Fixing Garbled Tags

Many older Chinese and Japanese MP3 files store GBK (Simplified Chinese), Big5
(Traditional Chinese), or Shift-JIS (Japanese) text in ID3 tags that claim to be
Latin-1. Most players then show garbage such as `ÖÜ½ÜÂ×`.

Rainy handles this in two steps:

1. **Repair when reading (on by default).** The scanner detects this mojibake
   and stores the corrected text in the database. Your files are not modified.
   The switch is **Repair garbled tags when reading** in **Admin → Settings**.
2. **Fix the files permanently.** Open the **Encoding** check in
   **Maintenance → Doctor** (or select tracks in **Tracks** and
   choose **Fix encoding**), review the old and new value of every field, and
   confirm. Rainy rewrites the tags as UTF-8, so every other player and
   Subsonic client shows them correctly too. This requires a writable music
   folder.

Detection is conservative: text changes only when the decoded result is
plausible Chinese or Japanese, so normal Western tags such as `Exémplé` are left
alone.

## Editing Playlists

On your own playlist, **Edit order** lets you drag songs into place and take
them out, and a song's **… → Remove from playlist** removes that one. **Edit
details** changes the name, description, and visibility, and saves only what
you changed.

When the playlist was changed on another device or in another tab since the
page loaded, a new order or a removal is not saved. The page then shows the
latest songs, so you can make the change again.

## Playlist Files

Choose **Import playlist** on the Playlists page and select a UTF-8
`.m3u` or `.m3u8` file. Preview the matches, name the playlist, and choose
**Create playlist**. It is private and contains only the matched songs in
their original order, including repeated songs. No music files are changed.

Paths must be relative to a music library. If the playlist lives inside a
subfolder and its entries are relative to that folder, enter the folder in
**Playlist folder**. Paths from the library root use an empty folder.
Windows path separators are accepted; absolute paths and URLs are not.
Matching uses exact paths, including letter case.

The preview identifies missing files, unsupported paths, and paths that match
more than one library. Choose a library to resolve ambiguous paths and
preview again. Unmatched entries are skipped only after you acknowledge
them. Files are limited to 512 KiB and 10,000 entries.

The playlist's **… → Export M3U8** action downloads a list of its playable
songs, including their library-relative paths. It contains no audio or
credentials. Keep it relative to the library root when using another player.
Rainy adds an optional track-id comment so imports into the same instance can
distinguish identical paths in different libraries; imports elsewhere fall
back to paths. Other players ignore this comment.

## Related Docs

- [Management](management.md)
- [Configuration: server settings](../operations/configuration.md#server-settings)
- [Troubleshooting](../operations/troubleshooting.md)
