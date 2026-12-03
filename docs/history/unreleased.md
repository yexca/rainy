# Unreleased

Changes through v0.3.1 are summarized in [v0.3.1](v0.3.1.md).

> [!IMPORTANT]
> This release adds a database migration (`0018_track_loudness`). Back up
> the application-state directory (`/config`) before upgrading.

<details>
<summary><strong>Playback And The Web Player</strong></summary>

- The web app is available in Japanese (`日本語`), with automatic browser
  language detection, Japanese typography fallbacks, and a language menu on the
  sign-in and setup pages.
- **Volume normalization** also works for songs without ReplayGain tags: the
  server measures their loudness with ffmpeg when they are first played, and
  Subsonic clients receive it as `replayGain`.
- The artists and the album in the bottom bar link to their pages.
- **Lyrics in the bar** (off by default) shows the synced lyric line and its
  translation in the bottom bar; hovering shows the song.
- The bottom bar's volume slider stays in view instead of sliding out on hover,
  and is a row of bars that jump while music plays, higher the louder it is set.
- A bottom bar narrowed by the side panel leaves out shuffle and repeat, so the
  lyrics button no longer covers the artwork.
- In the **Anthropic** style, Home leaves out the search pill beside Shuffle; the
  search icon in the header opens the same palette.
- A dialog that stays open when you press outside it, such as a confirmation
  or a dialog whose request is running, pulses briefly. The close button of a
  dialog whose request is running is disabled.

</details>

<details>
<summary><strong>Operations And Deployment</strong></summary>

- The default `docker-compose.yml` sets a container memory limit
  (`RAINY_MEM_LIMIT`, default `1g`), a matching Go soft heap limit
  (`GOMEMLIMIT`, default `700MiB`), a process and thread cap
  (`RAINY_PIDS_LIMIT`, default `1024`), `no-new-privileges:true`, and
  `json-file` log rotation (3 × 10 MiB).
- Compose defaults `TZ` to `Asia/Tokyo`.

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
