import { useEffect, useMemo, useState } from 'react'

import { useMediaQuery } from '@/hooks/use-media-query'
import { groupBilingual, type DisplayLine } from '@/lib/lyrics/bilingual'

import { usePlayerDock } from '../dock'
import { barLyricIndex } from '../lib/bar-lyrics'
import { usePipLyrics } from '../pip/pip-lyrics'
import { usePlayback, usePlayer } from '../store'
import type { PlayableTrack } from '../types'
import { useLyrics } from './use-lyrics'

/** A new song shows its title this long before its lyrics (ms). */
const SONG_FIRST_MS = 4000
/** Paused this long (ms), the bar shows the song again. */
const PAUSE_MS = 2000
const NO_LINES: DisplayLine[] = []

/** Whether the song area can show lyrics: it needs a pointer that hovers to show the song again. */
export function useBarLyricsSupported(): boolean {
  return useMediaQuery('(hover: hover)')
}

/** The lyric line the bottom bar shows in place of the song, with a key per line; `null` = show the song. */
export function useBarLyric(track: PlayableTrack | undefined): { key: string; line: DisplayLine } | null {
  const enabled = usePlayerDock((s) => s.barLyrics)
  const supported = useBarLyricsSupported()
  // Lyrics already on screen elsewhere are not repeated.
  const elsewhere = usePlayer((s) => s.panel === 'lyrics' || s.nowPlayingOpen)
  const pip = usePipLyrics((s) => s.mode !== null)
  const on = enabled && supported && !elsewhere && !pip && !!track && !track.isRadio
  const { data } = useLyrics(on ? track : undefined)
  const lines = useMemo(() => (on && data?.synced ? groupBilingual(data.lines, true) : NO_LINES), [on, data])
  const index = usePlayback((s) => barLyricIndex(lines, s.currentTime * 1000))

  const song = track ? `${track.id}:${track.segment?.position ?? ''}` : ''
  const [introduced, setIntroduced] = useState('')
  useEffect(() => {
    const timer = setTimeout(() => setIntroduced(song), SONG_FIRST_MS)
    return () => clearTimeout(timer)
  }, [song])

  const isPlaying = usePlayer((s) => s.isPlaying)
  const [rested, setRested] = useState(false)
  useEffect(() => {
    if (isPlaying) return
    const timer = setTimeout(() => setRested(true), PAUSE_MS)
    return () => {
      clearTimeout(timer)
      setRested(false)
    }
  }, [isPlaying])

  if (index < 0 || introduced !== song || (!isPlaying && rested)) return null
  return { key: `${song}:${index}`, line: lines[index] }
}
