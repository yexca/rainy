# Unreleased

Changes through v0.3.0 are summarized in [v0.3.0](v0.3.0.md).

> [!IMPORTANT]
> This release adds a database migration (`0017_track_cover_hash`). Back up
> the application-state directory (`/config`) before upgrading. The first
> library scan after the upgrade (the startup scan, unless
> `RAINY_SCAN_ON_START=false`) reads the embedded picture of every song that
> has one, which takes longer than a usual scan on large libraries; songs do
> not count as updated and no full scan is needed.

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

</details>
