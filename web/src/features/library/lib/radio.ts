import type { PlayableTrack } from '@/features/player/types'
import type { RadioStation } from '@/lib/api/types'

export type { PlayableTrack }

export const RADIO_ID_PREFIX = 'radio:'

export function urlHost(url: string): string {
  try {
    return new URL(url).host
  } catch {
    return ''
  }
}

export function isHttpUrl(value: string): boolean {
  try {
    const url = new URL(value)
    return url.protocol === 'http:' || url.protocol === 'https:'
  } catch {
    return false
  }
}

export function radioToTrack(station: RadioStation, liveLabel: string): PlayableTrack {
  const now = station.updatedAt || station.createdAt
  return {
    id: `${RADIO_ID_PREFIX}${station.id}`,
    libraryId: 0,
    program: false,
    segmentCount: 0,
    artists: [],
    albumArtists: [],
    path: '',
    dir: '',
    filename: '',
    suffix: '',
    size: 0,
    mtime: 0,
    title: station.name,
    album: urlHost(station.homepageUrl || station.streamUrl),
    artist: liveLabel,
    albumArtist: '',
    albumId: '',
    artistId: '',
    albumArtistId: '',
    trackNumber: 0,
    trackTotal: 0,
    discNumber: 0,
    discTotal: 0,
    discSubtitle: '',
    year: 0,
    date: '',
    releaseDate: '',
    originalYear: 0,
    genre: '',
    genres: [],
    composer: '',
    comment: '',
    hasLrc: false,
    hasLyrics: false,
    bpm: 0,
    compilation: false,
    duration: 0,
    bitrate: 0,
    sampleRate: 0,
    bitDepth: 0,
    channels: 0,
    codec: '',
    lossless: false,
    instrumental: false,
    hasCover: false,
    rgTrackGain: null,
    rgTrackPeak: null,
    rgAlbumGain: null,
    rgAlbumPeak: null,
    mbzTrackId: '',
    mbzAlbumId: '',
    mbzArtistId: '',
    mbzAlbumArtistId: '',
    sortTitle: '',
    sortAlbum: '',
    sortArtist: '',
    sortAlbumArtist: '',
    missing: false,
    createdAt: station.createdAt,
    updatedAt: now,
    starred: false,
    starredAt: null,
    rating: 0,
    playCount: 0,
    playedAt: 0,
    coverArt: '',
    contentType: '',
    streamUrlOverride: station.streamUrl,
    isRadio: true,
  }
}
