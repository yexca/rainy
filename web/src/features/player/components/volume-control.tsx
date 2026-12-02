import { Volume, Volume1, Volume2, VolumeX } from 'lucide-react'
import { useState, type CSSProperties, type KeyboardEvent } from 'react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/utils'

import { useSliderDrag } from '../hooks/use-slider-drag'
import { canControlVolume } from '../lib/audio-support'
import { usePlayer } from '../store'
import type { PlayerTone } from './scrubber'

const STEP = 0.05

/** The bars of the player bar's volume slider: each has its own tempo and phase, and a still height. */
const BEATS = [
  { duration: 0.95, delay: -0.1, still: 0.4 },
  { duration: 1.15, delay: -0.7, still: 0.7 },
  { duration: 0.85, delay: -0.4, still: 0.55 },
  { duration: 1.05, delay: -0.9, still: 1 },
  { duration: 1.25, delay: -0.25, still: 0.6 },
  { duration: 0.9, delay: -0.6, still: 0.85 },
  { duration: 1.1, delay: -0.05, still: 0.45 },
  { duration: 0.8, delay: -0.5, still: 0.75 },
  { duration: 1.2, delay: -1, still: 0.95 },
  { duration: 1, delay: -0.3, still: 0.5 },
  { duration: 0.9, delay: -0.8, still: 0.8 },
  { duration: 1.15, delay: -0.45, still: 0.65 },
  { duration: 0.85, delay: -0.15, still: 0.9 },
  { duration: 1.05, delay: -0.65, still: 0.4 },
]

/**
 * Bars that jump while playing, as high as the volume is loud, and lie down to dots when paused or
 * muted. They are lit up to the level. With reduced motion they stand still at that height.
 */
function VolumeBeats({ level, active }: { level: number; active: boolean }) {
  const playing = usePlayer((s) => s.isPlaying)
  return (
    <div
      className={cn(
        'flex h-full w-full items-center justify-between rounded-md transition-[--beat,color] duration-200 ease-out',
        active ? 'text-primary' : 'text-foreground/60 group-hover/vol:text-primary',
      )}
      style={{ '--beat': playing ? level : 0 } as CSSProperties}
    >
      {BEATS.map((beat, i) => (
        <span
          key={i}
          className="h-6 w-[3px] animate-volume-beat rounded-full bg-current"
          style={{
            // The bar the level ends in is lit in part.
            opacity: 0.25 + 0.75 * Math.min(1, Math.max(0, level * BEATS.length - i)),
            transform: `scaleY(calc(0.12 + 0.88 * var(--beat) * ${beat.still}))`,
            animationDuration: `${beat.duration}s`,
            animationDelay: `${beat.delay}s`,
            animationPlayState: playing && level > 0 ? 'running' : 'paused',
          }}
        />
      ))}
    </div>
  )
}

function VolumeSlider({ tone, className }: { tone: PlayerTone; className?: string }) {
  const { t } = useTranslation('player')
  const volume = usePlayer((s) => s.volume)
  const muted = usePlayer((s) => s.muted)
  const setVolume = usePlayer((s) => s.setVolume)
  const [dragging, setDragging] = useState(false)
  const shown = muted ? 0 : volume
  const sheet = tone === 'sheet'

  const handlers = useSliderDrag({
    getValue: () => {
      const s = usePlayer.getState()
      return s.muted ? 0 : s.volume
    },
    relativeTouch: true,
    onStart: () => setDragging(true),
    onMove: (ratio) => setVolume(ratio),
    onEnd: (ratio, committed) => {
      setDragging(false)
      if (committed) setVolume(ratio)
    },
  })

  const onKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    let next: number | null = null
    if (event.key === 'ArrowRight' || event.key === 'ArrowUp') next = shown + STEP
    else if (event.key === 'ArrowLeft' || event.key === 'ArrowDown') next = shown - STEP
    else if (event.key === 'Home') next = 0
    else if (event.key === 'End') next = 1
    if (next === null) return
    event.preventDefault()
    event.stopPropagation()
    setVolume(Math.min(1, Math.max(0, next)))
  }

  return (
    <div
      role="slider"
      tabIndex={0}
      aria-label={t('volume')}
      aria-valuemin={0}
      aria-valuemax={100}
      aria-valuenow={Math.round(shown * 100)}
      aria-valuetext={`${Math.round(shown * 100)}%`}
      data-dragging={dragging || undefined}
      onKeyDown={onKeyDown}
      {...handlers}
      className={cn(
        'group/vol relative flex min-w-0 flex-1 cursor-pointer touch-none items-center outline-none select-none',
        sheet ? 'h-7' : 'h-8',
        'focus-visible:[&>div]:ring-2 focus-visible:[&>div]:ring-ring/60',
        className,
      )}
    >
      {sheet ? (
        <div
          className={cn(
            'relative h-[9px] w-full overflow-hidden rounded-full bg-white/25 transition-transform duration-200 ease-out',
            dragging ? 'scale-y-100' : 'scale-y-[0.5]',
          )}
        >
          <div
            className={cn('absolute inset-0 origin-left', dragging ? 'bg-white' : 'bg-white/80')}
            style={{ transform: `scaleX(${shown})` }}
          />
        </div>
      ) : (
        <VolumeBeats level={shown} active={dragging} />
      )}
    </div>
  )
}

function VolumeIcon({ level, className }: { level: number; className?: string }) {
  if (level <= 0) return <VolumeX className={className} strokeWidth={1.75} />
  if (level < 0.34) return <Volume className={className} strokeWidth={1.75} />
  if (level < 0.67) return <Volume1 className={className} strokeWidth={1.75} />
  return <Volume2 className={className} strokeWidth={1.75} />
}

/** Now Playing volume row (hidden where `audio.volume` is read-only, i.e. iOS). */
export function SheetVolume({ className }: { className?: string }) {
  if (!canControlVolume()) return null
  return (
    <div className={cn('flex items-center gap-3 text-white/60', className)}>
      <Volume className="size-4 shrink-0" fill="currentColor" strokeWidth={1.5} aria-hidden />
      <VolumeSlider tone="sheet" />
      <Volume2 className="size-4 shrink-0" fill="currentColor" strokeWidth={1.5} aria-hidden />
    </div>
  )
}

/**
 * Player bar volume: mute toggle + slider, always out so nothing in the bar moves under the pointer.
 * A bar too narrow for both (the side panel is open) gives the slider's room to the song.
 */
export function BarVolume({ className }: { className?: string }) {
  const { t } = useTranslation('player')
  const volume = usePlayer((s) => s.volume)
  const muted = usePlayer((s) => s.muted)
  const toggleMute = usePlayer((s) => s.toggleMute)
  if (!canControlVolume()) return null
  return (
    <div className={cn('flex items-center', className)}>
      <button
        type="button"
        onClick={toggleMute}
        aria-label={muted ? t('unmute') : t('mute')}
        aria-pressed={muted}
        className="grid size-8 place-items-center rounded-md text-muted-foreground transition-colors hover:bg-accent hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none"
      >
        <VolumeIcon level={muted ? 0 : volume} className="size-[18px]" />
      </button>
      <div className="hidden w-24 @min-[42rem]/bar:flex">
        <VolumeSlider tone="bar" className="mx-1.5" />
      </div>
    </div>
  )
}
