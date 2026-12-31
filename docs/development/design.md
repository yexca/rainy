# Design

Rainy's interface aims for calm, modern, Apple Music-inspired minimalism: lots
of whitespace, large artwork, and restrained color. The exact tokens and sizes
are part of the contract in
[§9.3](../architecture/contract.md#93-design-system) and
[§9.4](../architecture/contract.md#94-ios-style-player); this page
explains the rules every UI change must keep.

## Principles

- **Mobile first.** Design at 375 px width first, then scale up. Respect iOS
  safe areas and keep every touch target at least 44 px.
- **Artwork leads.** Covers are square, rounded, lazy-loaded, and fade in.
  Missing art shows the mascot (see [Mascot](#mascot)), or a gradient
  placeholder with a glyph when illustrations are off. Artists are circles.
- **Accent sparingly.** The accent color marks play buttons, active
  navigation, and progress, not decoration.
- **Every string is translated.** Use i18next keys with `en`, `zh`, and `ja`
  text, `en` first as the base locale; never hard-code visible copy.
- **No redundant helper text.** Avoid helper labels and explanatory captions
  that repeat what the layout, grouping, icons, and visual hierarchy already
  show. Icon buttons keep their accessible names.
  - A page subtitle carries live data (a count, a size, a status such as
    "5 issues found") or is left out; it never describes what the page is
    for. On every page it sits to the right of the title, on its baseline
    (on its own line below when it does not fit), so the header keeps its
    height while the count loads.
  - Express a rule through the control instead of a caption: multi-value tags
    are chips, a cover preview is its own drop target and picker, a disabled
    Save button means there is nothing to save, a priority list is chips in
    order, a choice between two is a segmented control, a pattern shows a
    live preview on a synthetic sample, and a setting that only reaches the
    library with a full scan offers a **Full scan** button once saved.
  - A one-line explanation that is still useful goes in a `title` tooltip.
    Warnings about consequences (files are modified, rights to download)
    stay visible.
  - A switch that lets the server contact other services is followed by one
    line saying when it makes contact, then those services as small chips
    (`OutboundNotice`), whether the switch is on or off.
  - An empty state is its title with an icon or the mascot; a line below it
    stays only when it names an action or a consequence, never to say what
    would appear there.
- **Accessible by default.** Every icon button has an `aria-label`, focus rings
  stay visible, and color contrast meets WCAG AA.

## Theme

- shadcn/ui `new-york` components themed by CSS variables.
- Light and dark themes follow the system unless the user overrides them.
- **Styles.** Four presets set the surfaces, borders, radius, fonts, and their
  own accent for both themes: `anthropic` (warm paper tones, a terracotta
  accent, serif page titles), `openai` (neutral greys, an ink accent that is
  near-black in light and near-white in dark, pill buttons, Inter), `apple`
  (default: cool greys, a blue accent, the system font, larger radius), and
  `google-md` (blue-tinted surfaces, a Material blue accent,
  Roboto). Styles only bundle what Rainy already ships (Inter); other faces
  are used when the system has them. Keep each style's light and dark blocks
  complete so no token leaks from another style.
- **A style is more than colours.** Each one also picks its layout (see
  [Layout](#layout): where the chrome sits, how Search & quick actions shows, and what
  the collapsed sidebar looks like) and
  the colour it starts with: immersive mode for `apple` (so a new browser
  starts immersive), `original` for the others. Entering `apple` turns
  immersive mode on and leaving it turns it off; a colour the user picked
  against the style stays.
- **Surfaces follow each style's design source too.** Page, card, menu,
  fill, border, and text colours come from the same place as the accents:
  `anthropic` the brand Light, Dark, Light Gray, and Mid Gray (the steps in
  between derived at the brand's neutral hue), `openai` the Apps SDK gray
  scale and its translucent borders (white page, grey sidebar; `#212121` page
  in dark), `apple` the HIG system grays (a grouped `systemGray6` page with
  white cards; muted fills one step darker than the page, so tab and segmented
  control tracks show on it; the dark `systemGray2` for secondary text), and
  `google-md`
  Material 3 surface, container, and outline roles of the Google Blue seed.
  Where a source gives no value (Apple's label colours and dark page), the
  style keeps its own. Text keeps 7:1 on page, card, and menu, and secondary
  text 4.5:1 on page, card, and muted fills. The browser chrome colour is
  the page colour.
- **One colour choice.** The colour picker lists immersive mode first, as a
  colour wheel, then, past a thin divider, the style's highlights. Immersive
  mode changes the surfaces and light or dark as well as the highlight, so it
  is a colour of its own rather than a switch beside the highlights, and the
  hint under the label says what it does while it is chosen.
- **Accents follow each style's design source.** `original` is the style's own
  accent; the others are the hues that source publishes, and a style offers
  only those: `anthropic` Blue and Green (brand colours), `openai` Blue,
  Purple, and Orange (Apps SDK info, discovery, and warning solids), `apple`
  Purple, Pink, and Orange (HIG system colours), `google-md` Green, Purple, and
  Orange (Material 3 primary tones, 40 in light and 80 in dark). The values are
  the published ones: Apple's system colours and the Apps SDK solids keep white
  text even where it falls below 4.5:1, Material's tones pass on their own, and
  Anthropic's brand colours are kept in dark and darkened in light at the brand
  hue until they pass on the page. A hue the style does not offer shows as
  `original`, and choosing that style again brings the hue back. Swatches show
  the current theme's colour. The focus ring (`--ring`) is the accent unless
  that falls below 3:1 on the page; then it takes the source's higher-contrast
  value (Apple's light Orange uses its increased-contrast orange). OpenAI's ink
  accent has the SDK's blue as its ring, and Material's light rings are tone
  50.
- **More contrast.** When the system asks for more contrast
  (`prefers-contrast: more`), Apple uses its increased-contrast colours, OpenAI
  the next Apps SDK step (both with dark text on the lighter dark-theme
  colours), and Anthropic's light accents reach 7:1; Material's tones stay.
- **Covers never colour a style.** With any colour but immersive mode, album, playlist,
  and artist pages look like every other page of the style in use: the
  style's own surfaces and accent, no colours taken from the artwork, and
  nothing blurred behind the header. The artwork itself is the only picture on
  the page.
- **Immersive mode** is the one place where covers set the colours, like the
  Apple Music album view, and it does so for the whole app — sidebar, header,
  player, menus — using the cover page on screen, or else the playing song.
  The cover's dominant colour becomes the background (a deep tone in the dark
  theme or for dark covers, a pale tint otherwise) and its most vivid colour
  the highlight (the style's own highlight when there is no cover or it is
  greyscale). Without a cover the user's theme returns. The next cover's
  colours never snap in: the colours themselves glide to it while the page
  stays live (nothing is captured or laid over the page, so scrolling and
  loading during the change look as usual), and they change at once with
  reduced motion. While a cover page loads, the colours on screen stay until
  its cover is known, so going from one cover page to the next changes them
  once.
  The cover's colours also fill the window as three soft colour fields (its
  own hue, the accent's, and a neighbouring one; radial gradients, no blur
  filters) behind the app, and the chrome is see-through over them: the
  sidebar and the page are transparent, the app header is thin glass because
  pages scroll under it, the pages' sticky top bars only lightly tint their
  soft scroll edge (see [Surfaces](#surfaces-motion-and-icons)), and cards
  and fills are translucent veils; nothing inside a page paints the solid
  page colour. Menus and dialogs stay opaque. Album, playlist, and artist
  pages also blur their
  artwork into a soft glow behind the header; that glow belongs to this mode
  only. Every text colour keeps WCAG AA contrast on each field. From tablets
  up the fields drift while music plays and reduced motion is off; phones
  keep them still and keep their opaque bars.
- Each style picks its Latin faces and falls back to system and CJK fonts;
  `h1` titles use the style's heading face. Times and durations use tabular
  numbers.

The surface tokens and the role each takes from its style's source (light /
dark where they differ; "derived" and "own" values are Rainy's). The values are
those of the Anthropic brand guidelines, `@openai/apps-sdk-ui` 0.2.2, the HIG
system colours of June 2025, and Material's SchemeFidelity
(`material-color-utilities` 0.3.0) for the seed `#1a73e8`.

| Token | `anthropic` | `openai` | `apple` | `google-md` |
| --- | --- | --- | --- | --- |
| `--background` | Light / Dark | gray-0 / gray-200 | systemGray6 / own | surface |
| `--card`, `--sidebar` | derived | surface-secondary | white / systemGray6 | surfaceContainerLow |
| `--popover` | derived | surface-elevated | white / systemGray5 | surfaceContainer |
| `--secondary` | Light Gray / derived | gray-100 / gray-300 | systemGray5 | secondaryContainer |
| `--muted` | derived | own | quaternarySystemFill on the page / systemGray6 | surfaceContainerHigh |
| `--accent` (hover, selection) | Light Gray / derived | gray-100 / gray-350 | systemGray5 / systemGray4 | surfaceContainerHighest |
| `--border` | Light Gray / derived | alpha-10 / alpha-12 | systemGray4 | outlineVariant |
| `--input` (outlines) | Mid Gray / derived | alpha-15 / alpha-20 | systemGray3 | outline |
| `--foreground` | Dark / Light | gray-1000 / white | own | onSurface |
| `--muted-foreground` | derived / Mid Gray | gray-500 / gray-700 | dark systemGray2 / accessible systemGray | onSurfaceVariant |

## Layout

| Width | Navigation | Player |
| --- | --- | --- |
| 1024 px and wider | App header, left sidebar (208 px) below it, collapsible to icons | Floating 56 px player bar over the content |
| 768 to 1023 px | App header, collapsed icon sidebar | Bottom player bar |
| Below 768 px | App header, 49 px bottom tab bar plus the safe area, both on the page background | Floating 56 px mini player above the tab bar |

A full-width app header runs across the top at every width. From tablets up
it uses the sidebar's colours: the sidebar toggle and the logo on the left; on
the right, a round tray of quick controls (Search; appearance with theme,
style, colour and language), a divider, and the account menu (avatar, plus the
name and role on desktops). Settings and About sit in the sidebar footer. Phones
get a header with no strip of its own, like the tab bar: the logo on the left,
and Search, the appearance button and the account avatar on the right: 36 px
buttons set edge to edge, each with a touch target as tall as the header
(44 px). One layer behind the phone header, mini player, and tab bar paints
the page background (the cover's colour fields in immersive mode) and fades
out towards the content, so pages dissolve under the chrome without a
backdrop blur.
The mobile bottom tab bar holds **Home**, **Library**, **Playlists**, and
**Manage** (for managers). Once Radio has a station or a program show,
**Radio** takes the tab after Library and Manage becomes an icon button at
the start of the header's right-hand controls, so the bar keeps four tabs.
From tablets up, page top bars stick right below the header; phones have none
(see [Typography and Density](#typography-and-density)).

That is the `anthropic` layout. From tablets up each style arranges the same
controls its own way; phones always get the header above.

| Style | Chrome | Search & quick actions | Collapsed sidebar |
| --- | --- | --- | --- |
| `anthropic` | App header | Search icon in the tray | Icons |
| `openai` | Sidebar | Search field under the logo | Icons |
| `apple` | Sidebar | Pill on Home only | Icons |
| `google-md` | App header | Search field in the middle of the header | 80 px rail with labels |

- **Sidebar chrome** has no app header. The sidebar reaches the top of the
  window with the toggle and the logo above its groups, and its bottom-left
  corner holds the account row (avatar, name and role; the menu opens upwards)
  with the appearance button, and Search when it is an icon, beside it,
  in place of Settings and About (both are in the account menu). On the icon
  rail they stack, the avatar at the bottom. Page top bars stick to the top of
  the window.
- **The search field** is a rounded pill button showing a search icon,
  placeholder, and keyboard shortcut. It opens the same Spotlight palette as
  the icon; on a collapsed sidebar only its icon stays. When the active style
  has no search entry in its chrome on desktop (`apple`), Home renders a
  search pill in its top-right actions beside Shuffle.
- **The rail with labels** (Material) shows each item as its icon on a pill,
  filled while active or hovered, with the label on a line below; it scrolls
  when the items do not fit.

Switching between a header style and a sidebar style animates: the header
slides up while the account row rises in the corner, and back again. Mark
elements that take part with `data-chrome-motion`; they may transition
position and size but never colours. The Appearance panel stays open while a
style keeps the chrome; when its button moves to the other chrome, the panel
closes.

The Search button and field name the shortcut, Ctrl+K (⌘K on Apple devices),
which opens the Spotlight palette from anywhere — a centered dialog from
tablets up, a full-screen search layer on phones with the field and Cancel at
the top, so the keyboard never covers the field. When idle, it shows only what
is worth one click: recent searches as chips, the playing track as a card with
its transport buttons, the library pages as tiles, and a few playlists as cover
cards. Phones keep the chips and the playing track, since the tab bar already
covers navigation. Rarer pages and commands (settings, management, admin,
shuffle, a new playlist) stay out of the idle screen and appear as soon as a
query matches them. Typing searches songs, albums, artists, and playlists live
alongside matching pages and actions, and offers a link to the full
`/search?q=` results page, which the keyboard's Search key opens on phones.
The Search page shows recent searches as the same chips.

Navigation is tiered so everyday listening stays uncluttered. Managers get
four sections under **Manage**, each a single sidebar item: **Tracks** (the
track list and the folders on disk, two views switched by an icon control in
the page header), **Add** (upload, links, online, review), **Maintenance**
(groups, doctor, trash, history), and, for admins, **Admin** (libraries,
users, settings, status). A section's pages are one row of horizontal tabs at
the top of each of its pages, so the sidebar never grows a second level; the
page title is the section's name and stays put while switching tabs. A
feature's own settings sit beside it, behind a gear in its page header that
opens a settings sheet (or, for a whole page's rules, a block on that page),
so no page has to send the user elsewhere to change how it works. On phones
the Manage tab opens a grouped list of the sections the user's role can see,
and each section page has a back button to it.

The CSS variables `--tabbar-h`, `--miniplayer-h`, `--playerbar-h`, and
`--safe-top`/`--safe-bottom` describe the player chrome. Pages use the
`.page-pad` utility so content never hides behind it.

### Page Width

Every page uses `<Page>` with `<PageHeader>` first. Each page picks one of two
widths so the title, subtitle, section tabs, and body share the same left and
right edges across every tab of a section:

| Page | Width | Used by |
| --- | --- | --- |
| Full width (`<Page>`) | The whole content area | Library browsing, collections, detail pages, and listening reports |
| Centered (`<Page centered>`) | Centered up to 1152 px (`--page-max-w`, `72rem`) | Management (Tracks, Add, Maintenance), Admin, Settings, and About |

Sticky top bars and collection selection bars bleed across the full content pane
through `.bleed-x` while keeping their controls aligned to the page column.
Horizontal shelves bleed the same way; from 768 px they add `.gutter-fade-x`: a
side with items scrolled past it keeps a clear band at the pane edge and fades
items in over the gutter and the first 40 px of the column, instead of cutting
them at the pane edge. A side with nothing hidden has no fade, and items snap
past the fade so a snapped item is never faded. Phones keep the edge-to-edge
scroll.
Bars inside a page (the Tracks actions and column headings, selection bars,
day headings) scroll with the page: no background, just a hairline below
them. Multi-section
forms and settings stack with 32 px (`gap-8`) between sections. Do not add
page-level `max-w-*` or `mx-auto` wrappers; pick one of the two `<Page>` widths.
Full-page empty, error, and status states stay centered.

## Typography and Density

- Page titles are large and bold. On tablets and desktops the title collapses
  into the page's top bar while scrolling, with its subtitle beside it
  (`PageHeader` handles this).
- Home's title is a greeting, so it gets no top bar of its own at any width
  (`PageHeader bar={false}`): while scrolling, the app header shows it after
  the logo, and styles with the sidebar chrome show nothing.
- Phones keep the app header on screen and show no second bar below it: no
  page has a top bar of its own. While scrolling, the title appears in the app
  header after the logo, as on Home; on a page with a back button (list pages
  under Library and Manage, and album, artist, and playlist pages) the back
  button takes the logo's place and the title appears beside it. The page's
  compact buttons sit beside its large title, and a detail page's favorite and
  "…" buttons flank its Play and Shuffle buttons.
- Section titles are `text-xl font-semibold`; body text is `text-sm`; secondary
  text uses `text-muted-foreground`.
- Desktop list rows are 48 px. Mobile rows are 60 px with 44 px artwork and
  iOS-style hairline separators inset from the artwork; mobile rows in an
  album's track list are 52 px.

## Surfaces, Motion, and Icons

- Glass surfaces (player bar, side panel) use a translucent background with a
  strong backdrop blur and a subtle border on larger screens. Phones,
  including landscape phones up to 540 px high, use opaque surfaces to keep
  native scrolling smooth. Backdrop filters never animate.
- A page's sticky top bar, once the page scrolls under it, is a soft scroll
  edge rather than a strip: no border, and a layer behind its controls that
  reaches 24 px below the bar and fades out there, so content dissolves under
  the title. Larger screens blur that layer with a light tint of the page
  colour (lighter still in immersive mode); landscape phones paint the page
  colour without a blur.
- Scrollbars, with a mouse or trackpad, are a thin rounded thumb on a clear
  track in the foreground colour, stronger on hover, in every scroll area
  (base styles in `index.css`). The page always reserves its scrollbar's
  width (`scrollbar-gutter: stable`), so content and fixed chrome keep the
  same right edge on short and long pages and while a dialog or menu locks
  scrolling. Full-screen Now Playing fills the window over it: the reserve goes
  only while the stage covers everything, so nothing is seen moving. Touch
  devices keep the system's overlay scrollbars and reserve
  nothing. Hide a scroller's bar with `scrollbar-none` (horizontal shelves,
  tabs, breadcrumbs, lyrics); do not restyle one bar on its own.
- Motion uses `motion/react` springs and honours the user's reduced-motion
  preference. Mobile presses scale down slightly for feedback.
- A dialog that stays open — a confirmation pressed outside, or a dialog whose
  request is running — pulses: a centred panel grows by at most 10 px and
  settles, and a bottom sheet, or any panel under reduced motion, lights its
  outline. The press keeps focus where it was, and Escape pulses the same way
  while a request holds the dialog, whose close button is disabled
  (`held` in `components/ui`, `dismissible` on `ResponsiveDialog`).
- An open dialog, sheet, or drawer keeps the keyboard focus and gives it back
  to the control that opened it, also when state opens it instead of a trigger
  (`useReturnFocus`, applied in `components/ui`). A drawer focuses its panel
  unless a field in it has `autoFocus`. With a coarse pointer a text field does
  not get the focus back, since that would open the on-screen keyboard.
- Menus, selects and popovers are modal: a press outside closes them and
  does nothing else, so it never plays, opens or changes what is underneath.
  A mouse opens a menu as it presses; a touch or pen opens it on the tap
  (`DropdownMenuTrigger`), so a scroll that starts on a trigger leaves it
  shut.
- Skeletons hold their place invisibly for the first 150 ms and then fade in
  and pulse (`animate-skeleton`), so content that arrives quickly never
  flashes a skeleton first and nothing shifts when it does show.
- Icons come from lucide-react at `size-4` or `size-5` with a 1.75 stroke.
  The desktop player bar's side controls use 18 px icons with a 1.9 stroke,
  and transport controls use filled glyphs.
- On touch devices, disable the tap highlight and body overscroll.

## Mascot

Rainy's mascot is a girl with long silver-blue hair, blue cat-ear headphones
with raindrop ear cups, a white sailor dress, and a clear umbrella that drips
music notes. She is also the app icon: listening to music, eyes closed, on the
rain-blue tile.

- **Where she appears.** Full-size empty states (empty library pages and
  history, no search results, an empty trash, a clean doctor report, no plays in
  the listening report), month and year recaps and the home recap card,
  errors (offline, render errors), 404, no access, the
  startup splash, the admin scan panel while a scan runs, beside the sign-in
  card on wide screens, Settings › Mascot, and as a companion in the
  bottom-right corner on tablets and desktops. Route changes keep the small
  spinner. Compact empty states in panels
  and lists keep their icon.
- **Missing artwork.** Songs and albums without a cover show one of three
  square mascot covers (picked by title, so a grid doesn't repeat one picture);
  artists without a photo, playlists without a cover, and radio stations each
  have their own. Covers that are still loading keep the plain gradient, so the
  mascot never flashes in before real art. The lock screen and notifications
  (Media Session) show the same placeholder for songs without a cover.
- **Corner companion.** She sits on top of the player chrome (on the floating bottom
  bar near its right end, beside the floating window) and follows playback: listening
  while music plays, waving when paused, asleep after two minutes. Clicking her
  shows a short line; the × hides her. While she shows, the end of every page
  and the sticky action bars keep her height clear, so the last rows scroll
  out from under her, and only her outline takes clicks: the empty corners
  beside her head pass them to the page. Where the page comes to rest with a
  control mostly under her, she ducks behind the player and comes back when
  the spot is clear; keyboard focus brings her up. She never appears on phones, where
  the tab bar and mini player already fill the bottom edge.
- **Off switches.** Settings › Mascot turns the illustrations and the
  companion off separately; with illustrations off, empty and error states fall
  back to their icons.
- **Art rules.** Illustrations are decorative transparent WebP files
  (`alt=""`), sized by height, with a white sticker outline so they work in
  light and dark themes. New poses keep the same character sheet and palette;
  upper-body poses for the corner end in a flat bottom edge.

## iOS-Style Player

The player is Rainy's signature surface. Changes must keep this behavior:

- **Mini player (mobile).** A floating capsule above the tab bar in the
  playing cover's colour (blended into the page, readable on light and dark
  themes), with round 40 px artwork, one-line title and artist, play/pause and
  next; the played part of the song is a lighter fill from the left. Tapping
  or swiping up opens Now Playing; swiping left or right skips to the next or
  previous song.
- **Now Playing.** A full-screen sheet on phones (a large overlay on desktop)
  that slides up with a spring and closes by dragging down from the grabber.
  The background uses static gradients from the artwork colors on phones,
  taken from the same two cover colours as immersive mode and the mini
  player (the cover's main colour, or its vivid one when the cover is mostly
  grey), so the player, its tint and the app agree;
  larger screens add one blurred cover sized to the player container, drifting
  only during playback and when reduced motion is off. Backgrounds cross-fade
  on cover changes; loading the palette does not create another layer.
  Text stays light. The artwork shrinks with a spring when paused and grows
  back when playing. Menus, popovers and action sheets opened from Now
  Playing or the floating window belong to it rather than the page: dark
  glass in its cover colours with light text, whatever the theme or immersive
  mode. Dialogs keep the page theme.
- **Controls.** The title, a tappable artist link, a star button, and a "…"
  menu sit above a scrubber that thickens while dragging, with elapsed and
  remaining time beneath. Transport controls are large filled glyphs with
  press feedback. The volume slider is hidden on iOS, where the page cannot set
  volume. An AirPlay button appears while Safari finds a device to play on.
- **Lyrics.** Synced lyrics highlight the active line, dim the others,
  auto-scroll to keep the active line centered, and seek when a line is tapped.
  Timed words light up in the active line as they are sung.
  Plain lyrics scroll normally. Bilingual lyrics show the translation beneath
  each line at about two thirds of its size and slightly dimmer, and every line
  carries a `lang` hint so Japanese and Korean use their own CJK glyphs. A
  translation toggle sits beside the lyrics toggle while lyrics are open.
- **Queue.** "Playing Next" supports drag-to-reorder, shuffle, repeat, and
  clear.
- **Desktop player bar.** Laid out like the Apple Music web player: a 56 px
  glass pill floating above the bottom edge, centred over the content (the
  sidebar and side panel run to the bottom beside it). Transport on the left;
  in the middle a small artwork, the left-aligned title over "artist · album"
  and the "…" menu, with the progress line running underneath; lyrics, queue,
  volume, and a player options menu on the right. The title gets the room:
  the elapsed and remaining times and the star appear over its end only while
  the song area is hovered (a starred song keeps its star in view), and the
  layout choice, floating (picture-in-picture) lyrics, and the auto-stop timer
  live in the options menu, with a tinted button beside it while either of the
  last two is on. The volume slider stays out beside the speaker, so no button
  moves under the pointer. A bar narrowed by the window or the side panel gives
  room to the song by hiding first the slider, then shuffle, repeat, and the
  star. The slider is a row of bars lit up to the level that jump while music
  plays, as high as the volume is loud, and rest as dots when paused or muted.
  Clicking the artwork opens full-screen Now Playing; clicking the title
  switches to the floating window. The mouse seeks to wherever it presses on
  the progress, and hovering previews that time. Queue and lyrics open in a
  360 px side panel.
- **Auto-stop timer.** One timer button (Now Playing, floating window; the
  player bar's options menu) opens a small panel that leads with what is
  running. With nothing running it lists the ways to stop: at the end of this
  song, in 15 to 60 minutes, or a custom time on a − / + stepper. A running
  sleep timer takes the top as a large countdown with the clock time it stops
  at, "+10 min" and "Turn off", and the list folds away under "Change time".
  "When you're away" (stop after a time without activity) is a switch at the
  bottom rather than a mode, because it is a standing preference rather than a
  one-off: it runs beside a sleep timer, stays on until turned off, and is also
  in Settings. Outside the panel the button carries the minutes left (or a note
  for the end of the song), so a glance tells how long the music has. Playback
  fades out over the last ten seconds instead of cutting off, the end-of-song
  option never stops mid-song, and the message left behind has an undo icon
  that resumes playback.
- **Player layouts (tablet and desktop).** The layout menu (the floating
  window's layout button, the top of the bar's options menu) lists three
  options, top to bottom: full screen, a floating window in the bottom-right
  corner, and the bottom bar; full screen covers either of the others and
  returns to it on close. The bottom bar's handle holds a chevron
  and a pin. Unpinned, the bar auto-hides like NetEase Cloud Music: it slides
  away, leaving the handle, and comes back on hover. The chevron hides or shows
  it right away; the pin keeps it open. The floating window is a
  compact Now Playing (artwork backdrop, transport, volume, lyrics and queue
  inside it); its grabber shrinks it back to the bottom bar. Now Playing names
  the page the song was played from (or its album) at the top, a link back to
  it; double-clicking the artwork in the window or in full screen goes there too. Layout-dependent spacing
  uses `--player-reserve` and `--player-clearance`, never `--playerbar-h`.
- **Keyboard.** Space plays or pauses, ←/→ seek 5 seconds, Shift+←/→ change
  track, and M mutes. Ctrl/⌘+K opens Search & quick actions.
- **Continuity.** The next track preloads shortly before the end; Media Session
  exposes artwork and transport controls; half a track or 4 minutes of it count
  as a play, which is reported when the track ends or the page is hidden. A song that cannot be played shows a toast and is
  skipped; while the server is unreachable, the song and its position stay and
  playback goes on when the connection is back.

## PWA

The manifest names the app "Rainy", uses `standalone` display, and lists
64 px, 192 px, 512 px, and maskable 512 px icons; `index.html` links a 180 px
Apple touch icon. All of them come from the mascot icon art:
`pnpm generate-pwa-assets` renders the favicon and the regular icons from
`web/public/icon-source.png`, and
`RAINY_ICON_SET=adaptive pnpm generate-pwa-assets` renders the maskable and
Apple icons from the full-bleed `web/public/icon-source-maskable.png`, whose
head stays inside the central 80 % because the platform cuts its own shape. iOS
meta tags enable full-screen, black-translucent status bar, and
`viewport-fit=cover` layouts.
An "update available" toast offers new versions instead of reloading silently.

## Related Docs

- [Frontend architecture](../architecture/frontend.md)
- [Testing: browser checks](testing.md#browser-checks)
- [Playback guide](../user/playback.md)
