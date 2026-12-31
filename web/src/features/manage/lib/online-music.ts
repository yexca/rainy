import type { OnlinePlatform, OnlineQualityType, OnlineSong } from '../../../lib/api/types.ts'

// As lxmusic.Platforms.
export const PLATFORMS: readonly OnlinePlatform[] = ['kw', 'kg', 'tx', 'wy', 'mg']

// As lxmusic.Qualities, lowest first.
export const QUALITIES: readonly OnlineQualityType[] = ['128k', '320k', 'flac', 'flac24bit']

export function isPlatform(value: unknown): value is OnlinePlatform {
  return typeof value === 'string' && (PLATFORMS as readonly string[]).includes(value)
}

export function isQuality(value: unknown): value is OnlineQualityType {
  return typeof value === 'string' && (QUALITIES as readonly string[]).includes(value)
}

// Kugou lists one song once per file hash.
export function songKey(song: Pick<OnlineSong, 'platform' | 'id' | 'extra'>): string {
  return `${song.platform}:${song.id}:${song.extra.hash ?? ''}`
}

export function bestQuality(song: Pick<OnlineSong, 'qualities'>): OnlineQualityType | null {
  let best: OnlineQualityType | null = null
  for (const q of song.qualities) {
    if (isQuality(q.type) && (best === null || QUALITIES.indexOf(q.type) > QUALITIES.indexOf(best))) best = q.type
  }
  return best
}

export function expectedQuality(song: Pick<OnlineSong, 'qualities'>, want: OnlineQualityType): OnlineQualityType | null {
  const listed = QUALITIES.filter((q) => song.qualities.some((s) => s.type === q))
  const limit = QUALITIES.indexOf(want)
  const atOrBelow = listed.filter((q) => QUALITIES.indexOf(q) <= limit)
  return atOrBelow.at(-1) ?? listed[0] ?? null
}

export function uniqueSongs(songs: readonly OnlineSong[]): OnlineSong[] {
  const seen = new Set<string>()
  const out: OnlineSong[] = []
  for (const song of songs) {
    const key = songKey(song)
    if (seen.has(key)) continue
    seen.add(key)
    out.push(song)
  }
  return out
}

export function chunk<T>(list: readonly T[], size: number): T[][] {
  const out: T[][] = []
  for (let i = 0; i < list.length; i += size) out.push(list.slice(i, i + size))
  return out
}
