import { ListMusic, Maximize2, MessageSquareQuote, MoreHorizontal, Music, Radio } from 'lucide-react'
import { AnimatePresence, motion } from 'motion/react'
import { useCallback, useEffect, useLayoutEffect, useRef, useState, type PointerEvent as ReactPointerEvent, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import { ArtistLinks } from '@/components/artist-links'
import { CoverArt } from '@/components/cover-art'
import { Button } from '@/components/ui/button'
import { TrackActionsMenu } from '@/features/library/components/track-actions'
import { formatDuration } from '@/lib/format'
import { guessLang } from '@/lib/lyrics/bilingual'
import { albumPath } from '@/lib/paths'
import { cn } from '@/lib/utils'

import { usePlayerDock } from '../dock'
import { useBarLyric } from '../hooks/use-bar-lyric'
import { seekByKey } from '../hooks/seek-by-key'
import { useSliderDrag } from '../hooks/use-slider-drag'
import { pointerRatio } from '../lib/dock'
import { usePlaybackPrefs } from '../prefs'
import { useCurrentTrack, usePlayback, usePlayer, type PlaybackState } from '../store'
import type { PlayableTrack, PlayerPanel } from '../types'
import { BarOptions } from './bar-options'
import { LiveBadge } from './live-badge'
import { Marquee } from './now-playing-parts'
import { StarButton } from './star-button'
import { ModeToggle, NextButton, PlayPauseButton, PrevButton, RepeatButton, ShuffleButton } from './transport'
import { BarVolume } from './volume-control'

export function PlayerBar({ onMenuOpenChange }: { onMenuOpenChange?: (open: boolean) => void }) {
  const { t } = useTranslation('player')
  const track = useCurrentTrack()
  const panel = usePlayer((s) => s.panel)
  const setPanel = usePlayer((s) => s.setPanel)
  const togglePanel = (p: PlayerPanel) => setPanel(panel === p ? 'none' : p)

  return (
    <div
      role="region"
      aria-label={t('region')}
      data-player-surface="bar"
      className="ui-chrome glass @container/bar mx-auto grid h-(--playerbar-h) w-full max-w-[880px] grid-cols-[auto_minmax(0,1fr)_auto] items-center gap-3 rounded-full border border-border/60 px-4 shadow-xl shadow-black/10 dark:shadow-black/40"
    >
      <div className="flex items-center gap-0.5 @min-[36rem]/bar:gap-1.5">
        <ShuffleButton tone="bar" className="hidden size-8 @min-[36rem]/bar:grid" />
        <PrevButton tone="bar" size="sm" />
        <PlayPauseButton tone="bar" size="md" />
        <NextButton tone="bar" size="sm" />
        <RepeatButton tone="bar" className="hidden size-8 @min-[36rem]/bar:grid" />
      </div>

      <BarNowPlaying track={track} onMenuOpenChange={onMenuOpenChange} />

      <div className="flex items-center justify-end gap-0.5">
        <BarToggle
          label={t('lyrics.title')}
          active={panel === 'lyrics'}
          disabled={!track}
          onClick={() => togglePanel('lyrics')}
        >
          <MessageSquareQuote className="size-[18px]" strokeWidth={1.9} />
        </BarToggle>
        <BarToggle label={t('queue.title')} active={panel === 'queue'} onClick={() => togglePanel('queue')}>
          <ListMusic className="size-[18px]" strokeWidth={1.9} />
        </BarToggle>
        <BarVolume />
        <BarOptions onMenuOpenChange={onMenuOpenChange} />
      </div>
    </div>
  )
}

function BarToggle({
  label,
  active,
  disabled,
  onClick,
  children,
}: {
  label: string
  active: boolean
  disabled?: boolean
  onClick: () => void
  children: ReactNode
}) {
  return (
    <ModeToggle tone="bar" active={active} disabled={disabled} onClick={onClick} aria-label={label} className="size-8 rounded-md">
      {children}
    </ModeToggle>
  )
}

function BarNowPlaying({
  track,
  onMenuOpenChange,
}: {
  track: PlayableTrack | undefined
  onMenuOpenChange?: (open: boolean) => void
}) {
  const { t } = useTranslation('player')
  const setNowPlayingOpen = usePlayer((s) => s.setNowPlayingOpen)

  if (!track) {
    return (
      <div className="flex h-full min-w-0 flex-col pt-2 @min-[36rem]/bar:mx-2">
        <div className="flex h-[34px] min-w-0 items-center gap-2">
          <div className="grid size-[34px] shrink-0 place-items-center rounded-md bg-muted text-muted-foreground/60">
            <Music className="size-4" strokeWidth={1.5} />
          </div>
          <p className="min-w-0 truncate text-[13px] font-medium text-muted-foreground">{t('idle.title')}</p>
        </div>
        <div aria-hidden className="h-3 py-1">
          <div className="h-1 rounded-full bg-foreground/10" />
        </div>
      </div>
    )
  }

  return (
    <div className="group/np flex h-full min-w-0 flex-col pt-2 @min-[36rem]/bar:mx-2">
      <div className="flex h-[34px] min-w-0 items-center gap-2">
        <button
          type="button"
          onClick={() => setNowPlayingOpen(true)}
          aria-label={t('openNowPlaying')}
          data-player-artwork="bar"
          className="group/art relative shrink-0 rounded-md outline-none focus-visible:ring-2 focus-visible:ring-ring/60"
        >
          <CoverArt coverArt={track.coverArt} size={34} rounded="md" keepPrevious icon={track.isRadio ? Radio : undefined} />
          <span className="absolute inset-0 grid place-items-center rounded-md bg-black/40 text-white opacity-0 transition-opacity group-hover/art:opacity-100 group-focus-visible/art:opacity-100">
            <Maximize2 className="size-3.5" />
          </span>
        </button>

        <BarTitle track={track} />
        {track.starred ? <StarButton track={track} tone="bar" className="hidden @min-[36rem]/bar:grid" /> : null}
        {track.isRadio ? null : (
          <TrackActionsMenu
            tracks={[track]}
            onOpenChange={onMenuOpenChange}
            trigger={
              <Button variant="ghost" size="icon" aria-label={t('common:actions.more')} className="size-8 rounded-full text-muted-foreground">
                <MoreHorizontal className="size-5" strokeWidth={1.75} />
              </Button>
            }
          />
        )}
      </div>
      {track.isRadio ? (
        <div aria-hidden className="h-3 py-1">
          <div className="h-1 rounded-full bg-foreground/10" />
        </div>
      ) : (
        <BarProgress />
      )}
    </div>
  )
}

const NP_REVEAL = 'group-hover/np:opacity-100 group-has-[:focus-visible]/np:opacity-100'
const NP_FADE = 'group-hover/np:[mask-image:var(--np-fade)] group-has-[:focus-visible]/np:[mask-image:var(--np-fade)]'

function BarTitle({ track }: { track: PlayableTrack }) {
  const { t } = useTranslation('player')
  const setMode = usePlayerDock((s) => s.setMode)
  const lyric = useBarLyric(track)
  const titleRef = useRef<HTMLButtonElement>(null)
  const extrasRef = useRef<HTMLDivElement>(null)

  useLayoutEffect(() => {
    const title = titleRef.current
    const extras = extrasRef.current
    if (!title) return
    if (!extras) {
      title.style.removeProperty('--np-fade')
      return
    }
    const measure = () => {
      const width = extras.offsetWidth
      title.style.setProperty(
        '--np-fade',
        width > 0 ? `linear-gradient(to left, transparent ${width}px, #000 calc(${width}px + 1.25rem))` : 'none',
      )
    }
    measure()
    const observer = new ResizeObserver(measure)
    observer.observe(extras)
    return () => observer.disconnect()
  }, [track.isRadio])

  return (
    <div className="relative min-w-0 flex-1 leading-tight">
      <div data-slot="bar-song" className={cn('transition-opacity duration-150', lyric && SONG_HIDDEN)}>
        <button
          ref={titleRef}
          type="button"
          onClick={() => setMode('window')}
          aria-label={t('dock.openWindow')}
          className="block w-full text-left outline-none after:absolute after:inset-0 after:rounded-md focus-visible:after:ring-2 focus-visible:after:ring-ring/60"
        >
          {/* On an unrounded box: a mask clips to its element's rounded corners. */}
          <span className={cn('block min-w-0', NP_FADE)}>
            <Marquee className="text-[13px] font-medium">{track.title}</Marquee>
          </span>
        </button>

        {track.isRadio ? null : (
          <div
            ref={extrasRef}
            className={cn(
              'pointer-events-none absolute top-0 right-0 flex h-4 items-center gap-1 opacity-0 transition-opacity',
              NP_REVEAL,
            )}
          >
            <BarTimes />
            <StarButton
              track={track}
              tone="bar"
              className={cn('size-6 group-hover/np:pointer-events-auto', track.starred && '@min-[36rem]/bar:hidden')}
            />
          </div>
        )}
        {track.isRadio ? (
          <span className="pointer-events-none flex min-w-0 items-center gap-1.5 text-xs font-medium text-muted-foreground">
            <LiveBadge tone="bar" className="px-1.5 py-0 text-[9px]" />
            <span className="truncate">{t('live.radio')}</span>
          </span>
        ) : (
          <BarByline track={track} />
        )}
      </div>
      <BarLyric lyric={lyric} />
    </div>
  )
}

/** Not for focus on the "…" button: it gets visible focus back when the mouse closes its menu. */
const SONG_HIDDEN =
  'opacity-0 delay-400 group-[:is(:hover,:has([data-slot=bar-song]_:focus-visible),:has([aria-expanded=true]))]/np:opacity-100 group-[:is(:hover,:has([data-slot=bar-song]_:focus-visible),:has([aria-expanded=true]))]/np:delay-0'
const LYRIC_HIDDEN =
  'transition-opacity duration-150 delay-400 group-[:is(:hover,:has([data-slot=bar-song]_:focus-visible),:has([aria-expanded=true]))]/np:pointer-events-none group-[:is(:hover,:has([data-slot=bar-song]_:focus-visible),:has([aria-expanded=true]))]/np:opacity-0 group-[:is(:hover,:has([data-slot=bar-song]_:focus-visible),:has([aria-expanded=true]))]/np:delay-0'

function BarLyric({ lyric }: { lyric: ReturnType<typeof useBarLyric> }) {
  const translate = usePlaybackPrefs((s) => s.lyricsTranslation)
  const translation = translate ? lyric?.line.translations[0] : undefined
  return (
    <AnimatePresence>
      {lyric ? (
        <motion.div
          key="lyric"
          aria-hidden
          className="pointer-events-none absolute inset-x-0 -inset-y-0.5"
          initial={{ opacity: 0 }}
          // Matches the song's `delay-400`.
          animate={{ opacity: 1, transition: { duration: 0.15, delay: 0.4 } }}
          exit={{ opacity: 0, transition: { duration: 0.15 } }}
        >
          <div data-slot="bar-lyric" className={cn('pointer-events-auto relative h-full overflow-hidden', LYRIC_HIDDEN)}>
            <AnimatePresence initial={false}>
              <motion.div
                key={lyric.key}
                className="absolute inset-0 flex flex-col justify-center"
                initial={{ opacity: 0, y: 10 }}
                animate={{ opacity: 1, y: 0 }}
                exit={{ opacity: 0, y: -10 }}
                transition={{ duration: 0.2, ease: 'easeOut' }}
              >
                <span lang={guessLang(lyric.line.text)} className={cn('truncate font-medium', translation ? 'text-[13px]' : 'text-sm')}>
                  {lyric.line.text}
                </span>
                {translation ? (
                  <span lang={guessLang(translation)} className="truncate text-xs font-medium text-muted-foreground">
                    {translation}
                  </span>
                ) : null}
              </motion.div>
            </AnimatePresence>
          </div>
        </motion.div>
      ) : null}
    </AnimatePresence>
  )
}

/** A ring would be clipped by the marquee, so focus underlines. */
const BYLINE_LINK =
  'pointer-events-auto rounded-sm outline-none hover:text-foreground hover:underline focus-visible:bg-accent focus-visible:text-foreground focus-visible:underline'

function BarByline({ track }: { track: PlayableTrack }) {
  const artistId = track.segment && track.artist !== track.segment.track.artist ? '' : track.artistId
  return (
    <Marquee className="pointer-events-none relative text-xs font-medium text-muted-foreground">
      <ArtistLinks display={track.artist} artists={track.artists} fallbackId={artistId} className={BYLINE_LINK} />
      {track.album ? (
        <>
          {track.artist ? ' · ' : null}
          {track.albumId ? (
            <Link to={albumPath({ id: track.albumId, program: track.program })} className={BYLINE_LINK}>
              {track.album}
            </Link>
          ) : (
            track.album
          )}
        </>
      ) : null}
    </Marquee>
  )
}

function BarTimes() {
  const duration = usePlayback((s) => s.duration)
  const seconds = usePlayback((s) => Math.floor(s.currentTime))
  if (!(duration > 0)) return null
  return (
    <span aria-hidden className="tnum shrink-0 text-[11px] text-muted-foreground">
      {formatDuration(seconds)} / −{formatDuration(Math.max(0, duration - seconds))}
    </span>
  )
}

function BarProgress() {
  const { t } = useTranslation('player')
  const duration = usePlayback((s) => s.duration)
  const seconds = usePlayback((s) => Math.floor(s.currentTime))
  const [drag, setDrag] = useState<number | null>(null)
  const [hover, setHover] = useState<number | null>(null)
  const dragRef = useRef<number | null>(null)
  const fillRef = useRef<HTMLDivElement>(null)
  const bufferRef = useRef<HTMLDivElement>(null)
  const inactive = !(duration > 0)

  const paint = useCallback((ratio: number, buffered?: number) => {
    const r = Number.isFinite(ratio) ? Math.min(1, Math.max(0, ratio)) : 0
    if (fillRef.current) fillRef.current.style.transform = `scaleX(${r})`
    if (buffered !== undefined && bufferRef.current) {
      const b = Number.isFinite(buffered) ? Math.min(1, Math.max(0, buffered)) : 0
      bufferRef.current.style.transform = `scaleX(${b})`
    }
  }, [])

  useEffect(() => {
    const apply = (s: PlaybackState) => {
      const buffered = s.duration > 0 ? s.buffered / s.duration : 0
      paint(dragRef.current ?? (s.duration > 0 ? s.currentTime / s.duration : 0), buffered)
    }
    apply(usePlayback.getState())
    return usePlayback.subscribe(apply)
  }, [paint])

  const setDragging = (value: number | null) => {
    dragRef.current = value
    setDrag(value)
    if (value !== null) paint(value)
  }

  const handlers = useSliderDrag({
    disabled: inactive,
    getValue: () => {
      const s = usePlayback.getState()
      return s.duration > 0 ? s.currentTime / s.duration : 0
    },
    onStart: setDragging,
    onMove: setDragging,
    onEnd: (ratio, committed) => {
      setDragging(null)
      const s = usePlayback.getState()
      if (committed && s.duration > 0) s.seek(ratio * s.duration)
      else paint(s.duration > 0 ? s.currentTime / s.duration : 0)
    },
  })

  const onPointerMove = (event: ReactPointerEvent<HTMLDivElement>) => {
    if (event.pointerType !== 'touch' && !inactive) {
      const rect = event.currentTarget.getBoundingClientRect()
      setHover(pointerRatio(event.clientX, rect.left, rect.width))
    }
    handlers.onPointerMove(event)
  }

  const dragging = drag !== null
  const shown = dragging ? drag * duration : seconds
  const elapsed = formatDuration(shown)
  const total = formatDuration(duration)
  const preview = dragging ? drag : hover

  return (
    <div
      role="slider"
      tabIndex={inactive ? -1 : 0}
      aria-label={t('seek')}
      aria-valuemin={0}
      aria-valuemax={Math.round(duration)}
      aria-valuenow={Math.round(shown)}
      aria-valuetext={t('position', { elapsed, total })}
      aria-disabled={inactive || undefined}
      onKeyDown={(event) => {
        if (!inactive) seekByKey(event)
      }}
      {...handlers}
      onPointerMove={onPointerMove}
      onPointerLeave={() => setHover(null)}
      className={cn(
        'group/progress relative h-3 w-full touch-none rounded-full outline-none select-none focus-visible:ring-2 focus-visible:ring-ring/60',
        inactive ? 'cursor-default' : 'cursor-pointer',
      )}
    >
      <div
        className={cn(
          'absolute inset-x-0 top-1/2 -mt-[3px] h-1.5 overflow-hidden rounded-full bg-foreground/10 transition-transform duration-150 ease-out',
          dragging ? 'scale-y-100' : 'scale-y-[0.67] group-hover/progress:scale-y-100',
        )}
      >
        <div ref={bufferRef} className="absolute inset-0 origin-left bg-foreground/10" style={{ transform: 'scaleX(0)' }} />
        {preview !== null && !dragging ? (
          <div className="absolute inset-y-0 left-0 bg-foreground/15" style={{ width: `${preview * 100}%` }} />
        ) : null}
        <div
          ref={fillRef}
          className={cn(
            'absolute inset-0 origin-left',
            dragging ? 'bg-primary' : 'bg-foreground/60 group-hover/progress:bg-primary',
          )}
          style={{ transform: 'scaleX(0)' }}
        />
      </div>
      {preview !== null ? (
        <span
          aria-hidden
          className="tnum pointer-events-none absolute bottom-full mb-1 -translate-x-1/2 rounded-md bg-popover px-1.5 py-0.5 text-[10px] leading-none font-medium whitespace-nowrap text-popover-foreground shadow-md ring-1 ring-border"
          style={{ left: `clamp(1.25rem, ${preview * 100}%, calc(100% - 1.25rem))` }}
        >
          {formatDuration(preview * duration)}
        </span>
      ) : null}
    </div>
  )
}
