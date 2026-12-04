/**
 * Play whole collections (album, artist, playlist, genre, library shuffle) from anywhere — cards,
 * shelves and menus — without first opening their pages.
 */
import { useQueryClient } from '@tanstack/react-query'
import { useCallback } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { usePlayer } from '@/features/player/store'
import { api } from '@/lib/api/endpoints'
import type { Track } from '@/lib/api/types'
import { errorMessage } from '@/lib/errors'
import { albumPath, artistPath, playlistPath } from '@/lib/paths'

import { albumQuery, artistQuery, playlistQuery } from './queries'

/** Max tracks queued by "play all" style actions. */
export const MAX_QUEUE = 1000
/** Size of server-side random picks ("Shuffle all", genre shuffle). */
export const SHUFFLE_SIZE = 300

/** A collection to play; `name` is what Now Playing calls it ("Playing from"). */
export type CollectionSource =
  | { kind: 'album'; id: string; name?: string }
  | { kind: 'artist'; id: string; name?: string }
  | { kind: 'playlist'; id: string; name?: string }
  | { kind: 'genre'; name: string }
  | { kind: 'starred' }
  | { kind: 'library' }

export type QueueMode = 'play' | 'shuffle' | 'next' | 'queue'

/**
 * The page a collection's songs are played from (the queue entries' `from`); `undefined` for a
 * library shuffle, which has no page of its own: the page it was started on.
 */
export function collectionPath(source: CollectionSource): string | undefined {
  switch (source.kind) {
    case 'album':
      return albumPath({ id: source.id, program: false })
    case 'artist':
      return artistPath(source.id)
    case 'playlist':
      return playlistPath(source.id)
    case 'genre':
      return `/albums?genre=${encodeURIComponent(source.name)}`
    case 'starred':
      return '/favorites'
    case 'library':
      return undefined
  }
}

/** Hook returning a loader for the tracks of a collection (cached through React Query). */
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
          // Artists whose tracks only credit them as album artist are covered by the query too;
          // fall back to the top tracks of the detail endpoint just in case.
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

/**
 * `play(source, mode)` loads the collection's tracks and plays / shuffles / queues them, with
 * toasts for queue actions and errors.
 */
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
        const fromName =
          source.kind === 'starred' ? t('common:nav.favorites') : source.kind === 'library' ? undefined : source.name
        const opts = from === undefined ? {} : { from, fromName }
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
