# Unreleased

Changes through v0.3.1 are summarized in [v0.3.1](v0.3.1.md).

> [!IMPORTANT]
> This release adds database migrations (`0018_track_loudness`,
> `0019_user_two_factor`). Back up the application-state directory (`/config`)
> before upgrading.
>
> **Automatic scan** and **Scan when the server starts** are off by default.
> Every upgraded server stops scanning at startup, and one that never saved its
> settings also stops scanning hourly; turn them on in **Admin → Settings** to
> keep them.

<details>
<summary><strong>Playback And The Web Player</strong></summary>

- The web app is available in Japanese (`日本語`), with automatic browser
  language detection, Japanese typography fallbacks, and a language menu on the
  sign-in and setup pages.
- **Volume normalization** also works for songs without ReplayGain tags: the
  server measures their loudness with ffmpeg when they are first played, and
  Subsonic clients receive it as `replayGain`.
- The artists and the album in the bottom bar link to their pages.
- Now Playing shows where the song was played from, such as its playlist,
  album, mix, or search, and clicking it goes back there. In the floating
  window and the full-screen player, double-clicking the artwork does the same.
  Once that page turns out to be gone, the link goes to the song's album.
- **Lyrics in the bar** (off by default) shows the synced lyric line and its
  translation in the bottom bar; hovering shows the song.
- The bottom bar's volume slider stays in view instead of sliding out on hover,
  and is a row of bars that jump while music plays, higher the louder it is set.
- A bottom bar narrowed by the side panel leaves out shuffle and repeat, so the
  lyrics button no longer covers the artwork.
- The bottom bar no longer shows labels when you hover over its buttons, the
  artwork or the song title, and neither does the repeat button in full-screen
  Now Playing.
- **Picked for You** on Home has a **Try new** mode: songs you have never
  played, by artists and in genres you rarely hear, each with the reason it was
  picked. **Rediscover** puts the favorites you like most and haven't heard
  for longest first.
- In the **Anthropic** style, Home leaves out the search pill beside Shuffle; the
  search icon in the header opens the same palette.
- **Immersive** is a colour instead of a switch: the colour wheel at the start
  of the colour picker turns it on, and any other colour turns it off. An
  immersive setting saved before upgrading carries over; a highlight colour
  that was chosen together with Immersive is replaced by the cover's.
- A dialog that stays open when you press outside it, such as a confirmation
  or a dialog whose request is running, pulses briefly. The close button of a
  dialog whose request is running is disabled.
- Disc art turns while its disc plays: on the album page, the disc of the
  playing song slides out from behind the cover and spins, and so does its
  picture beside the disc's songs. In the full-screen player, the disc spins
  out from behind the cover while the song plays.
- Opening a page with a long list, such as an album from its artist's page,
  starts at the top again instead of where the previous page was scrolled,
  and going back returns to where you were.
- Program pages list episodes by date, under year headings when a program
  spans several years. An album whose songs each carry their own day, such as
  uploads collected into one album, can switch to the same **Timeline**; it
  opens as **Album** until you pick it.
- After you click a button or slider, Space and the arrow keys still play,
  pause and seek instead of pressing that button again or moving the slider; a
  control you reach with Tab keeps them. **Esc** leaves the focused button or
  text field.
- The **Queue** / **Lyrics** switch in the side panel keeps its size and place
  when the lyrics' translation and picture-in-picture buttons appear.
- On phones, pages with a back button, such as Albums or an album, no longer
  add a second bar below the header: the back button takes the logo's place
  and the page title appears beside it as you scroll. An album's, artist's or
  playlist's favorite and "…" buttons sit beside **Play** and **Shuffle**, and
  back from an album opened by a link goes to Albums instead of Home.
- No phone page adds a second bar below the header any more: on Library,
  Playlists, Manage, Settings and the other pages without a back button, the
  page title appears in the header after the logo as you scroll, like Home's
  greeting.
- The phone tab bar reads **Home · Library · Playlists · Manage**. Once Radio
  has a station or a program show, it gets a tab of its own
  (**Home · Library · Radio · Playlists**) and **Manage** moves to a button in
  the top-right corner, and the Library page leaves Radio out of its list.
  The buttons in the top-right corner sit closer together.
- The **Auto-stop timer** panel leads with what is running: a large countdown,
  the time the music stops, **+10 min** and **Turn off**. It can stop **At the
  end of this song**, offers 15 to 60 minutes and a custom time set with − and
  +, and the timer button shows the minutes left. Playback fades out over the
  last ten seconds, and the message afterwards has an undo button that resumes
  playback.
- **Inactivity** is now **When you're away**, a switch at the bottom of the
  timer panel and in **Settings → Playback** that runs alongside the sleep
  timer instead of replacing it. A saved Inactivity setting carries over.
- The Daily Mix and Weekly Mix pages, the playlist order editor, the empty
  search page and the idle bottom bar leave out their explanatory lines.
- On phones, **Picked for You** keeps its refresh and play buttons beside the
  title, with the mode pills on a row below.

</details>

<details>
<summary><strong>Users And Access</strong></summary>

- **Two-factor sign-in**: each user can turn it on in **Settings → Account**
  with an authenticator app. Signing in on the web then asks for a code after
  the password, and turning it on signs out the user's other browsers.
  After 5 wrong codes the code step locks for 15 minutes, and each further
  lock doubles up to a day, so a leaked password alone cannot guess its way
  past the code.
- While two-factor sign-in is on, Subsonic apps sign in with a generated
  **app password** (or an API key) instead of the account password. A new
  app password replaces the old one at once, every change or reset of the
  account password revokes it, and an app signed in with it cannot change
  passwords or manage users.
- Administrators can turn two-factor sign-in off for another user who lost
  their authenticator in **Admin → Users**, which also shows who has it on.
  Their own is turned off only in **Settings → Account** with the password and
  a code; `rainy user reset-totp <username>` turns it off from the host when
  the only administrator loses their authenticator.
- An administrator changes their own password only in **Settings → Account**
  with the current password: **Admin → Users** resets other users' passwords.

</details>

<details>
<summary><strong>Library Management</strong></summary>

- **Tracks → Add → Links** downloads from SoundCloud too: track, playlist, and
  album links, and `on.soundcloud.com` share links from the SoundCloud app.
  With SoundCloud sign-in cookies in **Admin → Settings → yt-dlp**, it gets
  higher-quality audio and the original files that uploaders offer. The setting
  is **Allow downloads from YouTube, bilibili, and SoundCloud**.
- With **Whole playlist** off, a link to a playlist or album itself, such as
  a SoundCloud set or a YouTube `playlist?list=` link, downloads nothing
  instead of the whole playlist. The job says why and offers **Download
  playlist**.
- **Sign in with QR code** in **Admin → Settings → yt-dlp** signs the server
  in to bilibili by scanning a code with the bilibili app, instead of pasting
  cookies.
- **Renew the bilibili sign-in** (on by default) lets the server renew a QR
  sign-in's cookies before bilibili ends the session, checking twice a day
  while downloads from links are allowed. Turn it off to keep the server from
  contacting bilibili on its own.
- Managers who are not administrators upload, download and browse folders in
  the server's current libraries and can choose among them, instead of always
  targeting the first library ever added, which may have been removed. Until
  an administrator adds a library, **Tracks → Add** and **Folders** say so.

</details>

<details>
<summary><strong>Operations And Deployment</strong></summary>

- The default `docker-compose.yml` sets a container memory limit
  (`RAINY_MEM_LIMIT`, default `1g`), a matching Go soft heap limit
  (`GOMEMLIMIT`, default `700MiB`), a process and thread cap
  (`RAINY_PIDS_LIMIT`, default `1024`), `no-new-privileges:true`, and
  `json-file` log rotation (3 × 10 MiB).
- Compose defaults `TZ` to `Asia/Tokyo`.
- A new instance starts without a library: the home page leads the
  administrator to **Add library**, where the Docker music folder is `/data`.
  `RAINY_MUSIC_DIR` only sets the demo-mode library.
- **Automatic scan** and the new **Scan when the server starts** setting in
  **Admin → Settings** are off by default (`RAINY_SCAN_INTERVAL=0`,
  `RAINY_SCAN_ON_START=false`). An existing server has no stored value for the
  new setting, so it stops scanning at startup even when it keeps its saved
  scan interval; one that never saved its settings also stops scanning every
  hour. Turn them on there, or set those variables, to keep them. Adding a
  library, manual scans, and changes made through Rainy work as before.

</details>

<details>
<summary><strong>Development And Docs</strong></summary>

- The README links the public demo, shows screenshots of the web app, and groups
  its features by task. Translated READMEs are in Simplified Chinese and Japanese;
  the Traditional Chinese README is removed.
- The security and contributing guides are in `.github/`, the privacy notice is
  `docs/privacy.md`, the development Compose file is `docker/dev.yml`, and the
  Node version file is `web/.nvmrc`.
- Claude Code explains why a shell command that writes to a guardrail file is
  denied.

</details>
