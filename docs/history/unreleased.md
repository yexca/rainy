# Unreleased

Changes through v0.4.1 are summarized in [v0.4.1](v0.4.1.md).

<details>
<summary><strong>Playback And The Web Player</strong></summary>

- A cover already shown on the page appears at once when the player
  artwork opens or re-lays out, such as full-screen Now Playing or its
  queue, instead of fading in again. A larger size still loading starts
  from the smaller one already shown and sharpens as it arrives.

</details>

<details>
<summary><strong>Library Browsing And Search</strong></summary>

- A member's artist page lists the albums of its groups under
  **Discography → Group albums**, next to its own albums and the ones it
  appears on.
- On phones, a song's **More** sheet low in a long album stays open instead of
  closing as it opens, and in Safari opening it no longer resets the page's
  position: going to an artist or album from the sheet opens that page at the
  top, and Back returns to the same place in the album.
- On phones in immersive mode, album, artist, and playlist pages no longer
  show a seam under the header: the cover's glow fades in below it.
- **Discover** on the home page keeps its albums for an hour instead of
  picking new ones on every visit; its refresh button still picks new ones at
  once.
- On tablets and desktops, horizontal shelves (home, album, search, and the
  listening report) fade out at the page edges as they scroll, leaving a clear
  margin by the sidebar instead of being cut off there.

</details>

<details>
<summary><strong>Library Management</strong></summary>

- **Edit members** takes names as chips: a comma, `、`, a semicolon, or Enter
  adds one, a pasted list splits into one chip per name, and a chip can be
  edited or removed. A chip being edited keeps its commas, so a name with a
  comma stays one member.
- Genre fields in the tag editor also split on `、`, and pasting a list into
  an artist or genre field adds one chip per value.
- The tag editor is reorganized into **Tags**, **Lyrics**, **Songs**, and
  **Raw tags**. The larger header cover is the cover control (choose, drop,
  find online, remove, whole album), the title and artist follow your edits,
  and a format line shows bitrate, sample rate, and length. **Tags** groups
  the album fields, shows optional fields only when they hold a value, and
  ends with collapsible file information. **Raw tags** links fields edited on
  **Tags** and edits the others in place.
- Saving in the tag editor no longer asks twice: the footer counts the
  changes, opens a review of each old and new value, and saves directly.
- With several tracks selected, the tag editor shows only their shared
  fields, offers an **N values** menu where they disagree, and lists every
  track's number, title, and disc for editing one by one.
- On phones, the **Tracks** selection bar hides the mini player while
  selecting, and in immersive mode it takes on the cover's colours instead of
  a flat band.

</details>

<details>
<summary><strong>Operations And Deployment</strong></summary>

- The Go toolchain moves to go1.26.12 for standard library security fixes in
  `net/http`, `net/http/httputil`, and `mime/multipart`.

</details>
