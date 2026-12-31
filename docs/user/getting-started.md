# Getting Started

This page assumes Rainy is running. To install it, follow the
[Quick Start](../../README.md#quick-start) or the NAS guides in
[Docker](../operations/docker.md).

## 1. Create the Administrator

Open `http://<host>:7650`. On a new instance, Rainy shows a setup page instead
of the sign-in page. It first asks for the setup code, so only someone with
access to the server can create the administrator. When it starts, Rainy
writes the code, such as `7KQ4-M2XP-9HTR`, to `setup-code.txt` in the data
folder (`./config` with Docker Compose) and prints it in its log. Read either
one:

```sh
sudo cat config/setup-code.txt
docker compose logs rainy | grep setupCode
```

The file is readable only by the user Rainy runs as (root unless you set
`PUID`), hence `sudo`; on a NAS, open it in the file manager or look for the
`setupCode` line in the container's log view. Each start makes a new code and
rewrites the file, so after a restart use the latest one. Upper or lower case
and the dashes do not matter.

Then choose a username and a strong password; this account becomes the
administrator. Setup is available only until the first account exists; the
code stops working then, and Rainy deletes the file.

## 2. Add Your Music Library

A new instance has no library, so the home page shows **Add library**. It opens
**Admin → Libraries** with the add dialog: enter a name and the folder that
holds your music. With the standard Docker setup, that folder is `/data`.
Rainy scans a library as soon as it is added; follow the progress under
**Admin → Libraries**. Albums appear on the home page as soon as the scan
finishes.

Rainy does not scan again on its own until you turn on **Automatic scan** or
**Scan when the server starts** on **Admin → Libraries**; see
[Library](library.md#what-gets-scanned).

If the library stays empty, see
[Troubleshooting](../operations/troubleshooting.md#the-library-is-empty).

## 3. Explore

- **Home** shows **Made for You** (your daily and weekly mix, plus last month's
  recap in the first week of the month), **Picked for You** songs, random
  (**Discover**) albums, recently played albums, and albums added in the last
  two weeks; see [Listening](listening.md#songs-on-the-home-page).
- **Library** and **Playlists** (on phones; **Radio** gets a tab of its own
  once it has a station or a program show) or the sidebar (on tablets and
  desktops) lead to playlists, albums, artists, songs, favorites, your
  listening report, and radio. Filter albums and songs by favorites, genre,
  or text (a title, artist, or album name) from their toolbars; the filters
  combine with the sort order, and **Play** and **Shuffle** on the Songs page
  play the filtered songs. Filter artists by name the same way. Sorting albums
  by **Random** shuffles them once: the order stays while you scroll, open an
  album, and come back. Choose **Random** again for a new one.
- **Search** (top right on Home, the search button in the bar, or Ctrl+K / ⌘K)
  finds songs, albums, artists, playlists, and pages; it ignores case, accents,
  and full-width characters. Songs, albums, and artists are also found by
  [pinyin and romaji](library.md#pinyin-and-romaji).

Tap an album to open it, or the artist name under its cover to open the artist.
Use the "…" menu on any track to play it next, add it to the queue or a
playlist, go to its album or artist, add it to favorites, download it (when
[downloads](index.md#roles) are allowed for you), and (for managers) edit its
tags.

An album's song list shows each file's own quality (such as `FLAC 24/96` or
`MP3 320 kbps`) and a lyrics column that marks songs with lyrics. Once you have
played songs from the album, a bar shows how often you played each one
compared with your most played song there. Phones show the quality under the
title and the lyrics mark beside the "…" menu, without the bar.

## 4. Add People

Under **Admin → Users**, create accounts for everyone who should listen. Grant
the roles:

- **Downloads** to let someone save original files.
- **Library manager** only to people you trust with your music files.
- **Administrator** only to people who should manage the server itself.

You can also limit a listener to part of your music: set **Library access** to
**Selected** in their user dialog, then check whole libraries or, after
expanding a library, the folders they may see, such as one folder per artist.
On a phone, open **Choose folders** to reach the tree. A library with only some
folders checked shows a dash in its checkbox, and the dialog lists every
selection so you can remove it without finding it in the tree. A checked folder
includes every folder below it, and checking a whole library replaces its
folder selections. Files moved
out of a checked folder disappear for that listener. Administrators and library
managers always see every library.

Everyone can protect their account with two-factor sign-in in **Settings →
Account**, which asks for a code from an authenticator app when signing in on
the web; Subsonic apps then use an app password
([Clients](clients.md#two-factor-sign-in)). If someone else loses their
authenticator, choose **Turn off two-factor sign-in** in their row's menu or
user dialog; they then sign in with their password alone. Your own two-factor
sign-in is turned off only in **Settings → Account**, with your password and a
code. If you lose your authenticator and no other administrator can help,
turn it off from the host with `rainy user reset-totp <username>`
([Security](../operations/security.md#two-factor-sign-in)).

**Signed-in devices** in **Settings → Account** shows where your account is
signed in: each browser and app with the address and time of the sign-in and
when it was last used. **Log out** beside a device ends its access at once,
for example after you lose a phone, and **Log out all other devices** ends
every one except the one you are using. Subsonic apps are not listed; see
[Clients](clients.md#lost-devices).

## 5. Add More Libraries (Optional)

A library is a music folder inside the container. To add another one, mount it
in Compose (for example `/path/to/more-music:/music2`), recreate the container,
then add `/music2` under **Admin → Libraries**. Removing a library never
touches files and keeps its songs' favorites, ratings, play counts, and
playlist entries: they come back when you add the folder again or when the
same files appear in another library. **Delete permanently** on a removed
library deletes that data for good, after Rainy backs up the database.

## 6. Install the App and Connect Clients

- Install the web app on your phone: see
  [Playback](playback.md#install-the-app). This requires HTTPS.
- Connect Subsonic apps: see [Clients](clients.md).

## Related Docs

- [Library](library.md)
- [Configuration](../operations/configuration.md)
- [Deployment security](../operations/security.md)
