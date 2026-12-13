# Unreleased

Changes through v0.4.2 are summarized in [v0.4.2](v0.4.2.md).

> [!IMPORTANT]
> This release adds a database migration (`0022_artist_aliases`). Back up the
> application-state directory (`/config`) before upgrading.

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
- Managers can merge the names an artist has released under into one
  artist, from the artist page (**… → Other names**) or **Maintenance →
  Names**, and pick the name it is shown with. Songs credited to any of the
  names count towards that artist in browsing, search, and Subsonic apps,
  while still showing the name they credit, and a merged name can be split
  off again.
- On an album that offers a timeline, Album and Timeline sit in a small
  **Layout** menu beside the songs' count and length, instead of taking a
  row of their own above the songs.
- On phones in immersive mode, the cover's glow on album, artist, and
  playlist pages reaches up behind the header without a seam, however bright
  the cover, and fades as you scroll past it.

</details>

<details>
<summary><strong>Library Management</strong></summary>

- Music source scripts for online music are held to tighter limits. Deep
  recursion in a script fails its download link with an error instead of
  being able to bring down the whole server. A regular expression stuck
  backtracking gives up after a second instead of keeping a CPU core busy
  forever. A script that runs past its 10-second limit is stopped at once,
  so waiting downloads fail right away and the next one starts the script
  afresh. A script can no longer send a `Host` header naming a different
  host than its URL, which could make a configured HTTP proxy fetch an
  internal address.
- Opening the **Artist** filter in **Manage → Tracks** after **Add group**
  in **Maintenance → Groups** no longer breaks the page, and the artist list
  of **Add group** no longer shows "No results" after the filter was used.
- Pressing Enter to confirm a Japanese, Chinese, or Korean input method's
  conversion in Safari no longer adds the half-typed word as a value in the
  tag editor's multi-value fields, a group's members, or **Admin → Settings
  → Cover image files**. Backspace that clears the last character of a
  reading no longer removes the last value either.
- A link inside a library folder that leads outside it, such as a Windows
  directory junction to another drive, no longer lets Rainy reach files
  outside your libraries: on Windows, a tag edit, rename, upload, or delete
  through a junction could change files elsewhere on the disk. Scans no
  longer add songs behind such a link (on Linux they showed up but never
  played). Songs added from behind one earlier stay in the library with
  their plays, stars, and playlist entries, but cannot be played until their
  folder is moved into the library or added as a library of its own. Links
  that stay inside a library work as before, and a junction that loops back
  into its own folder no longer adds the same songs again and again.
- **Manage → Tracks** on a computer fits its tools in one row. With nothing
  selected the row holds search, **Filters**, **Columns**, and rescan;
  selecting tracks turns it into the selection bar with **Edit tags**,
  **Rename / organize**, and **Delete**, and **Cover**, **Fix encoding**,
  **Rebuild tags**, and **Rescan** under **More**, so the actions keep their
  names on narrower windows instead of shrinking to unlabeled icons. **Trash**
  and **Review** show their actions only once something is selected, in the
  same bar. Each problem in **Maintenance → Doctor** has one button for its
  usual fix, with any other action under **…**, and on phones the buttons
  keep their names.

</details>

<details>
<summary><strong>Playback And The Web Player</strong></summary>

- Clicking or tapping outside a panel, such as **Appearance**, the auto-stop
  timer, the **Filters** panel, or a tag editor menu, only closes the panel.
  The click no longer also plays a song, opens a page, or presses whatever is
  underneath, the same as with menus.
- Full-screen Now Playing on a computer or tablet has a **Turntable** view:
  the song plays on a record that shows its disc art (or its cover).
  The tonearm drops when the song plays, lifts when it pauses, and moves
  toward the center as the song goes on, and the line being sung shows under
  the title. The disc no longer peeks out from behind the large cover in the
  other views, so it no longer crowds the lyrics.

</details>

<details>
<summary><strong>Subsonic Clients</strong></summary>

- A Subsonic app that sends its saved plays in one go no longer gets an error
  when one of the songs was deleted or is outside your libraries. Rainy
  records the other plays and skips that song, so the app does not send the
  batch again and count the same plays twice, on Rainy and on Last.fm or
  ListenBrainz. Play times also stay with the right songs when an app leaves
  some of them blank.
- Seeking in a song a Subsonic app streams without converting, such as an MP3
  asked for as MP3, starts at the chosen point instead of the beginning.
  Rainy converts the rest of the song from there when ffmpeg is available.
- Downloading an album whose songs sit in different folders no longer puts
  two files with the same name in the zip, which made unzipping overwrite
  one of the songs.
- Changing a password and creating, editing, or deleting users from a
  Subsonic app now needs the app to sign in with your password. Apps that
  sign in only with a token or an API key get an error for these actions:
  that sign-in travels in the links apps hand to speakers and casting
  devices, and someone who copied one could otherwise take over the account.
  Playing, browsing, and everything else work as before, and the web app is
  unaffected.
- Turning off **Allow downloads** in **Admin → Settings** stops downloads
  from Subsonic apps for administrators too, as it already did in the web
  app, and apps are told downloads are off so they can hide their download
  buttons.

</details>

<details>
<summary><strong>Users And Access</strong></summary>

- Creating the administrator on a new server needs a one-time setup code.
  When it starts, Rainy writes the code to `setup-code.txt` in the data
  folder (`./config`) and prints it in its log, so read it with
  `sudo cat config/setup-code.txt` or
  `docker compose logs rainy | grep setupCode`. Before, whoever reached the
  port first could claim the server, and so could a web page open in your
  own browser, even with the port bound to the host only. Each start makes a
  new code, wrong codes are limited to five per 15 minutes, and once the
  administrator exists the code stops working and the file is deleted.
  Servers that already have an account are unaffected; scripts that create
  the first administrator through the API send the code as `setupCode`.
- Saving your name or email in **Settings → Account** changes only those
  fields. A save that overlapped an administrator's change to your account
  could put back the role, download permission, or libraries the
  administrator had just removed; the administrator's change now stays.
- The web app offers **Download** in the "…" menus of songs and albums
  exactly when the server would allow it. While **Allow downloads** is off in
  **Admin → Settings**, the menus leave it out instead of offering a download
  that fails, and administrators get it even when their own account's
  download permission is unchecked. Saving the setting updates the
  administrator's menus right away; other open tabs follow once reloaded.

</details>

<details>
<summary><strong>Development And Docs</strong></summary>

- `RAINY_MODE=development` answers only requests addressed to `localhost`,
  a name under `.localhost`, or an IP address, and refuses any other name
  with `403`. A web page that pointed its own name at a development server
  (DNS rebinding) could otherwise use it as the automatically signed-in
  administrator. The new `RAINY_DEV_HOSTS` adds names of your own.

</details>
