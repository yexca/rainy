import { ListMusic, Music, Radio, type LucideIcon } from 'lucide-react'
import { useCallback, useEffect, useState, type CSSProperties } from 'react'
import { useTranslation } from 'react-i18next'

import { useMascotArt } from '@/hooks/use-mascot-art'
import { coverSrcSet, coverUrlForPixels, snapCoverSize } from '@/lib/cover'
import { coverStandIn, forgetCover, isCoverLoaded, rememberCover } from '@/lib/loaded-covers'
import { placeholderArt, type PlaceholderKind } from '@/lib/placeholder-art'
import { cn } from '@/lib/utils'

const ROUNDED = {
  none: 'rounded-none',
  sm: 'rounded-sm',
  md: 'rounded-md',
  lg: 'rounded-lg',
  xl: 'rounded-xl',
} as const

export interface CoverArtProps {
  /** Cover art id (`track.coverArt`, `album.coverArt`, …). Empty → placeholder. */
  coverArt?: string | null
  /**
   * Rendered width in CSS px. Picks the image resolution (1x/2x `srcset`) and, unless `fluid`,
   * the element size.
   */
  size: number
  /** Fill the parent's width instead of rendering at `size` (grids, hero art). */
  fluid?: boolean
  alt?: string
  /** `circle` for artists. */
  shape?: 'square' | 'circle'
  /** Corner radius (default: `lg` from 160px up, `md` below). Ignored for circles. */
  rounded?: keyof typeof ROUNDED
  /** Load eagerly (above-the-fold hero art). */
  priority?: boolean
  /** Placeholder glyph (default: music note), shown when mascot illustrations are off. */
  icon?: LucideIcon
  /**
   * Which mascot artwork stands in for a missing cover. Default: `artist` for circles,
   * `playlist` / `radio` for the `ListMusic` / `Radio` icons, else `cover` (one of three
   * variants picked by `alt`).
   */
  placeholder?: PlaceholderKind
  /** Drop the shadow + hairline ring (e.g. inside an already framed surface). */
  flat?: boolean
  /**
   * Keep showing the previously loaded cover until the new one has loaded, then cross-fade the
   * new one in on top of it (no placeholder flash between tracks — use for the player's artwork).
   */
  keepPrevious?: boolean
  className?: string
  style?: CSSProperties
}

/**
 * Square artwork with lazy loading, a fade-in, a 1x/2x `srcset`, and a placeholder when the
 * cover is missing or fails to load: the mascot (docs/development/design.md#mascot), or a soft
 * gradient with a glyph when illustrations are off (docs/architecture/contract.md §9.3). A cover
 * that is still loading sits on the plain gradient, so the mascot never flashes before it, or on
 * another size of it the page has already loaded (`coverStandIn`). A cover the page has loaded
 * before (`@/lib/loaded-covers`) shows at once when the element mounts.
 */
export function CoverArt({
  coverArt,
  size,
  fluid,
  alt,
  shape = 'square',
  rounded,
  priority,
  icon: Icon = Music,
  placeholder,
  flat,
  keepPrevious,
  className,
  style,
}: CoverArtProps) {
  const { t } = useTranslation()
  const [layers, setLayers] = useState<{ shown: LoadedImage | null; under: LoadedImage | null }>({ shown: null, under: null })
  const settle = useCallback(
    (image: LoadedImage | null) =>
      setLayers((l) => {
        if (!image) return { shown: null, under: null }
        if (l.shown?.src === image.src) return l
        // The cover it replaces stays underneath until the new one has faded in.
        return { shown: image, under: l.shown }
      }),
    [],
  )
  useEffect(() => {
    if (!layers.under) return
    const timer = window.setTimeout(() => setLayers((l) => ({ ...l, under: null })), FADE_MS + 50)
    return () => window.clearTimeout(timer)
  }, [layers.under])
  const radius = shape === 'circle' ? 'rounded-full' : ROUNDED[rounded ?? (size >= 160 ? 'lg' : 'md')]
  const id = coverArt ?? ''
  const src = id ? coverUrlForPixels(id, size) : ''
  const srcSet = id ? coverSrcSet(id, size) : ''
  const px = snapCoverSize(size)
  const iconSize = Math.round(Math.min(64, Math.max(14, size * 0.34)))
  const mascot = useMascotArt()
  const [failed, setFailed] = useState('')
  const missing = !src || failed === src
  const kind: PlaceholderKind =
    placeholder ?? (shape === 'circle' ? 'artist' : Icon === ListMusic ? 'playlist' : Icon === Radio ? 'radio' : 'cover')

  // A size of this cover the page has not loaded yet starts from another size it has (picked
  // when `src` changes), until the new one has faded in over it.
  const [standIn, setStandIn] = useState(() => ({ src, image: id ? coverStandIn(id, { src, srcSet }) : null }))
  if (standIn.src !== src) setStandIn({ src, image: id ? coverStandIn(id, { src, srcSet }) : null })
  const [loaded, setLoaded] = useState('')
  const [faded, setFaded] = useState('')
  useEffect(() => {
    if (!loaded) return
    const timer = window.setTimeout(() => setFaded(loaded), FADE_MS + 50)
    return () => window.clearTimeout(timer)
  }, [loaded])
  const onLoaded = useCallback(
    (image: LoadedImage | null) => {
      if (image) setLoaded(image.src)
      if (keepPrevious) settle(image)
    },
    [keepPrevious, settle],
  )
  const onFailed = useCallback(
    (failedSrc: string, failedSet: string) => {
      setFailed(failedSrc)
      forgetCover(id, { src: failedSrc, srcSet: failedSet })
    },
    [id],
  )
  const preview = standIn.image && standIn.src === src && faded !== src && !missing ? standIn.image : null

  // While a new cover loads, the last loaded one sits beneath it; once it has loaded, the one
  // it replaced stays until the fade-in ends. All are rendered from one keyed list so the old
  // <img> keeps its DOM node (no reload or decode flash) when it moves underneath.
  const below = keepPrevious && src ? (layers.shown && layers.shown.src !== src ? layers.shown : layers.under) : null
  const images: { image: LoadedImage & { px?: number }; layer: 'below' | 'preview' | 'current' }[] = []
  if (below && below.src !== src && below.src !== preview?.src) images.push({ image: below, layer: 'below' })
  if (preview) images.push({ image: preview, layer: 'preview' })
  if (src) images.push({ image: { src, srcSet }, layer: 'current' })

  return (
    <div
      data-slot="cover-art"
      className={cn(
        'relative isolate aspect-square shrink-0 overflow-hidden bg-muted select-none',
        !flat && 'shadow-sm ring-1 ring-black/5 dark:ring-white/10',
        radius,
        fluid && 'w-full',
        className,
      )}
      style={fluid ? style : { width: size, height: size, ...style }}
    >
      <div
        aria-hidden
        className="absolute inset-0 grid place-items-center bg-linear-to-br from-muted via-muted to-muted-foreground/20"
      >
        {mascot ? null : (
          <Icon className="text-muted-foreground/55" style={{ width: iconSize, height: iconSize }} strokeWidth={1.5} />
        )}
      </div>
      {mascot && missing ? (
        <img
          aria-hidden
          alt=""
          src={placeholderArt(kind, alt)}
          loading="lazy"
          decoding="async"
          draggable={false}
          className="absolute inset-0 size-full object-cover"
        />
      ) : null}
      {images.map(({ image, layer }) =>
        layer === 'current' ? (
          <CoverImage
            key={image.src}
            src={image.src}
            srcSet={image.srcSet}
            alt={alt ?? t('a11y.coverArt')}
            priority={priority}
            coverId={id}
            px={px}
            fadeIn={Boolean(below)}
            onSettled={onLoaded}
            onError={onFailed}
          />
        ) : (
          <CoverImage
            key={image.src}
            src={image.src}
            srcSet={image.srcSet}
            alt=""
            priority={priority}
            fadeIn={layer === 'preview' && Boolean(below)}
            soft={layer === 'preview' && (image.px ?? px) < px}
          />
        ),
      )}
    </div>
  )
}

/** Length of a cover's fade-in (`duration-300` below). */
const FADE_MS = 300

interface LoadedImage {
  src: string
  srcSet: string
}

interface CoverImageProps {
  src: string
  srcSet: string
  /** `''` marks the image decorative (a previous cover or another size underneath the current one). */
  alt: string
  priority?: boolean
  /** The current cover's id: remembered once loaded (`rememberCover`), and shown at once if it was. */
  coverId?: string
  /** The current cover's snapped size (`snapCoverSize`). */
  px?: number
  /** Fade in even when already loaded (a previous cover is underneath to cross-fade from). Layers without `coverId` otherwise start shown. */
  fadeIn?: boolean
  /** A smaller size standing in for the current cover: blurred a little, so it reads as soft, not blocky. */
  soft?: boolean
  /** Called with the image once it loaded, or `null` if it failed. */
  onSettled?: (image: LoadedImage | null) => void
  /** Called with `src` and `srcSet` when it fails to load. */
  onError?: (src: string, srcSet: string) => void
}

/** Keyed by `src` so load/error state resets whenever the cover changes. */
function CoverImage({ src, srcSet, alt, priority, coverId, px = 0, fadeIn, soft, onSettled, onError }: CoverImageProps) {
  // A cover this page has shown before is in the memory cache: no fade from the placeholder.
  // Layers underneath were shown already.
  const [state, setState] = useState<'loading' | 'loaded' | 'error'>(() =>
    !fadeIn && (coverId === undefined || isCoverLoaded(coverId, { src, srcSet })) ? 'loaded' : 'loading',
  )
  const loaded = useCallback(() => {
    setState('loaded')
    if (coverId) rememberCover(coverId, px, { src, srcSet })
    onSettled?.({ src, srcSet })
  }, [coverId, px, onSettled, src, srcSet])

  const [crossFades] = useState(Boolean(fadeIn))
  // Cached images can finish before React attaches `onLoad`.
  const ref = useCallback(
    (img: HTMLImageElement | null) => {
      if (!img?.complete || img.naturalWidth === 0) return
      // Resolve the transparent start first, or a decoded image would be shown before the first
      // paint without its cross-fade.
      if (crossFades) void getComputedStyle(img).opacity
      loaded()
    },
    [crossFades, loaded],
  )

  if (state === 'error') return null
  return (
    <img
      ref={ref}
      src={src}
      srcSet={srcSet}
      alt={alt}
      aria-hidden={alt ? undefined : true}
      loading={priority ? 'eager' : 'lazy'}
      fetchPriority={priority ? 'high' : undefined}
      decoding="async"
      draggable={false}
      onLoad={loaded}
      onError={() => {
        setState('error')
        onSettled?.(null)
        onError?.(src, srcSet)
      }}
      className={cn(
        'absolute inset-0 size-full object-cover transition-opacity duration-300 ease-out',
        state === 'loaded' ? 'opacity-100' : 'opacity-0',
        soft && 'scale-105 blur-[3px]',
      )}
    />
  )
}
