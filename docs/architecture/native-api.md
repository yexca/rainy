# Native API

The native API is the JSON API of Rainy's own web app and mobile apps. Other
players use the [Subsonic API](subsonic.md).

| Path | For | Stability |
| --- | --- | --- |
| `/api/v1` | Every client: browsing, playback, playlists, the queue, listening, and the account | Only grows; see [Compatibility](#compatibility) |
| `/api/manage`, `/api/admin` | The web app of the same version | None; may change with every release |
| `/api/health` | Monitoring | Stable |
| `/api` followed by a v1 endpoint | Pages and installed web apps from before v1 | Transitional; a later release drops it ([contract §7.10](contract.md#710-api-without-a-version)) |

Endpoint tables, request bodies, and response shapes are in
[contract §7](contract.md#7-native-api-api--json-contract), and the matching
TypeScript types are in
[contract §8](contract.md#8-typescript-contract-websrclibapitypests).

## Compatibility

`/api/v1` keeps every endpoint, parameter, accepted value, response field, and
error code it has, with the same meaning and default. It may gain endpoints,
optional parameters and fields, accepted values, response fields, and event
types. Clients therefore ignore response fields and event types they do not
know. Anything that would break a client needs `/api/v2`, with v1 kept beside
it.

- `apiRevision` in `GET /api/v1/auth/status` is a whole number that grows by
  one with every release that adds to v1. A client reads it before it relies on
  an addition, because a server ignores parameters and fields it does not know.
- `transcodeFormats` and `loudness` in the same response tell what the server's
  tools can do, which depends on the installation and not on the revision.
- `serverId` in the same response is a random id that a server gets at its
  first start and keeps. It is the same at every address of a server, so an
  app can tell before it signs in or sends a token that a home and a public
  address lead to the same one. It is public and proves nothing: another
  server can send the same id, so a token still belongs only on HTTPS or a
  trusted network. A restored or copied application-state directory keeps the
  id.
- v1 refuses with `400` a value that it does not understand, instead of
  guessing ([contract §7](contract.md#7-native-api-api--json-contract)), so a
  mistake shows during development and a value can get a meaning later.

`internal/api/testdata/v1.txt` lists what each revision takes, and
`TestV1Manifest` compares it with the code. It fails when a listed line is gone
or different, and when the code takes something that is not listed. To add to
v1, put the new lines under a new `revision` in that file and raise
`apiRevision` in `internal/api/v1.go`; the test prints the lines and the
checksum. The last revision can still change until a release contains it. An
addition to a response has no line of its own: note it there as a `#` comment.

## Samples

[`internal/api/testdata/v1`](../../internal/api/testdata/v1) shows what every
endpoint of v1 takes and answers, recorded from a server with a small made-up
library. An app copies the folder into its own tests and decodes each file, so
a mismatch shows without a running server.

- Each `.json` file is one complete answer. `error*.json` are error answers,
  and `events.txt` is the start of the event stream.
- `requests.json` lists the requests in the order they were made, with the
  body, the status, and the file of the answer (`answer`). An answer that is
  not JSON, such as audio, has a `contentType` instead. v1 accepted every
  body there that has a success status, so an app can compare them with what
  it sends.
- Ids and times are the same in every recording. A list in random order is
  sorted by id, and secrets are placeholders such as `example-token`.

`TestV1Samples` makes the requests again and fails when an answer differs, when
an endpoint has no request, and with a clear message when an answer lacks a
field or a type that it had. After an addition to v1, write the samples again
and review the difference:

```sh
go test ./internal/api -run TestV1Samples -update
```

## Authentication

- The web app signs in with `POST /api/v1/auth/login`, which sets the HttpOnly
  `rainy_session` cookie (`SameSite=Lax`, `Secure` when the request arrived
  over HTTPS, or with `X-Forwarded-Proto: https` behind `RAINY_TRUST_PROXY`).
- An app signs in with `POST /api/v1/auth/token` and a name for its device. The
  answer holds the session token and never sets a cookie. The web sign-in is
  the reverse: it sets the cookie and never returns the token, so no script on
  a page can read it. Both check the same credentials and two-factor codes
  under the same limits.
- Any request may send `Authorization: Bearer <token>`, where the token is a
  session token or the user's API key. Such a request uses only that token: a
  session cookie sent with it is ignored, also when the token is invalid.
  Other schemes, such as the `Basic` header of a reverse proxy, change
  nothing.
- `GET /api/v1/me/sessions` lists the user's signed-in devices, and `DELETE`
  ends one or all others. An ended session's token stops working at once.
  Each device has an id made for this list, so no response carries a token,
  its hash, or the browser's user agent
  ([contract §7.1](contract.md#71-auth--me)).
- `/api/v1/me/preferences` holds the settings a user has on every device: which
  songs to leave out of queues and recommendations. The server applies them to
  the daily and weekly mix and the song picks. A client applies them to the
  queues it builds and passes them, under the same names, to
  `/api/v1/recommend/next` as `filter`
  ([contract §7.1](contract.md#71-auth--me)).
- Sessions use a sliding expiry controlled by `RAINY_SESSION_TTL`.
- With `RAINY_MODE=development`, `/api` requests without valid credentials
  act as the development user (`RAINY_DEV_USER`); see
  [Configuration](../operations/configuration.md).
- With `RAINY_MODE=demo`, every `/api` request is the demo account whatever
  credentials it carries, and requests that would change something answer
  `403 demo_read_only` before a handler runs; see
  [Demo mode](../operations/configuration.md#demo-mode).
- `GET /api/v1/auth/status` reports whether the server is initialized and
  whether it is a demo (`demo`). On a demo server, `GET /api/v1/demo` returns
  the copyright contact and the music credits the web app shows visitors.
  `POST /api/v1/auth/setup` creates the first administrator and is rejected once
  any user exists. It also needs `setupCode`, the one-time code the server
  prints in its log and writes to `setup-code.txt` in the data folder at
  startup while no user exists (`401 setup_code_invalid` when missing or
  wrong); no response carries the code, and once setup succeeds it stops
  working and the file is deleted.
- Failed sign-ins, on the web and in apps together, are rate limited in
  memory: 10 failures within 10 minutes for one client IP or one username lock
  that key for 5 minutes. Password
  changes and turning two-factor sign-in on or off share a limit of their
  own, so a stolen session cannot guess the password: 5 wrong passwords or
  codes within 15 minutes lock them for that user for 15 minutes. Wrong setup
  codes have theirs: 5 within 15 minutes lock that client IP out of setup for
  15 minutes.

## Authorization

Three guards protect the routes:

| Guard | Applies to |
| --- | --- |
| Signed-in user | Their profile, preferences, password, API key, and signed-in devices; browsing, search, streaming, covers, lyrics, favorites, ratings, playlists, queue, radio stations, program shows, their own bookmarks of tracks they can read, events, their own listening report and history, mixes, the daily and weekly mixes and song picks, and their own scrobbling accounts |
| Manager (`canManage` or administrator) | `/api/manage/*`: tags, tag rebuild, covers, lyrics, rename, active libraries without host paths, placement, upload, online metadata lookup, link and online music downloads, downloads held for review, delete, trash, missing-track purge, folders, program folders, doctor, encoding repair, and history |
| Administrator | `/api/admin/*`: users, libraries, scans, server settings, statistics, system information, cache, yt-dlp and its cookies, scrobbling credentials, and music sources; plus creating, editing, and deleting radio stations under `/api/v1/radios` |

Downloads additionally require the user's download permission (administrators
always have it) and the `enableDownloads` server setting. `GET /api/v1/auth/status`
reports that decision for the signed-in user as `mayDownload`, and the web app
shows download actions only while it is true. Only a playlist's
owner or an administrator can modify it (others get `403`); someone else's
private playlist answers `404`.

## Conventions

- Errors use an HTTP status plus
  `{"error":{"code":"<code>","message":"<text>"}}`. The `readonly` code (409)
  means the music files are not writable by the server. The `outdated` code (409)
  means that something newer is stored and nothing was changed.
- Every `429` carries `Retry-After`, the seconds until the request is worth
  repeating.
- Several devices can write the same queue, bookmarks, stars, ratings, and
  playlists without overwriting each other's newer changes. A client sends how
  long ago the user made a change to the queue, a bookmark, a star, or a rating
  (`ageMs`), and the version of the playlist it reordered or removed songs from
  (`ifVersion`); a write based on something older is answered `outdated`. Both
  are required ([contract §7.4](contract.md#74-playlists--queue--radio)).
- A star, a rating, and a change to the queue or to the songs of a playlist
  need all their fields. A request that lacks one is refused, so a mistake in a
  client never empties a list or takes a star away.
- Lists accept `offset`, `limit` (default 50, maximum 1000 unless the contract
  gives an endpoint a lower cap), `sort`, and `order`, and return
  `{"items":[...],"total":N}`. A list with `sort=random` is paged with a
  `seed`, which gives every page from the same order.
- `/api/v1/artists/index` returns the A–Z letters of the artist list sorted by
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
  folder, or the starred items includes them. `programs` overrides either
  default.
  `/api/v1/programs` lists the shows with the user's progress, and
  `/api/v1/bookmarks` keeps the position in each episode, shared with Subsonic
  bookmarks. `/api/v1/albums/{id}` gives a show's episodes in playing order with
  these positions ([contract §7.2](contract.md#72-library)).
- Tracks carry `releaseDate`, the date or year of their tags in one form, so
  clients don't read the raw `date`. `/api/v1/years` lists the years of the
  library with their song and album counts.

## Media Endpoints

- `/api/v1/stream/{trackId}` serves the original file with HTTP range support, or a
  chunked transcode when a format or bitrate is requested. Without ffmpeg, a
  requested format that needs a transcode answers `503`.
- `/api/v1/cover/{coverArtId}` serves resized covers. Versioned IDs are cached as
  immutable, so a changed cover gets a new URL instead of a stale cache entry.
- `/api/v1/cover/{coverArtId}/colors` returns the cover's main and vivid colors and
  a coarse grid of its colors, so that no client reads the pixels. Palettes are
  the client's part, because they depend on its theme
  ([contract §5.9](contract.md#59-artwork)).
- `/api/v1/events` is a server-sent event stream (`scan`, `library`,
  `nowPlaying`) with a keep-alive comment every 25 seconds and
  `X-Accel-Buffering: no` for nginx-based proxies
  ([Reverse proxy](../operations/reverse-proxy.md#requirements-for-any-proxy)).

## Changing the API

Change the Go handler, `web/src/lib/api/types.ts`, `endpoints.ts`, and the
contract in the same change; an addition to v1 also follows
[Compatibility](#compatibility) and updates the [samples](#samples). A route of v1 declares every parameter and the
body it takes, as [contract §5.12](contract.md#512-app--server) describes.
`internal/model/contract_test.go` and
`internal/app/contract_test.go` lock the Go JSON field names to the field
lists in the contract, so a renamed field fails the backend tests.

## Related Docs

- [Subsonic](subsonic.md)
- [Library management](library-management.md)
- [Frontend](frontend.md)
