import type { LucideIcon } from 'lucide-react'
import { useState, type ReactNode, type Ref } from 'react'

import { CoverArt } from '@/components/cover-art'
import { DiscFace } from '@/components/disc-face'
import { Skeleton } from '@/components/ui/skeleton'
import { useIsMobile } from '@/hooks/use-media-query'
import { coverUrlForPixels } from '@/lib/cover'
import { cn } from '@/lib/utils'

import { useImmersive, usePhoneCoverGlow } from '../lib/use-cover-theme'

export interface CollectionHeroProps {
  coverArt: string
  shape?: 'square' | 'circle'
  /** Disc art that peeks out from behind the (square) artwork, like a record from its sleeve. */
  disc?: string
  /**
   * The disc on show is the one in the player, playing or paused: the peeking disc stays out and
   * turns while it plays, as does a circular cover (an album whose only picture is its disc).
   */
  discState?: 'playing' | 'paused'
  icon?: LucideIcon
  /** Small label above the title on desktop ("Album", "Playlist", …). */
  kind?: ReactNode
  title: string
  /** Receives the `<h1>` (the nav bar watches it to collapse). */
  titleRef?: Ref<HTMLHeadingElement>
  /** Accent line under the title (artist link, owner…). */
  byline?: ReactNode
  /** Muted meta line (genre · year · format). */
  meta?: ReactNode
  description?: ReactNode
  /** Play / Shuffle buttons: rendered stretched on phones, inline on desktop. */
  playButtons?: (layout: 'inline' | 'stretch') => ReactNode
  /**
   * Compact controls before `trailing` (star): on phones they flank the buttons, this one on the
   * left; on desktop both follow them.
   */
  leading?: ReactNode
  /** Compact controls after the buttons ("…"). */
  trailing?: ReactNode
  className?: string
}

/**
 * Blurred, saturated artwork glow behind a hero, in immersive mode only: with the mode off the
 * hero sits on the style's plain page and no cover is drawn behind it. It fades out through a
 * mask rather than into the page colour, because the immersive page is see-through. From 768px
 * it scrolls with the hero (`className` sizes it). On phones it is part of the backdrop instead
 * (`<CoverGlow/>`, reaching `phoneHeight` below the app header): the surface that hides content
 * under the header repaints the backdrop, and can repaint a fixed glow but not one in the page.
 */
export function ArtworkBackdrop({
  coverArt,
  phoneHeight,
  className,
}: {
  coverArt: string
  phoneHeight: string
  className?: string
}) {
  const immersive = useImmersive()
  const isMobile = useIsMobile()
  const [loaded, setLoaded] = useState(false)
  usePhoneCoverGlow(immersive && isMobile && coverArt ? coverArt : null, phoneHeight)
  if (!immersive || isMobile || !coverArt) return null
  return (
    <div
      aria-hidden
      className={cn(
        'pointer-events-none absolute inset-x-0 top-0 -z-10 overflow-hidden [mask-image:linear-gradient(to_bottom,rgb(0_0_0/0.9),rgb(0_0_0/0.45),transparent)]',
        className,
      )}
    >
      <img
        src={coverUrlForPixels(coverArt, 64)}
        alt=""
        decoding="async"
        onLoad={() => setLoaded(true)}
        className={cn(
          'absolute inset-0 size-full scale-125 object-cover blur-3xl saturate-150 transition-opacity duration-700',
          loaded ? 'opacity-45 dark:opacity-40' : 'opacity-0',
        )}
      />
    </div>
  )
}

/**
 * Header of album / playlist / artist pages: large artwork with title, byline, meta and
 * Play / Shuffle. Phones: centred stack (Apple Music iOS); desktop: artwork left, text right.
 */
export function CollectionHero({
  coverArt,
  shape = 'square',
  disc,
  discState,
  icon,
  kind,
  title,
  titleRef,
  byline,
  meta,
  description,
  playButtons,
  leading,
  trailing,
  className,
}: CollectionHeroProps) {
  const controls = leading || trailing
  const circle = shape === 'circle'
  const [discFailed, setDiscFailed] = useState('')
  const peek = !!disc && !circle && discFailed !== disc
  const cover = (shadow: string) => (
    <CoverArt coverArt={coverArt} size={300} fluid priority shape={shape} icon={icon} alt={title} className={shadow} />
  )
  return (
    <div className={cn('flex flex-col items-center gap-5 pt-2 pb-6 md:flex-row md:items-end md:gap-8 md:pt-4 md:pb-8', className)}>
      <div
        className={cn(
          'group relative w-[min(68vw,300px)] shrink-0 md:w-56 lg:w-60',
          circle && 'w-[min(52vw,220px)] md:w-52 lg:w-56',
          // The disc sticks out on the right: the pair is centred on phones and keeps clear of the text.
          peek && '-translate-x-[7%] md:mr-9 md:translate-x-0 lg:mr-10',
        )}
      >
        {peek ? (
          // An explicit height keeps the disc inside the cover's top and bottom edges (the width
          // follows from the aspect ratio). Shadow and ring stay on this frame, which does not turn.
          <span
            aria-hidden
            className={cn(
              'absolute top-[4%] left-[22%] aspect-square h-[92%] rounded-full shadow-lg ring-1 shadow-black/15 ring-black/5 transition-transform duration-500 ease-out group-hover:translate-x-[8%] motion-reduce:transition-none dark:ring-white/10',
              // The disc in play stays out.
              discState && 'translate-x-[8%]',
            )}
          >
            <DiscFace
              // Upright again once its music leaves the player.
              key={discState ? 'in-player' : 'idle'}
              coverArt={disc}
              size={300}
              spinning={discState === 'playing'}
              onError={() => setDiscFailed(disc)}
              className="block size-full"
            />
          </span>
        ) : null}
        {/* The loading placeholder is see-through in immersive mode: keep the disc behind it hidden. */}
        {peek ? <div aria-hidden className="absolute inset-0 rounded-lg bg-background" /> : null}
        {circle ? (
          // A circular cover turns as a disc does; its shadow stays below, on the frame.
          <div className="rounded-full shadow-xl shadow-black/10 dark:shadow-black/40">
            <div className={cn(discState && 'animate-disc-spin', discState !== 'playing' && '[animation-play-state:paused]')}>
              {cover('shadow-none')}
            </div>
          </div>
        ) : (
          cover('shadow-xl shadow-black/10 dark:shadow-black/40')
        )}
      </div>
      <div className="flex w-full min-w-0 flex-col items-center text-center md:items-start md:text-left">
        {kind ? (
          <div className="mb-1 hidden text-xs font-semibold tracking-wider text-muted-foreground uppercase md:block">
            {kind}
          </div>
        ) : null}
        <h1
          ref={titleRef}
          className="max-w-full text-[22px] leading-7 font-bold tracking-tight text-balance break-words md:text-3xl md:leading-tight lg:text-4xl"
        >
          {title}
        </h1>
        {byline ? (
          <div className="mt-0.5 max-w-full truncate text-[20px] leading-7 text-primary md:mt-1 md:text-xl">{byline}</div>
        ) : null}
        {meta ? (
          <div className="mt-1 max-w-full text-[13px] font-medium text-muted-foreground md:text-sm md:font-normal">{meta}</div>
        ) : null}
        {description ? (
          <p className="mt-2 line-clamp-3 max-w-prose text-sm text-pretty text-muted-foreground">{description}</p>
        ) : null}
        {playButtons ? (
          <>
            <div className="mt-5 flex w-full items-center gap-2 md:hidden">
              {leading}
              <div className="min-w-0 flex-1">{playButtons('stretch')}</div>
              {trailing}
            </div>
            <div className="mt-6 hidden items-center gap-2 md:flex">
              {playButtons('inline')}
              {controls ? (
                <div className="ml-2 flex items-center gap-1">
                  {leading}
                  {trailing}
                </div>
              ) : null}
            </div>
          </>
        ) : controls ? (
          <div className="mt-5 flex items-center gap-1 md:mt-6">
            {leading}
            {trailing}
          </div>
        ) : null}
      </div>
    </div>
  )
}

export function CollectionHeroSkeleton({ shape = 'square' }: { shape?: 'square' | 'circle' }) {
  return (
    <div className="flex flex-col items-center gap-5 pt-2 pb-6 md:flex-row md:items-end md:gap-8 md:pt-4 md:pb-8" aria-hidden>
      <Skeleton
        className={cn(
          'aspect-square w-[min(68vw,300px)] shrink-0 md:w-56 lg:w-60',
          shape === 'circle' ? 'w-[min(52vw,220px)] rounded-full md:w-52' : 'rounded-lg',
        )}
      />
      <div className="flex w-full flex-col items-center gap-2.5 md:items-start">
        <Skeleton className="h-7 w-2/3 max-w-sm md:h-9" />
        <Skeleton className="h-5 w-1/3 max-w-48" />
        <Skeleton className="h-4 w-1/4 max-w-40" />
        <div className="mt-4 flex w-full gap-3 md:w-auto">
          <Skeleton className="h-12 flex-1 rounded-xl md:h-9 md:w-28 md:flex-none md:rounded-full" />
          <Skeleton className="h-12 flex-1 rounded-xl md:h-9 md:w-28 md:flex-none md:rounded-full" />
        </div>
      </div>
    </div>
  )
}
