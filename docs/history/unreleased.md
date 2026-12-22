# Unreleased

Changes through v0.4.4 are summarized in [v0.4.4](v0.4.4.md).

<details>
<summary><strong>Playback And The Web Player</strong></summary>

- On phones and tablets, menus such as the album's Album and Timeline order,
  list sorting and the account menu open on a tap, so a scroll that starts on
  their button no longer opens them.
- When the server can't be reached, the web player stays on the current song
  and continues where it stopped once the connection is back, instead of
  skipping songs and stopping.
- The web app downloads less before it first shows, most noticeably on the
  sign-in page: Chinese, Japanese and the tag editor load only when they are
  used, and still work offline.
- The mascot in the corner ducks behind the player while a button of the page
  is where she stands, so every button stays in reach in narrower windows.
- Full-screen Now Playing fills the whole window on systems that show
  scrollbars, without a strip along the right edge.
- In the light Apple style, tab bars, segmented controls, and icon tiles stand
  out from the page, and secondary text is slightly darker.
- The new password and its confirmation line up in Settings.

</details>

<details>
<summary><strong>Library And Browsing</strong></summary>

- Albums sorted by Random show every album once. The order stays while you
  scroll, go back, or the library changes; choosing Random again shuffles
  anew.
- A library change refreshes only the open lists it can affect, and a scan that
  finds nothing new leaves album, artist, and song lists alone.
- In a large library, a quick scan that finds a few changed songs no longer
  holds up favorites, ratings, and play counts while it updates albums and
  artists.
- The artist list, its letter index, and artist search open much faster for
  users limited to some libraries or folders.
- **Maintenance → Doctor** describes each problem in the interface language
  instead of English.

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
