# Unreleased

Changes through v0.2.1 are summarized in [v0.2.1](v0.2.1.md).

> [!IMPORTANT]
> This release adds a database migration (`0010_album_artist_tag`). Back up the
> application-state directory (`/config`) before upgrading. The first library
> scan after the upgrade merges albums that were split by artist; their
> favorites, ratings, and play counts move to the merged album.

<details>
<summary><strong>Library Browsing And Search</strong></summary>

- An album whose songs have no album artist tag and different artists is no
  longer split into one album per artist. It is filed under the artist every
  song starts with, else under **Various Artists**, and opening it from any of
  its artists shows every song.

</details>

<details>
<summary><strong>Playback And The Web Player</strong></summary>

- Hovering the song in the bottom bar no longer clips the corners of the
  title and artist text.
- The **Radio** page opens on **Programs**; **Stations** is the second tab.

</details>
