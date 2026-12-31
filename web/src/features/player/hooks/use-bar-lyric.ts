import { useEffect, useMemo, useState } from 'react'

import { useMediaQuery } from '@/hooks/use-media-query'
import { groupBilingual, type DisplayLine } from '@/lib/lyrics/bilingual'

import { usePlayerDock } from '../dock'
import { barLyricIndex } from '../lib/bar-lyrics'
import { usePipLyrics } from '../pip/pip-lyrics'
import { usePlayback, usePlayer } from '../store'
import type { PlayableTrack } from '../types'
import { useLyrics } from './use-lyrics'

const SONG_FIRST_MS = 4000
const PAUSE_MS = 2000
const NO_LINES: DisplayLine[] = []

export function useBarLyricsSupported(): boolean {
  return useMediaQuery('(hover: hover)')
}

export function useBarLyric(track: PlayableTrack | undefined): { key: string; line: DisplayLine } | null {
  const enabled = usePlayerDock((s) => s.barLyrics)
  const supported = useBarLyricsSupported()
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
