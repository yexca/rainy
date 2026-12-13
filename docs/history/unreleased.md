# Unreleased

Changes through v0.4.2 are summarized in [v0.4.2](v0.4.2.md).

<details>
<summary><strong>Library Browsing And Search</strong></summary>

- An `artist.jpg` belongs only to the artist its folder is for. A group's
  album or a collaboration kept in a member's or another artist's folder no
  longer gives that group or guest the same picture, and an artist without
  an image no longer borrows a collaboration's cover; it shows its own
  solo album's cover or a placeholder. The next library scan updates
  existing artist images.
- An image in a `.artists` folder at the top of a library, named after an
  artist (`.artists/Example Member.jpg`), becomes that artist's picture.
  It takes precedence over `artist.jpg` and also works for group members
  and guests that have no folder of their own.

</details>

<details>
<summary><strong>Playback And The Web Player</strong></summary>

- Clicking or tapping outside a panel, such as **Appearance**, the auto-stop
  timer, the **Filters** panel, or a tag editor menu, only closes the panel.
  The click no longer also plays a song, opens a page, or presses whatever is
  underneath, the same as with menus.

</details>
