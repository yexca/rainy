# Frontend

The web app lives in `web/`. It is a Vite single-page app built with React 19,
TypeScript, Tailwind CSS v4, and shadcn/ui. `pnpm build` writes `web/dist`,
which `web/embed.go` embeds into the Go binary, so production needs no separate
web server.

The precise layout, routes, and cross-feature contracts are in
[contract §9](contract.md#9-frontend-architecture-web); the API types are in
[contract §8](contract.md#8-typescript-contract-websrclibapitypests).

## Structure

| Path | Responsibility |
| --- | --- |
| `src/lib/api/` | Fetch client, contract types, and one typed function per endpoint. `apiUrl` puts `/manage` and `/admin` under `/api` and everything else under `/api/v1` |
| `src/lib/` | Query client and keys, i18n setup, formatting, theme, and other shared helpers |
| `src/components/`, `src/components/ui/` | Shared components and generated shadcn components |
| `src/hooks/` | Shared hooks: auth state, server-sent events, theme, and media queries |
| `src/stores/` | Global UI state (`useUI`): cross-feature dialog openers and shell preferences |
| `src/layouts/` | The root layout, route guards, the signed-in app shell (sidebar, header, mobile tab bar, player slots), navigation, and the auth layout |
| `src/features/auth/` | Sign-in and first-run setup; the forms check their fields without a schema library, so these first pages load less |
| `src/features/library/` | Home, browsing, search, favorites, playlists, radio, listening reports, and the daily and weekly mixes |
| `src/features/player/` | Audio engine, queue store, player UI, lyrics, play reporting, and the PWA update prompt |
| `src/features/settings/` | Per-user settings, the About page, and the Last.fm sign-in callback |
| `src/features/manage/` | The track table and tag editor, upload, link and online downloads, folders, doctor, trash, and history |
| `src/features/admin/` | Users, libraries, and server settings (general, yt-dlp, sources, scrobbling, system) |
| `src/features/demo/` | The demo welcome notice, About this demo, and the music credits |
| `src/locales/{en,zh,ja}/` | Translations, one namespace file per feature plus `common`; `src/locales/<lng>.ts` collects a language |

Every page module lives at `src/features/<area>/pages/<name>-page.tsx` and is
lazy-loaded by `src/router.tsx`. Manage routes require a manager or
administrator, admin routes require an administrator (others see a forbidden
page), and signed-out users are redirected to `/login` (or `/setup` before the
first account exists).

## State

- Server state uses TanStack Query. A `401` from any non-auth call invalidates
  the auth query, which sends the router to the sign-in page.
- Server-sent events from `/api/v1/events` keep scan progress and library views
  current; only a running scan is polled as well, on **Admin → Libraries**. A
  `library` event refreshes the queries its reason can affect, and all of them
  when the reason is unknown or the connection was lost
  ([contract §9.2](contract.md#92-cross-feature-contracts)). A lost connection
  is retried after 1 to 30 seconds, doubling with each failure, and at once when
  the page becomes visible again, as mobile browsers drop it in the background.
- The player keeps its queue and transport in a Zustand store. Playback
  position lives in a separate high-frequency store so lists do not re-render
  on every time update, and progress bars are painted from it without a render.
  The audio engine runs outside React and follows the player store directly, so
  playback never waits for a render.
- The queue is saved to `localStorage` immediately and to `/api/v1/queue` after a
  short debounce, so a Subsonic client can resume where the browser stopped.
  Seeking while paused schedules a server save as well. A save carries how long
  ago the queue last played or was changed, so a tab left open does not
  overwrite the newer queue of another device
  ([contract §9.4](contract.md#94-ios-style-player)). Restoration preserves
  the current occurrence and its position when a compact local snapshot omits
  radio entries, or when the restored queue omits unavailable files. If the
  current song is unavailable, playback starts paused at the first playable
  entry with no carried-over playback position.

Track lists keep only loaded rows in memory; unloaded rows have implicit
positions. Their virtualizer keys, and the queue's keys, keep stable function
references during scrolling so measurements are reused. Artist browsing loads
200 artists per page, and other sorts load the next page near the end of the
visible list. The name view takes its letters, counts, and offsets from
`/api/v1/artists/index`, so the A–Z rail, letter headers, and scroll height exist
before the artists load; only the pages around the visible rows are fetched,
and a letter jump loads from that letter's offset.

The document is the scroll container, and React Router's scroll restoration
puts a new page at the top and a page reached with Back where it was. Lists in
the page use `usePageVirtualizer` instead of TanStack's `useWindowVirtualizer`:
it starts the virtualizer from the window's offset when it attaches, so a list
rendered during navigation does not scroll back to the previous page's offset.
A virtual row can unmount while one of its overlays is open, so a row's "…"
menu on phones only opens the shared action sheet (`<ActionSheetHost/>`)
rather than owning a Drawer of its own.

## Player and PWA

One audio element plays the current track while a second one buffers the next
track about 20 seconds before the end; the two swap when the track ends. For
gapless playback the second one is told to play a little earlier, by the time
an element takes until it is heard, which the engine measures. On
iOS a single element plays everything, because WebKit requires a user gesture
per element. With the smart crossfade the next track starts earlier, under the
fade-out of the current one, where the server measured the sound of both to
start, fade, and end. Streams load lazily: while paused, changing tracks only updates
the UI. Media Session exposes metadata and transport controls to lock screens,
headsets, and car displays. The streaming quality setting chooses between
original files and transcoded streams; a server without ffmpeg always sends
the original.

When an entry fails to play, the engine first asks the server whether it is
there. A file that cannot be played is skipped; while the server is
unreachable, the entry and its position stay and playback goes on there once
the server answers. The rules are under *Playback failures* in
[contract §9.4](contract.md#94-ios-style-player).

`vite-plugin-pwa` generates the service worker and manifest from
`web/pwa.config.ts`. The service worker precaches the built app shell and
caches covers and their colors, under `/api/v1/cover` and the older `/api/cover`,
for offline browsing; streams, downloads, and the
event stream bypass it entirely. A new version waits for the listener to accept an update
prompt instead of reloading during playback. Pages, the tag editor, and the
languages other than English are separate chunks loaded when they are first
used. The precache holds all of them, so they work offline and keep matching
the running version until the listener accepts the update. Without a service
worker (plain HTTP), a page left open across a server update can ask for a
chunk that is gone; the page, the tag editor, and the language switch then
report it and offer to reload. The behavior contract for the
player is in [Design](../development/design.md#ios-style-player).

## Internationalization

Every user-visible string goes through i18next with `en`, `zh`, and `ja`
translations. The language follows the saved choice, then the browser
language, then English. Adding a string means adding it to every locale.

English is part of the main bundle, as the fallback. Every other language is
one chunk, loaded before the first render or before a switch takes effect, so
the interface never shows raw keys or a flash of English. If the chunk cannot
be loaded, the app starts in English, and a switch leaves the current language
in place with an error message.

## Development Server

`pnpm dev` serves the app on port 5173 and proxies `/api` and `/rest` to the
backend (`http://localhost:7650` by default; override with `RAINY_BACKEND`).
See [Local development](../development/local-dev.md).

## Related Docs

- [Design](../development/design.md)
- [Frontend guidelines](../development/frontend-guidelines.md)
- [Native API](native-api.md)
- [Testing](../development/testing.md)
