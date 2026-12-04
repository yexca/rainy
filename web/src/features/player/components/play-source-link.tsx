import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/utils'

import { usePlaySource } from '../hooks/use-play-source'
import type { PlayableTrack } from '../types'

/**
 * "Playing from <name>" at the top of Now Playing: goes to the page the song was played from
 * (`hooks/use-play-source.ts`). `top` (phone sheet, full-screen stage): "Playing from" over the
 * name, centred; `inline` (floating window header): the name alone. Nothing when the page has
 * no name.
 */
export function PlaySourceLink({
  track,
  variant,
  className,
}: {
  track: PlayableTrack
  variant: 'top' | 'inline'
  className?: string
}) {
  const { t } = useTranslation('player')
  const source = usePlaySource(track)
  if (!source?.name) return null
  const label = t('source.label', { name: source.name })

  if (variant === 'inline') {
    return (
      <button
        type="button"
        onClick={source.go}
        aria-label={label}
        className={cn(
          'min-w-0 truncate rounded-md text-left text-[11px] font-medium text-white/70 outline-none hover:text-white focus-visible:ring-2 focus-visible:ring-white/60',
          className,
        )}
      >
        {source.name}
      </button>
    )
  }

  return (
    <button
      type="button"
      onClick={source.go}
      aria-label={label}
      className={cn(
        'group/source flex min-h-11 max-w-full min-w-0 flex-col items-center justify-center rounded-lg px-3 text-center outline-none focus-visible:ring-2 focus-visible:ring-white/60',
        className,
      )}
    >
      <span className="text-[10px] font-semibold tracking-wider text-white/55 uppercase">{t('source.playingFrom')}</span>
      <span className="max-w-full truncate text-[13px] font-semibold text-white/90 group-hover/source:text-white">{source.name}</span>
    </button>
  )
}
