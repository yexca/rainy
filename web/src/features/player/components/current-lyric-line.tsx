import { AnimatePresence, motion, useReducedMotion } from 'motion/react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { groupBilingual, guessLang, type DisplayLine } from '@/lib/lyrics/bilingual'
import { cn } from '@/lib/utils'

import { useLyrics } from '../hooks/use-lyrics'
import { barLyricIndex } from '../lib/bar-lyrics'
import { usePlaybackPrefs } from '../prefs'
import { usePlayback, usePlayer } from '../store'
import type { PlayableTrack } from '../types'

const NO_LINES: DisplayLine[] = []

/**
 * The synced lyric line being sung, with its translation when translations show, under the
 * turntable (docs/architecture/contract.md §9.4); which line follows the bottom bar's rule
 * (`barLyricIndex`: none before the first line, in a long gap, or after the last). It keeps its
 * height when there is no line, so the controls stay put. A click opens the lyrics.
 */
export function CurrentLyricLine({ track, className }: { track: PlayableTrack; className?: string }) {
  const { t } = useTranslation('player')
  const reduce = useReducedMotion() ?? false
  const { data } = useLyrics(track)
  const lines = useMemo(() => (data?.synced ? groupBilingual(data.lines, true) : NO_LINES), [data])
  const index = usePlayback((s) => barLyricIndex(lines, s.currentTime * 1000))
  const translate = usePlaybackPrefs((s) => s.lyricsTranslation)
  const setPanel = usePlayer((s) => s.setPanel)
  const line = index >= 0 ? lines[index] : undefined
  const translation = translate ? line?.translations[0] : undefined

  return (
    <div className={cn('relative h-14', className)}>
      <AnimatePresence initial={false} mode="wait">
        {line ? (
          <motion.button
            key={`${track.id}:${track.segment?.position ?? ''}:${index}`}
            type="button"
            onClick={() => setPanel('lyrics')}
            title={t('lyrics.title')}
            className="block w-full rounded-md text-left outline-none hover:opacity-80 focus-visible:ring-2 focus-visible:ring-white/60"
            initial={{ opacity: 0, y: reduce ? 0 : 6 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: reduce ? 0 : -6 }}
            transition={{ duration: 0.2 }}
          >
            <span lang={guessLang(line.text)} className="block truncate text-lg leading-7 font-semibold text-white">
              {line.text}
            </span>
            {translation ? (
              <span lang={guessLang(translation)} className="block truncate text-sm leading-5 font-medium text-white/60">
                {translation}
              </span>
            ) : null}
          </motion.button>
        ) : null}
      </AnimatePresence>
    </div>
  )
}
