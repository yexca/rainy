# Unreleased

Changes through v0.4.4 are summarized in [v0.4.4](v0.4.4.md).

<details>
<summary><strong>Playback And The Web Player</strong></summary>

- On phones and tablets, menus such as the album's Album and Timeline order,
  list sorting and the account menu open on a tap, so a scroll that starts on
  their button no longer opens them.

</details>

<details>
<summary><strong>Subsonic Clients</strong></summary>

- Album lists by year return the right albums, newest first, when a client
  uses 0 as the last year.
- Editing a user in a Subsonic client while downloads are turned off for the
  server no longer removes that user's own download permission.
- Giving a user only the cover art role in a Subsonic client no longer makes
  them a manager with access to every library. The upload role still does.

</details>
