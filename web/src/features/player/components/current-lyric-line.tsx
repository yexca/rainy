import { AnimatePresence, motion, useReducedMotion } from 'motion/react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { groupBilingual, guessLang, type DisplayLine } from '@/lib/lyrics/bilingual'
import { cn } from '@/lib/utils'

import { useLyrics } from '../hooks/use-lyrics'
import { barLyricIndex } from '../lib/bar-lyrics'
import { MORPH_BACK_DELAY_S, MORPH_S, TURNTABLE_EASE } from '../lib/turntable'
import { usePlaybackPrefs } from '../prefs'
import { usePlayback, usePlayer } from '../store'
import type { PlayableTrack } from '../types'
import { SungText } from './sung-words'

const NO_LINES: DisplayLine[] = []

/** The line's `h-14` plus the 12px above it. */
export const LYRIC_LINE_SLOT = 68

export function CurrentLyricLineSlot({ track, shown }: { track: PlayableTrack; shown: boolean }) {
  const reduce = useReducedMotion() ?? false
  const [mounted, setMounted] = useState(shown)
  if (shown && !mounted) setMounted(true)
  return (
    <motion.div
      className="relative shrink-0"
      initial={false}
      animate={{ height: shown ? LYRIC_LINE_SLOT : 0, opacity: shown ? 1 : 0 }}
      transition={{
        height: { duration: reduce ? 0 : MORPH_S, delay: shown || reduce ? 0 : MORPH_BACK_DELAY_S, ease: TURNTABLE_EASE },
        opacity: shown ? { delay: reduce ? 0 : 0.26, duration: 0.3 } : { duration: 0.18 },
      }}
      onAnimationComplete={() => {
        if (!shown) setMounted(false)
      }}
    >
      {mounted ? <CurrentLyricLine track={track} className="mt-3" /> : null}
    </motion.div>
  )
}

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
              <SungText line={line} />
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
