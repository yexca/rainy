import type { PlaylistDetail, Track } from '@/lib/api/types'

export interface PlaylistEditPlan {
  order: string[]
}

export function planPlaylistEdit(
  originalLength: number,
  kept: readonly number[],
  trackIds: readonly string[],
): PlaylistEditPlan | null {
  const unchanged = kept.length === originalLength && kept.every((index, i) => index === i)
  return unchanged ? null : { order: [...trackIds] }
}

export async function applyPlaylistEdit(
  plan: PlaylistEditPlan,
  ops: { replace: (trackIds: string[]) => Promise<unknown> },
): Promise<void> {
  await ops.replace(plan.order)
}

export function withTracks(detail: PlaylistDetail, tracks: Track[]): PlaylistDetail {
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
