# Security

Rainy is a personal music server with accounts. Library data and media require
sign-in, and only managers and administrators can change files. Rainy is still
designed for home and small-group use: keep it on a trusted network or behind
HTTPS, and limit who can reach it.

This document is for operators. For vulnerability reporting, use the
[Security Policy](../../.github/SECURITY.md); for implementation rules, use
[Secure development](../development/security.md).

## Network Exposure

The default Compose mapping publishes port 7650 on every host interface. To
reach Rainy only from the Docker host (for example, behind a local reverse
proxy), bind it to loopback in the Compose file:

```yaml
ports:
  - "127.0.0.1:7650:7650"
```

For remote access, prefer a VPN such as Tailscale or WireGuard, or a reverse
proxy with HTTPS; see [Reverse proxy](reverse-proxy.md). Do not forward port
7650 from your router over plain HTTP: passwords, session cookies, and Subsonic
credentials would cross the internet unencrypted.

## Accounts and Roles

- Creating the administrator account on a new instance needs a one-time setup
  code that Rainy prints in its server log at startup and writes to
  `setup-code.txt` in the data folder, readable only by its owner; the web
  app never shows it
  ([Getting started](../user/getting-started.md#1-create-the-administrator)).
  Someone who reaches the port before you cannot claim the instance without
  it, and neither can a web page that points its own name at the server (DNS
  rebinding) from your own browser. Until the administrator exists, treat the
  log and that file as secrets: anyone who can read either can create that
  account. Five wrong codes within 15 minutes lock that client address out of
  setup for 15 minutes. Each start makes a new code, and once the
  administrator exists the code stops working and the file is deleted.
- Use strong, unique passwords. Rainy only enforces a minimum of 4
  characters, so choose much longer ones yourself.
- Give the **manager** permission only to people you trust with your files:
  managers can edit tags, rename, upload, and delete (to the trash).
- Downloads are governed by the per-user download permission and the global
  **Allow downloads** setting.
- An administrator can reset another user's password, which also ends all of
  that user's web sessions and revokes their API key and app password. The
  `rainy user reset-password` command does the same from the host. Their own
  password is changed only in **Settings → Account** with the current one, so
  a stolen session or API key cannot set a new password and keep the account.
- `RAINY_MODE=development` signs every native API request without a valid
  session in as `RAINY_DEV_USER`, an administrator by default. Use it only for
  a local preview; never on a server anyone else can reach. It answers only
  requests addressed to `localhost`, a name under `.localhost`, an IP
  address, or a name in `RAINY_DEV_HOSTS`, so other web pages cannot reach it
  through DNS rebinding; that does not make it safe to expose.
- `RAINY_MODE=demo` lets anyone browse and play the server's libraries and
  open its administration pages, and refuses every change; see
  [Demo mode](configuration.md#demo-mode). Everything in its libraries and the
  names of its accounts are public, so give it a data directory and music made
  for showing, never a production library. `RAINY_DEMO_CONTACT` and
  `credits.json` are public too.

## Sessions and Rate Limiting

Web sessions use an HttpOnly, `SameSite=Lax` cookie with a sliding lifetime of
`RAINY_SESSION_TTL` (default 30 days). The cookie is marked `Secure` when the
request arrived over HTTPS or, with `RAINY_TRUST_PROXY=true`, with
`X-Forwarded-Proto: https`.

Apps that use Rainy's own API sign in with the same password, two-factor code,
and limits, but hold a session token that they send in an
`Authorization: Bearer` header. Whoever has the token is signed in as that
user, so it belongs in the app's protected storage and needs HTTPS outside a
trusted network. Each such session lasts as long as a web session.

**Settings → Account → Signed-in devices** lists a user's web and app sessions
with the address and time of the sign-in and the last use. Users can log out
one device or all others there; it takes effect at once. Rainy stores the name
an app gives its device and, for browsers, derives one such as
`Firefox · Windows` from the user agent; either is what the client claims, not
proof of what it is. Subsonic apps and API keys have no session and are not in
the list: change the password, or revoke the app password or API key, to shut
them out.

A reverse proxy must not add an `Authorization: Bearer` header of its own:
Rainy then uses only that token and ignores the session cookie, so nobody can
sign in on the web. HTTP Basic authentication at the proxy is fine.

Failed sign-ins are limited in memory: 10 failures within 10 minutes for one
client address or username lock it for 5 minutes. Subsonic authentication
allows 20 failures in the same window; failed Subsonic API keys count against
the client address. The counters reset when Rainy restarts. Behind a reverse proxy, set
`RAINY_TRUST_PROXY=true` so the limit applies per real client instead of to the
proxy. Never enable it when clients can reach Rainy directly, because they
could then choose their own address.

## Two-Factor Sign-In

Each user can turn on two-factor sign-in in **Settings → Account**: signing
in on the web then asks for a time-based code (TOTP, RFC 6238) from an
authenticator app after the password. Each code works once, and wrong codes
count against the sign-in limit above. Turning it on signs the user's other
browsers out.

Wrong codes also have a budget of their own per user: after 5 wrong codes the
code step locks for 15 minutes, even for the right code, and each further lock
doubles, up to 24 hours. A correct code, a password change or reset, and an
administrator's two-factor reset clear it; so does a day without a wrong code
after the last lock ends. Codes are checked only after the correct password,
so nobody without it can spend the budget or lock the user out, and users
without two-factor sign-in are never affected. Someone who has the password
gets a handful of guesses a day instead of thousands; change a password that
may have leaked. Turning two-factor sign-in off in **Settings → Account**
counts its code against the same budget. The budget is kept in memory and
resets when Rainy restarts.

While it is on, Subsonic clients cannot use the account password: they sign
in with a random app password the server generates, or with an API key. A
leaked account password therefore does not open the account from a Subsonic
client. A request signed in with the app password cannot create, change, or
delete users or change passwords; those changes are made in the web app.
Making a new app password stops the old one at once, and every change or reset
of the account password revokes it. An API key, by contrast, is not a
password: it keeps working without a code on the web API and in Subsonic
clients until it is revoked in **Settings → Apps** or the password changes, so
revoke it when you turn two-factor sign-in on if it may have leaked.

An administrator can turn two-factor sign-in off for another user who lost
their authenticator in **Admin → Users**. Administrators turn off their own
only in **Settings → Account**, with the password and a current code, so a
stolen session cannot remove it. When the only administrator loses their
authenticator, turn it off from the host:

```sh
docker compose exec rainy rainy user reset-totp <username>
```

The user then signs in with the password alone and can turn two-factor
sign-in on again with a new secret.

## Subsonic Credentials

Subsonic clients send either the password (plain or hex-encoded) or a salted
MD5 token on every request, often in the URL. Use HTTPS for any client outside
your home network. Prefer OpenSubsonic API keys where the client supports
them: each user has at most one key, which can be regenerated or revoked in
**Settings → Apps** without changing the password. With two-factor sign-in on,
clients without API keys use the app password instead of the account password.

## Stored Secrets

- `secret.key` (created with owner-only permissions on first start) encrypts
  stored passwords with AES-256-GCM, together with two-factor secrets, app
  passwords, the Last.fm shared secret, linked scrobbling credentials, and
  yt-dlp sign-in cookies and the bilibili refresh token. Passwords and app
  passwords are reversible by design because Subsonic token authentication
  requires them. Anyone with both `rainy.db` and `secret.key` can recover every
  password and app password.
- Session tokens and API keys are stored only as SHA-256 hashes.
- Restrict access to the data folder, and treat backups of it as sensitive.
  See [Database](database.md#backups).

## Filesystem and Container Boundaries

- Mount only your music at `/data` and a dedicated folder at `/config`. Never
  mount a host root, home directory, or the Docker socket.
- Every file operation is confined to the library roots, and libraries may not
  overlap the data directory or each other.
- Mount the music read-only (`:ro`) if nobody should edit files through Rainy.
- The container runs as root by default. Set a nonzero `PUID:PGID` or explicit
  `user:` to run as an unprivileged user. Web file edits and deletion require
  two confirmation stages; these do not replace API authorization or mount permissions.
- The default Compose file enables `no-new-privileges:true` and bounds memory,
  process count, and container log size; see
  [Resource limits and logging](docker.md#resource-limits-and-logging).
- Keep the image up to date; see [Docker](docker.md#upgrade).

## Outbound Requests

Rainy makes no outbound requests by default. Online metadata lookup, yt-dlp
downloads, online music, and scrobbling are administrator settings that are
off by default; each sends data only as described in
[Privacy](../privacy.md). Music source scripts run on the server and may
reach only public internet addresses, never loopback, private, or reserved
ones. Import only scripts you trust.

## Known Limitations

- The service worker's cover cache survives sign-out on a shared device. Use a
  private browser profile on shared computers.

## Logs and Diagnostics

Logs may contain usernames, client addresses, library paths, and file names.
Redact them before sharing, and never post a database, `secret.key`, session
cookie, or API key in an issue. See [Privacy](../privacy.md).

## Related Docs

- [Configuration](configuration.md)
- [Reverse proxy](reverse-proxy.md)
- [Security Policy](../../.github/SECURITY.md)
- [Security documentation map](../security/index.md)
