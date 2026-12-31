import { create } from 'zustand'
import { createJSONStorage, persist } from 'zustand/middleware'

import { clampLongTrackMinutes, DEFAULT_LONG_TRACK_MINUTES } from './lib/long-tracks'
import {
  REPLAY_GAIN_MODES,
  STREAM_QUALITIES,
  TRANSCODE_FORMATS,
  type ReplayGainMode,
  type StreamQuality,
  type TranscodeFormat,
} from './types'

export interface PlaybackPrefs {
  quality: StreamQuality
  format: TranscodeFormat
  replayGain: ReplayGainMode
  preloadNext: boolean
  smartCrossfade: boolean
  lyricsTranslation: boolean
  skipLongTracks: boolean
  longTrackMinutes: number
  skipInstrumentals: boolean
}

export interface PlaybackPrefsState extends PlaybackPrefs {
  setPrefs(patch: Partial<PlaybackPrefs>): void
  resetPrefs(): void
}

export const DEFAULT_PLAYBACK_PREFS: PlaybackPrefs = {
  quality: 'original',
  format: 'mp3',
  replayGain: 'off',
  preloadNext: true,
  smartCrossfade: false,
  lyricsTranslation: true,
  skipLongTracks: true,
  longTrackMinutes: DEFAULT_LONG_TRACK_MINUTES,
  skipInstrumentals: true,
}

function sanitize(input: Partial<PlaybackPrefs> | undefined): PlaybackPrefs {
  const p = input ?? {}
  return {
    quality: (STREAM_QUALITIES as readonly string[]).includes(p.quality ?? '')
      ? (p.quality as StreamQuality)
      : DEFAULT_PLAYBACK_PREFS.quality,
    format: (TRANSCODE_FORMATS as readonly string[]).includes(p.format ?? '')
      ? (p.format as TranscodeFormat)
      : DEFAULT_PLAYBACK_PREFS.format,
    replayGain: (REPLAY_GAIN_MODES as readonly string[]).includes(p.replayGain ?? '')
      ? (p.replayGain as ReplayGainMode)
      : DEFAULT_PLAYBACK_PREFS.replayGain,
    preloadNext: typeof p.preloadNext === 'boolean' ? p.preloadNext : DEFAULT_PLAYBACK_PREFS.preloadNext,
    smartCrossfade: typeof p.smartCrossfade === 'boolean' ? p.smartCrossfade : DEFAULT_PLAYBACK_PREFS.smartCrossfade,
    lyricsTranslation:
      typeof p.lyricsTranslation === 'boolean' ? p.lyricsTranslation : DEFAULT_PLAYBACK_PREFS.lyricsTranslation,
    skipLongTracks: typeof p.skipLongTracks === 'boolean' ? p.skipLongTracks : DEFAULT_PLAYBACK_PREFS.skipLongTracks,
    longTrackMinutes: clampLongTrackMinutes(p.longTrackMinutes),
    skipInstrumentals:
      typeof p.skipInstrumentals === 'boolean' ? p.skipInstrumentals : DEFAULT_PLAYBACK_PREFS.skipInstrumentals,
  }
}

export function longTrackLimit(prefs: Pick<PlaybackPrefs, 'skipLongTracks' | 'longTrackMinutes'>): number {
  return prefs.skipLongTracks ? prefs.longTrackMinutes * 60 : 0
}

export const usePlaybackPrefs = create<PlaybackPrefsState>()(
  persist(
    (set) => ({
      ...DEFAULT_PLAYBACK_PREFS,
      setPrefs: (patch) => set((s) => sanitize({ ...s, ...patch })),
      resetPrefs: () => set(DEFAULT_PLAYBACK_PREFS),
    }),
    {
      name: 'rainy.playback',
      version: 1,
      storage: createJSONStorage(() => localStorage),
      partialize: (s): PlaybackPrefs => ({
        quality: s.quality,
        format: s.format,
        replayGain: s.replayGain,
        preloadNext: s.preloadNext,
        smartCrossfade: s.smartCrossfade,
        lyricsTranslation: s.lyricsTranslation,
        skipLongTracks: s.skipLongTracks,
        longTrackMinutes: s.longTrackMinutes,
        skipInstrumentals: s.skipInstrumentals,
      }),
      merge: (persisted, current) => ({ ...current, ...sanitize(persisted as Partial<PlaybackPrefs>) }),
    },
  ),
)
