import type { TFunction } from 'i18next'
import { ChevronDown, Lock } from 'lucide-react'
import { useId, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import type { TrackTags } from '@/lib/api/types'
import { formatBitrate, formatBytes, formatDateTime, formatDuration, formatSampleRate } from '@/lib/format'
import { cn } from '@/lib/utils'

const PAGE = 50

/** Collapsible read-only technical info at the bottom of the Tags tab. */
export function FileInfo({ items }: { items: readonly TrackTags[] }) {
  const { t } = useTranslation('manage')
  const panelId = useId()
  const [open, setOpen] = useState(false)
  const [shown, setShown] = useState(PAGE)
  const totalSize = items.reduce((sum, i) => sum + (i.file.size || i.track.size), 0)
  const totalDuration = items.reduce((sum, i) => sum + (i.file.duration || i.track.duration), 0)
  const summary =
    items.length > 1
      ? t('file.summary', { count: items.length, size: formatBytes(totalSize), duration: formatDuration(totalDuration) })
      : formatBytes(totalSize)

  return (
    <section className="hairline-t pt-1.5">
      <Button
        type="button"
        variant="ghost"
        className="w-full justify-between gap-3 px-1.5 font-medium text-foreground/80 max-sm:h-11"
        aria-expanded={open}
        aria-controls={panelId}
        onClick={() => setOpen((v) => !v)}
      >
        {t('editor.fileInfo')}
        <span className="flex min-w-0 items-center gap-2 text-xs font-normal text-muted-foreground">
          <span className="tnum truncate">{summary}</span>
          <ChevronDown className={cn('transition-transform', open && 'rotate-180')} />
        </span>
      </Button>
      {open ? (
        <div id={panelId} className="grid gap-3 pt-2">
          {items.slice(0, shown).map((item) => (
            <FileCard key={item.track.id} item={item} framed={items.length > 1} />
          ))}
          {items.length > shown ? (
            <Button variant="outline" className="max-sm:h-11" onClick={() => setShown((n) => n + PAGE)}>
              {t('file.showMore', { count: items.length - shown })}
            </Button>
          ) : null}
        </div>
      ) : null}
    </section>
  )
}

function FileCard({ item, framed }: { item: TrackTags; framed: boolean }) {
  const { t } = useTranslation('manage')
  const f = item.file
  const rows: [string, ReactNode][] = [
    [t('file.format'), [f.format || item.track.suffix, f.codec || item.track.codec].filter(Boolean).join(' · ').toUpperCase()],
    [t('file.duration'), formatDuration(f.duration || item.track.duration)],
    [t('file.size'), formatBytes(f.size || item.track.size)],
    [t('file.bitrate'), formatBitrate(f.bitrate || item.track.bitrate) || '—'],
    [t('file.sampleRate'), formatSampleRate(f.sampleRate || item.track.sampleRate) || '—'],
    [t('file.bitDepth'), (f.bitDepth || item.track.bitDepth) > 0 ? `${f.bitDepth || item.track.bitDepth}-bit` : '—'],
    [t('file.channels'), channelsLabel(f.channels || item.track.channels, t)],
    [t('file.modified'), formatDateTime(f.mtime || item.track.mtime)],
    [t('file.added'), formatDateTime(item.track.createdAt)],
  ]
  if (item.pictures.length > 0) {
    rows.push([
      t('cover.pictures'),
      item.pictures
        .map((p) => [p.type || t('cover.pictureType'), p.mimeType, p.description ? `“${p.description}”` : ''].filter(Boolean).join(' · '))
        .join(', '),
    ])
  }
  return (
    <div className={cn('px-1.5', framed && 'rounded-lg border p-3')}>
      <div className="mb-2 flex items-start gap-2">
        <p className="min-w-0 flex-1 font-mono text-xs break-all text-foreground/85">{f.path || item.track.path}</p>
        {item.writable ? null : (
          <Badge variant="outline" className="shrink-0 gap-1 text-amber-600 dark:text-amber-400">
            <Lock />
            {t('file.readonly')}
          </Badge>
        )}
      </div>
      <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1 text-[13px] sm:grid-cols-[auto_minmax(0,1fr)_auto_minmax(0,1fr)]">
        {rows.map(([label, value]) => (
          <div key={label} className="contents">
            <dt className="text-muted-foreground">{label}</dt>
            <dd className="tnum min-w-0 truncate" title={typeof value === 'string' ? value : undefined}>
              {value}
            </dd>
          </div>
        ))}
      </dl>
    </div>
  )
}

function channelsLabel(n: number, t: TFunction<'manage'>): string {
  if (n === 1) return t('file.mono')
  if (n === 2) return t('file.stereo')
  return n > 0 ? t('file.channelsN', { count: n }) : '—'
}
