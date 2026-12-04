import { useQuery } from '@tanstack/react-query'

import { api } from '@/lib/api/endpoints'
import { queryKeys } from '@/lib/query-keys'

import type { PlayableTrack } from '../types'

/**
 * The picture of the disc `track` is on (`album.discArt`), or `undefined` when its disc has none.
 * Reads the album through the album page's query, so coming from that page asks for nothing.
 */
export function useDiscArt(track: PlayableTrack): string | undefined {
  const albumId = track.isRadio ? '' : track.albumId
  const { data } = useQuery({
    queryKey: queryKeys.album(albumId),
    queryFn: ({ signal }) => api.albums.get(albumId, { signal }),
    staleTime: 60_000,
    enabled: !!albumId,
  })
  const disc = track.discNumber || 1
  return data?.discArt.find((d) => d.disc === disc)?.coverArt
}
