import { useEffect, useMemo, type CSSProperties } from 'react'

import { useCurrentTrack, usePlayer } from '@/features/player/store'
import { useCoverSeeds } from '@/hooks/use-cover-seeds'
import { useTheme } from '@/hooks/use-theme'
import { coverUrlForPixels } from '@/lib/cover'
import { coverTheme, nowPlayingTint } from '@/lib/cover-theme'
import { cn } from '@/lib/utils'

import { useCoverGlow, useImmersive, usePageCover } from '../lib/use-cover-theme'

/** Where each colour field sits: the cover's own colour behind the sidebar and header, the others across the page. */
const FIELD_CLASSES = [
  '-top-[38vmax] -left-[26vmax] size-[92vmax]',
  '-right-[22vmax] -bottom-[42vmax] size-[96vmax] [animation-delay:-8s]',
  '-top-[12vmax] right-[4vmax] size-[62vmax] [animation-delay:-15s]',
]

/** The custom property on `<html>` that holds field `i`'s colour. */
function fieldVar(i: number): string {
  return `--immersive-field-${i}`
}

/**
 * The colour fields behind the whole app (radial gradients, no blur filters). The sidebar, the
 * header and the page are see-through over them (`:root[data-immersive]` in index.css). They
 * drift from tablets up while music plays. Their colours come from `<html>` with the other
 * tokens, so the next cover's colours reach the fields and the app in the same glide.
 */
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

/**
 * Immersive mode (the `cover` colour in Settings → Appearance): colours the whole app — sidebar,
 * header, player, menus, highlight — with the cover of the album / playlist / artist page on
 * screen, or else with the playing track's cover; the previous colours stay while the next cover
 * is sampled and then glide to the next ones (`applyTheme`, lib/theme-morph.ts). The cover's
 * colours also fill the window as soft colour fields that show through the sidebar, the header
 * and the page. Without a cover (or with another colour chosen) the user's theme applies and
 * nothing is rendered. Mounted once in the app shell.
 */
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

/**
 * A cover page's blurred artwork glow on phones (`usePhoneCoverGlow`, from `ArtworkBackdrop`),
 * fixed to the top of the viewport (`.cover-glow` in index.css). The shell draws it twice with
 * the same geometry: in the backdrop, over the colour fields and under the page, and inside
 * `<PhoneChromeSky/>`, so the surface that hides content under the header repaints exactly what
 * the backdrop shows there, whatever the cover. It fades out as the page scrolls past the hero.
 */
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

/**
 * The playing track's cover colour for the phone mini player, as `--now-playing-tint` on
 * `<html>` (`nowPlayingTint`), with immersive mode on or off. The previous cover's colour stays
 * while the next one is sampled; with no cover the property is unset and the mini player falls
 * back to the accent. Mounted by the shell on phones.
 */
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
