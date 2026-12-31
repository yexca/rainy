import type { PlaylistDetail, Track } from '@/lib/api/types'

/** `kept`: the original positions of the rows, in their present order. */
export function isUnedited(originalLength: number, kept: readonly number[]): boolean {
  return kept.length === originalLength && kept.every((index, i) => index === i)
}

function withTracks(detail: PlaylistDetail, tracks: Track[]): PlaylistDetail {
  const sum = (list: readonly Track[]) => list.reduce((total, t) => total + (t.duration || 0), 0)
  const duration = Math.max(0, detail.duration - sum(detail.tracks) + sum(tracks))
  const songCount = Math.max(0, detail.songCount - detail.tracks.length + tracks.length)
  return { ...detail, tracks, songCount, duration }
}

export function withoutPositions(detail: PlaylistDetail, positions: readonly number[]): PlaylistDetail {
  const drop = new Set(positions)
  const tracks = detail.tracks.filter((_, i) => !drop.has(i))
  if (tracks.length === detail.tracks.length) return detail
  return withTracks(detail, tracks)
}
