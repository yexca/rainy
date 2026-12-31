# Native API

The native API under `/api` is the JSON API used by Rainy's web app. It is not a
stable public API for third-party clients; use the [Subsonic API](subsonic.md)
for those. Endpoint tables, request bodies, and response shapes are in
[contract §7](contract.md#7-native-api-api--json-contract), and the matching
TypeScript types are in
[contract §8](contract.md#8-typescript-contract-websrclibapitypests).

## Authentication

- The web app signs in with `POST /api/auth/login`, which sets the HttpOnly
  `rainy_session` cookie (`SameSite=Lax`, `Secure` when the request arrived
  over HTTPS, or with `X-Forwarded-Proto: https` behind `RAINY_TRUST_PROXY`).
- Any request may instead send `Authorization: Bearer <token>`, where the token
  is a session token or the user's API key.
- Sessions use a sliding expiry controlled by `RAINY_SESSION_TTL`.
- With `RAINY_MODE=development`, `/api` requests without valid credentials
  act as the development user (`RAINY_DEV_USER`); see
  [Configuration](../operations/configuration.md).
- With `RAINY_MODE=demo`, every `/api` request is the demo account whatever
  credentials it carries, and requests that would change something answer
  `403 demo_read_only` before a handler runs; see
  [Demo mode](../operations/configuration.md#demo-mode).
- `GET /api/auth/status` reports whether the server is initialized and
  whether it is a demo (`demo`). On a demo server, `GET /api/demo` returns
  the copyright contact and the music credits the web app shows visitors.
  `POST /api/auth/setup` creates the first administrator and is rejected once
  any user exists. It also needs `setupCode`, the one-time code the server
  prints in its log and writes to `setup-code.txt` in the data folder at
  startup while no user exists (`401 setup_code_invalid` when missing or
  wrong); no response carries the code, and once setup succeeds it stops
  working and the file is deleted.
- Failed sign-ins are rate limited in memory: 10 failures within 10 minutes
  for one client IP or one username lock that key for 5 minutes. Password
  changes and turning two-factor sign-in on or off share a limit of their
  own, so a stolen session cannot guess the password: 5 wrong passwords or
  codes within 15 minutes lock them for that user for 15 minutes. Wrong setup
  codes have theirs: 5 within 15 minutes lock that client IP out of setup for
  15 minutes.

## Authorization

Three guards protect the routes:

| Guard | Applies to |
| --- | --- |
| Signed-in user | Their profile, password, and API key; browsing, search, streaming, covers, lyrics, favorites, ratings, playlists, queue, radio stations, program shows, their own bookmarks of tracks they can read, events, their own listening report and history, mixes, the daily and weekly mixes and song picks, and their own scrobbling accounts |
| Manager (`canManage` or administrator) | `/api/manage/*`: tags, tag rebuild, covers, lyrics, rename, active libraries without host paths, placement, upload, online metadata lookup, link and online music downloads, downloads held for review, delete, trash, missing-track purge, folders, program folders, doctor, encoding repair, and history |
| Administrator | `/api/admin/*`: users, libraries, scans, server settings, statistics, system information, cache, yt-dlp and its cookies, scrobbling credentials, and music sources; plus creating, editing, and deleting radio stations under `/api/radios` |

Downloads additionally require the user's download permission (administrators
always have it) and the `enableDownloads` server setting. `GET /api/auth/status`
reports that decision for the signed-in user as `mayDownload`, and the web app
shows download actions only while it is true. Only a playlist's
owner or an administrator can modify it (others get `403`); someone else's
private playlist answers `404`.

## Conventions

- Errors use an HTTP status plus
  `{"error":{"code":"<code>","message":"<text>"}}`. The `readonly` code (409)
  means the music files are not writable by the server. The `outdated` code (409)
  means that something newer is stored and nothing was changed.
- Several devices can write the same queue, bookmarks, and playlists without
  overwriting each other's newer changes. A client may send how long ago the
  user made a change to the queue or a bookmark (`ageMs`), and the version of
  the playlist it edited (`ifVersion`); a write based on something older is
  answered `outdated`. Both are optional
  ([contract §7.4](contract.md#74-playlists--queue--radio)).
- Lists accept `offset`, `limit` (default 50, maximum 1000 unless the contract
  gives an endpoint a lower cap), `sort`, and `order`, and return
  `{"items":[...],"total":N}`. A list with `sort=random` is paged with a
  `seed`, which gives every page from the same order.
- `/api/artists/index` returns the A–Z letters of the artist list sorted by
  name, with the list's filters and library scope, so the web app draws the
  letter rail and jumps to a letter's offset without loading every page.
- Every state-changing endpoint uses a non-GET method.
- Timestamps are unix milliseconds, and JSON arrays are never `null`.
- Batch management endpoints return `200` with per-item errors, so one
  read-only file does not hide the successful items.
- Tracks and albums carry `program`: the track lies in a program library or
  a program folder, or every present track of the album does. Program episodes stay out of the home
  page, random picks, recommendations, an artist's albums and top songs, and the
  default album, artist, and song lists; a list narrowed to ids, an album, a
  folder, or the starred items includes them, as does `programs=include`.
  `/api/programs` lists the shows with the user's progress, and
  `/api/bookmarks` keeps the position in each episode, shared with Subsonic
  bookmarks. `/api/albums/{id}` gives a show's episodes in playing order with
  these positions ([contract §7.2](contract.md#72-library)).
- Tracks carry `releaseDate`, the date or year of their tags in one form, so
  clients don't read the raw `date`. `/api/years` lists the years of the
  library with their song and album counts.

## Media Endpoints

- `/api/stream/{trackId}` serves the original file with HTTP range support, or a
  chunked transcode when a format or bitrate is requested.
- `/api/cover/{coverArtId}` serves resized covers. Versioned IDs are cached as
  immutable, so a changed cover gets a new URL instead of a stale cache entry.
- `/api/cover/{coverArtId}/colors` returns the cover's main and vivid colors and
  a coarse grid of its colors, so that no client reads the pixels. Palettes are
  the client's part, because they depend on its theme
  ([contract §5.9](contract.md#59-artwork)).
- `/api/events` is a server-sent event stream (`scan`, `library`,
  `nowPlaying`) with a keep-alive comment every 25 seconds and
  `X-Accel-Buffering: no` for nginx-based proxies.

## Changing the API

Change the Go handler, `web/src/lib/api/types.ts`, `endpoints.ts`, and the
contract in the same change. `internal/model/contract_test.go` and
`internal/app/contract_test.go` lock the Go JSON field names to the field
lists in the contract, so a renamed field fails the backend tests.

## Related Docs

- [Subsonic](subsonic.md)
- [Library management](library-management.md)
- [Frontend](frontend.md)
