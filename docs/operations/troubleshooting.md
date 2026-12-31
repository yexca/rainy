# Troubleshooting

Start with the container log: `docker compose logs --tail=200 rainy`. Rainy and
its entrypoint explain most permission and configuration problems there.

## The Page Does Not Open

- Check that the container is running: `docker compose ps`.
- Confirm the port mapping. The host side (`RAINY_HOST_PORT`, default `7650`)
  must not be used by another service, and the NAS firewall must allow it.
- If the health check stays unhealthy, make sure `RAINY_ADDRESS` and
  `RAINY_PORT` are not overridden inside the container; the check connects to
  `127.0.0.1:7650`.
- A configuration error, such as an invalid duration, stops startup with a
  message naming the variable.

## The Library Is Empty

- Open **Admin → Libraries** and check that a library exists, that its path
  is `/data`, and that the folder exists. A new instance has no library until
  an administrator adds one.
- Check that `RAINY_MUSIC_PATH` points at the right host folder.
- Check that `PUID:PGID` can read it. The log reports a folder that is not
  readable.
- Folders containing a `.rainyignore` file, hidden folders, and NAS system
  folders (`@eaDir`, `#recycle`, `#snapshot`, `$RECYCLE.BIN`, `lost+found`) are
  skipped. See [Library](../user/library.md#what-gets-scanned).
- After fixing the problem, start a scan from **Admin → Libraries**.

## New Music Does Not Appear

Files uploaded or edited through Rainy appear immediately. Music copied into a
library folder outside Rainy appears after a scan: start one from **Admin →
Libraries**, rescan one folder from **Tracks → Folders**, or turn on
**Automatic scan** on **Admin → Libraries**.

## Management Reports Read-Only Files

The music volume is mounted with `:ro`, or `PUID:PGID` lacks write permission
on the files. Check the NAS shared-folder permissions and the file owners, for
example with `ls -ln /path/to/music/<album>`. See
[Docker](docker.md#permissions-puid-and-pgid).

## Tracks Show as Missing After a Disk or Share Went Offline

Rainy refuses to scan a library whose root is missing, unreadable, or suddenly
empty, so a disconnected share does not mark everything missing; the log says
`library unavailable` and names the root (for example, "refusing to mark them
missing (is the share mounted?)"). An unreadable or suddenly empty folder
inside a library is logged as a `scanner:` warning and its tracks are left
unchanged. The exact rules are in [Reliability](reliability.md#storage-and-scans).

Tracks marked missing come back automatically when their files reappear.
Purge them from **Maintenance → Doctor** only when the files are gone for good.

## A Subsonic Client Cannot Connect

- Enter the server address without `/rest`, and check `http` versus `https`.
- Try an API key if the password contains unusual characters.
- After repeated failures, sign-in is locked for 5 minutes: 10 failed web
  sign-ins or 20 failed Subsonic authentications within 10 minutes. Wait and
  retry.

See [Clients](../user/clients.md).

## Transcoding Does Not Work

The image includes ffmpeg. When running the binary yourself, install ffmpeg or
set `RAINY_FFMPEG_PATH`. **Admin → Status** shows whether ffmpeg was
found and its version. Without ffmpeg, Rainy streams original files.

## A Scan Reports Errors

Open **Error details** under the counters on **Admin → Libraries** to see
which files failed and why. For the full message, search the server log for
`scanner: cannot read tags` and `scanner: cannot save track`, or `scanning
library` for a library that was skipped:

```sh
docker logs rainy 2>&1 | grep -E "scanner: cannot|scanning library"
```

A file reported with the wrong extension plays once renamed to the extension
the list gives. A file reported as unsupported or corrupt also fails in other
players; replace it or convert it to a
[supported format](../user/library.md#supported-formats).
A permission error means `PUID:PGID` cannot read the file.

## Scan Progress Does Not Move

A reverse proxy is buffering `/api/v1/events`. Disable buffering for that path;
a rule for `/api/events` alone does not cover it in a proxy other than nginx.
See [Reverse proxy](reverse-proxy.md).

## Uploads Fail Through the Proxy

Raise the proxy's request body limit (`client_max_body_size` in nginx), or
upload through the LAN address.

## Playback Stops on iOS When the Screen Locks

Use the installed PWA, or keep the Safari tab open. iOS limits background web
audio; lock-screen playback usually works, but the system may suspend a page
that stays in the background for a long time. Native clients such as Amperfy
or play:Sub are more robust for long sessions.

## Log Times Are Wrong

Set `TZ`, for example `TZ=Asia/Tokyo`. The web app always shows times in the
browser's time zone.

## The Setup Code Is Refused

Each start makes a new setup code and only the latest one works. The data
folder always holds the latest; in the log, use the last matching line:

```sh
sudo cat config/setup-code.txt
docker compose logs rainy | grep setupCode
```

After five wrong codes, setup refuses that browser's address for 15 minutes.
Restarting Rainy ends the wait and prints a new code.

## A Forgotten Password

Reset it from the host. For a non-root deployment, add `-u <PUID>:<PGID>`
to match the configured runtime user:

```sh
docker compose exec rainy rainy user reset-password <username> '<new-password>'
```

## A Lost Authenticator

When a user who has turned on two-factor sign-in loses their authenticator,
another administrator turns it off in **Admin → Users**. For the only
administrator, turn it off from the host, adding `-u <PUID>:<PGID>` as above
for a non-root deployment:

```sh
docker compose exec rainy rainy user reset-totp <username>
```

## Related Docs

- [Docker](docker.md)
- [Configuration](configuration.md)
- [Reverse proxy](reverse-proxy.md)
