# Library Management

Library management is what distinguishes Rainy from a read-only music server.
Managers can change tags, covers, lyrics, file names, and folder layout, upload
files, and delete them. Because these features write to the operator's own
music collection, they follow strict rules. The HTTP contract is in
[contract §7.6](contract.md#76-manage-requires-canmanage-or-admin);
user-facing behavior is in [Management](../user/management.md).

## Rules for Every File Operation

Every operation in `internal/manage`:

1. Resolves paths with `util.SafeJoin(root, rel)`, which rejects absolute
   paths, `..`, NUL bytes, and results outside the library root, and then
   checks the result with the link-aware `util.EnsureWithinRoot`, so a link
   inside a library cannot redirect a write outside it (see [Links](#links)).
2. Holds the scanner's library lock across the file change and the rescan, so a
   scheduled scan never sees a half-finished operation. HTTP handlers wait a
   bounded time for the lock and answer `409` when the library stays busy.
   Once it has the lock, an operation runs to its end even when the client
   disconnects, so the database cannot fall behind the disk.
3. Rescans the affected paths afterwards (old and new paths for renames), so
   the database follows the disk. Deleting, purging, and saving only a folder
   image update the index directly instead. A rescan that fails is logged and
   does not fail the operation: the files have changed, and the next scan
   catches up.
4. Writes an `edit_log` row describing what changed.
5. Publishes a `library` event so open browsers refresh.

Read-only mounts, and files the server has no permission to write, fail
gracefully with the `readonly` error and a helpful message instead of partial
writes.

Moving a file never overwrites another one. Between two file systems, such as
a library and a data directory on another volume, the file is copied with its
modification time and flushed to disk before the original is removed, and a
failed move leaves one copy. When the database cannot record a rename, a
deletion, or a restore, the files move back. Lyrics, cue sheets, and folder
images are written to a temporary file in the same folder and renamed into
place, so an interrupted write never leaves half a file.

## Links

A link inside a library is a symbolic link or, on Windows, a directory
junction or volume mount point. `util.EnsureWithinRoot` resolves every kind
(Go's `filepath.EvalSymlinks` does not resolve junctions) and refuses a path
that resolves outside the library root, or that passes through a dangling
link or one it cannot resolve. A Windows volume mount point resolves to its
volume, so it always leads outside the root. Streaming, downloads, artwork, lyrics, and every management operation
check it, so a link that stays inside the root works like a folder or file at
the link's path (except a `.lrc` file that is a link itself, see
[contract §5.10](contract.md#510-transcode--lyrics)), and a link that leaves the root makes its files unavailable.

The scanner applies the same rule, so that every track it indexes can also be
played and edited:

- A link that resolves outside the root is not followed: nothing behind it is
  indexed, and the scanner logs a `scanner:` warning naming the link and its
  target. Cover images and cue sheets linked from outside the root are
  ignored the same way.
- Tracks already indexed behind such a link (a folder replaced by a link, or a
  library indexed by an older Rainy) are left unchanged, like the tracks of an
  unreadable folder. They keep their IDs, stars, ratings, play counts, and
  playlist entries and are never marked missing or purged as a side effect;
  they cannot be played while the link leads outside the library. A targeted
  rescan of such a file leaves its row unchanged too.
- A dangling link, or one whose target is offline, is treated like an
  unreadable folder as well.
- A link back to a folder already walked (a loop) is walked once.

Leaving those tracks unchanged, rather than marking them missing, keeps user
data safe when a link is temporary or misconfigured. To use music stored
outside the library, add its folder as its own library, or on Linux mount it
inside the library folder: a Linux mount point, such as a Docker bind mount,
is a directory, not a link. To keep the IDs of tracks indexed behind a link, move the files
into the library at the same paths, or add the link's target as a library and
then delete the link: the tracks that go missing take over their files in the
new library through cross-library reconciliation
([contract §5.8](contract.md#58-scanner)).

The web app asks for confirmation in two stages before most of these operations
(see [Management](../user/management.md)). These confirmations are a web
interaction contract; direct API clients still use manager authorization and the
usual filesystem guards.

## Tags

Tags are read and written through TagLib compiled to WebAssembly
(`go.senan.xyz/taglib`), using upper-case TagLib property names such as
`TITLE`, `ALBUMARTIST`, and `TRACKNUMBER`. A tag edit replaces only the listed
keys; an empty list deletes a key, and other tags are untouched. The web
editor sends per-track differences only, so a batch edit never overwrites a
field the user did not change.

When TagLib cannot parse a file, reading falls back to ffprobe/ffmpeg. Writing
such a file still requires TagLib and reports a per-track error.

The TagLib WASM build tolerates invalid UTF-8 in a WAV's legacy LIST/INFO
container, so such files are read through TagLib, which keeps their correctly
declared ID3 tags, audio properties, and embedded covers instead of falling
back to ffprobe, which can let undecodable INFO fields replace good ID3 fields.
Reading never modifies files, and a full scan re-reads the tags of every file.

Managers can explicitly rebuild tags for selected tracks. Rainy first reads the
existing tags, copies the file in its library folder, writes tags to the copy
through TagLib, verifies it, and then replaces the original. If the old tags
cannot be read or contain replacement characters from lossy decoding, readable
indexed fields provide a fallback. A lossy field without a usable fallback causes
that file to fail without replacing the original; lossy indexed values are never
written as fallbacks. WAV INFO remains an active tag container saved normally by
TagLib alongside ID3, and is never converted to JUNK during rebuilding. TagLib may
normalize rewritten INFO text to UTF-8, so rebuilding preserves tags rather than
their original serialized bytes. The operation is logged and rescanned.

## Online Lookup

With the administrator setting `onlineMetadata` on (it is off by default),
the tag editor can search NetEase Cloud Music, QQ Music, Kugou, Kuwo, and the
iTunes Search API through `internal/metasearch`. It never writes files: a
chosen result fills the editor's draft (fields, cover, lyrics), and saving
goes through the normal tag, cover, and lyrics endpoints with their lock, edit
log, and rescan. The full list of outbound requests is in
[Runtime topology](index.md#runtime-topology).
Covers are proxied only from the providers' image hosts, so the browser does
not contact them and the proxy cannot reach other addresses. The same setting
lets the artist members dialog ask MusicBrainz for a group's members; the
suggestions only fill the dialog, and saving goes through the members
endpoint. See
[contract §5.13](contract.md#513-metasearch).

## Downloads from Links

With the administrator setting `ytdlpEnabled` on (off by default), managers can
paste a YouTube, bilibili, or SoundCloud link in Add → Links. The
server runs [yt-dlp](https://github.com/yt-dlp/yt-dlp) through `internal/ytdlp` with a fixed
argument list in a work directory under `<data>/tmp`: configuration files,
plugins, and the generic extractor are disabled, and only links to the
supported hosts are accepted, so yt-dlp cannot be pointed at other servers.
Rainy then writes the title, artist, album, date, source link, and a square
cover cropped from the thumbnail through TagLib, and imports the files exactly
like an upload (see [Uploads](#uploads)): library lock, rescan, a `download`
edit-log row per file, and a library event. Existing files are never
overwritten.

Administrators install and update yt-dlp from the settings of **Add → Links**
(the gear in its header):
Rainy downloads the official release from GitHub into `<data>/ytdlp`, verifies
it against the release checksums, and checks that it runs before replacing the
old binary. An operator can instead point `RAINY_YTDLP_PATH` at a binary they
manage themselves, which Rainy then never updates. yt-dlp needs ffmpeg to
extract audio. Optional sign-in cookies are filtered to the site's own domain
and stored encrypted with `secret.key`; no endpoint returns them. See
[contract §5.14](contract.md#514-ytdlp).

## Online Music

With the administrator setting `lxSourcesEnabled` on (off by default),
managers can search the five catalogues lx-music knows (Kuwo, Kugou, QQ Music,
NetEase Cloud Music, and Migu) in **Add → Online** and download songs into
a library through `internal/lxmusic`. Rainy ships no way to obtain audio
itself: the download link comes from an lx-music *custom source* script that
an administrator imports in the settings of **Add → Online**. Scripts run on the
server in a goja interpreter with only the lx-music script API; their network
access is limited to public internet addresses, and every call has a time
limit. With several sources, Rainy tries the enabled ones in priority order
until one delivers a file that is really audio (or uses one fixed source,
when the administrator chooses that); like lx-music, it asks a source for a
new link once when the first one has expired (HTTP 401, 403 or 410, or a
host that does not resolve).

A downloaded file gets the catalogue's title, artists, album, lyrics (with a
paired translation), and cover written through TagLib, and is then imported
like an upload: library lock, rescan, a `download` edit-log row naming the
song's catalogue page, the quality, and the source, and a library event.
Existing files are never overwritten. See
[contract §5.15](contract.md#515-lxmusic).

## Review Before Importing

A link or online download started with `review` (the administrator setting
`reviewDownloads`, on by default, decides when the request does not say) is
prepared the same way but not imported: each file moves into
`<data>/staging/<id>/` next to an `item.json` manifest holding its destination
and edit-log details, and the job finishes with the item ids. Managers see
these items in **Add → Review**, with the tags read from the file, the
path an import would use now, and possible duplicates: a file already at that
path, tracks an earlier download from the same source imported (from the edit
log), and tracks with the Library Doctor's duplicate key (artist, title, and a
duration within 2 seconds). Correcting tags writes them into the staged file
through TagLib; the library, folder, and `organize` flag can change too.
Importing places the items exactly like an upload, grouped by destination:
library lock, rescan, a `download` edit-log row marked `reviewed`, and a
library event. When the target exists, `keep` (the default) adds ` (n)` and
`skip` leaves the item staged; library files are never overwritten. Staged
items survive restarts and use data-directory space until they are imported
or discarded; a half-written item is removed at startup.

## Encoding Repair

Many older Chinese and Japanese files store GBK, Big5, or Shift-JIS text in tags
that claim to be Latin-1. With `fixEncodingOnScan` enabled (the default), the
scanner repairs this text when reading, without modifying files. The doctor's
encoding tool previews the same repair per field and, on confirmation, writes
the corrected text back as UTF-8. Detection is deliberately conservative so
legitimate Western text is left alone.

## Rename and Organize

Rename patterns use tokens such as `{albumartist}`, `{album}`, `{track:2}`, and
`{title}`, with `/` for directories and `[...]` for optional segments. Rainy
always previews a batch first, marking each item `ok`, `unchanged`,
`conflict`, or `invalid`. Illegal characters are replaced, sidecar `.lrc` and `.cue` files
move with their track, and folders left empty (or holding only NAS junk files
such as `@eaDir` or `.DS_Store`) are removed, never the library root.

## Trash

Deleting a track moves the file (with its `.lrc` and `.cue` sidecars) to
`<data>/trash/<libraryId>/<original path>`, adding ` (n)` when that name is
taken, even with another extension, so that each trashed file has its own
sidecars. It records a trash entry and marks the track missing. A sidecar that
cannot be moved stays in the library, and that is logged. The entry keeps the
original path. A new file at that path is indexed independently of the track
in the trash. Replaced folder covers go to the trash as well; restoring one
updates the covers of the albums in its folder.

Restoring checks all destinations, including any trashed lyrics and cue sheet,
before moving files. A conflict keeps the entry and its files in the trash,
and so does a move that fails: files already moved go back. Entries of a
removed library can be restored once the library is active again.
The original audio path must be free in the index or belong to the track
being restored, including when the entry has no track ID. A successful
restore rescans the file and returns the track with its ID, favorites and
playlist entries. The track stays missing until a scan reads the restored
file, so if that rescan fails, the next quick scan indexes it and its album.
If multiple trash entries share the same ID, the first
successful restore claims the missing track's identity. The other entries
stay in the trash and are indexed independently when restored. Permanently
deleting a missing track's last trash entry also removes its indexed record
and annotations. An entry whose file cannot be deleted stays in the trash.
Because the trash lives in the data directory, deleted music keeps using space
there until the trash is emptied.

## Uploads

Uploads are staged in `<data>/tmp` and then moved into the chosen library
folder. Each file is capped at 2 GiB and one request at 32 GiB.

Uploads, link downloads, and online music are all placed the same way. The
administrator setting `organizeByTags` (on by default) decides whether files
are organized by tags with the server's rename pattern or keep their uploaded
folder structure and names; a request's optional `organize` flag overrides
it, and a download job keeps the value it started with. Managers, who cannot
read server settings, see the current placement and pattern through
`GET /api/manage/placement`, shown in the destination chips that the Upload, Links, and
Online pages under **Add** share. They choose the target library
from `GET /api/manage/libraries` (the active libraries, without host paths);
until an administrator adds one, nothing can be added. Imported tracks without an
artist or album tag are reported back so the web app can offer the tag
editor.

## Library Doctor

The doctor finds tracks with missing tags, albums without covers, likely
duplicates, songs repeated within an album, missing files, and encoding
problems, and links each issue to the tool that fixes it. It checks only when
a manager asks and keeps the last result per library scope in memory until a
restart; opening the doctor reads that result. Listing a page checks its
issues again and drops the fixed ones, so lists and counts shrink as problems
are fixed, while problems that appear later wait for the next check. The
encoding check reads raw tags only of files whose size or modification time
changed since it last read them. Likely duplicates
share a normalized artist and title and a duration within two seconds,
anywhere in the library. Repeated songs are tracks of one album that share a
normalized title and a duration within two seconds, or a disc and track
number, whatever their artists; this catches two copies of a release merged
into one album under different artist spellings. A set the duplicates check
already reports in full is not listed again. Missing files leave out trashed tracks and the songs of
removed libraries, which wait for their folder or another library to bring
them back. A missing file whose track someone starred, rated, played,
bookmarked, or put in a playlist is marked as having listening data (a flag,
never whose data).

**Relink** fixes a missing file the scanner could not match, for example a
song re-encoded or retagged elsewhere: a manager picks a live track with the
same title and a duration within two seconds, on the same album or else by the
same artist. The missing track keeps its ID and takes over that track's file;
the two tracks' stars, ratings, play counts, bookmarks, playlist entries, and
history are merged, and the other track's row goes away
([contract §7.6](contract.md#76-manage-requires-canmanage-or-admin)). No file
changes; the change is logged as `relink`.

## Removed Libraries

Removing a library under **Admin → Libraries** never touches files and never
deletes user data: the library row stays with `removed_at` set, and its tracks
become missing tracks that keep their stars, ratings, play counts, bookmarks,
playlist entries, play history, program folders, and the users' grants. Scans
skip removed libraries.

- Adding the folder of a removed library again, or **Restore**, makes it
  active with the same ID and scans it; its songs come back at their paths.
- A song whose file appears in another library takes its old ID back on the
  next scan (cross-library reconciliation,
  [contract §5.8](contract.md#58-scanner)). A removed library whose songs all
  moved is deleted.
- **Delete permanently** deletes a removed library and its songs' user data.
  It first snapshots the database as `auto-pre-purge-<UTC time>` under
  `<data>/backups` (the newest three are kept) and deletes nothing when the
  snapshot fails.

## Related Docs

- [Backend](backend.md)
- [Secure development](../development/security.md)
- [Management guide](../user/management.md)
