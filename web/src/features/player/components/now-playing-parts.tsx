import { Airplay, ListMusic, MessageSquareQuote, Radio } from 'lucide-react'
import { animate, motion, useReducedMotionConfig, type AnimationPlaybackControls } from 'motion/react'
import { useEffect, useLayoutEffect, useRef, useState, type FocusEvent, type MouseEvent, type PointerEventHandler, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import { ArtistLinks } from '@/components/artist-links'
import { CoverArt } from '@/components/cover-art'
import { DiscFace } from '@/components/disc-face'
import { TrackActionsMenu } from '@/features/library/components/track-actions'
import { albumPath } from '@/lib/paths'
import { cn } from '@/lib/utils'

import { showAirPlayPicker, useAirPlay } from '../engine/engine'
import { usePlaySource } from '../hooks/use-play-source'
import { usePlayer } from '../store'
import type { PlayableTrack, PlayerPanel } from '../types'
import { StarButton } from './star-button'
import { StopTimerButton } from './stop-timer-button'
import { PipLyricsButton } from './pip-lyrics-button'
import { TranslationToggle } from './translation-toggle'
import { ModeToggle } from './transport'

/**
 * Scrolls text back and forth when it doesn't fit (Apple Music style); static otherwise. Links
 * inside hold it: a hovered link pauses the scroll, and a link with keyboard focus rewinds it, so
 * the browser can bring the link into view.
 */
export function Marquee({ children, className }: { children: ReactNode; className?: string }) {
  const outerRef = useRef<HTMLDivElement>(null)
  const innerRef = useRef<HTMLSpanElement>(null)
  const scroll = useRef<AnimationPlaybackControls>(undefined)
  const reduceMotion = useReducedMotionConfig()
  const [overflow, setOverflow] = useState(0)
  const [focused, setFocused] = useState(false)

  // The text sets the inner box's width (it does not wrap), so watching both boxes also catches new
  // children; children that are elements are new on every render and would not do as a dependency.
  useLayoutEffect(() => {
    const outer = outerRef.current
    const inner = innerRef.current
    if (!outer || !inner) return
    const measure = () => setOverflow(Math.max(0, Math.ceil(inner.scrollWidth - outer.clientWidth)))
    measure()
    const observer = new ResizeObserver(measure)
    observer.observe(outer)
    observer.observe(inner)
    return () => observer.disconnect()
  }, [])

  // A focused link that new children removed never blurs.
  useLayoutEffect(() => {
    if (focused && !outerRef.current?.contains(document.activeElement)) setFocused(false)
  }, [children, focused])

  useEffect(() => {
    const inner = innerRef.current
    if (!inner || overflow === 0 || focused || reduceMotion) return
    const travel = overflow / 28
    const total = 2.5 + travel + 2.5 + travel
    const controls = animate(
      inner,
      { x: [0, 0, -overflow, -overflow, 0] },
      {
        duration: total,
        times: [0, 2.5 / total, (2.5 + travel) / total, (5 + travel) / total, 1],
        ease: 'easeInOut',
        repeat: Number.POSITIVE_INFINITY,
      },
    )
    scroll.current = controls
    return () => {
      controls.stop()
      scroll.current = undefined
      animate(inner, { x: 0 }, { duration: 0 })
    }
  }, [overflow, focused, reduceMotion])

  const onLink = (target: EventTarget) => target instanceof Element && target.closest('a') !== null
  const onBlur = (event: FocusEvent<HTMLDivElement>) => {
    if (event.currentTarget.contains(event.relatedTarget)) return
    event.currentTarget.scrollLeft = 0
    setFocused(false)
  }

  return (
    <div
      ref={outerRef}
      className={cn('overflow-hidden whitespace-nowrap', className)}
      onPointerOver={(event) => {
        if (onLink(event.target)) scroll.current?.pause()
      }}
      onPointerOut={() => scroll.current?.play()}
      onFocus={(event) => {
        if (event.target.matches(':focus-visible')) setFocused(true)
      }}
      onBlur={onBlur}
    >
      <span ref={innerRef} className="inline-block pr-px">
        {children}
      </span>
    </div>
  )
}

/**
 * Large artwork that springs smaller while paused (Apple Music behaviour). With `opensSource`, a
 * double-click goes to the page the song was played from (`hooks/use-play-source.ts`). A `disc`
 * (the picture of the disc the song is on) waits behind the cover; with `discOut` it slides out to
 * the right and turns, and back in it hides.
 */
export function NowPlayingArtwork({
  track,
  playing,
  opensSource,
  disc,
  discOut = false,
  className,
}: {
  track: PlayableTrack
  playing: boolean
  opensSource?: boolean
  disc?: string
  discOut?: boolean
  className?: string
}) {
  const source = usePlaySource(track)
  const onDoubleClick = opensSource ? source?.go : undefined
  return (
    <motion.div
      className={cn('relative aspect-square', className)}
      onDoubleClick={onDoubleClick}
      // Keep the double-click from selecting the title next to the artwork.
      onMouseDown={onDoubleClick ? (event) => event.detail > 1 && event.preventDefault() : undefined}
      initial={false}
      animate={{ scale: playing ? 1 : 0.8 }}
      transition={{ type: 'spring', stiffness: 260, damping: 22 }}
    >
      {disc ? <DiscBehind key={disc} disc={disc} out={discOut} spinning={discOut && playing} /> : null}
      <CoverArt
        coverArt={track.coverArt}
        size={512}
        fluid
        priority
        flat
        keepPrevious
        rounded="xl"
        icon={track.isRadio ? Radio : undefined}
        alt={track.album || track.title}
        className={cn(
          'ring-1 ring-white/10 transition-shadow duration-500',
          playing ? 'shadow-[0_28px_60px_-12px_rgba(0,0,0,0.6)]' : 'shadow-[0_14px_36px_-12px_rgba(0,0,0,0.45)]',
        )}
      />
    </motion.div>
  )
}

/**
 * The disc behind the Now Playing cover. In, it sits wholly behind the cover and is faded out too:
 * the artwork flight hides the cover while the stage opens and closes, and the disc must not show
 * through. A new disc (keyed by its art) starts in and then slides out.
 */
function DiscBehind({ disc, out, spinning }: { disc: string; out: boolean; spinning: boolean }) {
  const [failed, setFailed] = useState(false)
  const [placed, setPlaced] = useState(false)
  useEffect(() => {
    // Two frames: the browser has drawn it in before it is moved out, so the move animates.
    let frame = requestAnimationFrame(() => {
      frame = requestAnimationFrame(() => setPlaced(true))
    })
    return () => cancelAnimationFrame(frame)
  }, [])
  if (failed) return null
  return (
    <span
      aria-hidden
      className={cn(
        'absolute top-[4%] left-[4%] aspect-square h-[92%] rounded-full shadow-[0_14px_36px_-12px_rgba(0,0,0,0.5)] ring-1 ring-white/10 transition-[translate,opacity] duration-700 ease-out motion-reduce:transition-none',
        out && placed ? 'translate-x-[20%]' : 'opacity-0',
      )}
    >
      <DiscFace coverArt={disc} size={512} spinning={spinning} onError={() => setFailed(true)} className="block size-full" />
    </span>
  )
}

/** Title + artist · album (→ their pages) + star + actions menu, on artwork backgrounds. */
export function NowPlayingTitle({
  track,
  size = 'lg',
  className,
  onPointerDown,
}: {
  track: PlayableTrack
  size?: 'lg' | 'sm'
  className?: string
  onPointerDown?: PointerEventHandler<HTMLDivElement>
}) {
  const { t } = useTranslation('player')
  const large = size === 'lg'
  const bylineText = large ? 'text-[21px] leading-7' : 'text-sm leading-5'

  return (
    <div className={cn('flex items-center gap-3', className)} onPointerDown={onPointerDown}>
      <div className="min-w-0 flex-1">
        <Marquee className={cn('font-semibold text-white', large ? 'text-[21px] leading-7' : 'text-base leading-6')}>{track.title}</Marquee>
        {track.isRadio ? (
          <p className={cn('truncate text-white/60', bylineText)}>{t('live.radio')}</p>
        ) : (
          <NowPlayingByline track={track} className={bylineText} />
        )}
      </div>
      <StarButton track={track} tone="sheet" />
      {!track.isRadio ? (
        <TrackActionsMenu
          tracks={[track]}
          className="size-9 rounded-full bg-white/10 text-white hover:bg-white/20 hover:text-white focus-visible:ring-white/60 dark:hover:bg-white/20"
        />
      ) : null}
    </div>
  )
}

/** A ring would be clipped by the marquee, so focus underlines. */
const BYLINE_LINK = 'rounded-sm outline-none hover:text-white/85 hover:underline focus-visible:text-white focus-visible:underline'

/** "artist · album", each linked to its page; following a link closes full-screen Now Playing. */
function NowPlayingByline({ track, className }: { track: PlayableTrack; className?: string }) {
  const setNowPlayingOpen = usePlayer((s) => s.setNowPlayingOpen)
  // A song inside a file may name another artist than the file, whose page its id would open.
  const artistId = track.segment && track.artist !== track.segment.track.artist ? '' : track.artistId
  const onClick = (event: MouseEvent) => {
    if (event.target instanceof Element && event.target.closest('a')) setNowPlayingOpen(false)
  }
  return (
    <div onClick={onClick}>
      <Marquee className={cn('text-white/60', className)}>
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
    </div>
  )
}

/** Opens the AirPlay device picker (only where Safari supports it and a device is around). */
export function AirPlayButton({ className }: { className?: string }) {
  const { t } = useTranslation('player')
  const available = useAirPlay((s) => s.available)
  if (!available) return null
  return (
    <ModeToggle tone="sheet" active={false} onClick={showAirPlayPicker} aria-label={t('airplay')} className={cn('size-11', className)}>
      <Airplay className="size-[22px]" strokeWidth={1.9} />
    </ModeToggle>
  )
}

/** Lyrics (+ translation while lyrics show) + picture-in-picture lyrics · AirPlay · auto-stop timer + queue under the transport. */
export function NowPlayingActions({
  track,
  className,
  showAirPlay = true,
}: {
  track: PlayableTrack
  className?: string
  showAirPlay?: boolean
}) {
  const { t } = useTranslation('player')
  const panel = usePlayer((s) => s.panel)
  const setPanel = usePlayer((s) => s.setPanel)
  const airPlay = useAirPlay((s) => s.available)
  const toggle = (p: PlayerPanel) => setPanel(panel === p ? 'none' : p)

  return (
    <div className={cn('flex items-center justify-between', className)}>
      <div className="flex items-center gap-2">
        <ModeToggle tone="sheet" active={panel === 'lyrics'} onClick={() => toggle('lyrics')} aria-label={t('lyrics.title')} className="size-11">
          <MessageSquareQuote className="size-[22px]" strokeWidth={1.9} />
        </ModeToggle>
        {panel === 'lyrics' ? <TranslationToggle track={track} tone="sheet" /> : null}
        <PipLyricsButton tone="sheet" />
      </div>
      {showAirPlay && airPlay ? <AirPlayButton /> : null}
      <div className="flex items-center gap-2">
        <StopTimerButton tone="sheet" />
        <ModeToggle tone="sheet" active={panel === 'queue'} onClick={() => toggle('queue')} aria-label={t('queue.title')} className="size-11">
          <ListMusic className="size-[22px]" strokeWidth={1.9} />
        </ModeToggle>
      </div>
    </div>
  )
}
