import { useQueryClient } from '@tanstack/react-query'
import { useCallback } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { usePlayer } from '@/features/player/store'
import { api } from '@/lib/api/endpoints'
import type { Track } from '@/lib/api/types'
import { errorMessage } from '@/lib/errors'

import { collectionPath, type CollectionSource } from './collection-source'
import { albumQuery, artistQuery, playlistQuery } from './queries'

export { collectionPath, type CollectionSource } from './collection-source'

export const MAX_QUEUE = 1000
export const SHUFFLE_SIZE = 300

export type QueueMode = 'play' | 'shuffle' | 'next' | 'queue'

export function useCollectionTracks() {
  const queryClient = useQueryClient()
  return useCallback(
    async (source: CollectionSource, shuffle: boolean): Promise<Track[]> => {
      switch (source.kind) {
        case 'album':
          return (await queryClient.fetchQuery(albumQuery(source.id))).tracks
        case 'playlist':
          return (await queryClient.fetchQuery(playlistQuery(source.id))).tracks
        case 'artist': {
          const page = await api.tracks.list({ artistId: source.id, sort: 'album', limit: MAX_QUEUE })
          if (page.items.length > 0) return page.items
          return (await queryClient.fetchQuery(artistQuery(source.id))).topTracks
        }
        case 'genre':
          if (shuffle) return api.random({ size: SHUFFLE_SIZE, genre: source.name })
          return (await api.tracks.list({ genre: source.name, sort: 'album', limit: MAX_QUEUE })).items
        case 'starred':
          return (await api.tracks.list({ starred: true, sort: 'starred', order: 'desc', limit: MAX_QUEUE })).items
        case 'library':
          return api.random({ size: SHUFFLE_SIZE })
      }
    },
    [queryClient],
  )
}

export function usePlayCollection() {
  const { t } = useTranslation()
  const load = useCollectionTracks()

  return useCallback(
    async (source: CollectionSource, mode: QueueMode = 'play') => {
      try {
        const tracks = await load(source, mode === 'shuffle')
        if (tracks.length === 0) {
          toast(t('library:toast.nothingToPlay'))
          return
        }
        const player = usePlayer.getState()
        const from = collectionPath(source)
        const opts = from === undefined || !('id' in source) ? {} : { from, fromName: source.name }
        switch (mode) {
          case 'play':
            player.playTracks(tracks, undefined, { shuffle: false, ...opts })
            break
          case 'shuffle':
            player.playTracks(tracks, undefined, { shuffle: true, ...opts })
            break
          case 'next':
            toast(t('common:toast.playingNext', { count: player.playNext(tracks, opts) }))
            break
          case 'queue':
            toast(t('common:toast.addedToQueue', { count: player.addToQueue(tracks, opts) }))
            break
        }
      } catch (error) {
        toast.error(errorMessage(error, t))
      }
    },
    [load, t],
  )
}
