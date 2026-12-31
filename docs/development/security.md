# Secure Development

Rainy has direct write access to an operator's music collection. Security work
must therefore protect both the usual web boundaries and the files themselves.
Read the repository [Security Policy](../../.github/SECURITY.md) and
[Deployment security](../operations/security.md) before changing
authentication, file handling, or anything reachable without sign-in.

This document is for contributors changing the codebase. Operators should use
[Deployment security](../operations/security.md), and vulnerability reporters
should use the [Security Policy](../../.github/SECURITY.md).

## Trust Boundaries

- Unauthenticated clients may reach only the app shell, `GET /api/health`,
  `GET /api/v1/auth/status`, sign-in on the web (`POST /api/v1/auth/login`) and
  in apps (`POST /api/v1/auth/token`), sign-out, and `POST /api/v1/auth/setup`
  while no user exists, which also needs the setup code from the server log or
  data folder.
  Everything else requires an authenticated user.
- Listeners may read the library and change only their own state (favorites,
  ratings, playlists, queue, bookmarks, profile, password, API key, and
  signed-in devices).
- A listener limited to some libraries or folders reads only those. The limit
  is the store's library scope set with the authenticated user, not a handler
  check: raw SQL outside the store uses `store.TracksFrom`, `AlbumsFrom`, or
  `ArtistsFrom`, and an id outside the scope answers as unknown. Folder paths
  are inlined into the scope's SQL as quoted literals, so they are validated
  with `model.CleanFolderPath` before they are stored or used.
- Managers may change files through `/api/manage`. Administrators also manage
  users, libraries, scans, and server settings.
- Library roots and the data directory are trusted operator mounts. Paths from
  requests, tags, uploads, archive names, and the database remain untrusted.
- Outbound requests leave the server only for the optional features described
  in [Outbound Requests](#outbound-requests).

## Outbound Requests

Rainy makes no outbound request unless an administrator turns on the setting
of the feature that needs it; every such setting is off by default. Every
client comes from `outbound.NewClient` (`internal/outbound`), which takes an
explicit redirect policy (`outbound.Redirects`: none, or a maximum count with
an HTTPS-only or no-downgrade flag and a host check), applies the environment's
`HTTPS_PROXY`/`HTTP_PROXY`, and bounds dial and response-header time. A
package may pass its own transport, as `internal/lxmusic` does with its
guarded one. `TestOutboundClientsUseThisPackage` fails when production code
builds an `http.Client` any other way or uses `http.DefaultClient`,
`http.DefaultTransport`, or the package-level request helpers (`http.Get`,
`http.Head`, `http.Post`, `http.PostForm`). There is no global egress
policy: each package below adds its own controls.

| Package | Admin setting | Destinations | Package-specific controls |
| --- | --- | --- | --- |
| `internal/metasearch` (online metadata in the tag editor and group members; managers search) | `onlineMetadata` | Fixed API URLs of NetEase Cloud Music, QQ Music, Kugou, Kuwo, the iTunes Search API, and the MusicBrainz artist API | Redirects stay on the same host (at most three) and never leave HTTPS once a request reached it (Kugou's search is plain HTTP); covers are fetched only from the provider image hosts in `coverHosts`; MusicBrainz requests are spaced one second apart, carry an identifying user agent, and are retried at most twice when MusicBrainz answers busy with a `Retry-After` of five seconds or less |
| `internal/ytdlp` (link downloads; managers submit links, administrators install yt-dlp) | `ytdlpEnabled` | YouTube, bilibili, and SoundCloud through yt-dlp; GitHub for the yt-dlp binary; `b23.tv` and `on.soundcloud.com` share links | See below |
| `internal/lxmusic` (online music; administrators import source scripts) | `lxSourcesEnabled` | Catalogue search APIs, script links, and whatever source scripts request | Public internet addresses only, checked on the URL, after DNS resolution on every dialled address, and on every redirect (at most five, never from HTTPS back to plain HTTP); the refused ranges are in [contract §5.15](../architecture/contract.md#515-lxmusic); a configured proxy's own address is exempt, and what is asked of it is resolved and checked first; a script's `Host` header must name the URL's host and port, since a proxy fetches the host it names |
| `internal/scrobble` (Last.fm and ListenBrainz) | `lastfmEnabled`, `listenBrainzEnabled` | The fixed Last.fm and ListenBrainz API URLs | Redirects are never followed |

Every outbound client keeps these rules:

- Bound each request: a dial timeout plus a request or response-header
  timeout, and read every response body through a size cap
  (`outbound.ReadAll`).
- Use fixed endpoint URLs and pass user input only as an encoded parameter.
  Validate provider and song ids before they reach a request.
- Report failures by host. Errors drop Go's `*url.Error` wrapper, whose
  message repeats the full URL and may carry tokens.
- Treat every response as untrusted text.
- Add any new outbound host to [Privacy](../privacy.md) and, when it
  appears in tracked files, to `scripts/privacy-allowlist.json`.

yt-dlp runs with a fixed argument list (`--ignore-config`,
`--no-plugin-dirs`, the generic extractor disabled, the link last after `--`),
only for links whose host exactly matches the YouTube, bilibili, and
SoundCloud allow list, and writes only into its work directory. It gets an
allow-listed environment ([contract §5.14](../architecture/contract.md#514-ytdlp)),
so no secret in the server's environment reaches it. Rainy resolves
a `b23.tv` or `on.soundcloud.com` share link itself without following the
redirect and accepts it only when it points at a link of the same site. The
yt-dlp binary comes from the official GitHub release:
Rainy reads the latest tag from the GitHub API, builds the download URLs from
that validated tag instead of following a URL from the response, follows
redirects only over HTTPS to GitHub hosts, and verifies the binary against
`SHA2-256SUMS`. Sign-in cookies are credentials: keep them encrypted, out of
every API response, log line, and error message, and give each run a private
copy that is deleted with its work directory.

lx-music source scripts are third-party code imported by an administrator.
They run in a goja interpreter with only the lx-music API (no `require`, file
system, processes, or `fetch`). Every run of script code is stopped after
10 s and the interpreter discarded at once. The call stack holds at most
10,000 frames, so deep recursion through built-in callbacks such as
`forEach` fails the call instead of overflowing the Go stack, which would end
the process. A regular expression match that needs lookahead or
backreferences gives up after 1 s and counts as no match, because that
matcher ignores the interrupt. Request bodies and responses are bounded.
Other built-in functions also run to completion once started: `JSON.stringify`
or `join` of a value nested a hundred thousand levels deep takes seconds to
minutes, and its goroutine keeps a CPU core busy until it returns even though
the interpreter is already discarded. Memory use is not bounded, which is why
only administrators can import scripts. No endpoint returns a script, and songs sent back by clients
are validated before their ids reach a script.

Scrobbling sends only the plays, "now playing" updates, and loved tracks of
users who linked an account. The browser, never the server, opens the Last.fm
sign-in page, and the returned token is accepted only with the random `state`
issued to the same user. Last.fm session keys, ListenBrainz tokens, and the
Last.fm shared secret are credentials: keep them encrypted with `secret.key`,
out of every API response, log line, and error message.

## Filesystem Operations

- Build every absolute path with `util.SafeJoin(root, rel)`. It rejects
  absolute input, `..`, NUL bytes, and anything outside the root; the exact
  rules are in [contract §5.3](../architecture/contract.md#53-util). Use the
  link-aware helper `EnsureWithinRoot` before reading or moving images and
  other files found by pattern. It resolves symbolic links and Windows
  directory junctions and mount points itself, because
  `filepath.EvalSymlinks` does not resolve junctions and `os.Lstat` reports
  them as irregular files, not `fs.ModeSymlink`. Code that decides whether
  to follow a directory entry tests `util.IsLink`, never `fs.ModeSymlink`
  alone.
- Follow a link found while walking only when it resolves inside the library
  root, as the scanner does; see
  [Links](../architecture/library-management.md#links).
- Never touch files outside a library root or the data directory. A library
  may not overlap the data directory or another library.
- Hold the scanner's library lock across a mutation and its rescan, write an
  `edit_log` row, and move deletions to the trash instead of removing files.
  See [Library management](../architecture/library-management.md).
- Treat a read-only mount as a normal condition and return the `readonly`
  error.
- Bound resource use: uploads stream to the data directory's `tmp` folder
  under per-file, per-request, and file-count limits; image decoding,
  resizing, and ffmpeg processes stop when the request is cancelled.
- Run ffmpeg and ffprobe with a fixed argument list and the input as an
  absolute `file:` URL, never through a shell and never with user input as an
  option.

## Authentication and Authorization

- Enforce permissions in the backend with the auth guards. A hidden button is
  not authorization.
- Session tokens and API keys are credentials. Store only their SHA-256 hash,
  and never place them in URLs (Subsonic query authentication is the protocol's
  own exception), logs, or error messages. Only `POST /api/v1/auth/token`
  returns a session token: a response that sets the session cookie never
  carries it, so a script injected into a page cannot take it along. The
  device list names sessions by `auth.SessionID`.
- Read the credential of a native API request only through
  `auth.RequestToken`. A bearer token replaces the session cookie completely;
  falling back to the cookie would act on another session than the client
  meant, and a made-up token would exempt a cookie request from the
  cross-origin check below.
- Passwords are stored encrypted with `secret.key` because Subsonic token
  authentication needs them. Never log or return them, and never weaken the
  AES-GCM encryption or the key's file permissions.
- A Subsonic token (`t`+`s`) or API key is a bearer value that clients put in
  stream URLs, which reach casting devices and proxy logs. Subsonic methods
  that change credentials, roles, or users call `requireAccountAuth`, which
  accepts only `u` + `p` (error 42 otherwise) and refuses the app password of
  a user with two-factor sign-in; a new method of that kind calls it too.
- `RAINY_MODE=development` removes authentication from the native API. It is
  for the loopback-only development stack; never enable it in the production
  Compose file, the image defaults, or any example meant for operators. A page
  whose name an attacker points at the server after it loads (DNS rebinding)
  is same-origin with it and passes the cross-origin check, so in development
  mode `devHostGuard` (`internal/server/devhost.go`) answers every path with
  `403 forbidden` unless `Host` is `localhost`, a name under `.localhost`, an
  IP address, or listed in `RAINY_DEV_HOSTS`: browsers never send a loopback
  name to DNS or resolve an IP address. Production and demo serve any `Host`.
  Before the first user exists, the same trick reaches a production server's
  `POST /api/v1/auth/setup`, which is why setup needs the one-time setup code:
  `cmd/rainy` prints it in the server log, `app.New` writes it to an
  owner-only file in the data folder, and no response carries it, so a page
  in the operator's browser cannot read it
  ([Accounts and Roles](../operations/security.md#accounts-and-roles)).
- `RAINY_MODE=demo` ([Demo mode](../operations/configuration.md#demo-mode))
  fails closed. `/api` refuses every method but `GET`, `HEAD`, and
  `OPTIONS` before routing, except the read-only POSTs in `demoReadPosts`
  (`internal/api/demo.go`); a new POST that only computes an answer goes
  there. A new `GET` that contacts another server goes in
  `demoOutboundReads`, and its setting goes in `app.DemoSettings`. Every
  Subsonic method is registered as a read (`rd`) or a write (`wr`); a method
  that changes anything, even only the caller's own state, is a write and is
  added to `subsonicWrites` in `internal/subsonic/demo_test.go`. A new
  response field holding a host path, an email address, or a credential is
  left out in demo mode. The operator's `credits.json` and
  `RAINY_DEMO_CONTACT` reach the web app as links, so the server accepts only
  `http(s)` links without credentials there (and a bare email address for the
  contact), and the web app renders any other value as plain text.
- Keep the sign-in and Subsonic rate limits in place. Behind a proxy they
  depend on `RAINY_TRUST_PROXY`, which trusts only the last `X-Forwarded-For`
  hop or, without one, `X-Real-IP`: Caddy, Traefik, Apache, HAProxy, and
  AWS ALB append to `X-Forwarded-For` but pass on an `X-Real-IP` header as the
  client sent it. `True-Client-IP` is ignored.
- State-changing endpoints must use a non-GET method so the `SameSite=Lax`
  session cookie cannot be used for cross-site writes. Because that cookie
  still reaches sibling ports and subdomains, `/api` also refuses every
  request other than `GET`, `HEAD`, and `OPTIONS`, sign-in and setup
  included, whose `Sec-Fetch-Site` is not `same-origin` or `none` (or,
  without that header, whose `Origin` names another host or port). Exempt are
  the `RAINY_DEV_CORS` origin and a request with a bearer token, for which the
  cookie does not count, since browsers never add a bearer token on their own.
  Another `Authorization` scheme or an empty bearer token exempts nothing.

## Responses and Content

- Serve user-provided images only with raster image content types and
  `X-Content-Type-Options: nosniff`; anything else is served as
  `application/octet-stream`.
- Tags, lyrics, file names, and playlist names are untrusted text. Render them
  through React, never as raw HTML.
- API errors use stable codes and short messages. Log details server-side at
  an appropriate level; do not return stack traces or host paths to clients.

## Dependencies and Build Integrity

- Keep `CGO_ENABLED=0` and pure-Go dependencies; see
  [ADR-0001](../decisions/ADR-0001-pure-go-runtime.md).
- After changing Go modules, run `go mod tidy`, `make backend-verify`, the
  backend tests, and `make backend-vuln`.
- After changing the web lockfile, run `make frontend-audit`.
- A pull request that changes `go.mod`, `go.sum`, or a web manifest or
  lockfile must also pass the matching advisory audit in CI; the daily
  [Dependency audit](ci.md#dependency-audit) covers `main`.
- Pin third-party GitHub Actions to full commit SHAs and give workflows the
  least permissions they need.
- Keep CI commands in Makefile targets and follow the fail-closed result plan
  in [CI and release automation](ci.md). Only planned-out jobs may be skipped;
  release publication requires VERSION, release notes, main ancestry, and a
  successful Full run for the exact commit.

## Secrets and Public Data

- Never commit `.env` files with real values, databases, `secret.key`, logs,
  media, or personal paths. `.gitignore` is a convenience, not a secrecy
  boundary.
- Use reserved examples in code, tests, and docs: `example.com` or `.invalid`
  domains, `192.0.2.0/24` addresses, `/path/to/music`, and placeholder
  credentials. See [Testing](testing.md#test-data).
- Run `make sensitive-check` before committing and review the staged diff.

## Review Checklist

For a security-relevant change, record:

1. The asset and trust boundary affected.
2. Which roles may perform the action and which must be refused.
3. The failure behavior and whether it fails closed.
4. The smallest regression tests for the boundary.
5. Whether [SECURITY.md](../../.github/SECURITY.md), deployment guidance, or
   [Privacy](../privacy.md) must change.

Do not publish exploit details for an undisclosed vulnerability in a normal
issue or pull request. Use GitHub Private Vulnerability Reporting as described
in the Security Policy.

## Related Documentation

- [Backend](../architecture/backend.md)
- [Testing](testing.md)
- [Privacy and data handling](../privacy.md)
