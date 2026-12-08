# Unreleased

> [!IMPORTANT]
> This release adds database migrations (`0020_artist_members`,
> `0021_default_artist_separators`). Back up the application-state directory
> (`/config`) before upgrading. Run a full scan afterwards so songs whose
> artist tag names several artists are split by the new default **Artist
> separators**.

Changes through v0.4.0 are summarized in [v0.4.0](v0.4.0.md).

<details>
<summary><strong>Playback And The Web Player</strong></summary>

- Now Playing shows the album beside the artist, in the floating window, the
  full-screen player, and on phones; each of the artists and the album links to
  its page. The bottom bar separates the artist and album with `·` too.
- Swiping the mini player left or right on a phone skips to the next or
  previous song.
- Menus, the auto-stop timer panel and action sheets opened from Now Playing
  or the floating window take its cover colours instead of the page theme, in
  light and dark and with Immersive on or off.
- Now Playing's background comes from the same cover colours as Immersive and
  the mini player, so they match; a mostly white or grey cover with a coloured
  title or detail now gives the player that colour instead of grey.
- With Immersive on, an album, playlist or artist without artwork keeps the
  colours on screen instead of briefly flashing those of an earlier cover.

</details>

<details>
<summary><strong>Library Browsing And Search</strong></summary>

- **Albums**, **Artists**, and **Songs** have a filter field in their
  toolbar: on its own line on phones, at the right of the toolbar on larger
  screens. Songs match their title, artists, album, composer, or file name;
  albums their name or album artist; artists their name. The filter combines
  with the sort order and the other filters, stays in the page address, and
  keeps the previous results on screen while new ones load.
- On **Songs**, **Play** and **Shuffle** play the filtered songs.
- While a filter text is set, **Artists** lists the matching artists without
  letter sections or the A–Z index.

</details>

<details>
<summary><strong>Library Management</strong></summary>

- **Manage** has four sections, each with one row of tabs and its name as the
  page title: **Tracks** (the track list, or the library's **Folders** through
  the icons beside the title), **Add** (**Upload**, **Links**, **Online**, and
  **Review**, which always has its tab; the number waiting shows on it and on
  the sidebar's Add entry), **Maintenance** (**Groups**, **Doctor**,
  **Trash**, **History**; called Library tools before), and **Admin**
  (**Libraries**, **Users**, **Settings**, and **Status**, which holds what
  Settings → System showed). Links to `/admin/settings/system` open Status.
- Settings sit beside what they control. On **Links** and **Online**, the gear
  in the page header opens their settings for administrators, and while the
  feature is off its switch shows on the page itself. **Automatic scan** and
  **Scan when the server starts** are on **Admin → Libraries**, and **Artist
  separators** and **Names kept whole** are the **Splitting rules** on
  **Maintenance → Groups**, each saved on its own. **Admin → Settings** is
  one page without sub-tabs (Metadata, Streaming & downloads, Organizing
  files, Scrobbling). Old links to its yt-dlp, Sources, and Scrobbling pages
  open the new places.
- The manager's settings and empty states say less and show more. **Cover
  image files** are chips you drag into priority order, **Lyrics priority**
  is a `.lrc file | Embedded` switch, transcoding format and bitrate share a
  row, **Default rename pattern** shows the path it gives a sample song, and
  the **Splitting rules** show how a sample tag splits as you type. After
  saving a setting that only reaches the library with a full scan (genre or
  artist separators, names kept whole, ignored articles, encoding repair), a
  **Full scan** button appears beside it. Each switch that lets the server
  contact other services (online metadata lookup, link downloads, online
  music, scrobbling, the bilibili sign-in renewal) shows one line saying when
  and the services as chips. Descriptions that repeated a label became
  tooltips or were dropped, and the empty Trash, History, Review, and
  Libraries pages no longer explain what would appear there.
- On phones, **Manage** opens a list of the sections with the number of
  tracks and of downloads waiting; each section page goes back to it, and
  tapping Manage from elsewhere returns to the manager page last open.
- On phones, **Admin → Libraries** fits the screen when a library's folder
  path is long: the path is cut short instead of widening the page past the
  scan panel's edge.
- The upload list on **Add → Upload** shows the most recently added files
  first; files added together keep the order they upload in.
- Leaving **Maintenance → Doctor** during a check and coming back shows the
  check still running instead of offering **Check library** or **Refresh**
  again.
- After a scan with errors, **Error details** under the counters on **Admin →
  Libraries** lists the files that failed, up to 50, with their path in the
  library and why: an unsupported or corrupt file, an extension that does not
  match the content (with the extension to rename it to, such as `.flac` for
  a FLAC file named `.mp3`), no permission to read it, a file that
  disappeared, a song that could not be saved, or a library that was
  skipped. Songs that could not be saved count as errors during the scan
  too.
- With FFmpeg installed, an empty or non-audio file named like a FLAC file is
  reported as an unsupported or corrupt file instead of being added as a song
  without sound. A full scan reports the ones already in the library as
  errors.
- When NetEase Cloud Music refuses a lyrics request, the tag editor's online
  search says the lyrics could not be fetched instead of saying the song has
  none, and an online download logs the failure.
- **Names kept whole** (in the **Splitting rules** on **Maintenance →
  Groups**) lists artist names, one per line, that **Artist separators**
  never split, so a group named with `&` or `/` stays one artist while other
  values still split. A full scan applies it to the library.
- **Artist separators** default to `/ 、 ; ； & feat. ft.`, so one artist tag
  such as `Artist A、Artist B` or `Artist A feat. Artist B` lists both
  artists without changing a setting. A server that kept the empty default
  gets the new one on upgrade, while separators an administrator chose stay;
  add groups such as `Example & Band` to **Names kept whole**, or clear the
  separators to split only tags with several values. A full scan applies the
  change to songs already in the library.
- On a group's page, managers can choose **Edit members** in the **…** menu
  and list its members. The group's page shows them under **Members**, and
  each member's page shows the group under **Member of**. A user limited to
  some libraries does not see a group or member whose songs are all in
  libraries or folders they cannot open.
- **Maintenance → Groups** lists every group with its members, adds a group,
  edits or removes its members (also of a group whose songs are gone), and
  lets administrators edit the splitting rules.
- With **Online metadata lookup** on, **Edit members** offers **Find on
  MusicBrainz**, which suggests the group's current and former members from
  MusicBrainz. The server contacts `musicbrainz.org` only when a manager
  selects it; see [Privacy](../privacy.md#online-metadata-lookup).

</details>
