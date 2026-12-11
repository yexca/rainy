import { ChevronUp, RotateCcw } from 'lucide-react'
import { useId, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { Spinner } from '@/components/spinner'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'

import type { LyricsDirtyState } from '../lib/lyrics-draft'
import { FIELD_BY_ID } from '../lib/tag-fields'
import type { CommonValue, TagChange } from '../lib/tag-state'
import type { PendingCover } from './types'

export interface SaveBarProps {
  changes: readonly TagChange[]
  cover: PendingCover | null
  lyrics: LyricsDirtyState
  /** Songs in the file after saving, or `null` when unchanged. */
  segments: number | null
  trackCount: number
  /** Whether the editor holds unsaved changes (Revert all and Save follow it, not the review lines). */
  dirty: boolean
  /** Files the save writes, or `null` when not known here (a cover for the whole album). */
  fileCount: number | null
  saving: boolean
  canSave: boolean
  onSave: () => void
  onRevertAll: () => void
}

interface ReviewLine {
  id: string
  label: ReactNode
  from?: string
  to: string
}

/**
 * Footer: "N changes" opens the review (field: old → new, cover, lyrics, songs, raw keys), and
 * Save writes them directly.
 */
export function SaveBar({
  changes,
  cover,
  lyrics,
  segments,
  trackCount,
  dirty,
  fileCount,
  saving,
  canSave,
  onSave,
  onRevertAll,
}: SaveBarProps) {
  const { t } = useTranslation('manage')
  const panelId = useId()
  const [open, setOpen] = useState(false)

  const show = (value: CommonValue, bool: boolean): string => {
    if (value.mixed) return t('editor.multipleValues')
    if (bool) return value.value ? t('editor.yes') : t('editor.no')
    return value.value || t('tools.empty')
  }

  const lines: ReviewLine[] = changes.map((c) => {
    const bool = !!c.field && FIELD_BY_ID[c.field].kind === 'bool'
    const label = c.field ? t(`fields.${c.field}`) : <span className="font-mono text-xs">{c.key}</span>
    const id = c.field ?? `raw:${c.key}`
    if (c.from.mixed && c.to.mixed) return { id, label, to: t('editor.changedIn', { count: c.tracks }) }
    if (c.key && !c.to.mixed && !c.to.value) return { id, label, from: show(c.from, false), to: t('raw.deleted') }
    return { id, label, from: show(c.from, bool), to: show(c.to, bool) }
  })
  if (cover) {
    const scope = cover.scope === 'album' ? t('cover.scopeAlbumShort') : t('cover.scopeTracks', { count: trackCount })
    lines.push({
      id: 'cover',
      label: t('tabs.cover'),
      to: cover.kind === 'set' ? t('editor.coverNew', { scope }) : t('editor.coverRemoved', { scope }),
    })
  }
  if (lyrics.any) {
    const targets = [lyrics.embedded && t('lyrics.embedded'), lyrics.lrc && t('lyrics.lrcFile')].filter(Boolean).join(', ')
    lines.push({ id: 'lyrics', label: t('tabs.lyrics'), to: t('editor.lyricsEdited', { target: targets }) })
  }
  if (segments !== null) lines.push({ id: 'segments', label: t('tabs.segments'), to: t('editor.songCount', { count: segments }) })

  const expanded = open && lines.length > 0

  return (
    <div className="shrink-0">
      {expanded ? (
        <div id={panelId} className="hairline-t max-h-[min(16rem,40dvh)] overflow-y-auto overscroll-contain bg-muted/40 px-4 py-3 sm:px-5">
          <div className="mb-2 flex items-baseline justify-between gap-3">
            <h3 className="text-xs font-semibold tracking-wide text-muted-foreground">{t('editor.review')}</h3>
            {fileCount !== null ? (
              <span className="tnum text-xs text-muted-foreground">{t('editor.writesFiles', { count: fileCount })}</span>
            ) : null}
          </div>
          <dl className="grid grid-cols-[minmax(5.5rem,auto)_minmax(0,1fr)] gap-x-3 gap-y-1.5 text-[13px]">
            {lines.map((line) => (
              <div key={line.id} className="contents">
                <dt className="text-muted-foreground">{line.label}</dt>
                <dd className="min-w-0 [overflow-wrap:anywhere]">
                  {line.from !== undefined ? (
                    <>
                      <span className="text-muted-foreground line-through">{line.from}</span>
                      <span className="text-muted-foreground"> → </span>
                    </>
                  ) : null}
                  {line.to}
                </dd>
              </div>
            ))}
          </dl>
        </div>
      ) : null}
      <footer className="hairline-t flex items-center gap-2 px-4 pt-3 pb-[calc(var(--safe-bottom)+0.75rem)] sm:gap-3 sm:px-5 sm:pb-4">
        <div className="min-w-0 flex-1">
          {lines.length > 0 ? (
            <Button
              type="button"
              variant="ghost"
              className="-ml-3 max-w-full gap-1.5 px-3 max-sm:h-11"
              aria-expanded={expanded}
              aria-controls={expanded ? panelId : undefined}
              onClick={() => setOpen((v) => !v)}
            >
              <span className="size-1.5 shrink-0 rounded-full bg-primary" aria-hidden />
              <span className="truncate">{t('editor.changes', { count: lines.length })}</span>
              <ChevronUp className={cn('transition-transform', expanded && 'rotate-180')} />
            </Button>
          ) : null}
        </div>
        {dirty ? (
          <Button
            variant="ghost"
            className="max-sm:size-11 max-sm:px-0"
            disabled={saving}
            onClick={onRevertAll}
            aria-label={t('editor.revertAll')}
            title={t('editor.revertAll')}
          >
            <RotateCcw className="sm:hidden" />
            <span className="max-sm:hidden">{t('editor.revertAll')}</span>
          </Button>
        ) : null}
        <Button className="min-w-24 max-sm:h-11" onClick={onSave} disabled={!canSave}>
          {saving ? <Spinner size="sm" className="text-current" /> : null}
          {trackCount > 1 ? t('editor.saveTo', { count: trackCount }) : t('common:actions.save')}
        </Button>
      </footer>
    </div>
  )
}
