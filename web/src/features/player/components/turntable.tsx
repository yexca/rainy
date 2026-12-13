import { useReducedMotion } from 'motion/react'
import { useEffect, useRef, useState, type CSSProperties } from 'react'

import { CoverArt } from '@/components/cover-art'
import { coverSrcSet, coverUrlForPixels } from '@/lib/cover'
import { cn } from '@/lib/utils'

import {
  LABEL_RADIUS,
  RECORD_CENTER,
  RECORD_RADIUS,
  RIM_RADIUS,
  SPINDLE_RADIUS,
  TONEARM_LENGTH,
  TONEARM_PIVOT,
  TONEARM_REST,
  TURNTABLE_HEIGHT,
  TURNTABLE_WIDTH,
  tonearmAngle,
} from '../lib/turntable'
import { usePlayback } from '../store'
import type { PlayableTrack } from '../types'

/** Degrees a second at full speed: a turn every 3.6 s, half of 33⅓ rpm, calm enough beside lyrics. */
const SPEED = 100
/** How quickly the record speeds up once the arm is down, and slows down on pause (time constants, s). */
const SPIN_UP_S = 0.45
const SPIN_DOWN_S = 0.6
/** The record starts once the arm has nearly dropped; the arm lifts once the record has slowed (ms). */
const SPIN_DELAY_MS = 550
const LIFT_DELAY_MS = 350
const ARM_MOVE = 'transform 700ms cubic-bezier(0.32, 0.72, 0, 1)'
/** The arm's position is rounded to this many steps a song, so it re-renders only when it moves. */
const ARM_STEPS = 400

/** The arm's own drawing: a box around it with the pivot at `ARM_PIVOT`, in turntable units. */
const ARM_BOX = { width: 16, height: TONEARM_LENGTH + 18 }
const ARM_PIVOT = { x: 8, y: 14 }

const percentX = (units: number) => `${(units / TURNTABLE_WIDTH) * 100}%`
const percentY = (units: number) => `${(units / TURNTABLE_HEIGHT) * 100}%`

/** A circle around the record's centre (the box keeps the units square). */
function around(radius: number): CSSProperties {
  return {
    left: percentX(RECORD_CENTER.x - radius),
    top: percentY(RECORD_CENTER.y - radius),
    width: percentX(2 * radius),
    height: percentY(2 * radius),
  }
}

const GROOVES_RADIUS = RECORD_RADIUS - 1.2
/** Grooves stop a little outside the label area, where the stylus ends a song. */
const GROOVES_FROM = `${((LABEL_RADIUS + 3) / GROOVES_RADIUS) * 100}%`

/**
 * The stage's turntable (docs/architecture/contract.md §9.4): a picture record on the platter,
 * its whole face the song's disc art (its cover, cut round, when the disc has none), and a
 * tonearm. While the song plays the arm drops onto the record and then the record speeds up; on
 * pause it slows to a stop where it is and then the arm lifts. The arm follows the song from the
 * outer groove towards the centre (`tonearmAngle`). Grooves and light lie over the picture and
 * stay still while it turns. Decorative: the controls are elsewhere. Under reduced motion the
 * record stands still and the arm moves at once.
 */
export function Turntable({
  track,
  disc,
  playing,
  className,
}: {
  track: PlayableTrack
  /** The song's disc art (`useDiscArt`). */
  disc: string | undefined
  playing: boolean
  className?: string
}) {
  const reduce = useReducedMotion() ?? false
  const progress = usePlayback((s) => (s.duration > 0 ? Math.round((s.currentTime / s.duration) * ARM_STEPS) / ARM_STEPS : 0))
  const recordRef = useRef<HTMLDivElement>(null)
  const turn = useRef({ angle: 0, speed: 0 })

  // The record turns by frames rather than a CSS animation, so it can speed up and slow down.
  useEffect(() => {
    const record = recordRef.current
    if (!record || reduce) return
    const state = turn.current
    const startAt = performance.now() + (playing ? SPIN_DELAY_MS : 0)
    let last = performance.now()
    let frame = 0
    const step = (now: number) => {
      const dt = Math.min(0.05, Math.max(0, (now - last) / 1000))
      last = now
      const target = playing && now >= startAt ? SPEED : 0
      state.speed += (target - state.speed) * (1 - Math.exp(-dt / (target > state.speed ? SPIN_UP_S : SPIN_DOWN_S)))
      state.angle = (state.angle + state.speed * dt) % 360
      record.style.transform = `rotate(${state.angle}deg)`
      if (playing || state.speed > 0.5) frame = requestAnimationFrame(step)
      else state.speed = 0
    }
    frame = requestAnimationFrame(step)
    return () => cancelAnimationFrame(frame)
  }, [playing, reduce])

  const armAngle = playing ? tonearmAngle(progress) : TONEARM_REST

  return (
    <div aria-hidden className={cn('relative aspect-[112/100] select-none', className)}>
      {/* Platter rim */}
      <div className="absolute rounded-full bg-black/35 shadow-[0_28px_60px_-12px_rgba(0,0,0,0.6)] ring-1 ring-white/10" style={around(RIM_RADIUS)} />
      {/* Record: the picture is its whole face and turns with it */}
      <div ref={recordRef} className="absolute overflow-hidden rounded-full bg-[#0b0b0b]" style={around(RECORD_RADIUS)}>
        <RecordFace track={track} disc={disc} />
      </div>
      {/* Grooves over the picture (they look the same at any angle, so they stay put), clear of the centre */}
      <div
        className="pointer-events-none absolute rounded-full"
        style={{
          ...around(GROOVES_RADIUS),
          backgroundImage: 'repeating-radial-gradient(circle, rgb(0 0 0 / 0.14) 0 1px, rgb(255 255 255 / 0.03) 1px 2px, transparent 2px 3px)',
          maskImage: `radial-gradient(circle closest-side, transparent ${GROOVES_FROM}, #000 calc(${GROOVES_FROM} + 1px))`,
        }}
      />
      <div className="pointer-events-none absolute rounded-full shadow-[inset_0_0_0_2px_rgba(0,0,0,0.6)] ring-1 ring-black/50" style={around(RECORD_RADIUS)} />
      {/* Light on the record: it stays put while the record turns under it. */}
      <div
        className="pointer-events-none absolute rounded-full"
        style={{
          ...around(RECORD_RADIUS),
          backgroundImage:
            'conic-gradient(from 20deg, transparent 0%, rgb(255 255 255 / 0.09) 8%, transparent 15%, transparent 50%, rgb(255 255 255 / 0.06) 57%, transparent 64%)',
        }}
      />
      <div className="absolute rounded-full bg-neutral-300 shadow-[0_1px_2px_rgba(0,0,0,0.6)]" style={around(SPINDLE_RADIUS)} />

      {/* Tonearm base, then the arm turning about its pivot */}
      <svg className="absolute inset-0 size-full overflow-visible" viewBox={`0 0 ${TURNTABLE_WIDTH} ${TURNTABLE_HEIGHT}`}>
        <circle cx={TONEARM_PIVOT.x} cy={TONEARM_PIVOT.y} r={7} fill="rgb(0 0 0 / 0.4)" stroke="rgb(255 255 255 / 0.1)" strokeWidth={0.4} />
        <circle cx={TONEARM_PIVOT.x} cy={TONEARM_PIVOT.y} r={4.8} fill="#3f3f46" />
      </svg>
      <div
        className="absolute drop-shadow-[0_6px_6px_rgba(0,0,0,0.45)]"
        style={{
          left: percentX(TONEARM_PIVOT.x - ARM_PIVOT.x),
          top: percentY(TONEARM_PIVOT.y - ARM_PIVOT.y),
          width: percentX(ARM_BOX.width),
          height: percentY(ARM_BOX.height),
          transformOrigin: `${(ARM_PIVOT.x / ARM_BOX.width) * 100}% ${(ARM_PIVOT.y / ARM_BOX.height) * 100}%`,
          transform: `rotate(${armAngle}deg)`,
          transition: reduce ? 'none' : `${ARM_MOVE} ${playing ? 0 : LIFT_DELAY_MS}ms`,
        }}
      >
        <svg className="size-full overflow-visible" viewBox={`0 0 ${ARM_BOX.width} ${ARM_BOX.height}`}>
          <rect x={4.5} y={1} width={7} height={8} rx={1.6} fill="#52525b" />
          <line x1={8} y1={14} x2={8} y2={TONEARM_LENGTH + 6} stroke="#d4d4d8" strokeWidth={1.7} strokeLinecap="round" />
          <line x1={10.8} y1={TONEARM_LENGTH + 6} x2={13.8} y2={TONEARM_LENGTH + 4.5} stroke="#a1a1aa" strokeWidth={0.9} strokeLinecap="round" />
          <rect x={5.2} y={TONEARM_LENGTH + 4} width={5.6} height={10} rx={1} fill="#a1a1aa" />
          <rect x={6.3} y={TONEARM_LENGTH + 10.5} width={3.4} height={3.6} rx={0.5} fill="#27272a" />
          <circle cx={ARM_PIVOT.x} cy={ARM_PIVOT.y} r={3.2} fill="#a1a1aa" />
          <circle cx={ARM_PIVOT.x} cy={ARM_PIVOT.y} r={1.3} fill="#27272a" />
        </svg>
      </div>
    </div>
  )
}

/** The disc art, or the cover cut round when the disc has none (or its picture fails to load). */
function RecordFace({ track, disc }: { track: PlayableTrack; disc: string | undefined }) {
  const [failed, setFailed] = useState('')
  if (disc && failed !== disc) {
    return (
      <img
        src={coverUrlForPixels(disc, 512)}
        srcSet={coverSrcSet(disc, 512)}
        alt=""
        decoding="async"
        draggable={false}
        onError={() => setFailed(disc)}
        className="size-full object-cover"
      />
    )
  }
  return <CoverArt coverArt={track.coverArt} size={512} fluid flat keepPrevious shape="circle" placeholder="cover" alt="" className="size-full" />
}
