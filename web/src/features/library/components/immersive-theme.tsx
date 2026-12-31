import { useEffect, useMemo, type CSSProperties } from 'react'

import { useCurrentTrack, usePlayer } from '@/features/player/store'
import { useCoverSeeds } from '@/hooks/use-cover-seeds'
import { useTheme } from '@/hooks/use-theme'
import { coverUrlForPixels } from '@/lib/cover'
import { coverTheme, nowPlayingTint } from '@/lib/cover-theme'
import { cn } from '@/lib/utils'

import { useCoverGlow, useImmersive, usePageCover } from '../lib/use-cover-theme'

// Same places as the `sky-fields` utility in index.css.
const FIELD_CLASSES = [
  '-top-[38vmax] -left-[26vmax] size-[92vmax]',
  '-right-[22vmax] -bottom-[42vmax] size-[96vmax] [animation-delay:-8s]',
  '-top-[12vmax] right-[4vmax] size-[62vmax] [animation-delay:-15s]',
]

function fieldVar(i: number): string {
  return `--immersive-field-${i}`
}

function Backdrop({ count }: { count: number }) {
  const playing = usePlayer((s) => s.isPlaying)
  return (
    <div aria-hidden className="pointer-events-none fixed inset-0 -z-10 overflow-hidden">
      {Array.from({ length: count }, (_, i) => (
        <div
          key={i}
          className={cn('absolute max-w-none rounded-full motion-safe:md:animate-blob', FIELD_CLASSES[i % FIELD_CLASSES.length])}
          style={{
            background: `radial-gradient(closest-side, var(${fieldVar(i)}), transparent)`,
            animationPlayState: playing ? 'running' : 'paused',
          }}
        />
      ))}
    </div>
  )
}

export function ImmersiveTheme() {
  const { resolvedTheme, setOverride } = useTheme()
  const immersive = useImmersive()
  const pageCover = usePageCover((s) => s.coverArt)
  const trackCover = useCurrentTrack()?.coverArt
  const coverArt = immersive ? (pageCover ?? trackCover) : undefined
  const seeds = useCoverSeeds(coverArt, immersive, true)

  const theme = useMemo(() => {
    if (!seeds) return null
    const tokens = coverTheme(seeds, resolvedTheme === 'dark')
    const fields = Object.fromEntries(tokens.backdrop.map((color, i) => [fieldVar(i), color]))
    return { ...tokens, vars: { ...tokens.vars, ...fields } }
  }, [seeds, resolvedTheme])

  useEffect(() => {
    setOverride(theme)
  }, [theme, setOverride])

  useEffect(() => () => setOverride(null), [setOverride])

  return theme ? <Backdrop count={theme.backdrop.length} /> : null
}

export function CoverGlow({ className }: { className?: string }) {
  const coverArt = useCoverGlow((s) => s.coverArt)
  const height = useCoverGlow((s) => s.height)
  const loaded = useCoverGlow((s) => s.loaded !== null && s.loaded === s.coverArt)
  if (!coverArt) return null
  return (
    <div
      aria-hidden
      className={cn('cover-glow pointer-events-none inset-x-0 top-0 overflow-hidden', className)}
      style={{ '--glow-h': height } as CSSProperties}
    >
      <img
        key={coverArt}
        src={coverUrlForPixels(coverArt, 64)}
        alt=""
        decoding="async"
        onLoad={() => useCoverGlow.setState({ loaded: coverArt })}
        className={cn(
          'absolute inset-0 size-full scale-125 object-cover blur-3xl saturate-150 transition-opacity duration-700',
          loaded ? 'opacity-45 dark:opacity-40' : 'opacity-0',
        )}
      />
    </div>
  )
}

export function NowPlayingTint() {
  const coverArt = useCurrentTrack()?.coverArt
  const seeds = useCoverSeeds(coverArt, true, true)
  const tint = seeds ? nowPlayingTint(seeds) : null

  useEffect(() => {
    if (!tint) return
    const root = document.documentElement
    root.style.setProperty('--now-playing-tint', tint)
    return () => {
      root.style.removeProperty('--now-playing-tint')
    }
  }, [tint])

  return null
}
