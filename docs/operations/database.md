# Database

Rainy stores all of its state in SQLite, using the pure-Go `modernc.org/sqlite`
driver. There is no separate database server to run; see
[ADR-0003](../decisions/ADR-0003-sqlite-first.md).

## Location

```text
/config/rainy.db        (plus rainy.db-wal and rainy.db-shm while running)
/config/secret.key
```

On the host, these live in the folder configured by `RAINY_DATA_PATH`
(default `./config`). Outside Docker, the data directory is `RAINY_DATA_DIR`
(default `./config`).

## What Is Stored

| File or folder | Contents | Back up? |
| --- | --- | --- |
| `rainy.db` (with `-wal` and `-shm`) | Users, sessions with their device names, libraries, program folders, playlists, favorites, ratings, play history, skipped songs, plays too short to count, play queues, bookmarks and when they were deleted, radio stations, daily and weekly mixes, linked scrobbling accounts and plays waiting to be sent, imported music source scripts, settings, the library index, trash entries, and the edit history | Yes |
| `secret.key` | 32-byte key that encrypts stored passwords, the Last.fm shared secret, linked scrobbling credentials, and yt-dlp sign-in cookies | Yes. **Without it, every user must have their password reset** (see below). |
| `setup-code.txt` | The first-run setup code, only until the first administrator exists | No; each start writes a new one |
| `backups/` | Scheduled and CLI snapshots of the database and key (see [Backups](#backups)) | Copy them to other storage |
| `trash/` | Music files deleted in Rainy | Recommended |
| `ytdlp/` | yt-dlp installed by Rainy, its cache, and encrypted sign-in cookies | Optional; Rainy can install yt-dlp again |
| `cache/` | Resized cover images | No; rebuilt on demand |
| `tmp/` | Upload staging and running downloads | No |
| `staging/` | Downloads waiting in Add → Review, with their destination and source | Optional; they can be downloaded again |

The library index (tracks, albums, artists, genres) can be rebuilt by
rescanning, but favorites, ratings, playlists, play counts, and the edit
history cannot. Back up the whole database.

When `secret.key` is missing, Rainy creates a new one at startup and nothing
encrypted with the old key can be read: nobody can sign in until an
administrator resets each password with `rainy user reset-password` (see
[Docker](docker.md#command-line-tools)), the Last.fm shared secret must be
entered again, users must reconnect their scrobbling accounts, and yt-dlp
sign-in cookies must be pasted again.

## Migrations on Startup

Every start verifies that the recorded schema is a known contiguous prefix of the
embedded migrations, rejects a database from a newer or incomplete schema, and
applies any remaining migrations before the server listens. Before the first
pending migration of an existing database, Rainy takes a
[snapshot](#snapshots-before-upgrades). Each migration runs in its own
transaction; a failure rolls it back and stops startup with an error that names
the migration. Restore that snapshot or run the previous image in that case.
Migration rules for contributors are in
[Migrations](../development/migrations.md).

## Connection Settings

Rainy opens a reader pool (`query_only`, at least four connections or twice
the CPU count) and a single writer connection whose transactions take the
write lock up front (`BEGIN IMMEDIATE`). Every connection applies:

| Pragma | Value | Purpose |
| --- | --- | --- |
| `journal_mode` | `WAL` | Readers continue while the writer commits |
| `busy_timeout` | `10000` ms | Wait briefly for a competing writer |
| `foreign_keys` | `ON` | Enforce declared references |
| `synchronous` | `NORMAL` | Sync at WAL checkpoints rather than on every commit |
| `cache_size` | `-20000` (about 20 MB) | Page cache per connection |

The query planner relies on table statistics. At startup and after each scan
that refreshes the library totals, Rainy runs `PRAGMA optimize`, which
analyzes, with a row limit, only the tables that have no statistics yet or
whose size changed a lot since; failures are logged and do not stop startup or
the scan.

Closing the server checkpoints the WAL. Keep the data folder on a local disk:
SQLite over network file systems (NFS or SMB) risks locking problems and
corruption.

## Backups

### Scheduled Snapshots

While it runs, the server snapshots the database and `secret.key` once the
newest scheduled snapshot is older than `RAINY_BACKUP_INTERVAL` (default one
day), and keeps the newest `RAINY_BACKUP_KEEP` (default 7). It checks five
minutes after startup, then every quarter interval and at least hourly, so a
failed snapshot is retried at the next check and a stopped server catches up
soon after it starts again. Set `RAINY_BACKUP_INTERVAL=0` to turn them off;
see [Configuration](configuration.md#process-environment-variables).

Scheduled snapshots are named `auto-<UTC date>-<time>`, for example
`auto-20300101-030000`, and use the same format and checks as the CLI
snapshots below, so `rainy backup verify auto-20300101-030000` verifies one.
Pruning removes only older scheduled snapshots and scheduled directories that
an interrupted run left without a manifest; snapshots taken before upgrades or
library purges, or created with the CLI, are never removed by it, and do not
count as recent. Each
snapshot is a full copy of the database, so leave room for `RAINY_BACKUP_KEEP`
copies on the data volume. Successes and failures are written to the server
log. Stopping the server cancels a running snapshot and removes its directory.

### Snapshots Before Upgrades

When an existing database has migrations this release has not applied yet,
Rainy snapshots it before the first one runs. This happens at server startup
and in `rainy user` commands, which also migrate. The snapshot is named
`auto-pre-<number of the first pending migration>-<UTC date>-<time>`, for
example `auto-pre-0010-20300101-030000`, and holds the schema from before that
migration. It uses the same format and checks as every other snapshot.
The newest three are kept. A new database and an up-to-date one start without
a snapshot.

Migrations cannot be undone, so when the snapshot fails, startup stops before
any migration runs, and the server log names the cause. A missing or
mismatched `secret.key`, or a full data volume, are typical causes. Fix the
cause and start again. To upgrade without a snapshot, set
`RAINY_BACKUP_ON_UPGRADE=false` for that start. To go back to the previous
release, restore the snapshot as described in [Restore](#restore) and run an
image from before the migration it names; the
[release notes](../history/index.md) name each release's migrations.

### Snapshots Before Library Purges

Removing a library keeps its songs' favorites, ratings, play counts, and
bookmarks. Deleting a removed library permanently under **Admin → Libraries**
deletes them, so Rainy first snapshots the database and `secret.key` as
`auto-pre-purge-<UTC date>-<time>`, for example
`auto-pre-purge-20300101-030000`, and keeps the newest three. When the
snapshot fails, nothing is deleted and the server log names the cause. To get
the data back, restore the snapshot as described in [Restore](#restore).

### Snapshots From the CLI

The maintenance CLI can snapshot application state while Rainy is running:

```sh
docker compose exec rainy rainy backup create example-backup
docker compose exec rainy rainy backup verify example-backup
```

The snapshot is stored in `<data directory>/backups/example-backup/` with
`rainy.db`, `secret.key`, and `manifest.json`. The database is copied with
SQLite `VACUUM INTO`, including committed WAL data. The manifest records the
application version, migration names, file sizes, and SHA-256 hashes. The
command requires an existing database and key; it never creates a replacement
key or migrates the source. Choose a new name for every snapshot; names that
start with `auto-` are reserved for scheduled snapshots.

`verify` checks hashes, SQLite integrity and foreign keys, migration
compatibility, and whether the key decrypts stored credentials. It changes
neither the running installation nor the snapshot. Snapshots from a newer
schema require a compatible Rainy binary. Commands stop after ten minutes;
database files are limited to 16 GiB.

### Music, Trash, and Whole-Directory Copies

Scheduled and CLI snapshots contain database state and its key only. Back up music,
`trash/`, and any required `ytdlp/` files separately. A database snapshot
does not recreate a deleted music file or the files referenced by trash
entries. Copy completed snapshots to separate, protected storage; another
directory on the same disk is not protection against disk failure.

For a backup of the whole data directory, stop Rainy before copying it so
the database and filesystem state are consistent:

```sh
docker compose stop rainy
tar czf rainy-backup-$(date +%F).tar.gz \
  --exclude='./config/cache' --exclude='./config/tmp' ./config
docker compose start rainy
```

New files in the data folder belong to the configured runtime user (root by
default); nonzero PUID also adjusts existing state ownership. `secret.key` is readable
only by its owner. If `tar` reports permission errors, run it with `sudo`.

Treat backups as sensitive: together, `rainy.db` and `secret.key` reveal every
user's password. Store them encrypted and access-controlled.

Back up your music separately with your NAS tools (snapshots, Hyper Backup, or
similar), especially once managers can edit tags or rename files. Rainy's
trash and edit history help undo mistakes, but they are not a backup.

## Restore

For a scheduled or CLI snapshot:

1. Place its complete directory under `<data directory>/backups/<name>/`
   and run `rainy backup verify <name>` with a compatible Rainy binary.
2. Stop the container: `docker compose stop rainy`.
3. Preserve the current database, any `rainy.db-wal`, `rainy.db-shm` or
   `rainy.db-journal` files, and `secret.key` in a separate recovery directory.
   Copy the snapshot's database and key into the data directory together;
   do not leave a journal from another database beside the restored file.
4. Restore music and trash from the corresponding filesystem backup when
   needed. Database library paths must still point to the intended mounts.
5. Start the container: `docker compose start rainy`.

For a whole-data-directory backup:

1. Stop the container: `docker compose stop rainy`.
2. Replace the data folder with the backup contents.
3. Start it again: `docker compose start rainy`.

With a nonzero `PUID`, the entrypoint fixes the data folder's ownership on
startup. If the restored database is older than the running image, its
migrations run automatically.

## Maintenance

- **Clear the cover cache** under **Admin → Status**, or delete
  `cache/` while Rainy is stopped. The same tab shows the database, cache, and
  trash sizes.
- **Empty the trash** from **Maintenance → Trash** to reclaim space.
- **Purge missing tracks** from **Maintenance → Doctor** after files are removed on
  purpose.

## Related Docs

- [Data model](../architecture/data-model.md)
- [Migrations](../development/migrations.md)
- [Configuration](configuration.md)
