# Listening Report, Mixes, and Scrobbling

Rainy keeps a history of what each user plays and turns it into a listening
report, much like Last.fm, and picks a daily and a weekly mix for you from your library. It
can also send your plays to Last.fm or ListenBrainz ("scrobbling").

## What Counts as a Play

In the web app, a song counts as played once you have listened to half of it
or 4 minutes of it, whichever comes first. The play shows up when the song
ends, when you go to another song, or when you close the page or switch away
from it: play counts, your history, and Last.fm or ListenBrainz change then,
not in the middle of the song. With repeat-one, every time through is a play.

When the server can't be reached, the web app keeps up to 200 plays in the
browser and sends them the next time a song ends or you open Rainy, with the
time you listened. Signing out sends them, too; what can't be sent then is
lost.

Subsonic apps that report plays to the server (most do) decide themselves when
a play is complete, usually by the same rule. When an app reports a play twice
with the same time, it counts once. Plays from both are counted alike in play
counts, **Recently played**, and your report, and each play records which
player it came from.

Your report and history are private: other users, including administrators,
cannot see them in the app.

### Skipped Songs

When you move on from a song in the web app within 30 seconds (or before half
of a song under a minute), Rainy remembers the skip, except while the song
before is still [fading out](playback.md#smart-crossfade). A skip is not a
play: it changes nothing in your report, history, or play counts, and it is
never sent to Last.fm or ListenBrainz. Radio, program episodes, and songs
inside a longer file don't count.

Skipped songs come up a little less in infinite mode, the mixes, and the song
picks on the home page. One skip matters less than a low rating, several
matter more, and the effect halves every 30 days. Playing the song through
later cancels its earlier skips.

Rainy also notes with each play in the web app whether you chose the song or
Rainy suggested it (infinite mode, similar songs, a mix, or the home page's
song picks).
Suggested songs count half when Rainy works out which artists and genres you
like, so it follows your own choices more than its own; your report counts
every play the same.

These are stored in the server's database, only for you, with how long you
listened to each song in the web app. Skips and plays that were too short to
count are deleted after 180 days, and with your account.

## The Report

Open **Listening** in the sidebar (on phones: **Library → Listening**). The
period button in the top-right corner (below the title on phones) opens a
panel: pick the last 7, 30, or 90 days, the last 12 months, or all time, or
choose a year and then one of its months or **Whole year**. Months before your
first play are greyed out. While a month or year is shown, the arrows beside
the button step to the one before or after it. For the last days or months and
all time, the dates they cover appear beside the title. Days and hours follow
your device's time zone.

The **Overview** tab shows:

- **Totals**: plays and listening time (with the change against the period
  just before), how many artists, songs, and albums you played and how many of
  them were new to you, the days with music and your longest streak, and your
  plays per day.
- **Over time**: plays or listening hours per hour, day, week, or month,
  depending on the length of the period. Hover or touch a bar to see its value;
  with the keyboard, focus the chart and use the arrow keys.
- **Top artists, albums, and songs**. Tap a song to play the top songs from
  there, or open the "…" menu for more.
- **When you listen**: a weekday-by-hour grid; darker squares mean more plays.
- **Top genres** and **Players** (web, Symfonium, and so on).

For a calendar month or a calendar year, the
overview opens with a **recap**: your listening time, plays, songs, and
artists, your top artist and song, how many artists and songs were new to you,
the day of the week and time you listen most, your longest streak, and the
change in listening time against the month or year before. During the first
week of a month the home page offers last month's recap under **Made for
You**.

The **History** tab lists every play of the period, newest first and grouped
by day.

Songs deleted from the library stay in your history and report under their
old names, dimmed and without links. Listening time is the total length of the
songs you played.

## Daily Mix

**Made for You** on the home page has your **Daily Mix**: about 30 songs from
the library, picked for you once a day. It mixes:

- songs by artists similar to the ones you played most in the last 30 days
  (artists that share their genres);
- favorites to rediscover: songs you starred or played at least twice but
  haven't heard for a month;
- songs you have never played from the genres you listened to most in the
  last 90 days;
- songs by your top artists and your favorites.

Songs you rated one star are left out, songs you played in the last three days
are picked only when little else fits, and no artist appears more than twice
when the library allows it. Songs from your Daily Mixes of the last four days
wait their turn too, whether you played them or not, the most recent ones
longest; in a small library they come back sooner. A new
user without plays gets songs from the whole library. The mix stays the same
all day on every device and changes at midnight in your time zone; tap the card
to see the songs, or the play button to start it.

## Weekly Mix

Next to it sits your **Weekly Mix**: about 50 songs picked once a week, made
for finding music. It draws on the same sources as the Daily Mix but turns the
order around: songs you have never played come first, then artists similar to
the ones you play most, then favorites to rediscover. Songs you played in the
last seven days are picked only when little else fits, and no artist appears
more than three times when the library allows it. The mix stays the same from Monday to Sunday on every device
and changes on Monday at midnight in your time zone; the card shows the week it
belongs to.

## Songs on the Home Page

Below **Made for You**, **Picked for You** offers a song shelf above the album
shelves, with pills beside the title (under it on a phone) to switch between
modes. Tap a song to play the active mode from there, or the play button beside
the title to start from the top. On a wider screen, click an artist name to open the artist
(a song with several artists links each one); on a phone, use **Go to artist** in the song's
**…** menu, which lists each artist of a song that has several.

- **Quick picks**: a dozen songs that suit what you have been playing, by your
  top artists of the last 90 days and artists like them. The refresh button
  beside the title shows other songs.
- **Try new**: songs you have never played, by artists and in genres you rarely
  hear, one per artist. Each song says why it was picked after the artist, such
  as **New artist** or **Rarely played genre: Jazz**. It leaves out
  [artists you dislike](#artists-you-like-and-dislike) and songs without artist
  or genre tags, and appears once you have played about 20 songs. [Program](playback.md#programs)
  episodes you play don't count as music you have heard.
- **On repeat**: the songs you played most in the last 30 days (at least
  twice), most played first.
- **Rediscover**: songs you starred or played at least twice but haven't heard
  for a month. Songs you like more (starred, rated higher, played more) and
  haven't heard for longer come first, with some variety each time.

Quick picks, Try new, and Rediscover are picked again each time the home page
loads. The **Discover** albums below stay the same for an hour; the refresh
button beside either shelf picks new ones at once.

A song appears in one mode only, and modes without songs are hidden, so a new
user sees **Quick picks** directly, drawn from the whole library.

## Songs Left Out

Your mixes, Quick picks, Try new, Rediscover, and infinite mode leave out long
songs and instrumental versions, such as `Song (Instrumental)` or `歌名 (伴奏)`.
Turn either off, or change what counts as long, under
[Settings → Playback](playback.md#playback-settings). A change shows in the
song shelves at once and in your Daily Mix and Weekly Mix from the next one on.

When the library has too few other songs, such songs fill up the end of the
mixes and of Quick picks. Try new and Rediscover show them only when they have
nothing else to choose from. **On repeat** always shows what you played most.

## Artists You Like and Dislike

The mixes, infinite mode, Quick picks, and Try new weigh everything you have
told Rainy about an artist: which of their songs you starred, how you rated
them, how often you play them, which ones you skip, and the star or rating you
gave the artist. Likes and dislikes offset each other. Artists you like on the
whole come up a little more often and artists you dislike less often, still
with no more than a few songs per artist.

**Try new** leaves an artist out only when you clearly dislike them. For an
artist you know nothing else of, one song rated one star is enough; a song
rated two stars, or one bad song of an artist you otherwise like, is not. A
song you rated one star is never picked, whoever it is by.

Recommendations use only your own library and plays on the server. See also
[infinite mode](playback.md#infinite-mode).

## Scrobbling to Last.fm and ListenBrainz

An administrator first turns the service on in **Admin →
Settings → Scrobbling** (see [Configuration](../operations/configuration.md#server-settings)).
That only allows the service: every user, administrators included, then
connects their own account in **Settings → Scrobbling**, and plays go to that
user's account:

- **Last.fm**: select **Connect**, sign in on Last.fm, and allow access. Last.fm
  sends you back to Rainy, which finishes the connection. Starring or unstarring
  a song in Rainy or a Subsonic app also loves or unloves it on Last.fm.
- **ListenBrainz**: copy the user token from your ListenBrainz settings page,
  paste it, and select **Connect**.

From then on, Rainy sends each play and what is playing now. If the service
is unreachable, plays wait on the server and are sent later; the settings show
how many are waiting and the last error. Services refuse plays older than 14
days, so plays that waited that long are dropped. Only plays made while an
account is connected are sent.

The switch next to an account pauses scrobbling (plays made while paused are
not sent later). **Disconnect** forgets the account and its waiting plays; to
revoke Rainy's access completely, also remove it in your Last.fm or
ListenBrainz account settings. When a service stops accepting the connection,
the settings ask you to connect again, and waiting plays are sent afterwards.

If a Subsonic app scrobbles to Last.fm on its own, turn that off in the app,
or the service receives each play twice.

## Related Docs

- [Playback](playback.md)
- [Clients](clients.md)
- [Privacy](../privacy.md#scrobbling-to-lastfm-and-listenbrainz)
