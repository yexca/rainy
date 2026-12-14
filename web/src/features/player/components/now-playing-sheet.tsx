import { ChevronDown, Disc3, ListMusic, MessageSquareQuote, X } from 'lucide-react'
import {
  AnimatePresence,
  LayoutGroup,
  motion,
  useDragControls,
  useIsPresent,
  useMotionValue,
  useReducedMotion,
  useTransform,
  type PanInfo,
  type Variants,
} from 'motion/react'
import { useEffect, useLayoutEffect, useRef, useState, type PointerEvent as ReactPointerEvent, type ReactNode, type RefObject } from 'react'
import { useTranslation } from 'react-i18next'
import { useLocation } from 'react-router'

import { useIsMobile, useMediaQuery } from '@/hooks/use-media-query'
import { cn } from '@/lib/utils'

import { usePlayerDock } from '../dock'
import { flyArtwork } from '../hooks/artwork-flight'
import { useCoverColor } from '../hooks/use-cover-color'
import { useDiscArt } from '../hooks/use-disc-art'
import { useHeldWhileExiting } from '../hooks/use-held-while-exiting'
import { useSheetArea } from '../hooks/use-sheet-area'
import { FULL_CLIP_PATH, insetClipPath, rectCentreIn } from '../lib/dock'
import { sheetRecordSize } from '../lib/turntable'
import { LANDSCAPE_PHONE_QUERY } from '../lib/now-playing-lyrics'
import { useCurrentTrack, usePlayer } from '../store'
import type { PlayableTrack, PlayerPanel } from '../types'
import { CurrentLyricLineSlot, LYRIC_LINE_SLOT } from './current-lyric-line'
import { LiveProgress } from './live-badge'
import { LyricsView } from './lyrics-view'
import { NowPlayingBackground, NowPlayingPopups } from './now-playing-background'
import { AirPlayButton, NowPlayingActions, NowPlayingArtwork, NowPlayingTitle } from './now-playing-parts'
import { PlaySourceLink } from './play-source-link'
import { QueueView } from './queue-view'
import { Scrubber } from './scrubber'
import { SheetArtwork, StageArtwork } from './stage-artwork'
import { StopTimerButton } from './stop-timer-button'
import { PipLyricsButton } from './pip-lyrics-button'
import { TranslationToggle } from './translation-toggle'
import { NextButton, PlayPauseButton, PrevButton, RepeatButton, ShuffleButton } from './transport'
import { SheetVolume } from './volume-control'

const SHEET_SPRING = { type: 'spring', stiffness: 380, damping: 40, mass: 0.9 } as const
/** Stage: the controls moving up for the queue card, and the card itself. */
const STAGE_SPRING = { type: 'spring', stiffness: 420, damping: 40 } as const
/** Stage open / close: the iOS sheet curve, a little longer to open than to close (s). */
const STAGE_EASE = [0.32, 0.72, 0, 1] as const
const STAGE_OPEN_S = 0.5
const STAGE_CLOSE_S = 0.42
/** Scale the stage's content starts from / ends at while it grows out of / into the dock. */
const STAGE_CONTENT_SCALE = 0.92
/** Drag distance / velocity that dismisses the sheet. */
const DISMISS_OFFSET = 120
const DISMISS_VELOCITY = 500
/** Desktop queue / lyrics side panel width (docs/architecture/contract.md §9.4; keep in sync with `w-[360px]`). */
const SIDE_PANEL_WIDTH = 360
/** The phone sheet shows the lyric line under the title only while the record keeps this size beside it (px). */
const SHEET_LINE_MIN_RECORD = 200

/**
 * Now Playing (docs/architecture/contract.md §9.4): full-screen sheet on phones (spring slide-up, drag down to
 * dismiss), full-window "stage" on larger screens, plus the desktop side panel for queue /
 * lyrics. Mounted once by the shell; open state = `usePlayer().nowPlayingOpen`.
 */
export function NowPlayingSheet() {
  const isMobile = useIsMobile()
  // Phones in landscape are wider than the mobile breakpoint but still get the sheet.
  const landscapePhone = useMediaQuery(LANDSCAPE_PHONE_QUERY)
  const sheet = isMobile || landscapePhone
  const open = usePlayer((s) => s.nowPlayingOpen)
  const track = useCurrentTrack()
  const setNowPlayingOpen = usePlayer((s) => s.setNowPlayingOpen)
  const visible = open && !!track

  useCloseOnNavigate()

  // Nothing to show any more (queue cleared): reset the flag.
  useEffect(() => {
    if (open && !track) setNowPlayingOpen(false)
  }, [open, track, setNowPlayingOpen])

  return (
    <>
      <NowPlayingPopups coverArt={visible ? track?.coverArt : undefined}>
        <AnimatePresence>
          {visible && track ? (
            sheet ? (
              <MobileNowPlaying key="sheet" track={track} />
            ) : (
              <StageNowPlaying key="stage" track={track} />
            )
          ) : null}
        </AnimatePresence>
      </NowPlayingPopups>
      {!isMobile ? <SidePanel hidden={visible} /> : null}
    </>
  )
}

function close() {
  usePlayer.getState().setNowPlayingOpen(false)
}

/** Close Now Playing whenever the route changes (e.g. "Go to album" from the menu). */
function useCloseOnNavigate() {
  const { pathname } = useLocation()
  const last = useRef(pathname)
  useEffect(() => {
    if (pathname === last.current) return
    last.current = pathname
    close()
  }, [pathname])
}

/** A Radix menu / dialog is open on top: let it handle Escape. */
function overlayOnTop(): boolean {
  return document.querySelector('[role="menu"], [role="alertdialog"], [role="dialog"][data-state="open"]') !== null
}

/**
 * Modal behaviour for the full-screen surfaces: lock page scrolling, Escape closes, focus moves
 * in (and back out on close), browser chrome takes the backdrop colour.
 */
function useModalSurface(ref: RefObject<HTMLElement | null>, chromeColor: string) {
  useEffect(() => {
    const root = document.documentElement
    const previousOverflow = root.style.overflow
    const previousFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null
    root.style.overflow = 'hidden'
    ref.current?.focus({ preventScroll: true })
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape' && !event.defaultPrevented && !overlayOnTop()) close()
    }
    window.addEventListener('keydown', onKey)
    return () => {
      root.style.overflow = previousOverflow
      window.removeEventListener('keydown', onKey)
      previousFocus?.focus({ preventScroll: true })
    }
  }, [ref])

  // Tint the browser / status bar like the backdrop while open.
  useEffect(() => {
    const metas = Array.from(document.querySelectorAll<HTMLMetaElement>('meta[name="theme-color"]'))
    const previous = metas.map((m) => m.content)
    for (const meta of metas) meta.content = chromeColor
    return () => metas.forEach((meta, i) => (meta.content = previous[i]))
  }, [chromeColor])
}

// ---------------------------------------------------------------------------------------------
// Phone: full-screen sheet
// ---------------------------------------------------------------------------------------------

function MobileNowPlaying({ track }: { track: PlayableTrack }) {
  const { t } = useTranslation('player')
  const ref = useRef<HTMLDivElement>(null)
  const controls = useDragControls()
  const y = useMotionValue(0)
  const radius = useTransform(y, [0, 80], [0, 32])
  const panel = usePlayer((s) => s.panel)
  const isPlaying = usePlayer((s) => s.isPlaying)
  const landscape = useMediaQuery(LANDSCAPE_PHONE_QUERY)
  const palette = useCoverColor(track.coverArt)
  useModalSurface(ref, palette.top)
  const offscreen = typeof window === 'undefined' ? 1000 : window.innerHeight + 40
  // The cover turns into the record, centred, on the turntable (`SheetArtwork`); radio has none.
  const turntable = usePlayer((s) => s.stageTurntable) && !track.isRadio
  const disc = useDiscArt(track)
  const [areaEl, setAreaEl] = useState<HTMLDivElement | null>(null)
  const [slotEl, setSlotEl] = useState<HTMLDivElement | null>(null)
  const area = useSheetArea(areaEl, slotEl, String(turntable))
  // Portrait only, and only while the record keeps its size beside the line under the title.
  const lyricLine =
    turntable &&
    !landscape &&
    sheetRecordSize({ width: area.width, height: area.height - LYRIC_LINE_SLOT, reach: area.reach }) >= SHEET_LINE_MIN_RECORD
  const artwork = (
    <SheetArtwork
      track={track}
      disc={disc}
      playing={isPlaying}
      turntable={turntable}
      area={area}
      reserve={lyricLine ? LYRIC_LINE_SLOT : 0}
    />
  )

  const startDrag = (event: ReactPointerEvent) => {
    if (event.pointerType === 'mouse' && event.button !== 0) return
    // Buttons inside the drag areas keep working: drags only start after movement.
    controls.start(event)
  }

  const onDragEnd = (_: unknown, info: PanInfo) => {
    if (info.offset.y > DISMISS_OFFSET || info.velocity.y > DISMISS_VELOCITY) close()
  }

  const controlsBlock = (
    <div className="shrink-0">
      {track.isRadio ? <LiveProgress tone="sheet" /> : <Scrubber tone="sheet" />}
      <div className={cn('flex items-center justify-evenly', landscape ? 'my-1' : 'my-3')}>
        <PrevButton tone="sheet" />
        <PlayPauseButton tone="sheet" />
        <NextButton tone="sheet" />
      </div>
      <SheetVolume className={landscape ? 'mb-1' : 'mb-5'} />
      <NowPlayingActions track={track} className="-mx-1.5" turntable />
    </div>
  )

  return (
    <motion.div
      ref={ref}
      role="dialog"
      aria-modal="true"
      aria-label={t('nowPlaying')}
      tabIndex={-1}
      className="ui-chrome fixed inset-0 z-50 flex touch-none flex-col overflow-hidden text-white outline-none"
      style={{ y, borderTopLeftRadius: radius, borderTopRightRadius: radius }}
      // Pixels (not %) so the drag offset and the corner radius share one numeric motion value.
      initial={{ y: offscreen }}
      animate={{ y: 0 }}
      exit={{ y: offscreen }}
      transition={SHEET_SPRING}
      drag="y"
      dragControls={controls}
      dragListener={false}
      dragConstraints={{ top: 0, bottom: 0 }}
      dragElastic={{ top: 0, bottom: 1 }}
      dragMomentum={false}
      onDragEnd={onDragEnd}
    >
      <NowPlayingBackground coverArt={track.coverArt} playing={isPlaying} />

      <div className="relative flex min-h-0 flex-1 flex-col pt-safe pr-safe pb-safe pl-safe">
        {/* Grabber */}
        <div className="flex h-8 shrink-0 items-start justify-center pt-2" onPointerDown={startDrag}>
          <button
            type="button"
            onClick={close}
            aria-label={t('close')}
            className="grid h-6 w-20 place-items-center rounded-full outline-none focus-visible:ring-2 focus-visible:ring-white/60"
          >
            <span className="h-[5px] w-9 rounded-full bg-white/45" />
          </button>
        </div>
        {/* Landscape: beside the artwork, over the title, where the height is short. */}
        {landscape ? null : (
          <div className="-mt-1 flex shrink-0 justify-center px-7" onPointerDown={startDrag}>
            <PlaySourceLink track={track} variant="top" />
          </div>
        )}

        {landscape ? (
          <div className="flex min-h-0 flex-1 gap-6 px-6 pb-2">
            <div className="flex min-h-0 w-[44%] shrink-0 flex-col">
              {panel === 'none' ? (
                <div ref={setAreaEl} className="flex min-h-0 flex-1 items-center justify-center" onPointerDown={startDrag}>
                  {artwork}
                </div>
              ) : (
                <PanelContent panel={panel} track={track} tone="sheet" />
              )}
            </div>
            <div className="flex min-w-0 flex-1 flex-col justify-center gap-2">
              <PlaySourceLink track={track} variant="top" className="self-center" />
              <NowPlayingTitle track={track} size="sm" onPointerDown={startDrag} />
              {controlsBlock}
            </div>
          </div>
        ) : (
          <>
            {panel === 'none' ? (
              <div ref={setAreaEl} className="flex min-h-0 flex-1 items-center justify-center px-7 py-4" onPointerDown={startDrag}>
                {artwork}
              </div>
            ) : (
              <div className="flex min-h-0 flex-1 flex-col">
                <CompactHeader track={track} onPointerDown={startDrag} />
                <PanelContent panel={panel} track={track} tone="sheet" />
              </div>
            )}
            <div className="shrink-0 px-7 pb-2">
              {panel === 'none' ? (
                <>
                  <NowPlayingTitle track={track} className="mb-3" onPointerDown={startDrag} />
                  <div ref={setSlotEl}>
                    <CurrentLyricLineSlot track={track} shown={lyricLine} />
                  </div>
                </>
              ) : null}
              {controlsBlock}
            </div>
          </>
        )}
      </div>
    </motion.div>
  )
}

function CompactHeader({ track, onPointerDown }: { track: PlayableTrack; onPointerDown: (event: ReactPointerEvent) => void }) {
  return (
    <div className="flex shrink-0 items-center gap-3 px-6 pt-2 pb-3" onPointerDown={onPointerDown}>
      <motion.div initial={{ scale: 0.8, opacity: 0 }} animate={{ scale: 1, opacity: 1 }} transition={{ type: 'spring', stiffness: 400, damping: 30 }}>
        <NowPlayingArtworkThumb track={track} />
      </motion.div>
      <NowPlayingTitle track={track} size="sm" className="min-w-0 flex-1" />
    </div>
  )
}

function NowPlayingArtworkThumb({ track }: { track: PlayableTrack }) {
  return <NowPlayingArtwork track={track} playing className="w-16" />
}

function PanelContent({ panel, track, tone }: { panel: PlayerPanel; track: PlayableTrack; tone: 'sheet' | 'stage' }) {
  return (
    <div className="relative min-h-0 flex-1">
      <AnimatePresence mode="wait" initial={false}>
        <motion.div
          key={panel}
          className="absolute inset-0"
          initial={{ opacity: 0, y: 12 }}
          animate={{ opacity: 1, y: 0 }}
          exit={{ opacity: 0, y: -8 }}
          transition={{ duration: 0.18 }}
        >
          {panel === 'lyrics' ? <LyricsView track={track} tone={tone} /> : <QueueView tone={tone} />}
        </motion.div>
      </AnimatePresence>
    </div>
  )
}

// ---------------------------------------------------------------------------------------------
// Tablet / desktop: full-window stage
// ---------------------------------------------------------------------------------------------

/**
 * The box a `fixed inset-0` layer such as the stage gets: the viewport less a classic scrollbar's
 * reserved gutter (`scrollbar-gutter: stable` on <html>). `clientWidth` stops subtracting that
 * gutter once the stage locks page scrolling, so a probe measures it the same before and after.
 */
function fixedLayerBox(): DOMRect {
  const probe = document.createElement('div')
  probe.style.cssText = 'position:fixed;inset:0;visibility:hidden;pointer-events:none'
  document.body.append(probe)
  const box = probe.getBoundingClientRect()
  probe.remove()
  return box
}

/**
 * Where the stage grows from and collapses into: the docked player of the current layout (the
 * floating window or the bar's pill), as a `clip-path` on the stage and its centre as a fraction
 * of the stage. `null` when it is not on the page (an idle window): the stage slides and fades.
 */
function dockSurface(): { clip: string; origin: { x: number; y: number } } | null {
  const mode = usePlayerDock.getState().mode
  const surface = document.querySelector<HTMLElement>(`[data-player-surface="${mode}"]`)
  const rect = surface?.getBoundingClientRect()
  if (!surface || !rect || rect.width === 0 || rect.height === 0) return null
  const box = fixedLayerBox()
  const radius = Number.parseFloat(getComputedStyle(surface).borderTopLeftRadius) || 0
  return { clip: insetClipPath(rect, box, radius), origin: rectCentreIn(rect, box) }
}

/**
 * Opening, the stage grows out of the docked player (its clip opens from the window / pill to the
 * whole window while the layer fades in fast); closing, it shrinks back into it and fades out at
 * the end, uncovering the dock. Resolved when each animation starts, so the dock is measured
 * where it is then. Reduced motion: a plain fade.
 */
function stageVariants(reduce: boolean): Variants {
  return {
    docked: () => {
      const clip = reduce ? null : (dockSurface()?.clip ?? null)
      const move = { duration: STAGE_CLOSE_S, ease: STAGE_EASE }
      const fade = { duration: 0.2, delay: clip ? STAGE_CLOSE_S - 0.2 : 0, ease: 'easeIn' } as const
      if (!clip) return { opacity: 0, y: reduce ? 0 : 40, transition: { y: move, opacity: fade } }
      return { clipPath: clip, opacity: 0, transition: { clipPath: move, opacity: fade } }
    },
    open: {
      clipPath: FULL_CLIP_PATH,
      opacity: 1,
      y: 0,
      transition: {
        clipPath: { duration: STAGE_OPEN_S, ease: STAGE_EASE },
        y: { duration: STAGE_OPEN_S, ease: STAGE_EASE },
        opacity: { duration: 0.16, ease: 'easeOut' },
      },
    },
  }
}

/**
 * The stage's content (not its backdrop, which keeps filling the clip) zooms with it, around the
 * docked player's centre: up from {@link STAGE_CONTENT_SCALE} as the clip opens, back down as it
 * closes, so it reads as growing out of the dock rather than being uncovered. Uniform, so text
 * keeps its shape; the origin jumps while the scale is 1. Children of `stageVariants`.
 */
function stageContentVariants(reduce: boolean): Variants {
  return {
    docked: () => {
      const dock = reduce ? null : dockSurface()
      if (!dock) return { scale: 1 }
      return {
        scale: STAGE_CONTENT_SCALE,
        originX: dock.origin.x,
        originY: dock.origin.y,
        transition: { scale: { duration: STAGE_CLOSE_S, ease: STAGE_EASE }, originX: { duration: 0 }, originY: { duration: 0 } },
      }
    },
    open: { scale: 1, transition: { scale: { duration: STAGE_OPEN_S, ease: STAGE_EASE } } },
  }
}

/**
 * The cover flies from the docked player's artwork to the stage's as it opens, and back as it
 * closes (`flyArtwork`), alongside the clip and zoom; before paint, so neither real artwork shows
 * in its place first.
 */
function useArtworkFlight(reduce: boolean) {
  const isPresent = useIsPresent()
  useLayoutEffect(() => {
    if (reduce) return
    const dock = usePlayerDock.getState().mode
    if (isPresent) flyArtwork(dock, 'stage', STAGE_OPEN_S, STAGE_EASE)
    else flyArtwork('stage', dock, STAGE_CLOSE_S, STAGE_EASE)
  }, [isPresent, reduce])
}

function StageNowPlaying({ track }: { track: PlayableTrack }) {
  const { t } = useTranslation('player')
  const ref = useRef<HTMLDivElement>(null)
  // Closing hands the side panel / window its view back (`setNowPlayingOpen`): keep the stage's
  // layout, so it does not jump to the centred artwork while it collapses.
  const panel = useHeldWhileExiting(usePlayer((s) => s.panel))
  const reduceMotion = useReducedMotion() ?? false
  useArtworkFlight(reduceMotion)
  const setPanel = usePlayer((s) => s.setPanel)
  const isPlaying = usePlayer((s) => s.isPlaying)
  const palette = useCoverColor(track.coverArt)
  useModalSurface(ref, palette.top)
  // Lyrics take the right column (the shared `panel`); the queue is a card under the controls,
  // independent of it, so both can be open.
  const lyricsOpen = panel === 'lyrics'
  const [queueOpen, setQueueOpen] = useState(() => usePlayer.getState().panel === 'queue')
  // The large cover turns into the record on the turntable (`StageArtwork`); the queue's thumbnail
  // layout wins over both. Radio has no record to play.
  const turntableOn = usePlayer((s) => s.stageTurntable)
  const setStageTurntable = usePlayer((s) => s.setStageTurntable)
  const turntable = turntableOn && !track.isRadio
  // The record shows the disc the song is on.
  const disc = useDiscArt(track)

  return (
    <motion.div
      ref={ref}
      role="dialog"
      aria-modal="true"
      aria-label={t('nowPlaying')}
      tabIndex={-1}
      className="ui-chrome fixed inset-0 z-50 flex flex-col overflow-hidden text-white outline-none"
      data-slot="now-playing-stage"
      variants={stageVariants(reduceMotion)}
      initial="docked"
      animate="open"
      exit="docked"
    >
      <NowPlayingBackground coverArt={track.coverArt} playing={isPlaying} />

      <motion.div variants={stageContentVariants(reduceMotion)} className="relative flex min-h-0 flex-1 flex-col">
        <header className="relative flex h-16 shrink-0 items-center justify-between px-5 pt-safe">
          <button
            type="button"
            onClick={close}
            aria-label={t('close')}
            className="grid size-10 place-items-center rounded-full bg-white/10 text-white transition-colors outline-none hover:bg-white/20 focus-visible:ring-2 focus-visible:ring-white/60"
          >
            <ChevronDown className="size-5" />
          </button>
          {/* Centred in the header, clear of the close button and the toggles (up to 6 × 40px). */}
          <div className="pointer-events-none absolute inset-x-0 top-[var(--safe-top)] bottom-0 flex items-center justify-center">
            <PlaySourceLink track={track} variant="top" className="pointer-events-auto max-w-[calc(100%-35rem)]" />
          </div>
          <div className="relative flex items-center gap-1">
            <StopTimerButton tone="stage" />
            <PipLyricsButton tone="stage" />
            {lyricsOpen ? <TranslationToggle track={track} tone="stage" /> : null}
            {!track.isRadio ? (
              <StageToggle active={turntableOn} onClick={() => setStageTurntable(!turntableOn)} label={t('turntable')}>
                <Disc3 className="size-[18px]" strokeWidth={1.9} />
              </StageToggle>
            ) : null}
            <StageToggle active={lyricsOpen} onClick={() => setPanel(lyricsOpen ? 'none' : 'lyrics')} label={t('lyrics.title')}>
              <MessageSquareQuote className="size-[18px]" strokeWidth={1.9} />
            </StageToggle>
            <StageToggle active={queueOpen} onClick={() => setQueueOpen(!queueOpen)} label={t('queue.title')}>
              <ListMusic className="size-[18px]" strokeWidth={1.9} />
            </StageToggle>
          </div>
        </header>

        <div
          className={cn(
            'relative mx-auto flex min-h-0 w-full flex-1 px-10 pb-10',
            lyricsOpen ? 'max-w-6xl gap-14' : 'max-w-xl justify-center',
            queueOpen ? 'items-stretch' : 'items-center',
          )}
        >
          <LayoutGroup>
            <motion.div
              layout="position"
              transition={STAGE_SPRING}
              className={cn(
                'relative flex w-full flex-col',
                lyricsOpen ? 'max-w-[400px] shrink-0' : 'max-w-[440px]',
                queueOpen && 'min-h-0 pt-4',
              )}
            >
              {queueOpen ? (
                <div className="flex items-center gap-4">
                  <motion.div layoutId="stage-artwork" transition={STAGE_SPRING} data-player-artwork="stage" className="w-20 shrink-0">
                    <NowPlayingArtwork track={track} playing opensSource />
                  </motion.div>
                  <NowPlayingTitle track={track} size="sm" className="min-w-0 flex-1" />
                </div>
              ) : (
                <>
                  <StageArtwork
                    track={track}
                    disc={disc}
                    playing={isPlaying}
                    turntable={turntable}
                    lyricsOpen={lyricsOpen}
                    layoutTransition={STAGE_SPRING}
                  />
                  <NowPlayingTitle track={track} className="mt-7" />
                  <CurrentLyricLineSlot track={track} shown={turntable && !lyricsOpen} />
                </>
              )}
              <motion.div layout="position" transition={STAGE_SPRING} className={queueOpen ? 'mt-3' : 'mt-4'}>
                {track.isRadio ? <LiveProgress tone="sheet" /> : <Scrubber tone="sheet" />}
                <div className="mt-2 flex items-center justify-between">
                  <ShuffleButton tone="sheet" className="size-10" />
                  <div className="flex items-center gap-4">
                    <PrevButton tone="sheet" />
                    <PlayPauseButton tone="sheet" />
                    <NextButton tone="sheet" />
                  </div>
                  <RepeatButton tone="sheet" className="size-10" />
                </div>
                <SheetVolume className={queueOpen ? 'mt-2' : 'mt-4'} />
                <AirPlayButton className={cn('mx-auto', queueOpen ? 'mt-1' : 'mt-3')} />
              </motion.div>

              <AnimatePresence initial={false} mode="popLayout">
                {queueOpen ? (
                  <motion.section
                    key="queue"
                    aria-label={t('queue.title')}
                    className="relative isolate mt-4 flex min-h-0 flex-1 flex-col overflow-hidden rounded-3xl pt-4 shadow-2xl shadow-black/40 ring-1 ring-white/15"
                    initial={{ opacity: 0, y: 48 }}
                    animate={{ opacity: 1, y: 0 }}
                    exit={{ opacity: 0, y: 48 }}
                    transition={STAGE_SPRING}
                  >
                    {/* Blur on a sibling layer: a backdrop filter on an ancestor would offset the drag overlay. */}
                    <div aria-hidden className="absolute inset-0 -z-10 bg-black/25 backdrop-blur-2xl" />
                    <QueueView tone="stage" className="px-2" />
                  </motion.section>
                ) : null}
              </AnimatePresence>
            </motion.div>
          </LayoutGroup>

          {lyricsOpen ? (
            <div className="flex h-full min-h-0 min-w-0 flex-1 flex-col py-4">
              <PanelContent panel="lyrics" track={track} tone="stage" />
            </div>
          ) : null}
        </div>
      </motion.div>
    </motion.div>
  )
}

function StageToggle({ active, onClick, label, children }: { active: boolean; onClick: () => void; label: string; children: ReactNode }) {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-pressed={active}
      aria-label={label}
      title={label}
      className={cn(
        'grid size-10 place-items-center rounded-full transition-colors outline-none focus-visible:ring-2 focus-visible:ring-white/60',
        active ? 'bg-white/25 text-white' : 'text-white/70 hover:bg-white/10 hover:text-white',
      )}
    >
      {children}
    </button>
  )
}

// ---------------------------------------------------------------------------------------------
// Desktop side panel (queue / lyrics while browsing with the bottom bar; the floating window
// shows them inside itself)
// ---------------------------------------------------------------------------------------------

function SidePanel({ hidden }: { hidden: boolean }) {
  const { t } = useTranslation('player')
  const panel = usePlayer((s) => s.panel)
  const setPanel = usePlayer((s) => s.setPanel)
  const barMode = usePlayerDock((s) => s.mode === 'bar')
  const track = useCurrentTrack()
  const show = panel !== 'none' && !hidden && barMode

  // Publish the panel width so the shell can make room for it instead of covering the page.
  useEffect(() => {
    if (!show) return
    const root = document.documentElement
    root.style.setProperty('--player-panel-w', `${SIDE_PANEL_WIDTH}px`)
    return () => {
      root.style.removeProperty('--player-panel-w')
    }
  }, [show])

  return (
    <AnimatePresence>
      {show ? (
        <motion.aside
          key="side-panel"
          aria-label={panel === 'lyrics' ? t('lyrics.title') : t('queue.title')}
          className="ui-chrome glass fixed top-(--app-header-h) right-0 bottom-(--player-reserve) z-35 flex w-[360px] max-w-[calc(100vw-4rem)] flex-col border-l border-border/60 shadow-[-12px_0_32px_-24px_rgba(0,0,0,0.35)]"
          initial={{ x: '100%' }}
          animate={{ x: 0 }}
          exit={{ x: '100%' }}
          transition={{ type: 'spring', stiffness: 420, damping: 42 }}
        >
          <header className="flex h-14 shrink-0 items-center gap-2 px-3">
            {/* Fixed width: the view's buttons come and go on the right without moving the switch. */}
            <div role="tablist" aria-label={t('panel')} className="grid w-48 shrink-0 grid-cols-2 rounded-lg bg-muted p-0.5">
              {(['queue', 'lyrics'] as const).map((p) => (
                <button
                  key={p}
                  type="button"
                  role="tab"
                  aria-selected={panel === p}
                  onClick={() => setPanel(p)}
                  className={cn(
                    'h-8 truncate rounded-md px-1 text-sm font-medium transition-[background-color,color,box-shadow] outline-none focus-visible:ring-2 focus-visible:ring-ring/50',
                    panel === p ? 'bg-background text-foreground shadow-sm' : 'text-muted-foreground hover:text-foreground',
                  )}
                >
                  {p === 'queue' ? t('queue.title') : t('lyrics.title')}
                </button>
              ))}
            </div>
            <div className="flex-1" />
            {panel === 'lyrics' ? <TranslationToggle track={track} tone="panel" /> : null}
            {panel === 'lyrics' ? <PipLyricsButton tone="panel" /> : null}
            <button
              type="button"
              onClick={() => setPanel('none')}
              aria-label={t('closePanel')}
              className="grid size-8 place-items-center rounded-md text-muted-foreground outline-none hover:bg-accent hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50"
            >
              <X className="size-4" />
            </button>
          </header>
          <div className="min-h-0 flex-1">
            {panel === 'lyrics' ? <LyricsView track={track} tone="panel" /> : <QueueView tone="panel" />}
          </div>
        </motion.aside>
      ) : null}
    </AnimatePresence>
  )
}
