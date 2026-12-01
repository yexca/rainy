# Unreleased

Changes through v0.3.0 are summarized in [v0.3.0](v0.3.0.md).

> [!IMPORTANT]
> This release adds a database migration (`0017_track_cover_hash`). Back up
> the application-state directory (`/config`) before upgrading. The first
> library scan after the upgrade (the startup scan, unless
> `RAINY_SCAN_ON_START=false`) reads the embedded picture of every song that
> has one, which takes longer than a usual scan on large libraries; songs do
> not count as updated and no full scan is needed.

> [!IMPORTANT]
> A demo server (`RAINY_MODE=demo`) does not start without `credits.json` in
> its data directory. Add the file before upgrading one; see
> [Music credits](../operations/configuration.md#music-credits).

<details>
<summary><strong>Library Browsing And Search</strong></summary>

- The search palette is wider on tablets and desktops, and recent searches
  show as chips there and on the Search page; with a mouse, a chip's remove
  button appears on hover.
- Before you type, the search palette shows the playing song as a card with
  previous, play/pause, and next buttons, the library pages as tiles, and your
  playlists as cover cards. Settings, management, and admin pages appear once
  your search matches them.
- On phones, search opens full screen with the field and Cancel at the top,
  so the keyboard never covers the results. Its idle screen keeps to recent
  searches and playback controls, and the keyboard's Search key opens the full
  results page.
- The home page lists its album shelves as Discover, Recently played, then
  Recently added.
- A program opens at `/radio/programs/<id>` and keeps **Radio** selected in
  the sidebar. Album links to a program, and program links to an album that is
  no longer a program, open the right page.

</details>

<details>
<summary><strong>Library Management</strong></summary>

- In the user dialog, library access is a choice between **All** and
  **Selected**. With **Selected**, tablets and desktops widen the dialog into
  two panes: the account on the left and one folder tree of every library on
  the right, each scrolling on its own. On phones the tree opens as its own
  page from **Choose folders**. Each library is the top of its tree and shows a
  dash while only some of its folders are checked. Your selections are listed
  as chips you can remove, and Save and Cancel stay at the bottom of the
  dialog.

- In the tag editor's Lyrics tab, embedded lyrics and the sidecar `.lrc` file
  can be viewed and edited independently or moved between each other, with an
  active-file indicator and a warning when the other source takes priority.
  **Lyrics priority** in **Admin → Settings** chooses whether `.lrc` files
  (default) or embedded lyrics play first when both exist.

</details>

<details>
<summary><strong>Playback And The Web Player</strong></summary>

- On tablets and desktops, full-screen Now Playing grows out of the bottom
  bar or floating window and shrinks back into it on close, with the cover
  flying between the two, and keeps its lyrics or queue layout while it
  leaves; switching between the bottom bar and the floating window animates
  both.
- Changing tracks cross-fades the player artwork and the Now Playing
  background from the old cover to the new one without a blank or dark
  moment, and the next song's cover is fetched ahead so it is ready when the
  track changes. Songs that embed the same picture share one cover, so the
  songs of an album load it once.
- While the corner mascot shows, the end of every page and the sticky action
  bars leave room for her, so she no longer covers the last rows or their
  buttons, and clicks on the empty corners beside her head reach the page.

</details>

<details>
<summary><strong>Demo Mode</strong></summary>

- Visitors first see a welcome notice: Rainy is software and the site only
  demonstrates it, the music is openly licensed, nothing is saved, and whom
  to contact about copyright (`RAINY_DEMO_CONTACT`). The notice and the
  music credits stay at **About this demo** in the account menu.

</details>
