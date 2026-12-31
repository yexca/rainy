# Management

Library managers and administrators can change the music library from the
**Manage** section, which has four entries in the sidebar: **Tracks**,
**Add**, **Maintenance**, and (for administrators) **Admin**. Each entry's
pages are tabs at the top of the page:

- **Tracks** shows the library's tracks as a list (the track table and tag
  editor) or as **Folders** on disk; the two icons beside the title switch
  between them.
- **Add** has **Upload** for files from this device, **Links** for YouTube,
  bilibili, and SoundCloud, **Online** for online music, and **Review** for
  downloads waiting to be checked. The number waiting shows on the Review tab
  and on the sidebar's Add entry.
- **Maintenance** has **Groups**, **Names**, **Doctor**, **Trash**, and
  **History**.
- **Admin** has **Libraries**, **Users**, **Settings**, and **Status**.

A feature's own settings sit beside it: the gear in the header of **Links**
and **Online** opens their settings for administrators, scanning is set on
**Admin → Libraries**, and artist splitting on **Maintenance → Groups**.

On phones **Manage** (a tab, or the wrench button in the top-right corner once
Radio has its own tab) opens a list of these sections with the number of
tracks and of downloads waiting; each section page has a back button to the
list, and tapping Manage from elsewhere returns to the manager page you had
open. Every change writes to your files, so:

- The music folder must be writable by the container user; see
  [Docker](../operations/docker.md#permissions-puid-and-pgid). On a read-only
  mount, these tools explain that files are read-only.
- Keep a backup of your music. Rainy's trash and edit history help undo
  mistakes, but they do not replace a backup.

The web app requires two explicit confirmation stages before the **Cover** action,
renaming files, repairing/rebuilding tags, deleting music to trash, or
permanently deleting trash. The first stage reviews the operation; the second
requires an acknowledgement and the final action. Canceling either stage sends
no mutation request. The tag editor saves directly; its footer lists the changes
first. These confirmations are a web interaction contract; direct API clients
still use manager authorization and the usual filesystem guards.

## Track List

The **Tracks** list is a table of every track with sortable, configurable columns
(cover, title, artist, album, album artist, track, disc, year, genre, format,
bitrate, time, size, path, and last change), search, and filters by library,
album, artist, genre, folder, or missing files. Select tracks with click,
Shift-click for a range, Ctrl/Cmd-click to toggle, or select everything that
matches; double-click a track to edit it. On phones, the list switches to a
selection mode, whose action bar takes the place of the tab bar and the mini
player until you tap **Done**.

While tracks are selected, the search row turns into the selection bar:
**Edit tags**, **Rename / organize**, and **Delete**, with **Cover**, **Fix
encoding**, **Rebuild tags**, and **Rescan** under **More**. **×** or Esc clears
the selection and brings the search back. With nothing selected, the rescan
button beside **Columns** rescans the library chosen in **Filters**, or the
first library when none is chosen; with a folder filter, only that folder.

## Tag Editor

The tag editor opens as a side panel on desktop and full screen on phones. It
is also available from the "…" menu of any track.

The header shows the cover, the title and artist as you edit them, and the
format, bitrate, sample rate, and length. The cover is its own control: click
it, or drop an image on it, to choose an image, find one online, or remove the
cover, and to apply the change to the selected tracks or the whole album. A new
image can be embedded in the files, saved as the folder image, or both;
removing can also move the folder image to the trash. A pending change shows a
badge on the cover until you save or undo it.

- **Tags** edits the common fields: title, artists, then the album group
  (album, album artist, track and disc number with their totals, date, and
  genre). Composer, disc subtitle, BPM, compilation, and comment appear when
  they hold a value; otherwise add them from the **+** chips. Each changed
  field shows a dot and can be reverted before saving. Artists, album artists,
  composers, and genres hold several values as chips: type `;` (for genres
  also a comma or `、`) or press Enter to add one, and a pasted list splits the
  same way; click a chip to edit it in place (the first artist stays first),
  where commas stay part of the value.
  **File info** at the bottom shows read-only file information, including the
  embedded pictures.
- **Lyrics** edits embedded lyrics or the `.lrc` file (see below).
- **Songs** marks the songs inside a long file (see
  [Songs Inside a File](#songs-inside-a-file)).
- **Raw tags** lists every tag as stored in the file, including custom ones.
  Tags that a field on **Tags** edits link there; the others are edited in
  place. Removing a tag can be undone until you save, and new tags are added
  in the last row.

With several tracks selected, **Tags** shows only what they share (artists,
the album group, the optional fields, and the cover), and **Lyrics** and
**Songs** are hidden. A field the tracks disagree on shows "Multiple values"
and is written only if you change it; when they hold at most five different
values, the **N values** menu lists each with its number of tracks, and
picking one writes it to all of them. Below, **Tracks** lists every track's
number, title, and disc for editing one by one; the results of the tools
appear there too.

The **Tools** menu previews each change before applying it: auto-number tracks
in the current order, tags from the file name, find and replace (with optional
regular expressions), change case, copy one field to another, and clear a
field.

**Search online** looks the selection up in NetEase Cloud Music, QQ Music,
Kugou, Kuwo, or iTunes. An administrator must first turn on **Online metadata
lookup** in **Admin → Settings**; until then the dialog explains how. The
search starts with the track's title and artist (or the album and album
artist when several tracks are selected), and a length badge shows how close
each result is to your file. Opening a result lists each field as current →
new value with a checkbox; fields that would change are selected. With several
tracks selected, only album-level fields (album, album artist, totals, date,
genre) are offered. You can also take the result's cover and, for a single
track, its lyrics, optionally with the translation paired line by line.
**Fill in editor** only changes the editor's draft: review it and save as
usual. The search terms are sent to the chosen service from the server; see
[Privacy](../privacy.md#online-metadata-lookup). If the Chinese catalogues
return few results because the server is outside mainland China, an
administrator can also turn on **Pretend to search from mainland China**.

The footer counts the pending changes; open it to review each one (field: old
→ new value, the cover, lyrics, songs, and raw tags) and the number of files
that will be written. **Save** (or Ctrl/Cmd+S) writes them directly, only the
fields that changed for each track, and reports any per-track errors; failed
tracks keep their changes so you can try again.

**Rebuild tags** reads the file's existing tags first and writes them again
through TagLib. WAV INFO stays active alongside ID3; rewritten INFO text may
be normalized to UTF-8. Rebuilding does not archive old metadata in padding
chunks. If Rainy cannot read an old field, it uses the track's readable indexed
title, artist, or album where available. A field containing replacement
characters with no usable indexed value causes the file to fail without
replacing the original. Select the tracks in **Tracks** and choose
**Rebuild tags**; each copy is verified before replacing the original.
To refresh only how Rainy shows a file's tags, run a full scan instead: it
updates the index without changing files.

## Covers

From the **Cover** action or the tag editor's cover, you can embed a picture in
the audio files, save it as `cover.jpg` or `cover.png` in the album folder, or
both. WebP, GIF, and BMP images, and JPEG or PNG images larger than 1600
pixels or 3 MB, are first converted to a JPEG of at most 1400 pixels, with
white in place of transparency. Saving a
folder image moves every existing `cover.*` image of that folder to the trash,
so it can be restored. **Remove cover** removes the embedded pictures and can
also move the folder image to the trash.

## Lyrics

Edit lyrics as plain text or LRC with `[mm:ss.xx]` timestamps, one track at a
time. While the track plays, **Stamp line** puts the current playback time at
the start of the current line and moves to the next one, which makes syncing
lyrics by ear easy. It leaves the times of single words inside the line as they
are. Switch between **Embedded** (`LYRICS` tag) and **.lrc
file** (the sidecar beside the audio file) to view and edit each source
independently, or move lyrics between them. When both exist, the tab marks
which file is active under the server's **Lyrics priority** setting and warns
when the source being edited is shadowed by the other. Saving empty text
removes lyrics from that source. A changed `.lrc` file is saved as UTF-8,
whatever its encoding was.

### Bilingual Lyrics

Many downloaded lyrics put the original line and its Chinese translation on one
line, separated by a space (`君の名前を呼んだ 我呼唤了你的名字`) or with the
translation in brackets at the end (`君の名前を呼んだ「我呼唤了你的名字」`). When you paste
or type lyrics like this, the Lyrics tab recognizes them and offers to split
them. **Preview** shows how each line would split, and **Split lines** rewrites
every timed line as two lines with the same timestamp, original first:

```text
[00:12.00]君の名前を呼んだ
[00:12.00]我呼唤了你的名字
```

This is the standard bilingual LRC layout, so Rainy and most Subsonic apps show
it as an original line with its translation. Nothing changes until you choose
**Split lines** and save; untimed lines are left as they are. Detection only
splits a line when a Japanese, Korean, or other non-Chinese part is followed by
a purely Chinese part, and only when most lines of the text look that way;
credit lines such as `词：…` do not count. Brackets around a translation are
dropped.

## Songs Inside a File

A long recording that holds several songs, such as a karaoke live stream, can
mark where each song starts and ends, one track at a time, on the **Songs** tab.
Listeners then play the songs on their own (see
[Playback](playback.md#songs-inside-a-file)).

1. Paste a timeline, one song per line, and choose **Use timeline**. A line
   starts with a time; the rest is the title, and the original artist after
   ` / ` or ` - `:

   ```text
   03:21 First Song / Original Artist
   1:02:03 - Second Song
   1:10:00~1:14:30 Third Song
   ```

   List markers such as `1.` or `-` are ignored. A song without an end runs to
   the next one, and the last one to the end of the file.
2. Adjust each song. Times are `h:mm:ss` or `m:ss`, with optional fractions.
   While the file plays, **Now** takes the playback position, and the play
   button next to a time plays the file from just before it, to check the cut.
   Move a song's end back to leave the talk after it out.
3. Save. A song lasts at least a second, the songs must not overlap, and the
   last one must end within the file; the tab marks a row that breaks a rule.

Rainy saves the songs as a cue sheet, a `.cue` file with the audio file's name
beside it, which other players such as foobar2000 also read. Saving no songs
removes the sheet. Editing an existing sheet changes only its songs: album
details, dates, and the codes of songs whose start stays the same are kept. A
sheet that describes several files (a CD image split into one file per track)
cannot be edited here. Cue sheets added to the library by other means are read
on the next scan; the history keeps the previous sheet of every change (its
first 8 KB when it is longer).

## Rename and Organize

**Rename / organize** moves and renames files by a pattern such as the default
`{albumartist}/{album}/[{disc}-]{track:2} {title}`.

| Token | Meaning |
| --- | --- |
| `{title}`, `{artist}`, `{album}`, `{albumartist}` | Tag values |
| `{track}`, `{disc}` | Track and disc numbers; `{disc}` is empty for single-disc albums |
| `{track:2}`, `{disc:2}` | Zero-padded to the given width |
| `{year}`, `{genre}`, `{composer}` | Tag values |
| `/` | Starts a new folder level |
| `[ ... ]` | Optional part, dropped when every token inside is empty |

The file extension is kept. Characters that are not allowed in file names are
replaced with `_`. The preview marks every file as ok, unchanged, conflict, or
invalid before anything moves. `.lrc` and `.cue` files move with their songs (a
cue sheet is updated to name the renamed file); when every
song of a folder moves to the same new folder, its folder images move too.
Folders left empty are removed (never the library root). The default pattern
is **Default rename pattern** in **Admin → Settings**, which shows the path it
gives a sample song as you type.

## Upload

**Add → Upload** accepts audio files and whole folders by drag and drop or
with **Choose files** and **Choose folder**, with per-file progress; other
files are skipped (covers and lyrics are edited in the tag editor). Each file
can be up to 2 GiB. The upload list shows the most recently added files
first. Uploaded files appear in the library immediately. An existing file is
never overwritten: a name that is taken gets a ` (1)` suffix.

At the top of **Add**, the chips beside **Upload**, **Links**, and **Online**
set where music goes, shared by all three: the library (when there are
several) and the folder (type a path or **Browse**). Until an administrator
adds a library, nothing can be added.

By default every file you add — picked, dragged in, downloaded from a link, or
taken from an online catalogue — is **organized by tags**: Rainy places it with
the rename pattern, under the folder you chose. The **By tags** chip shows the
pattern in use (**As is** when organizing is off). An administrator can turn this off with **Organize added music
by tags** in **Admin → Settings**; files then keep their names in the chosen
folder, and uploaded folder structure is kept.

A file without artist or album tags is still added, under
`[Unknown Artist]/[Unknown Album]` when organizing. Rainy then asks for the
missing tags: select **Fill in tags** in the notice or next to the file to open
the tag editor. Filling in tags does not move the file; use
[Rename / organize](#rename-and-organize) afterwards to file it by its new
tags.

Uploads through a reverse proxy are limited by the proxy's body size; see
[Reverse proxy](../operations/reverse-proxy.md).

### Download from a Link

**Links** downloads the audio of a YouTube or bilibili video or a SoundCloud
track, playlist, or album into the same destination as Upload.
Paste a link (share text such as bilibili's `【Title】 https://b23.tv/…` or a
SoundCloud app share with an `https://on.soundcloud.com/…` link works too),
choose the audio format, and select **Download**. **Original (no
conversion)** keeps the site's audio stream (Opus from YouTube, AAC from
bilibili, AAC from SoundCloud, or the uploader's original file when a
SoundCloud track offers a download and the server is signed in); M4A, MP3,
and Opus convert it. **Whole playlist** downloads up to 100 entries of the
playlist or multi-part video the link belongs to; with it off, a link to a
video in a playlist downloads just that video, and a link to a playlist or
album itself downloads nothing: the job says so, and **Download playlist**
starts it again with the whole playlist. Files go
to the chosen destination and are organized by tags like uploads; when
organizing is off they are named after the video or track title, and playlist
entries go into a folder named after the playlist, numbered in playlist order.
Rainy writes the title, artist (the channel or uploader when nothing better is
known), album,
date, the source link as the comment, album artist and track number when
known, and a square cover cut from the thumbnail; fix the rest in the tag
editor. Downloads run on the server, so you can leave the page; a server
restart cancels unfinished downloads, and live streams are skipped. Only
download what you have the right to keep; what the server sends where is in
[Privacy](../privacy.md#downloads-from-links).

An administrator sets this up on the **Links** page. While downloads are off,
the page shows the switch; the gear in the page header opens all of the
settings:

1. Turn on **Allow downloads from YouTube, bilibili, and SoundCloud**.
2. Select **Set up yt-dlp** (or the gear), then **Install yt-dlp**. Rainy downloads the official release from GitHub
   and verifies it. YouTube changes often: use **Check for updates** now and
   then and update when a new version is available.
3. Optionally add **sign-in cookies** for members-only, age-restricted, or
   higher-quality downloads, and for the original files SoundCloud uploaders
   offer. Export them with the
   [Get cookies.txt LOCALLY](https://chromewebstore.google.com/detail/get-cookiestxt-locally/cclelndahbckbenkjhflpdbgdldlbecc)
   browser extension for the current site only, then paste the file or choose
   it. For YouTube, sign in from a private window and close it after
   exporting, because YouTube soon invalidates the cookies of a session that
   stays open.
   For bilibili, you can instead select **Sign in with QR code** and scan the
   code with the bilibili app, then confirm in the app. The code is valid for
   3 minutes; closing the dialog cancels the sign-in. While **Renew the
   bilibili sign-in** is on (the default), the server renews these cookies
   before bilibili ends the session, checking twice a day; the cookie row
   shows the last renewal, and asks you to sign in again when bilibili has
   ended the session. Pasted cookies are not renewed.

> [!WARNING]
> Cookies are the keys to your account. Anyone, or any malicious program, that
> obtains them can act as you. Never share them. Rainy keeps only the cookies of
> the site itself, stores them encrypted on the server, never shows them again,
> and never uploads them anywhere; yt-dlp sends them only to that site during a
> download. Consider a separate account for downloads, and sign out in the
> browser to revoke a session.

## Online Music

**Add → Online** searches Kuwo, Kugou, QQ Music, NetEase Cloud Music, or
Migu and downloads songs into your library. Pick a catalogue, search, and
select songs (or use a row's download button). Under **Download options**
choose the best quality you
want (Hi-Res, FLAC, 320K, or 128K; a lower one is used when the song or the
sources lack it), and whether to embed the catalogue's lyrics (with a paired
translation) and cover. Rainy writes the title, artists, album, lyrics, and
cover, organizes files by tags like uploads (or names them
`Title - Artists.ext` when organizing is off), and records each download in
the edit history. Downloads run on the server, so you can leave the page. Only
download what you have the right to keep; what the server sends where is in
[Privacy](../privacy.md#online-music-and-music-sources).

Rainy cannot obtain songs by itself: the download link comes from a **music
source**, an lx-music custom source script that an administrator imports.
Rainy doesn't include or recommend any source. An administrator sets this up
on the **Online** page. While online music is off, the page shows the switch;
the gear in the page header opens the sources:

1. Turn on **Allow online music and music sources**.
2. Select **Music sources** (or the gear), then **Import** and choose the script's `.js` file, or paste a link to it
   (Rainy remembers the link so **Update from link** can fetch new versions).
3. Use **Test / restart** from the source's menu to check that it starts; the
   list shows which catalogues and qualities it provides.
4. With several sources, order them with the arrows. **Automatic fallback**
   (the default) tries the enabled sources from top to bottom until one
   delivers the song; **Always use one source** asks only the chosen one.

A source may show an update notice from its author with a link; hide these per
source in its menu.

> [!WARNING]
> A music source is third-party code that runs on your server. It may contact
> any public internet address and receives the songs you download. Rainy
> limits its run time and network access (never your local network), but not
> its memory use. Import only scripts you trust.

## Review Downloads Before Importing

**Review first** beside the destination on Links or Online is on by default (an
administrator sets the default with **Review downloads before importing** in
**Admin → Settings → Organizing files**) so you can check downloads before
they reach the library; turn it off to import right away. Finished downloads wait in **Add → Review**
instead of being added. Each one shows where it would be added and warns about possible
duplicates: a file with the same name already in the folder, an earlier
download from the same link or page, or tracks with the same artist and title
and about the same length.

Select a download to correct its title, artists, album, album artist, track
and disc numbers, year, and genre, or to change its folder and whether it is
organized by tags; **Save** shows the new path. **Import** adds the selected
downloads like any other added music. When a file with the same name exists,
**Keep both** adds ` (1)` to the new name and **Skip** leaves the download in
Review; existing files are never overwritten. **Discard** deletes downloads you
don't want. Waiting downloads survive a server restart and take space in the
data directory until they are imported or discarded.

## Trash

**Delete** moves files with their `.lrc` lyrics and `.cue` sheets to the trash
in the data folder. A restore brings back the track's favorites, ratings, play
counts, and playlist entries, even if the original path held another song in
the meantime. In **Maintenance → Trash**, restore files to their original
place or delete them permanently. If the audio, lyrics, or cue destination
is occupied, the entry stays in the trash. Free the reported path and retry.
If you moved a song outside Rainy and the index still lists it at the restore
destination, scan the library before retrying.
If trash entries share a track ID, the first successful restore of the missing
track keeps its favorites, ratings, play counts, and playlist entries.

## Doctor

**Maintenance → Doctor** finds common problems and links each one to the
tool that fixes it. It checks the library only when you ask: the first time,
choose **Check library**; afterwards the page opens on the last results, with
when they were found, and **Refresh** checks again. A check goes on if you
leave the page. Problems you fix drop out of the lists as you go; new ones
show up at the next check. Results are kept until the server restarts.
Checks with problems show as cards with their count, and the first one opens
below; checks that pass show as green chips. Each problem has a button for its
usual fix, and any other action is under **…**:

- **Missing tags**: tracks without a title, artist, album, or track number.
- **No cover**: albums without artwork.
- **Duplicates**: tracks with the same title and artist and nearly the same
  length.
- **Repeated in album**: songs listed more than once on one album, with the
  same title and nearly the same length or the same disc and track number,
  even when their artists are spelled differently. This usually means two
  copies of a release were merged into one album; delete the extra copy or
  fix its tags. Songs already listed under **Duplicates** are not repeated
  here.
- **Missing files**: tracks whose files are gone outside Rainy; **Remove**
  (under **…**, or **Remove all missing** for all of them) deletes their
  entries, with their plays and favorites, once you are sure.
  **Has listening data** marks a song someone favorited, rated, played,
  bookmarked, or put in a playlist. When the song now lives in another file
  that a rescan did not match, for example after re-encoding it, **Relink**
  lists songs with the same title and length on the same album or by the
  same artist; pick one, and the missing song takes over its file and keeps
  its favorites, plays, and playlist entries, merged with the chosen song's.
  The songs of a removed library are not listed: they wait for their folder
  under **Admin → Libraries**.
- **Encoding**: garbled GBK, Big5, or Shift-JIS tags that can be rewritten as
  UTF-8. **Preview & fix all** covers every listed track, also those further
  down that have not loaded yet; see
  [Library](library.md#fixing-garbled-tags).

## Folders

**Tracks → Folders** browses each library's directory tree on disk. A
collapsible folder tree and breadcrumb bar navigate nested directories; each
folder groups subfolders, audio tracks, artwork images, lyrics or text files,
and other files. Indexed tracks play directly from the folder or subfolder, open
in the tag editor, and support multi-select tag edits, cover updates, rename /
organize, and moving files to the trash. Audio files that have not been scanned
appear with a warning badge and a one-click folder rescan. Artwork thumbnails
and `.lrc`, `.txt`, `.cue`, `.log`, `.md`, `.nfo`, and `.m3u` files open in a
built-in preview dialog, and **Upload here** jumps to **Add → Upload** with
the current folder selected. **Actions** rescans the folder, opens it in the
track list, or edits the selected tracks.

### Program Folders

Open a folder of recorded shows and choose **Actions → Mark as program
folder**. Every file in it and in the folders below it becomes a program
episode, listed under **Radio → Programs** (see
[Playback](playback.md#programs)) and kept out of recommendations, random
picks, the home page, and the album and song lists. The folder shows a
**Program folder** badge, and the folders below it **In a program folder**.
**Actions → Unmark program folder** turns it back into music; the files are
not changed either way. A program is the album its episodes share, so keep one
album tag per show. Artist and album song counts still include episodes.

When a whole library holds recorded shows, an administrator can make it a
program library instead: turn on **Program library** when adding or editing it
under **Admin → Libraries**. Every file in it is then an episode, the library
card shows a **Programs** badge, and its folders show **Program library** here
instead of the mark action. Turning the switch off makes it a music library
again.

## Group Members

On a group's artist page, such as a band's or a duo's, choose **… → Edit
members**, or open **Maintenance → Groups** and choose **Add group** and the
group's artist, and enter the members' names, spelled as the songs tag
them. A comma (`,`, `，`, or `、`), a semicolon, or Enter turns the name into a
chip, and a pasted list splits the same way; select a chip to change it, or
its **×** to remove it. A chip being changed keeps its commas, so for a name
with a comma, add the part before the comma, then select its chip and type the
rest. The group's page then lists them under **Members**,
and each member's page lists the group under **Member of** and the group's
albums under **Discography → Group albums**; an album with the member's own
songs stays under **Albums** or **Appears on**. Playing a member's page plays
only the member's own songs. A member without songs is shown by name, without
a link. For a user limited to some libraries, a group or member
whose songs are all in libraries or folders they cannot open is left out. The
list is kept in Rainy's database, not in your files, so it stays through
rescans and tag edits; a group or member renamed in the tags is a different
artist, so edit the list again then.

**Maintenance → Groups** lists every group with members and its members, and
filters them by name. Each row edits the group's members or removes them
after you confirm. A group whose songs are gone, for example after renaming it
in the tags, shows **No songs** and can only be removed.

Administrators also set the **Splitting rules** there: the **Artist
separators** that split one artist tag into several artists, and the **Names
kept whole** that they never split, such as a group called `Example & Band`.
As you type, a sample tag joined by your separators shows the artists it
splits into. Both are saved with the block's own **Save**; select the **Full
scan** button that then appears to apply them to the songs already in the
library.

When an administrator has turned on **Online metadata lookup**, the dialog
also offers **Find on MusicBrainz**. It looks up groups with the artist's name
(or the artist's MusicBrainz ID, when the files carry one) and lists their
members. **Use these members** fills the list with the current members, and
**Include former members** adds the former ones; nothing changes until you
save. Check the names against your tags, since a member credited differently
there is a different artist.

## Other Names

When an artist has released songs under several names, merge them into one
artist: on the artist page choose **… → Other names**, or open
**Maintenance → Names** and choose **Merge names** and the artist, and enter
the other names, spelled as the songs tag them, as chips like group members.
**Shown as** picks which of the names the artist page, the artist list and
search show; the artist page lists the others under its name. The artist
keeps its own page and favorites, and gets the favorite and rating of each
name merged into it.

Songs and albums credited to another name then link to that artist and count
towards it, in browsing, search, and Subsonic apps, while still showing the
name they credit. Searching for any of the names finds the artist, and a
link to a merged name opens the artist it belongs to. A name belongs to one
artist only, and an artist with other names cannot itself become another
artist's name.

**Maintenance → Names** lists every artist with other names and filters them
by any name. Each row edits the names or splits them all off again after you
confirm; a split name is its own artist again, with its own favorite.
Nothing changes in your files, so the names stay through rescans and tag
edits. Artist images follow at the next library scan.

## History

**Maintenance → History** records every change Rainy made to your files:
tag edits and rebuilds, covers, lyrics, renames, uploads, downloads from links
and online music, deletions, restores, purges, and encoding fixes, with who
made them, when, and a readable before-and-after view. A track's history can
be shown on its own.

## Related Docs

- [Library](library.md)
- [Library management architecture](../architecture/library-management.md)
- [Deployment security](../operations/security.md)
