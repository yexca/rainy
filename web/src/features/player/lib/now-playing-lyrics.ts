type PlayerPanel = 'none' | 'queue' | 'lyrics'

export type NowPlayingSurface = 'sheet' | 'stage'

export type NowPlayingLyrics = Record<NowPlayingSurface, boolean>

export const DEFAULT_NOW_PLAYING_LYRICS: NowPlayingLyrics = { sheet: false, stage: true }

export const LANDSCAPE_PHONE_QUERY = '(orientation: landscape) and (max-height: 540px)'

export function sanitizeNowPlayingLyrics(input: unknown): NowPlayingLyrics {
  const p = (input && typeof input === 'object' ? input : {}) as Partial<Record<NowPlayingSurface, unknown>>
  return {
    sheet: typeof p.sheet === 'boolean' ? p.sheet : DEFAULT_NOW_PLAYING_LYRICS.sheet,
    stage: typeof p.stage === 'boolean' ? p.stage : DEFAULT_NOW_PLAYING_LYRICS.stage,
  }
}

export function openingPanel(current: PlayerPanel, showLyrics: boolean, isRadio: boolean): PlayerPanel {
  if (isRadio) return current
  if (showLyrics) return 'lyrics'
  return current === 'lyrics' ? 'none' : current
}

export function rememberLyrics(prefs: NowPlayingLyrics, surface: NowPlayingSurface, panel: PlayerPanel): NowPlayingLyrics {
  const show = panel === 'lyrics'
  return prefs[surface] === show ? prefs : { ...prefs, [surface]: show }
}
