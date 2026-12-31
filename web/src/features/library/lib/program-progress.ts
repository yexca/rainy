export type EpisodeState = 'played' | 'partial' | 'unplayed'

export interface EpisodeItem {
  id: string
  playCount: number
  duration: number
}

export interface EpisodeProgress {
  state: EpisodeState
  fraction: number
  remaining: number
}

export function episodeProgress(episode: EpisodeItem, positionMs: number | undefined): EpisodeProgress {
  if (positionMs !== undefined) {
    const position = positionMs / 1000
    const known = episode.duration > 0
    return {
      state: 'partial',
      fraction: known ? Math.min(1, Math.max(0, position / episode.duration)) : 0,
      remaining: known ? Math.max(0, episode.duration - position) : 0,
    }
  }
  return { state: episode.playCount > 0 ? 'played' : 'unplayed', fraction: 0, remaining: 0 }
}

export function continueIndex(episodes: readonly EpisodeItem[], positions: ReadonlyMap<string, number>): number {
  if (episodes.length === 0) return -1
  const next = episodes.findIndex((e) => episodeProgress(e, positions.get(e.id)).state !== 'played')
  return next >= 0 ? next : 0
}

export function hasProgress(episodes: readonly EpisodeItem[], positions: ReadonlyMap<string, number>): boolean {
  return episodes.some((e) => episodeProgress(e, positions.get(e.id)).state !== 'unplayed')
}
