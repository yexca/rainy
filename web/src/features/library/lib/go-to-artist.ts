import type { TFunction } from 'i18next'
import { MicVocal } from 'lucide-react'

import type { ArtistRef } from '@/lib/api/types'

import type { ActionItem } from './actions'

export function goToArtistItems(
  artists: readonly ArtistRef[],
  pathname: string,
  navigate: (to: string) => unknown,
  t: TFunction,
): ActionItem[] {
  const several = artists.length > 1
  return artists
    .filter((artist) => artist.id && pathname !== `/artists/${artist.id}`)
    .map((artist) => ({
      key: `goToArtist:${artist.id}`,
      label: several ? t('common:actions.goToNamedArtist', { name: artist.name }) : t('common:actions.goToArtist'),
      icon: MicVocal,
      onSelect: () => void navigate(`/artists/${artist.id}`),
    }))
}

export function artistRefs(artists: readonly ArtistRef[] | undefined, id: string, display: string): ArtistRef[] {
  if (artists && artists.length > 0) return [...artists]
  return id ? [{ id, name: display }] : []
}
