# Unreleased

> [!IMPORTANT]
> This release adds a database migration (`0020_artist_members`). Back up the
> application-state directory (`/config`) before upgrading.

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
<summary><strong>Library Management</strong></summary>

- When NetEase Cloud Music refuses a lyrics request, the tag editor's online
  search says the lyrics could not be fetched instead of saying the song has
  none, and an online download logs the failure.
- **Admin → Settings → Names kept whole** lists artist names, one per line,
  that **Artist separators** never split, so a group named with `&` or `/`
  stays one artist while other values still split. It applies from the next
  full scan.
- On a group's page, managers can choose **Edit members** in the **…** menu
  and list its members. The group's page shows them under **Members**, and
  each member's page shows the group under **Member of**. A user limited to
  some libraries does not see a group or member whose songs are all in
  libraries or folders they cannot open.
- **Library tools → Groups** lists every group with its members, adds a group,
  edits or removes its members (also of a group whose songs are gone), and
  shows administrators the names kept whole.
- With **Online metadata lookup** on, **Edit members** offers **Find on
  MusicBrainz**, which suggests the group's current and former members from
  MusicBrainz. The server contacts `musicbrainz.org` only when a manager
  selects it; see [Privacy](../privacy.md#online-metadata-lookup).

</details>
