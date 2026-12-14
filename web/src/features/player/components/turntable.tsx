import { motion } from 'motion/react'
import type { CSSProperties } from 'react'

import {
  LABEL_RADIUS,
  RECORD_CENTER,
  RECORD_RADIUS,
  RIM_RADIUS,
  SPINDLE_RADIUS,
  TONEARM_BASE_RADIUS,
  TONEARM_LENGTH,
  TONEARM_PIVOT,
  TONEARM_REST,
  TURNTABLE_EASE,
  tonearmAngle,
} from '../lib/turntable'
import { usePlayback } from '../store'

/**
 * The stage's turntable (docs/architecture/contract.md §9.4), drawn around the record: the stage's
 * artwork (`stage-artwork.tsx`) is the record itself, so the cover can turn into it. Here are the
 * platter under the record and the grooves, light and tonearm over it; the record turns by
 * `hooks/use-record-spin.ts`.
 */

/** The arm lifts once the record has slowed (s). */
const LIFT_DELAY_S = 0.35
const ARM_MOVE_S = 0.7
/** Where the arm waits off the turntable before it swings in, and leaves to (degrees). */
const ARM_AWAY = -26
/** The arm's position is rounded to this many steps a song, so it re-renders only when it moves. */
const ARM_STEPS = 400

/** Turntable units are placed relative to the record's own square. */
const RECORD_SIZE = 2 * RECORD_RADIUS
const ORIGIN = { x: RECORD_CENTER.x - RECORD_RADIUS, y: RECORD_CENTER.y - RECORD_RADIUS }
const PIVOT = { x: TONEARM_PIVOT.x - ORIGIN.x, y: TONEARM_PIVOT.y - ORIGIN.y }
const percent = (units: number) => `${(units / RECORD_SIZE) * 100}%`

/** The arm's own drawing: a box around it with the pivot at `ARM_PIVOT`, in turntable units. */
const ARM_BOX = { width: 16, height: TONEARM_LENGTH + 18 }
const ARM_PIVOT = { x: 8, y: 14 }

const GROOVES_RADIUS = RECORD_RADIUS - 1.2
/** Grooves stop a little outside the label area, where the stylus ends a song. */
const GROOVES_FROM = `${((LABEL_RADIUS + 3) / GROOVES_RADIUS) * 100}%`

/** A circle of `radius` turntable units around `centre` (the record's, by default). */
function circle(radius: number, centre = { x: RECORD_RADIUS, y: RECORD_RADIUS }): CSSProperties {
  return {
    left: percent(centre.x - radius),
    top: percent(centre.y - radius),
    width: percent(2 * radius),
    height: percent(2 * radius),
  }
}

/** The platter's rim under the record: it grows in once the cover starts turning into the record. */
export function TurntablePlatter({ reduce }: { reduce: boolean }) {
  return (
    <motion.div
      aria-hidden
      className="pointer-events-none absolute rounded-full bg-black/35 shadow-[0_28px_60px_-12px_rgba(0,0,0,0.6)] ring-1 ring-white/10"
      style={circle(RIM_RADIUS)}
      initial={{ opacity: 0, scale: reduce ? 1 : 0.9 }}
      animate={{ opacity: 1, scale: 1, transition: { delay: reduce ? 0 : 0.12, duration: reduce ? 0.2 : 0.42, ease: TURNTABLE_EASE } }}
      exit={{ opacity: 0, scale: reduce ? 1 : 0.92, transition: { delay: reduce ? 0 : 0.06, duration: reduce ? 0.2 : 0.28, ease: TURNTABLE_EASE } }}
    />
  )
}

/**
 * Grooves, light, spindle and tonearm over the record. The arm swings in from off the turntable
 * to its rest (`onArmIn` once it is there); with `armDown` it drops onto the record while the song
 * plays and follows it from the outer groove inwards (`tonearmAngle`), and lifts on pause once the
 * record has slowed. Leaving, it swings away first.
 */
export function TurntableTop({
  playing,
  armDown,
  onArmIn,
  reduce,
}: {
  playing: boolean
  armDown: boolean
  onArmIn: () => void
  reduce: boolean
}) {
  const progress = usePlayback((s) => (s.duration > 0 ? Math.round((s.currentTime / s.duration) * ARM_STEPS) / ARM_STEPS : 0))
  const angle = armDown && playing ? tonearmAngle(progress) : TONEARM_REST
  const armMove = armDown
    ? { duration: reduce ? 0 : ARM_MOVE_S, delay: playing || reduce ? 0 : LIFT_DELAY_S, ease: TURNTABLE_EASE }
    : { duration: reduce ? 0 : 0.38, delay: reduce ? 0 : 0.3, ease: TURNTABLE_EASE }

  return (
    <>
      <motion.div
        aria-hidden
        className="pointer-events-none absolute inset-0"
        initial={{ opacity: 0 }}
        animate={{ opacity: 1, transition: { delay: reduce ? 0 : 0.22, duration: reduce ? 0.2 : 0.3 } }}
        exit={{ opacity: 0, transition: { duration: 0.2 } }}
      >
        {/* Grooves over the picture (they look the same at any angle, so they stay put), clear of the centre */}
        <div
          className="absolute rounded-full"
          style={{
            ...circle(GROOVES_RADIUS),
            backgroundImage: 'repeating-radial-gradient(circle, rgb(0 0 0 / 0.14) 0 1px, rgb(255 255 255 / 0.03) 1px 2px, transparent 2px 3px)',
            maskImage: `radial-gradient(circle closest-side, transparent ${GROOVES_FROM}, #000 calc(${GROOVES_FROM} + 1px))`,
          }}
        />
        <div className="absolute inset-0 rounded-full shadow-[inset_0_0_0_2px_rgba(0,0,0,0.6)] ring-1 ring-black/50" />
        {/* Light on the record: it stays put while the record turns under it. */}
        <div
          className="absolute inset-0 rounded-full"
          style={{
            backgroundImage:
              'conic-gradient(from 20deg, transparent 0%, rgb(255 255 255 / 0.09) 8%, transparent 15%, transparent 50%, rgb(255 255 255 / 0.06) 57%, transparent 64%)',
          }}
        />
        <div className="absolute rounded-full bg-neutral-300 shadow-[0_1px_2px_rgba(0,0,0,0.6)]" style={circle(SPINDLE_RADIUS)} />
        {/* The tonearm's base */}
        <div className="absolute rounded-full bg-black/40 ring-1 ring-white/10" style={circle(TONEARM_BASE_RADIUS, PIVOT)} />
        <div className="absolute rounded-full bg-[#3f3f46]" style={circle(4.8, PIVOT)} />
      </motion.div>
      <motion.div
        aria-hidden
        className="pointer-events-none absolute drop-shadow-[0_6px_6px_rgba(0,0,0,0.45)]"
        style={{
          left: percent(PIVOT.x - ARM_PIVOT.x),
          top: percent(PIVOT.y - ARM_PIVOT.y),
          width: percent(ARM_BOX.width),
          height: percent(ARM_BOX.height),
          transformOrigin: `${(ARM_PIVOT.x / ARM_BOX.width) * 100}% ${(ARM_PIVOT.y / ARM_BOX.height) * 100}%`,
        }}
        initial={{ rotate: reduce ? angle : ARM_AWAY, opacity: 0 }}
        animate={{ rotate: angle, opacity: 1 }}
        transition={{ rotate: armMove, opacity: { duration: reduce ? 0.2 : 0.24, delay: armDown || reduce ? 0 : 0.3 } }}
        exit={{ rotate: reduce ? angle : ARM_AWAY, opacity: 0, transition: { duration: reduce ? 0.2 : 0.32, ease: TURNTABLE_EASE } }}
        onAnimationComplete={onArmIn}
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
      </motion.div>
    </>
  )
}
