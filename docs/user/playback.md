# Playback

Rainy's web app is a full music player on phones and desktops. It can also be
installed as an app (PWA).

## The Player

- **On phones**, a floating mini player sits above the tab bar. Tap it or swipe
  up to open **Now Playing**, and drag down to close it. Swipe it left for the
  next song or right for the previous one.
- **On tablets and desktops**, **Player layout** picks how the player sits on
  the page; the choice is saved in this browser. The bottom bar has it at the
  top of its **Player options** menu, and the floating window has its own
  button:
  - **Bottom bar** (the default) floats at the bottom of the window, laid out like
    the Apple Music web player: playback controls on the left, the current
    song in the middle, and lyrics, queue, volume, and **Player options** on
    the right. Click the artwork to open the full-screen player, the title to
    switch to the floating window, or an artist or the album to open its page.
    Hover over the song to see the elapsed and remaining time and a star to add
    it to your favorites; a favorite keeps its star in view. The volume slider
    beside the speaker is a row of bars that jump while music plays, higher the
    louder it is set; click or drag across them to set the volume. A narrow bar
    shows only the speaker; a narrower one also leaves out shuffle and repeat.
    Click anywhere on the thin progress line under the title to jump there;
    hovering shows the time at the pointer. Open the queue or lyrics in a
    side panel. **Player options** also holds [lyrics in the bar](#lyrics),
    picture-in-picture lyrics, and the auto-stop timer; while picture-in-picture
    lyrics or the timer is on, its highlighted button sits next to the menu
    (the timer's shows the minutes left). The tab above the bar hides it, and its pin chooses between
    keeping the bar open and hiding it until the pointer reaches the bottom
    edge.
  - **Floating window** is a small Now Playing window in the bottom-right
    corner. Its grabber shrinks it back to the bottom bar.
  - **Full-screen player** opens Now Playing over the page and returns to the
    chosen layout when closed.

  Now Playing shows where the song was played from at the top (in the
  floating window, next to its place in the queue): the album, playlist,
  artist, mix, search, or other page you started it on, or the song's album
  when there is none (for example, songs Rainy added by itself). Click it to go
  back there. In the floating window and the full-screen player, double-clicking
  the artwork does the same. If that playlist, album, or artist has been
  deleted or you can no longer see it, its page says it was not found, and
  from then on the link goes to the song's album instead.

Now Playing shows large artwork over a background made from the cover's colors,
the title with the artist and album under it (click either to open its page),
a scrubber with elapsed and remaining time, transport controls, a star, and a
"…" menu. Menus and panels opened from Now Playing or the floating window use
the same cover colors. On iPhone and iPad, an AirPlay button appears when AirPlay devices are
available.

The turntable button puts the song on a record player in place of the large
cover: at the top of the full-screen player on a computer or tablet, and in
the row under the volume on a phone, while the cover shows. The
whole record shows the song's [disc art](library.md#covers-and-lyrics), or its
cover when the disc has none. When the song plays, the tonearm drops onto the
record and the record starts turning; pausing stops the record and lifts the
arm. The arm moves from the edge of the record toward the center as the song
goes on, so it also shows how far along the song is. Under the title, the
line being sung appears when there is room; click it to open the lyrics. The
player remembers your choice.

Lock screens, headsets, car displays, and media keys control playback through
the Media Session API. Their buttons play, pause, and change track; drag the
progress bar there to move within a song.

### When a Song Can't Play

- **The connection is lost** or the server is down: Rainy stays on the song,
  says that it can't reach the server, and continues where the song stopped
  once the connection is back. Pause to stay stopped, or pick another song.
  Some browsers, mainly on iPhone and iPad, may not let the music start again
  on its own; the song then waits, paused, for you to press play.
- **The file is missing, damaged, or not supported:** Rainy says so and skips
  to the next song. After three songs in a row that can't play, playback stops.

### Keyboard Shortcuts (Desktop)

| Key | Action |
| --- | --- |
| Ctrl+K (⌘K on a Mac) | Search & quick actions |
| Space | Play or pause |
| ← / → | Back or forward 5 seconds |
| Shift+← / Shift+→ | Previous or next song |
| M | Mute or unmute |
| Ctrl+B (⌘B on a Mac) | Collapse or expand the sidebar |
| Esc | Leave the focused button or text field |

Space and the arrow keys control playback even after you click a button or
slider. A control you reach with Tab shows a focus ring and keeps these keys:
Space presses the button, and the arrow keys move the slider. Text fields always
keep every key; Esc clears a search field, and a second Esc leaves it.

## Queue

- Play an album, playlist, or selection to replace the queue, or use **Play
  next** and **Add to queue** from any "…" menu.
- In **Playing Next**, drag songs to reorder them, remove them, shuffle, change
  the repeat mode, turn infinite mode on or off, or clear the queue.
- To hear more like one song, choose **Play similar songs** from its "…" menu;
  see [Play Similar Songs](#play-similar-songs).
- In the full-screen player on tablets and desktops, the queue button slides
  the artwork and controls up and opens the queue in a card below them, so the
  queue and the lyrics can be open at the same time.
- Long songs (10 minutes or longer by default) are left out when you play a
  list or add several songs, and a message says how many; its undo button
  puts them back. The song you tap
  always plays, and when it is a long song the list's other long songs stay
  in the queue too, so an album of long pieces plays through from there. A
  list of only long songs is queued as it is. Turn this off or change the
  length under **Settings → Playback**.
- Instrumental versions are left out the same way: songs whose title marks
  them as an instrumental, off-vocal, or karaoke version, such as
  `Song (Instrumental)`, `Song -off vocal-`, or `歌名 (伴奏)`. Instrumental
  music itself is not skipped, and neither is a song called just
  "Instrumental". When you tap an instrumental version, the list's other
  instrumental versions stay, and a list of only instrumental versions is
  queued as it is. Turn this off under **Settings → Playback**.
- The queue is saved on the device immediately and on the server shortly
  after, including when you seek while paused. Reload the page or continue
  where you left off in a Subsonic app that supports play-queue sync.
- The device you used last wins: a tab left open, or one that was offline,
  does not replace a queue that you played or changed later elsewhere. The
  tab keeps its own queue until you use it again.

### Infinite Mode

Turn on infinite mode with the ∞ button in **Playing Next** (or in **Settings →
Playback**) and the music doesn't stop when the queue runs out. When two songs
or fewer are left, Rainy adds about ten songs like the ones you are playing:
songs by the same artists, songs you often play around the same time or keep in
a playlist with them, songs by artists sharing their genres, and songs from the
same genres, favoring songs you starred, rated highly, or play often, with at
most two songs per artist when the library allows it. Songs already in the queue
and songs you rated one star are left out, and songs you played in the last
day are picked only when little else fits.

Rainy learns which songs go together from the songs you chose yourself, not from
its own suggestions, once two songs came together at least twice (or share a
playlist that isn't very long). Plays in the web app count only when Rainy
[knows that you chose the song](listening.md#skipped-songs), which older plays
don't say; plays from Subsonic apps count. Only your own plays and the
playlists you can see are used.

Suggestions follow the songs you listened to and the ones you queued yourself.
A song you skip within 30 seconds (or before half of a song under a minute)
doesn't count, and a suggestion counts only once you have listened to it, so
skipping a few suggestions doesn't bring more like them. When you skipped
everything, Rainy goes by the artists you play most. Rainy also
[remembers the songs you skip](listening.md#skipped-songs) for a while and
suggests them a little less.

Suggested songs are marked with ∞ in the queue. Songs you add with **Add to
queue** play before them. Turning infinite mode off cancels the current
request and removes suggestions that haven't played yet. Turning it back on
requests fresh suggestions when two songs or fewer remain. Infinite mode
waits while repeat is on, and the choice is saved on the device.

### Play Similar Songs

**Play similar songs** in a song's "…" menu plays that song and then keeps
adding songs like it from your library, in place of the queue. When the song is
already playing, it plays on and only the songs after it are replaced. Above
the upcoming songs, **Playing Next** says which song they are similar to.

Songs are chosen as in infinite mode, with two differences: every new batch
starts from the song you picked, together with the last two you listened to
after it, so the music varies without drifting away; and songs that have nothing
in common with these come up only when your library has nothing more alike. The
fewer songs your library has by the same or similar artists and in the same
genres, the sooner that happens, so genre tags help.

It doesn't change whether infinite mode is on. It turns repeat off, waits while
you turn repeat on, and ends when you play something else, clear the queue, or
turn off the ∞ button. Program episodes, songs inside a longer file, and radio
stations don't have it.

## Auto-Stop Timer

The timer button (in Now Playing and the floating window, and under **Player
options** in the bottom bar) stops the music for you. Under **Stop playback**,
choose:

- **At the end of this song**, which stops when the song that is playing
  ends; the next song waits, paused. A radio station never ends, so this
  option is off for one and turns off when playback moves to one.
- **In 15 min** to **In 60 min**.
- **Custom time**, then set the minutes with − and + (5 minutes up to a full
  day) and choose **Start**.

While the timer runs, the panel shows how long is left and when the music
stops; **+10 min** adds time, **Turn off** cancels, and **Change time** picks a
different option. The timer button shows the minutes left (or a note for the
end of the song) without opening it. The timer is not kept when you reload
the page.

**When you're away** at the bottom of the panel stops playback when you haven't
used Rainy for the time below it (15 minutes to 2 hours). Moving the pointer,
tapping, typing, scrolling, or using the lock screen and media keys to skip or
seek starts the count again. It works alongside the timer, whichever comes
first, stays on until you turn it off, and is remembered on the device; it is
also in **Settings → Playback**. Only what you do in Rainy counts as activity,
so with it on, music stops while you work in other apps.

The music fades out over the last ten seconds before it stops. A message then
says why until you close it or start playback again; its undo button resumes
playback.

## Lyrics

The lyrics button in Now Playing switches between the lyrics and the artwork.
Now Playing opens the way you left it: on a phone it starts on the artwork, on a
larger screen on the lyrics, and each remembers your choice in this browser.
The player bar opens them in a side panel. Synced lyrics (from `.lrc`
files or timed embedded lyrics) highlight the current line and scroll with the
music; tap a line to jump to it. Plain lyrics scroll normally.

When the lyrics also time each word, the words of the current line light up as
they are sung. Rainy reads both common forms: enhanced LRC
(`[00:12.00]<00:12.00>Hello <00:12.50>world`) and times in square brackets
between the words (`[00:12.00]Hello [00:12.50]world`). **Lyrics in the bar** and
Safari's picture-in-picture show the whole line at once.

Bilingual lyrics show the translation in smaller text under each original
line. Rainy recognizes three layouts: lines that share a timestamp (original
first), lines that hold the original, a space, and the Chinese translation, and
lines that end with the translation in brackets (`待ってよ「等一下」`).
Japanese and Korean lines use matching Japanese or Korean fonts. The translation
button next to the lyrics button hides or shows translations; the choice is
remembered in this browser and is also under **Settings → Playback**. Managers can edit
lyrics; see [Management](management.md#lyrics).

On a computer, **Lyrics in the bar** under **Player options** shows the line
being sung in the bottom bar, with its translation, in place of the song. Hover
over it to see the song. It needs synced lyrics, shows each new song's title
first, and stays off while the lyrics show elsewhere. The choice is saved in this
browser.

### Picture-in-Picture Lyrics

The picture-in-picture button (in Now Playing and the floating window, and
under **Player options** in the bottom bar) opens a small window that stays on top
of other apps and windows. It shows the song, previous / play-pause / next,
the line being sung with its translation, and the next line dimmed. Press the
button again or close the window to stop.

- In Chrome and Edge on a computer, the window is a full mini player.
- In Safari (Mac, iPhone, and iPad) the lyrics play as a small video; its
  play and pause buttons control the music. On iPhone and iPad the lyrics may
  stop moving while Safari is in the background.
- Browsers without picture-in-picture (such as Firefox) don't show the
  button. Lyrics without timing can't follow the song, so the window says so.

## Playback Settings

These are under **Settings → Playback**. **Skip long songs**, its length, and
**Skip instrumental versions** are saved in your account and hold on all your
devices; the others are saved on the current device only.

| Setting | Options |
| --- | --- |
| Streaming quality | Original, or at most 320, 192, or 128 kbps. Lossless files and files above the limit are converted on the server |
| Conversion format | MP3, AAC, or Opus (Opus is replaced by AAC or MP3 where the browser cannot play it) |
| Volume normalization | Off, Song, or Album. Uses ReplayGain tags or, for a song without them, the loudness the server measures. Not available on iPhone and iPad, where the system controls volume |
| Gapless playback | On by default. Starts the next song right as the current one ends; see [Gapless playback](#gapless-playback). Not available on iPhone and iPad |
| Smart crossfade | Off by default. Starts the next song as the current one fades out; see [Smart crossfade](#smart-crossfade). Not available on iPhone and iPad |
| Skip long songs | On by default. Leaves songs of the chosen length (1–600 minutes, 10 by default) or longer out of the queue and out of [recommendations](listening.md#songs-left-out) |
| Skip instrumental versions | On by default. Leaves songs marked Instrumental, Off Vocal, Karaoke, 伴奏, and the like in their title out of the queue and out of [recommendations](listening.md#songs-left-out) |

The server measures a song without ReplayGain tags with ffmpeg when it is
first played with **Volume normalization** on, and the next song in the queue
ahead of time, and keeps the result until the file changes. Until then the
song plays at its own level, then moves to the new one smoothly; while the
server is measuring another song, the player waits and asks again. Loud songs
are turned down to the ReplayGain level (-18 LUFS); quiet songs are not turned
up. **Album** uses the song's own loudness when there is no album tag. Nothing
is measured on a demo server or without ffmpeg.

Formats the browser cannot play, such as APE or DSD, are converted
automatically even at **Original** quality (at 320 kbps). Conversion needs
ffmpeg, which the Docker image includes; without it the original file is sent.

When a song counts as played is described in
[What Counts as a Play](listening.md#what-counts-as-a-play).

### Gapless Playback

With **Gapless playback** on, Rainy buffers the next song and starts it right as
the current one ends, so live albums and albums mixed as a whole play through
without a pause. Nothing is cut or faded, and silence that is part of a song
stays.

A browser cannot join two files exactly: in music that goes on across the two,
the songs can overlap for a few hundredths of a second. Rainy adjusts to your
browser and speakers over the first songs. A short pause can remain when songs are
converted, since a converted file can carry a little silence at its ends, over AirPlay,
when a song's length is not known exactly, and when the connection is too slow
to buffer the next song in time.

### Smart Crossfade

With **Smart crossfade** on, songs pass into each other the way they end:

- When a song fades out, the next one starts once it is about half as loud,
  and both play together until the first is silent, for up to 8 seconds.
  A next song that fades in starts a little earlier.
- When a song stops at once, the next one starts right after its last sound.
- The silence at the end of a song and at the start of the next is skipped.

Consecutive songs of an album don't fade into each other, so live albums and
albums mixed as a whole stay as they are. Neither do program episodes, songs
inside a longer file, or radio. With the auto-stop timer at the end of the
song, it plays to its end.

The server measures where the sound of a song starts, fades, and ends together
with its loudness, when the song is first played or is next in the queue. Songs
that are not measured yet follow each other as without the setting, and so do
all songs on a demo server or without ffmpeg. Over AirPlay it has no effect.

## Internet Radio

**Radio → Stations** lists stations that an administrator added on that page with a
stream URL (MP3, AAC, Ogg, or HLS). Your
browser connects to the station directly, so the station sees your device's
address, not the server's.

## Programs

Recorded shows, such as radio programs kept as audio files, live in a folder a
library manager marked as a program folder, or in a library an administrator
made a program library (see [Management](management.md#program-folders)).
Every file in that folder and in the folders below it, or in that library, is
an episode. Episodes stay out of the music features:
the home page, random picks, the daily and weekly mixes, infinite mode, the
album and song lists, an artist's albums and top songs, and scrobbles to
Last.fm or ListenBrainz. Search, favorites, playlists, and the folder browser
still find them, and your own play history counts them. An artist's page lists
the artist's programs, and the ones the artist appears in, under **Programs**;
its album and song counts cover music only.

**Radio → Programs**, the tab the **Radio** page opens on, shows each program
as a card with its number of episodes and how far you got, the most recently
active first. A program opens its page, which stays under **Radio** in the
sidebar wherever you opened it from. Episodes are listed by date with their
month and day, under year headings when the program spans several years, and each
episode shows **Played**, or a thin bar with the time left when you stopped
partway. **Continue** plays from the first episode you have not
finished; **Play** starts a program you have not listened to yet.

Episodes play in the order of that page, also when you play the program from
its card or menu, and you can seek as usual. Rainy remembers where you
stopped in each episode, saving the position about every 15 seconds and when
you pause, seek, switch to another song, or close the page. Playing the episode
again starts from there, unless that is within its first 5 seconds or its last
30 seconds. Finishing an episode, or stopping in its last 30 seconds, forgets
the position. The place you reached last counts, on whichever device: a tab
that was left paused or offline does not bring an older one back. The position
is shared with Subsonic apps that use bookmarks.
Episodes are never skipped by **Skip long songs** or **Skip instrumental
versions**.

## Songs Inside a File

A long recording, such as a karaoke live stream or a CD kept as one file, can
mark the songs inside it with a cue sheet: a `.cue` file with the same name
next to the audio file. A library manager can write one in the tag editor
(see [Management](management.md#songs-inside-a-file)), and Rainy reads sheets
already in the library on the next scan.

A file with songs shows **N songs** next to its title, and **Songs…** in its
menu. Both open the list of songs with each one's original artist, where it
starts in the file, and its length:

- Tap a song to play it, or **Play songs** to play them all in order, leaving
  out what lies between them (talk, applause, breaks).
- **Add to queue** adds the songs after the songs already queued.

A song from a file plays only its own part: the time, the seek bar, the lock
screen, and the queue show the song, and at its end playback moves to the next
entry. Synced lyrics of the whole file show the lines of that song. Playing
songs of a file is not reported as a play of the file, not scrobbled, and does
not move a program episode's saved position. The queue keeps which song each
entry plays across reloads and devices; Subsonic apps get the whole file.

## Install the App

Installing requires HTTPS; see [Reverse proxy](../operations/reverse-proxy.md).

- **iPhone and iPad:** open the HTTPS address in Safari, tap **Share**, then
  **Add to Home Screen**.
- **Android:** open the address in Chrome and choose **Install app** from the
  menu.
- **Desktop:** use the install icon in the Chrome or Edge address bar, or
  **Install** under **Settings → Apps**.

The installed app opens full screen, opens even without a connection, keeps
covers cached for faster browsing, and offers to reload when a new version of
Rainy is deployed. Music itself is always streamed, not stored offline.

On iOS, lock-screen playback works in the installed app, but iOS may suspend a
web app that stays in the background for a long time. For long listening
sessions, a native Subsonic app can be more reliable; see [Clients](clients.md).

## Related Docs

- [Clients](clients.md)
- [Design: iOS-style player](../development/design.md#ios-style-player)
- [Troubleshooting](../operations/troubleshooting.md)
