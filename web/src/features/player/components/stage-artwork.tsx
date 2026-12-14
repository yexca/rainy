import { Radio } from 'lucide-react'
import { AnimatePresence, motion, useMotionValue, useReducedMotion, type Transition } from 'motion/react'
import { useCallback, useEffect, useLayoutEffect, useRef, useState, type Ref, type RefObject } from 'react'

import { CoverArt } from '@/components/cover-art'
import { coverSrcSet, coverUrlForPixels } from '@/lib/cover'
import { cn } from '@/lib/utils'

import { registerArtworkAngle, type ArtworkSurface } from '../hooks/artwork-flight'
import type { SheetArea } from '../hooks/use-sheet-area'
import { usePlaySource } from '../hooks/use-play-source'
import { useRecordSpin } from '../hooks/use-record-spin'
import { MORPH_BACK_DELAY_S, MORPH_S, sheetRecordSize, TURNTABLE_AROUND, TURNTABLE_EASE } from '../lib/turntable'
import type { PlayableTrack } from '../types'
import { LYRIC_LINE_SLOT } from './current-lyric-line'
import { TurntablePlatter, TurntableTop } from './turntable'

const PAUSE_SPRING = { type: 'spring', stiffness: 260, damping: 22 } as const
/** The stage keeps 380px of its height for the header, title and controls under the cover. */
const STAGE_CHROME = 380

/**
 * The stage's large artwork (docs/architecture/contract.md §9.4): the cover, or with `turntable`
 * the record on the turntable, sized from its column's width and the viewport's height. The whole
 * turntable is centred in the column. The turntable is shorter than the cover by the lyric line
 * that appears under the title without the lyrics column, so the controls stay put.
 */
export function StageArtwork({
  track,
  disc,
  playing,
  turntable,
  lyricsOpen,
  layoutTransition,
}: {
  track: PlayableTrack
  /** The song's disc art (`useDiscArt`). */
  disc: string | undefined
  playing: boolean
  turntable: boolean
  lyricsOpen: boolean
  /** For the shared `stage-artwork` layout, which the queue's thumbnail also has. */
  layoutTransition: Transition
}) {
  const ref = useRef<HTMLDivElement>(null)
  const box = useColumnBox(ref, `${turntable}:${lyricsOpen}`)
  const cover = Math.max(160, Math.min(box.width, box.height - STAGE_CHROME))
  const record = Math.max(
    140,
    Math.min(box.width / TURNTABLE_AROUND.width, (lyricsOpen ? cover : cover - LYRIC_LINE_SLOT) / TURNTABLE_AROUND.height),
  )
  return (
    <RecordArtwork
      ref={ref}
      surface="stage"
      track={track}
      disc={disc}
      playing={playing}
      turntable={turntable}
      cover={cover}
      record={record}
      shift={TURNTABLE_AROUND.shift}
      instant={box.instant}
      layoutId="stage-artwork"
      layoutTransition={layoutTransition}
      opensSource
    />
  )
}

/**
 * The phone sheet's large artwork (docs/architecture/contract.md §9.4): the cover as large as its
 * area allows, or with `turntable` the record centred in the area, the tonearm reaching into the
 * area's side padding. `reserve` is the lyric line's slot the record leaves room for.
 */
export function SheetArtwork({
  track,
  disc,
  playing,
  turntable,
  area,
  reserve,
}: {
  track: PlayableTrack
  disc: string | undefined
  playing: boolean
  turntable: boolean
  area: SheetArea
  reserve: number
}) {
  const cover = Math.max(0, Math.min(area.width, area.height))
  const record = sheetRecordSize({ width: area.width, height: area.height - reserve, reach: area.reach })
  return (
    <RecordArtwork
      track={track}
      disc={disc}
      playing={playing}
      turntable={turntable}
      cover={cover}
      record={record}
      shift={0}
      instant={area.instant}
    />
  )
}

/**
 * The cover, or with `turntable` the record on the turntable, which is the same element, so
 * switching turns one into the other. The cover shrinks, rounds into the record and slides onto
 * the platter as the platter grows in under it, its picture fading to the disc art; then the
 * grooves come in and the arm swings in and, while the song plays, drops. Back, the arm swings
 * away first and the record turns upright as it becomes the cover. `shift` moves the record off
 * the centre (a fraction of its size) so the whole turntable is centred instead.
 *
 * Paused, the cover springs smaller (Apple Music behaviour); the record does not. With
 * `opensSource`, a double-click goes to the page the song was played from
 * (`hooks/use-play-source.ts`). On a `surface`, the artwork flight lands on its picture's box
 * (`data-player-artwork-face`, round on the turntable), which does not turn: the record turns
 * inside it (`data-player-artwork-spin`), and the flight reads its angle from
 * `registerArtworkAngle` rather than from the page, so it never measures a turned square.
 */
function RecordArtwork({
  ref,
  surface,
  track,
  disc,
  playing,
  turntable,
  cover,
  record,
  shift,
  instant: resized,
  layoutId,
  layoutTransition,
  opensSource = false,
}: {
  ref?: Ref<HTMLDivElement>
  surface?: ArtworkSurface
  track: PlayableTrack
  disc: string | undefined
  playing: boolean
  turntable: boolean
  /** The cover's and the record's sizes (px). */
  cover: number
  record: number
  shift: number
  instant: boolean
  layoutId?: string
  layoutTransition?: Transition
  opensSource?: boolean
}) {
  const reduce = useReducedMotion() ?? false
  const size = turntable ? record : cover

  // The record turns only once the arm has swung in and dropped.
  const [armIn, setArmIn] = useState(false)
  if (!turntable && armIn) setArmIn(false)
  const on = useRef(turntable)
  useEffect(() => {
    on.current = turntable
  }, [turntable])
  const onArmIn = useCallback(() => {
    if (on.current) setArmIn(true)
  }, [])
  const armDown = turntable && (armIn || reduce)
  const rotate = useMotionValue(0)
  useRecordSpin(rotate, turntable, turntable && playing && armDown, reduce)
  // A layout effect, so it is in place for the flight a parent's layout effect starts on open.
  useLayoutEffect(() => (surface ? registerArtworkAngle(surface, () => rotate.get()) : undefined), [surface, rotate])

  const source = usePlaySource(track)
  const onDoubleClick = opensSource ? source?.go : undefined
  const instant = resized || reduce
  const morph = { duration: instant ? 0 : MORPH_S, delay: turntable || instant ? 0 : MORPH_BACK_DELAY_S, ease: TURNTABLE_EASE }

  return (
    <motion.div
      ref={ref}
      layoutId={layoutId}
      data-player-artwork={surface}
      className="relative mx-auto shrink-0"
      initial={false}
      animate={{
        width: size,
        height: size,
        marginTop: turntable ? record * TURNTABLE_AROUND.above : 0,
        marginBottom: turntable ? record * TURNTABLE_AROUND.below : 0,
        left: turntable ? record * shift : 0,
      }}
      transition={{ default: morph, layout: layoutTransition }}
    >
      <AnimatePresence>{turntable ? <TurntablePlatter key="platter" reduce={reduce} /> : null}</AnimatePresence>
      <motion.div
        data-player-artwork-face=""
        className="absolute inset-0 transition-[border-radius] ease-[cubic-bezier(0.32,0.72,0,1)] motion-reduce:transition-none"
        style={{
          borderRadius: turntable ? record / 2 : 'var(--radius-xl)',
          transitionDuration: `${morph.duration * 1000}ms`,
          transitionDelay: `${morph.delay * 1000}ms`,
        }}
        onDoubleClick={onDoubleClick}
        // Keep the double-click from selecting the title under the artwork.
        onMouseDown={onDoubleClick ? (event) => event.detail > 1 && event.preventDefault() : undefined}
        initial={false}
        animate={{ scale: turntable || playing ? 1 : 0.8 }}
        transition={PAUSE_SPRING}
      >
        <motion.div
          data-player-artwork-spin=""
          className={cn(
            'absolute inset-0 overflow-hidden rounded-[inherit] transition-[box-shadow,background-color] duration-500',
            turntable
              ? 'bg-[#0b0b0b]'
              : cn('ring-1 ring-white/10', playing ? 'shadow-[0_28px_60px_-12px_rgba(0,0,0,0.6)]' : 'shadow-[0_14px_36px_-12px_rgba(0,0,0,0.45)]'),
          )}
          style={{ rotate }}
        >
          <CoverArt
            coverArt={track.coverArt}
            size={512}
            fluid
            priority
            flat
            keepPrevious
            icon={track.isRadio ? Radio : undefined}
            alt={track.album || track.title}
            className="size-full rounded-[inherit]"
          />
          <AnimatePresence>{turntable && disc ? <DiscPicture key={disc} disc={disc} reduce={reduce} /> : null}</AnimatePresence>
        </motion.div>
      </motion.div>
      <AnimatePresence>
        {turntable ? <TurntableTop key="top" playing={playing} armDown={armDown} onArmIn={onArmIn} reduce={reduce} /> : null}
      </AnimatePresence>
    </motion.div>
  )
}

/** The disc art over the cover on the record, fading in once it has loaded; none if it fails. */
function DiscPicture({ disc, reduce }: { disc: string; reduce: boolean }) {
  const [loaded, setLoaded] = useState(false)
  const [failed, setFailed] = useState(false)
  // Cached images can finish before React attaches `onLoad`.
  const ref = useCallback((img: HTMLImageElement | null) => {
    if (img?.complete && img.naturalWidth > 0) setLoaded(true)
  }, [])
  if (failed) return null
  return (
    <motion.img
      ref={ref}
      src={coverUrlForPixels(disc, 512)}
      srcSet={coverSrcSet(disc, 512)}
      alt=""
      decoding="async"
      draggable={false}
      onLoad={() => setLoaded(true)}
      onError={() => setFailed(true)}
      className="absolute inset-0 size-full object-cover"
      initial={{ opacity: 0 }}
      animate={{ opacity: loaded ? 1 : 0 }}
      transition={{ delay: reduce ? 0 : 0.12, duration: reduce ? 0.2 : 0.36 }}
      exit={{ opacity: 0, transition: { delay: reduce ? 0 : MORPH_BACK_DELAY_S, duration: 0.3 } }}
    />
  )
}

/**
 * The width of the column the artwork is in and the viewport's height, which size it. `instant`
 * marks a change from resizing the window, which the artwork follows at once; it clears when
 * `mode` changes, so switching still animates.
 */
function useColumnBox(ref: RefObject<HTMLElement | null>, mode: string) {
  const [box, setBox] = useState(() => ({
    width: Math.min(440, Math.max(0, window.innerWidth - 80)),
    height: window.innerHeight,
    instant: true,
  }))
  const [seenMode, setSeenMode] = useState(mode)
  if (seenMode !== mode) {
    setSeenMode(mode)
    if (box.instant) setBox({ ...box, instant: false })
  }
  useLayoutEffect(() => {
    const column = ref.current?.parentElement
    if (!column) return
    let viewport = ''
    const update = () => {
      const now = `${window.innerWidth}x${window.innerHeight}`
      const instant = now !== viewport
      viewport = now
      const width = column.clientWidth
      const height = window.innerHeight
      setBox((b) => (b.width === width && b.height === height ? b : { width, height, instant }))
    }
    update()
    const observer = new ResizeObserver(update)
    observer.observe(column)
    window.addEventListener('resize', update)
    return () => {
      observer.disconnect()
      window.removeEventListener('resize', update)
    }
  }, [ref])
  return box
}
