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
  coverArt?: string | null
  size: number
  fluid?: boolean
  alt?: string
  shape?: 'square' | 'circle'
  rounded?: keyof typeof ROUNDED
  priority?: boolean
  icon?: LucideIcon
  placeholder?: PlaceholderKind
  flat?: boolean
  keepPrevious?: boolean
  className?: string
  style?: CSSProperties
}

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

/** Has to match `duration-300` below. */
const FADE_MS = 300

interface LoadedImage {
  src: string
  srcSet: string
}

interface CoverImageProps {
  src: string
  srcSet: string
  alt: string
  priority?: boolean
  coverId?: string
  px?: number
  fadeIn?: boolean
  soft?: boolean
  onSettled?: (image: LoadedImage | null) => void
  onError?: (src: string, srcSet: string) => void
}

function CoverImage({ src, srcSet, alt, priority, coverId, px = 0, fadeIn, soft, onSettled, onError }: CoverImageProps) {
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
      // Resolve the transparent start first, or a decoded image would show before the first paint
      // without its cross-fade.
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
