import { X } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import type { TrackTags } from '@/lib/api/types'
import { formatBitrate, formatDuration, formatSampleRate } from '@/lib/format'

import { FIELD_BY_ID, splitMulti } from '../lib/tag-fields'
import { summarizeField, type Edits } from '../lib/tag-state'
import { CoverControl } from './cover-control'
import type { PendingCover } from './types'

export interface EditorHeaderProps {
  items: readonly TrackTags[]
  edits: Edits
  trackCount: number
  cover: PendingCover | null
  onCoverChange: (cover: PendingCover | null) => void
  onFindOnline: () => void
  onClose: () => void
  coverDisabled: boolean
}

function distinct(values: readonly string[]): string[] {
  return [...new Set(values.filter(Boolean))]
}

/** One line of format facts: format · bitrate · sample rate · duration (several tracks: their ranges and total). */
function formatSummary(items: readonly TrackTags[]): string {
  if (items.length === 0) return ''
  const formats = distinct(items.map((i) => (i.file.format || i.track.suffix).toUpperCase()))
  const rates = distinct(items.map((i) => formatSampleRate(i.file.sampleRate || i.track.sampleRate)))
  const duration = formatDuration(items.reduce((sum, i) => sum + (i.file.duration || i.track.duration), 0))
  if (items.length === 1) {
    const one = items[0]
    return [formats[0], formatBitrate(one.file.bitrate || one.track.bitrate), rates[0], duration].filter(Boolean).join(' · ')
  }
  return [formats.slice(0, 3).join(' / '), rates.slice(0, 3).join(' / '), duration].filter(Boolean).join(' · ')
}

export function EditorHeader({ items, edits, trackCount, cover, onCoverChange, onFindOnline, onClose, coverDisabled }: EditorHeaderProps) {
  const { t } = useTranslation('manage')
  const field = (id: 'title' | 'artist' | 'album' | 'albumArtist') => summarizeField(items, edits, FIELD_BY_ID[id])
  const single = trackCount === 1 && items.length === 1
  const stem = items[0]?.track.path.split('/').pop()?.replace(/\.[^.]+$/, '') ?? ''

  let title: string
  let subtitle: string
  if (items.length === 0) {
    title = t('common:tagEditor.title')
    subtitle = ''
  } else if (single) {
    title = field('title').value || stem
    subtitle = [splitMulti(field('artist').value).join(' / '), field('album').value].filter(Boolean).join(' · ')
  } else {
    const album = field('album')
    const albumArtist = field('albumArtist')
    const artist = albumArtist.value || field('artist').value
    title = t('editor.titleMany', { count: trackCount })
    subtitle = [album.mixed ? t('editor.variousAlbums') : album.value, splitMulti(artist).join(' / ')].filter(Boolean).join(' · ')
  }

  return (
    <header className="flex items-start gap-4 px-4 pt-4 pb-4 sm:px-5 sm:pt-5">
      <div className="relative shrink-0">
        {items.length > 0 ? (
          <CoverControl items={items} pending={cover} onPendingChange={onCoverChange} onFindOnline={onFindOnline} disabled={coverDisabled} />
        ) : (
          <div className="size-20 rounded-lg bg-muted sm:size-22" />
        )}
        {trackCount > 1 ? (
          <span className="tnum pointer-events-none absolute -right-2 -bottom-2 min-w-6 rounded-full bg-primary px-1.5 text-center text-xs leading-6 font-semibold text-primary-foreground ring-3 ring-background">
            {trackCount > 999 ? '999+' : trackCount}
          </span>
        ) : null}
      </div>
      <div className="grid min-w-0 flex-1 gap-1 self-center">
        <h2 id="tag-editor-title" className="text-[17px] leading-snug font-semibold tracking-tight [overflow-wrap:anywhere] sm:text-lg">
          {title}
        </h2>
        {subtitle ? <p className="text-[13px] text-muted-foreground [overflow-wrap:anywhere]">{subtitle}</p> : null}
        {items.length > 0 ? <p className="tnum text-xs text-muted-foreground/80">{formatSummary(items)}</p> : null}
      </div>
      <Button variant="ghost" size="icon" onClick={onClose} aria-label={t('common:actions.close')} className="-mt-1 -mr-2 max-sm:size-11">
        <X className="size-5" />
      </Button>
    </header>
  )
}
