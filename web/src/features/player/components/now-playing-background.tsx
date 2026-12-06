import { AnimatePresence, motion } from 'motion/react'
import { useEffect, useState, type ReactNode } from 'react'

import { useMediaQuery } from '@/hooks/use-media-query'
import { PopupSurfaceContext } from '@/hooks/use-popup-surface'
import { coverUrlForPixels, preloadImage } from '@/lib/cover'
import { cn } from '@/lib/utils'

import { type CoverPalette, useCoverPalette } from '../hooks/use-cover-color'

/** Whether `src` has loaded (true for `''`). */
function useImageLoaded(src: string): boolean {
  const [loaded, setLoaded] = useState('')
  useEffect(() => {
    if (!src) return
    let live = true
    void preloadImage(src).then(() => {
      if (live) setLoaded(src)
    })
    return () => {
      live = false
    }
  }, [src])
  return !src || loaded === src
}

/**
 * Cover-colour gradients on phones; larger screens add one container-sized blurred cover.
 * Only the desktop artwork drifts. A new cover's layer fades in over the old one only once its
 * palette (and blurred image) is ready, so a track change goes cover to cover without passing
 * through the neutral fallback; palette updates repaint the current layer. A scrim keeps white
 * text readable.
 */
export function NowPlayingBackground({ coverArt, playing, className }: { coverArt: string | undefined; playing: boolean; className?: string }) {
  const color = useCoverPalette(coverArt)
  const detailed = useMediaQuery('(width >= 48rem) and (height > 540px)')
  const imageLoaded = useImageLoaded(detailed && coverArt ? coverUrlForPixels(coverArt, 128) : '')
  const [shown, setShown] = useState<{ coverArt: string | undefined; palette: CoverPalette }>({ coverArt, palette: color.palette })
  if (color.ready && imageLoaded && (shown.coverArt !== coverArt || shown.palette !== color.palette)) {
    setShown({ coverArt, palette: color.palette })
  }
  const { palette } = shown
  const src = shown.coverArt ? coverUrlForPixels(shown.coverArt, 128) : ''

  return (
    <div aria-hidden className={cn('pointer-events-none absolute inset-0 overflow-hidden bg-neutral-900', className)}>
      <AnimatePresence initial={false}>
        <motion.div
          key={shown.coverArt ?? ''}
          className="absolute inset-0"
          initial={{ opacity: 0 }}
          animate={{ opacity: 1 }}
          // The old layer stays opaque underneath while the new one fades in, so the cross-fade
          // never dips to the dark base.
          exit={{ opacity: 0, transition: { delay: 0.4, duration: 0.1 } }}
          transition={{ duration: 0.45, ease: 'easeOut' }}
          style={{
            background: `radial-gradient(ellipse at 15% 20%, ${palette.top}, transparent 65%), radial-gradient(ellipse at 90% 65%, color-mix(in srgb, ${palette.top} 80%, white), transparent 70%), linear-gradient(180deg, ${palette.top}, ${palette.bottom})`,
          }}
        >
          {detailed && src ? (
            <div className="absolute -inset-12 motion-safe:animate-blob" style={{ animationPlayState: playing ? 'running' : 'paused' }}>
              <img
                src={src}
                alt=""
                draggable={false}
                decoding="async"
                className="size-full max-w-none object-cover opacity-50 blur-[32px] saturate-150"
              />
            </div>
          ) : null}
        </motion.div>
      </AnimatePresence>
      <div className="absolute inset-0 bg-linear-to-b from-black/10 via-black/20 to-black/45" />
    </div>
  )
}

/**
 * Popups opened inside a surface with this background (menus, the timer panel, action sheets)
 * take the cover gradient's colours instead of the page theme (`PopupSurfaceContext`).
 */
export function NowPlayingPopups({ coverArt, children }: { coverArt: string | undefined; children: ReactNode }) {
  const { palette } = useCoverPalette(coverArt)
  return <PopupSurfaceContext value={palette}>{children}</PopupSurfaceContext>
}
