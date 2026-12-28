import { Radio } from 'lucide-react'
import { AnimatePresence, animate, motion, useMotionValue, useReducedMotion, useTransform, type PanInfo } from 'motion/react'
import { useEffect, useRef, type MouseEvent, type PointerEvent as ReactPointerEvent } from 'react'
import { useTranslation } from 'react-i18next'

import { CoverArt } from '@/components/cover-art'

import { keepsGoing } from '../lib/infinite'
import { useCurrentTrack, usePlayback, usePlayer, type PlaybackState } from '../store'
import type { PlayableTrack } from '../types'
import { LiveBadge } from './live-badge'
import { NextButton, PlayPauseButton } from './transport'

/** Upward swipe distance / velocity that opens Now Playing. */
const OPEN_OFFSET = -24
const OPEN_VELOCITY = -300
/** Sideways swipe distance / velocity that skips to the next or previous song. */
const SKIP_OFFSET = 56
const SKIP_VELOCITY = 400
/** Movement after which a press is a swipe, not a tap. */
const SWIPE_SLOP = 8
const SETTLE_SPRING = { type: 'spring', stiffness: 420, damping: 36 } as const

/**
 * Mobile floating mini player (docs/architecture/contract.md §9.4): a capsule above the tab bar
 * in the playing cover's colour (`--now-playing-tint`, mixed into the page background; the
 * accent until a cover is sampled), with the elapsed part of the track a lighter fill; tap or
 * swipe up opens Now Playing, swipe left / right skips to the next / previous song. Rendered by
 * the shell inside a fixed slot 8px above the tab bar (8px side margins); owns its height
 * (`--miniplayer-h`). Idle → nothing.
 */
export function MiniPlayer() {
  const track = useCurrentTrack()
  return <AnimatePresence initial={false}>{track ? <MiniPlayerPill key="mini" track={track} /> : null}</AnimatePresence>
}

/** Skip to the neighbouring entry: the next one as the next button does, the previous one without restarting the song. */
function skip(direction: 1 | -1) {
  const { queue, index, next, jumpTo } = usePlayer.getState()
  if (direction === 1) next()
  else jumpTo(index > 0 ? index - 1 : queue.length - 1)
}

function MiniPlayerPill({ track }: { track: PlayableTrack }) {
  const { t } = useTranslation('player')
  const setNowPlayingOpen = usePlayer((s) => s.setNowPlayingOpen)
  // Repeat-all wraps around the queue, as the transport buttons do; at the end of the queue,
  // infinite mode and similar songs go on with the songs they add, as the next button does.
  const canNext = usePlayer(
    (s) =>
      s.index < s.queue.length - 1 ||
      (s.repeat === 'all' && s.queue.length > 1) ||
      (keepsGoing(s) && !s.queue[s.index]?.isRadio),
  )
  const canPrev = usePlayer((s) => s.index > 0 || (s.repeat === 'all' && s.queue.length > 1))
  const reduceMotion = useReducedMotion() ?? false
  const open = () => setNowPlayingOpen(true)

  // The artwork and title follow a sideways swipe; the capsule itself stays put.
  const contentRef = useRef<HTMLSpanElement>(null)
  const x = useMotionValue(0)
  const opacity = useTransform(x, [-140, 0, 140], [0, 1, 0])
  const sideways = useRef(false)
  const pressedAt = useRef<{ x: number; y: number } | null>(null)

  const onDragEnd = (_: unknown, info: PanInfo) => {
    if (info.offset.y < OPEN_OFFSET || info.velocity.y < OPEN_VELOCITY) open()
  }

  const onPanStart = (_: unknown, info: PanInfo) => {
    sideways.current = Math.abs(info.offset.x) > Math.abs(info.offset.y)
  }

  const onPan = (_: unknown, info: PanInfo) => {
    if (!sideways.current) return
    const can = info.offset.x < 0 ? canNext : canPrev
    // Where there is nothing to skip to, the content only stretches a little.
    x.set(info.offset.x * (can ? 0.6 : 0.15))
  }

  const onPanEnd = (_: unknown, info: PanInfo) => {
    if (!sideways.current) return
    sideways.current = false
    const direction = info.offset.x < 0 ? 1 : -1
    const flung = Math.abs(info.velocity.x) > SKIP_VELOCITY && Math.sign(info.velocity.x) === Math.sign(info.offset.x)
    const can = direction === 1 ? canNext : canPrev
    if (!can || !(Math.abs(info.offset.x) > SKIP_OFFSET || flung)) {
      animate(x, 0, SETTLE_SPRING)
      return
    }
    if (reduceMotion) {
      x.set(0)
      skip(direction)
      return
    }
    // Out on the side it was swiped to, in from the other.
    const width = contentRef.current?.offsetWidth ?? 200
    void animate(x, -direction * width, { duration: 0.14, ease: 'easeIn' }).then(() => {
      skip(direction)
      x.set(direction * width * 0.5)
      animate(x, 0, SETTLE_SPRING)
    })
  }

  // A swipe ends with a click on whatever it started on: drop it. Measured here rather than in
  // `onPan`, which runs on the next frame, after a quick flick's click. Keyboard clicks have no
  // position (`detail` 0).
  const onPointerDownCapture = (event: ReactPointerEvent) => {
    pressedAt.current = { x: event.clientX, y: event.clientY }
  }
  const onClickCapture = (event: MouseEvent) => {
    const start = pressedAt.current
    if (event.detail === 0 || !start || Math.hypot(event.clientX - start.x, event.clientY - start.y) <= SWIPE_SLOP) return
    event.preventDefault()
    event.stopPropagation()
  }

  return (
    <motion.div
      className="ui-chrome relative h-(--miniplayer-h) overflow-hidden rounded-full bg-[color-mix(in_oklab,var(--now-playing-tint,var(--primary))_40%,var(--background))] shadow-lg shadow-black/15 transition-[background-color] duration-700 dark:shadow-black/40"
      initial={{ y: 72, opacity: 0 }}
      animate={{ y: 0, opacity: 1 }}
      exit={{ y: 72, opacity: 0 }}
      drag="y"
      dragDirectionLock
      dragConstraints={{ top: 0, bottom: 0 }}
      dragElastic={{ top: 0.35, bottom: 0.08 }}
      dragMomentum={false}
      onDragEnd={onDragEnd}
      onPanStart={onPanStart}
      onPan={onPan}
      onPanEnd={onPanEnd}
      onPointerDownCapture={onPointerDownCapture}
      onClickCapture={onClickCapture}
      style={{ touchAction: 'none' }}
    >
      {track.isRadio ? null : <MiniProgress />}
      <div className="relative flex h-full items-center gap-1 pr-1.5 pl-2">
        <button
          type="button"
          onClick={open}
          aria-label={t('openNowPlaying')}
          className="flex h-full min-w-0 flex-1 items-center rounded-full text-left outline-none transition-transform duration-150 active:scale-[0.98] focus-visible:ring-2 focus-visible:ring-ring/50"
        >
          <motion.span ref={contentRef} className="flex min-w-0 flex-1 items-center gap-3" style={{ x, opacity }}>
            <CoverArt coverArt={track.coverArt} size={40} shape="circle" keepPrevious icon={track.isRadio ? Radio : undefined} />
            <span className="min-w-0 flex-1 leading-tight">
              <span className="block truncate text-[15px] font-medium">{track.title}</span>
              <span className="flex min-w-0 items-center gap-1.5 text-[13px] text-foreground/75">
                {track.isRadio ? <LiveBadge tone="bar" className="px-1.5 py-0 text-[9px]" /> : null}
                <span className="truncate">{track.isRadio ? t('live.radio') : track.artist}</span>
              </span>
            </span>
          </motion.span>
        </button>
        <PlayPauseButton tone="bar" size="sm" />
        <NextButton tone="bar" size="sm" className="size-11" />
      </div>
    </motion.div>
  )
}

/** The elapsed part of the track as a lighter fill behind the content (DOM-driven, no re-renders). */
function MiniProgress() {
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const apply = (s: PlaybackState) => {
      const ratio = s.duration > 0 ? Math.min(1, Math.max(0, s.currentTime / s.duration)) : 0
      if (ref.current) ref.current.style.transform = `scaleX(${ratio})`
    }
    apply(usePlayback.getState())
    return usePlayback.subscribe(apply)
  }, [])
  return (
    <div ref={ref} aria-hidden className="absolute inset-0 origin-left bg-foreground/10" style={{ transform: 'scaleX(0)' }} />
  )
}
