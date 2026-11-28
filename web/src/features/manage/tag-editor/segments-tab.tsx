import { ClipboardPaste, Pause, Play, Plus, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { usePlayback, usePlayer } from '@/features/player/store'
import { fileTime } from '@/features/player/types'
import type { TrackTags } from '@/lib/api/types'
import { cn } from '@/lib/utils'

import { formatClock, MAX_SEGMENTS, parseClock, parseTimeline, rowKey, type RowProblem, type SegmentRow } from '../lib/segments'

export interface SegmentsTabProps {
  item: TrackTags
  rows: readonly SegmentRow[]
  problems: ReadonlyMap<number, RowProblem>
  onRowsChange: (rows: SegmentRow[]) => void
  disabled?: boolean
}

/** Seconds of the file played before a cut when previewing it. */
const PREVIEW_LEAD = 3

/**
 * The songs inside one file (its `.cue` sheet): paste a timeline, then adjust each song's start,
 * end, title and original artist. Times can be taken from playback of the file.
 */
export function SegmentsTab({ item, rows, problems, onRowsChange, disabled }: SegmentsTabProps) {
  const { t } = useTranslation('manage')
  const [timeline, setTimeline] = useState('')
  const durationMs = Math.round(item.track.duration * 1000)
  const isCurrent = usePlayer((s) => s.index >= 0 && s.queue[s.index]?.id === item.track.id)
  const isPlaying = usePlayer((s) => s.isPlaying)
  const position = usePlayback((s) => (isCurrent ? s.currentTime : 0))
  const current = usePlayer((s) => (s.index >= 0 ? s.queue[s.index] : undefined))
  const nowMs = isCurrent ? Math.round(fileTime(current, position) * 1000) : null

  const update = (index: number, patch: Partial<SegmentRow>) =>
    onRowsChange(rows.map((row, i) => (i === index ? { ...row, ...patch } : row)))

  const importTimeline = () => {
    const parsed = parseTimeline(timeline, durationMs)
    if (parsed.length === 0) {
      toast.error(t('segments.noTimes'))
      return
    }
    onRowsChange(parsed)
    setTimeline('')
    toast.success(t('segments.imported', { count: parsed.length }))
  }

  const addRow = () => {
    const last = rows[rows.length - 1]
    const start = Math.min(nowMs ?? (last ? (parseClock(last.end) ?? 0) : 0), Math.max(0, durationMs - 1000))
    onRowsChange([...rows, { key: rowKey(), start: formatClock(start), end: formatClock(durationMs), title: '', artist: '' }])
  }

  /** Play the whole file from a little before `ms` (to check a cut). */
  const preview = (ms: number | null) => {
    if (ms === null) return
    const player = usePlayer.getState()
    const whole = player.queue[player.index]
    if (!isCurrent || whole?.segment) player.playTracks([item.track], 0, { shuffle: false })
    else if (!player.isPlaying) player.play()
    usePlayback.getState().seek(Math.max(0, ms / 1000 - PREVIEW_LEAD))
  }

  return (
    <div className="space-y-4 py-4">
      <div className="space-y-2">
        <Textarea
          value={timeline}
          onChange={(e) => setTimeline(e.target.value)}
          placeholder={t('segments.timelinePlaceholder')}
          aria-label={t('segments.timeline')}
          rows={3}
          disabled={disabled}
          className="font-mono text-[13px]"
        />
        <div className="flex flex-wrap items-center gap-2">
          <Button type="button" size="sm" variant="secondary" disabled={disabled || timeline.trim() === ''} onClick={importTimeline}>
            <ClipboardPaste />
            {rows.length > 0 ? t('segments.replaceWithTimeline') : t('segments.useTimeline')}
          </Button>
          <span className="tnum ml-auto flex items-center gap-1 text-sm text-muted-foreground">
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              aria-label={isCurrent && isPlaying ? t('common:actions.pause') : t('common:actions.play')}
              onClick={() => (isCurrent && !current?.segment ? usePlayer.getState().togglePlay() : preview(PREVIEW_LEAD * 1000))}
            >
              {isCurrent && isPlaying ? <Pause fill="currentColor" /> : <Play fill="currentColor" />}
            </Button>
            {nowMs !== null ? formatClock(nowMs) : t('lyrics.notPlaying')}
          </span>
        </div>
      </div>

      {rows.length > 0 ? (
        <ol aria-label={t('segments.listLabel')} className="space-y-3">
          {rows.map((row, i) => {
            const problem = problems.get(i)
            return (
              <li key={row.key} className={cn('rounded-lg border p-2.5', problem && 'border-destructive/60')}>
                <div className="flex items-center gap-2">
                  <span className="tnum w-6 shrink-0 text-center text-sm text-muted-foreground">{i + 1}</span>
                  <Input
                    value={row.title}
                    onChange={(e) => update(i, { title: e.target.value })}
                    placeholder={t('segments.titlePlaceholder', { position: i + 1 })}
                    aria-label={t('segments.songTitle', { position: i + 1 })}
                    disabled={disabled}
                    className="min-w-0 flex-1"
                  />
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    aria-label={t('segments.remove', { position: i + 1 })}
                    disabled={disabled}
                    onClick={() => onRowsChange(rows.filter((_, j) => j !== i))}
                  >
                    <Trash2 />
                  </Button>
                </div>
                <div className="mt-2 flex flex-wrap items-center gap-2 pl-8">
                  <Input
                    value={row.artist}
                    onChange={(e) => update(i, { artist: e.target.value })}
                    placeholder={t('segments.artistPlaceholder')}
                    aria-label={t('segments.songArtist', { position: i + 1 })}
                    disabled={disabled}
                    className="min-w-40 flex-1"
                  />
                  <span className="flex flex-wrap items-center gap-1">
                    <TimeField
                      label={t('segments.start', { position: i + 1 })}
                      value={row.start}
                      invalid={problem === 'start' || problem === 'overlap' || problem === 'short'}
                      nowMs={nowMs}
                      disabled={disabled}
                      onChange={(start) => update(i, { start })}
                      onPreview={() => preview(parseClock(row.start))}
                    />
                    <span aria-hidden className="text-muted-foreground">–</span>
                    <TimeField
                      label={t('segments.end', { position: i + 1 })}
                      value={row.end}
                      invalid={problem === 'end' || problem === 'outside' || problem === 'short'}
                      nowMs={nowMs}
                      disabled={disabled}
                      onChange={(end) => update(i, { end })}
                      onPreview={() => preview(parseClock(row.end))}
                    />
                  </span>
                </div>
                {problem ? <p className="mt-1.5 pl-8 text-xs text-destructive">{t(`segments.problems.${problem}`)}</p> : null}
              </li>
            )
          })}
        </ol>
      ) : (
        <p className="py-6 text-center text-sm text-balance text-muted-foreground">{t('segments.empty')}</p>
      )}

      <Button type="button" variant="outline" size="sm" disabled={disabled || rows.length >= MAX_SEGMENTS} onClick={addRow}>
        <Plus />
        {t('segments.add')}
      </Button>
    </div>
  )
}

function TimeField({
  label,
  value,
  invalid,
  nowMs,
  disabled,
  onChange,
  onPreview,
}: {
  label: string
  value: string
  invalid: boolean
  nowMs: number | null
  disabled?: boolean
  onChange: (value: string) => void
  onPreview: () => void
}) {
  const { t } = useTranslation('manage')
  return (
    <span className="flex items-center gap-1">
      <Input
        value={value}
        onChange={(e) => onChange(e.target.value)}
        onBlur={() => {
          const ms = parseClock(value)
          if (ms !== null) onChange(formatClock(ms))
        }}
        inputMode="decimal"
        aria-label={label}
        aria-invalid={invalid || undefined}
        disabled={disabled}
        className="tnum w-24 text-center"
      />
      <Button
        type="button"
        variant="ghost"
        size="icon-sm"
        aria-label={t('segments.setToNow', { label })}
        title={nowMs === null ? t('segments.playToSet') : t('segments.setToNow', { label })}
        disabled={disabled || nowMs === null}
        onClick={() => nowMs !== null && onChange(formatClock(nowMs))}
      >
        <span className="text-[11px] font-semibold">{t('segments.now')}</span>
      </Button>
      <Button type="button" variant="ghost" size="icon-sm" aria-label={t('segments.preview', { label })} disabled={disabled} onClick={onPreview}>
        <Play />
      </Button>
    </span>
  )
}
