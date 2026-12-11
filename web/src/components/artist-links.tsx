import { Fragment, type MouseEvent, type PointerEvent } from 'react'
import { Link } from 'react-router'

import type { ArtistRef } from '@/lib/api/types'
import { artistParts } from '@/lib/artist-parts'

const stop = (event: MouseEvent) => event.stopPropagation()

/**
 * The display artist string with each of its artists linked to their own page; one artist,
 * or a string that does not name them, links to `fallbackId`.
 */
export function ArtistLinks({
  display,
  artists,
  fallbackId,
  className,
  stopPropagation = false,
  pointerEvents,
}: {
  display: string
  artists: ArtistRef[] | undefined
  fallbackId: string
  className?: string
  stopPropagation?: boolean
  /** Pointer handlers for each link (e.g. prefetching the artist it opens). */
  pointerEvents?: (artistId: string) => {
    onPointerEnter?: (event: PointerEvent) => void
    onPointerDown?: (event: PointerEvent) => void
    onPointerLeave?: (event: PointerEvent) => void
  }
}) {
  const events = stopPropagation ? { onClick: stop, onDoubleClick: stop } : {}
  const parts = artists && artists.length > 1 ? artistParts(display, artists) : null
  if (!parts) {
    if (!fallbackId) return <>{display}</>
    return (
      <Link to={`/artists/${fallbackId}`} className={className} {...events} {...pointerEvents?.(fallbackId)}>
        {display}
      </Link>
    )
  }
  return (
    <>
      {parts.map((part, i) =>
        part.artist ? (
          <Link
            key={i}
            to={`/artists/${part.artist.id}`}
            className={className}
            {...events}
            {...pointerEvents?.(part.artist.id)}
          >
            {part.text}
          </Link>
        ) : (
          <Fragment key={i}>{part.text}</Fragment>
        ),
      )}
    </>
  )
}
