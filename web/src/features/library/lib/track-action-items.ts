import { useQueryClient } from '@tanstack/react-query'
import { Disc3, Download, Infinity as InfinityIcon, ListEnd, ListMinus, ListMusic, ListPlus, ListStart, Star, StarOff, Tags } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useLocation, useNavigate } from 'react-router'
import { toast } from 'sonner'

import { usePlayer, type PlayableTrack } from '@/features/player/store'
import { useAuth } from '@/hooks/use-auth'
import { api } from '@/lib/api/endpoints'
import type { Track } from '@/lib/api/types'
import { errorMessage } from '@/lib/errors'
import { albumPath, isAlbumPath } from '@/lib/paths'
import { useUI } from '@/stores/ui'

import type { ActionGroups } from './actions'
import { artistRefs, goToArtistItems } from './go-to-artist'
import { removePlaylistRow, type ShownVersion } from './playlist-saves'
import { useToggleStar } from './star'

export interface TrackActionsContext {
  playlistId?: string
  playlistVersion?: ShownVersion
  position?: number
  canEditPlaylist?: boolean
}

const artistKey = (track: Track) => (track.artists?.length ? track.artists.map((artist) => artist.id).join('\n') : track.artistId)

export function useTrackActionGroups(tracks: readonly Track[], context?: TrackActionsContext): ActionGroups {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { pathname } = useLocation()
  const queryClient = useQueryClient()
  const { mayDownload, isManager } = useAuth()
  const toggleStar = useToggleStar()

  if (tracks.length === 0) return []
  const list = [...tracks]
  const ids = list.map((track) => track.id)
  const first: PlayableTrack = list[0]
  const single = list.length === 1
  const albumId = list.every((track) => track.albumId === first.albumId) ? first.albumId : ''
  const refs = artistRefs(first.artists, first.artistId, first.artist)
  const sameArtists = list.every((track) => artistKey(track) === artistKey(first))
  const artists = sameArtists
    ? refs
    : list.every((track) => track.artistId === first.artistId) && refs.length > 0
      ? [refs[0]]
      : []
  const allStarred = list.every((track) => track.starred)
  const canRemove =
    !!context?.playlistId &&
    context.playlistVersion !== undefined &&
    context.position !== undefined &&
    single &&
    context.canEditPlaylist !== false

  const removeFromPlaylist = async () => {
    if (!context?.playlistId || context.playlistVersion === undefined || context.position === undefined) return
    try {
      const result = await removePlaylistRow(queryClient, context.playlistId, context.position, context.playlistVersion)
      if (result === 'saved') toast.success(t('common:toast.removedFromPlaylist'))
      else if (result === 'changed') toast.error(t('library:toast.playlistChanged'))
    } catch (error) {
      toast.error(errorMessage(error, t))
    }
  }

  return [
    [
      {
        key: 'playNext',
        label: t('common:actions.playNext'),
        icon: ListStart,
        onSelect: () => {
          toast(t('common:toast.playingNext', { count: usePlayer.getState().playNext(list) }))
        },
      },
      {
        key: 'addToQueue',
        label: t('common:actions.addToQueue'),
        icon: ListEnd,
        onSelect: () => {
          toast(t('common:toast.addedToQueue', { count: usePlayer.getState().addToQueue(list) }))
        },
      },
      ...(single && !first.program && !first.segment
        ? [
            {
              key: 'playSimilar',
              label: t('common:actions.playSimilar'),
              icon: InfinityIcon,
              onSelect: () => {
                usePlayer.getState().playSimilar(first)
                toast(t('common:toast.playingSimilar', { title: first.title }))
              },
            },
          ]
        : []),
    ],
    [
      {
        key: 'addToPlaylist',
        label: t('common:actions.addToPlaylist'),
        icon: ListPlus,
        deferred: true,
        onSelect: () => useUI.getState().openAddToPlaylist(ids),
      },
      ...(canRemove
        ? [
            {
              key: 'removeFromPlaylist',
              label: t('common:actions.removeFromPlaylist'),
              icon: ListMinus,
              destructive: true,
              onSelect: () => void removeFromPlaylist(),
            },
          ]
        : []),
    ],
    [
      ...(albumId && !isAlbumPath(pathname, albumId)
        ? [
            {
              key: 'goToAlbum',
              label: t('common:actions.goToAlbum'),
              icon: Disc3,
              onSelect: () => navigate(albumPath({ id: albumId, program: first.program })),
            },
          ]
        : []),
      ...goToArtistItems(artists, pathname, navigate, t),
    ],
    [
      {
        key: 'star',
        label: allStarred ? t('common:actions.unfavorite') : t('common:actions.favorite'),
        icon: allStarred ? StarOff : Star,
        onSelect: () => void toggleStar('track', list, !allStarred),
      },
      ...(single && first.segmentCount > 0
        ? [
            {
              key: 'segments',
              label: t('common:actions.showSegments'),
              icon: ListMusic,
              deferred: true,
              onSelect: () => useUI.getState().openSegments(first),
            },
          ]
        : []),
      ...(single && mayDownload
        ? [{ key: 'download', label: t('common:actions.download'), icon: Download, href: api.downloadUrl(first.id), download: true }]
        : []),
    ],
    isManager
      ? [
          {
            key: 'editTags',
            label: t('common:actions.editTags'),
            icon: Tags,
            deferred: true,
            onSelect: () => useUI.getState().openTagEditor(ids),
          },
        ]
      : [],
  ]
}
