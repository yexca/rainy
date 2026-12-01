import { ArrowRightLeft, Clock, Eraser, Info, Pause, Play, TriangleAlert } from 'lucide-react'
import { useDeferredValue, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { usePlayback, usePlayer } from '@/features/player/store'
import type { TrackTags } from '@/lib/api/types'
import { analyzeBilingual, toPairedLrc } from '@/lib/lyrics/bilingual'
import { cn } from '@/lib/utils'

import { formatLrcTimestamp, highlightLine, isSyncedLrc, stampLine } from '../lib/lrc'
import { lyricsResolution, transferLyrics } from '../lib/lyrics-draft'
import { BilingualBanner } from './bilingual-banner'
import type { LyricsDraft, LyricsTarget } from './types'

export interface LyricsTabProps {
  item: TrackTags
  draft: LyricsDraft
  onDraftChange: (draft: LyricsDraft) => void
  disabled?: boolean
}

/** Shared box metrics of the textarea and its highlight layer (must match exactly). */
const BOX = 'px-3 py-2.5 font-mono text-[13px] leading-6 whitespace-pre-wrap break-words [overflow-wrap:anywhere] [tab-size:4]'

export function LyricsTab({ item, draft, onDraftChange, disabled }: LyricsTabProps) {
  const { t } = useTranslation('manage')
  const textareaRef = useRef<HTMLTextAreaElement>(null)
  const layerRef = useRef<HTMLDivElement>(null)

  const activeText = draft[draft.active]
  const setActiveText = (text: string) => onDraftChange({ ...draft, [draft.active]: text })
  const res = useMemo(() => lyricsResolution(item, draft), [item, draft])

  const synced = isSyncedLrc(activeText)
  // Analyse the text as the user types or pastes it; suggest a split, never apply one silently.
  const deferredText = useDeferredValue(activeText)
  const bilingual = useMemo(() => analyzeBilingual(deferredText), [deferredText])
  const [dismissedFor, setDismissedFor] = useState<Record<LyricsTarget, boolean>>({ embedded: false, lrc: false })

  const switchSource = (next: LyricsTarget) => {
    if (next === draft.active) return
    onDraftChange({ ...draft, active: next })
  }

  const splitBilingual = () => {
    const analysis = analyzeBilingual(activeText)
    if (analysis.timed === 0) return
    setActiveText(toPairedLrc(activeText, analysis))
    toast.success(t('lyrics.bilingualDone', { count: analysis.timed }))
  }

  const transfer = () => {
    if (!activeText.trim()) return
    const keepSource = draft.active === 'lrc' && item.lrcShared
    onDraftChange(transferLyrics(draft, draft.active, keepSource))
  }

  const stamp = (seconds: number) => {
    const el = textareaRef.current
    const caret = el ? el.selectionStart : activeText.length
    const result = stampLine(activeText, caret, seconds)
    setActiveText(result.text)
    requestAnimationFrame(() => {
      if (!el) return
      el.focus()
      el.setSelectionRange(result.caret, result.caret)
      // keep the caret line visible
      const line = result.text.slice(0, result.caret).split('\n').length
      const lineHeight = 24
      if (line * lineHeight > el.scrollTop + el.clientHeight - lineHeight) el.scrollTop = line * lineHeight - el.clientHeight / 2
    })
  }

  const transferLabel =
    draft.active === 'lrc'
      ? item.lrcShared
        ? t('lyrics.copyToEmbedded')
        : t('lyrics.moveToEmbedded')
      : t('lyrics.moveToLrc')

  const showSharedNote = item.lrcShared && draft.active === 'lrc' && !res.shadowed

  return (
    <div className="grid gap-4 pb-2">
      <div className="flex flex-wrap items-center gap-2 sm:gap-3">
        <ToggleGroup
          type="single"
          variant="outline"
          size="sm"
          value={draft.active}
          onValueChange={(v) => v && switchSource(v as LyricsTarget)}
          disabled={disabled}
          aria-label={t('lyrics.source')}
        >
          <ToggleGroupItem value="embedded" title={t('lyrics.embeddedHint')} className="gap-1.5">
            {res.hasEmbedded ? (
              <span
                className={cn('size-1.5 rounded-full', res.effective === 'embedded' ? 'bg-primary' : 'bg-muted-foreground/50')}
                aria-hidden
              />
            ) : null}
            <span>{t('lyrics.embedded')}</span>
            {res.bothExist && res.effective === 'embedded' ? (
              <span className="rounded bg-primary/15 px-1 text-[10px] font-medium text-primary">{t('lyrics.activeBadge')}</span>
            ) : null}
          </ToggleGroupItem>
          <ToggleGroupItem value="lrc" title={t('lyrics.lrcHint')} className="gap-1.5">
            {res.hasLrc ? (
              <span
                className={cn('size-1.5 rounded-full', res.effective === 'lrc' ? 'bg-primary' : 'bg-muted-foreground/50')}
                aria-hidden
              />
            ) : null}
            <span>{t('lyrics.lrcFile')}</span>
            {res.bothExist && res.effective === 'lrc' ? (
              <span className="rounded bg-primary/15 px-1 text-[10px] font-medium text-primary">{t('lyrics.activeBadge')}</span>
            ) : null}
          </ToggleGroupItem>
        </ToggleGroup>

        {activeText.trim() ? (
          <Badge variant={synced ? 'default' : 'secondary'}>{synced ? t('lyrics.synced') : t('lyrics.plain')}</Badge>
        ) : null}
        {bilingual.paired > 0 ? (
          <Badge variant="secondary" title={t('lyrics.bilingualPairedHint')}>
            {t('lyrics.bilingual')}
          </Badge>
        ) : null}

        <div className="ml-auto flex items-center gap-1">
          {activeText.trim() ? (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="text-muted-foreground"
              disabled={disabled}
              onClick={transfer}
            >
              <ArrowRightLeft />
              {transferLabel}
            </Button>
          ) : null}
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="text-muted-foreground"
            disabled={disabled || !activeText}
            onClick={() => setActiveText('')}
          >
            <Eraser />
            {t('lyrics.clear')}
          </Button>
        </div>
      </div>

      {res.bothExist ? (
        res.shadowed ? (
          <div role="status" className="rounded-lg border border-amber-500/30 bg-amber-500/5 p-3 text-sm">
            <div className="flex gap-2.5">
              <TriangleAlert className="mt-0.5 size-4 shrink-0 text-amber-600 dark:text-amber-400" strokeWidth={1.75} aria-hidden />
              <div className="min-w-0 flex-1 space-y-1">
                <p className="font-medium">
                  {res.effective === 'lrc'
                    ? t('lyrics.shadowedByLrc', { file: res.lrcFile })
                    : t('lyrics.shadowedByEmbedded', { file: res.audioFile, lrcFile: res.lrcFile })}
                </p>
                {res.effective === 'lrc' && item.lrcShared ? (
                  <p className="text-xs text-muted-foreground">{t('lyrics.sharedLrcHint', { file: res.lrcFile })}</p>
                ) : null}
              </div>
            </div>
            <div className="mt-2.5 flex flex-wrap justify-end gap-2">
              <Button
                type="button"
                variant="outline"
                size="sm"
                disabled={disabled}
                onClick={() => switchSource(res.effective!)}
              >
                {res.effective === 'lrc' ? t('lyrics.switchToLrc') : t('lyrics.switchToEmbedded')}
              </Button>
              {res.effective === 'lrc' && !item.lrcShared ? (
                <Button
                  type="button"
                  variant="secondary"
                  size="sm"
                  disabled={disabled}
                  onClick={() => onDraftChange({ ...draft, lrc: '' })}
                >
                  {t('lyrics.removeLrc')}
                </Button>
              ) : null}
              {res.effective === 'embedded' ? (
                <Button
                  type="button"
                  variant="secondary"
                  size="sm"
                  disabled={disabled}
                  onClick={() => onDraftChange({ ...draft, embedded: '' })}
                >
                  {t('lyrics.clearEmbedded')}
                </Button>
              ) : null}
            </div>
          </div>
        ) : (
          <div role="status" className="flex flex-wrap items-center justify-between gap-2 rounded-lg border bg-muted/40 px-3 py-2 text-xs text-muted-foreground">
            <span className="flex min-w-0 items-center gap-2">
              <Info className="size-3.5 shrink-0" aria-hidden />
              <span className="break-words">
                {res.effective === 'lrc'
                  ? t('lyrics.activeLrcBoth', { file: res.lrcFile })
                  : t('lyrics.activeEmbeddedBoth', { file: res.audioFile, lrcFile: res.lrcFile })}
              </span>
            </span>
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="h-7 px-2 text-xs"
              disabled={disabled}
              onClick={() => switchSource(draft.active === 'lrc' ? 'embedded' : 'lrc')}
            >
              {draft.active === 'lrc' ? t('lyrics.switchToEmbedded') : t('lyrics.switchToLrc')}
            </Button>
          </div>
        )
      ) : null}

      {showSharedNote ? (
        <div role="status" className="flex items-center gap-2 rounded-lg border bg-muted/40 px-3 py-2 text-xs text-muted-foreground">
          <Info className="size-3.5 shrink-0" aria-hidden />
          <span className="break-words">{t('lyrics.sharedLrcHint', { file: res.lrcFile })}</span>
        </div>
      ) : null}

      {bilingual.detected && !dismissedFor[draft.active] ? (
        <BilingualBanner
          analysis={bilingual}
          onSplit={splitBilingual}
          onDismiss={() => setDismissedFor((cur) => ({ ...cur, [draft.active]: true }))}
          disabled={disabled}
        />
      ) : null}

      <PlaybackStrip item={item} onStamp={stamp} disabled={disabled} />

      <div className="relative overflow-hidden rounded-md border border-input shadow-xs focus-within:border-ring focus-within:ring-[3px] focus-within:ring-ring/50 dark:bg-input/30">
        <div ref={layerRef} aria-hidden className={cn(BOX, 'pointer-events-none absolute inset-0 overflow-hidden text-foreground')}>
          {activeText.split('\n').map((line, i) => (
            <div key={i} className="min-h-6">
              {highlightLine(line).map((seg, j) => (
                <span
                  key={j}
                  className={cn(
                    seg.kind === 'time' && 'font-medium text-primary',
                    seg.kind === 'meta' && 'text-muted-foreground italic',
                  )}
                >
                  {seg.text}
                </span>
              ))}
            </div>
          ))}
        </div>
        <textarea
          ref={textareaRef}
          value={activeText}
          disabled={disabled}
          spellCheck={false}
          placeholder={t('lyrics.placeholder')}
          aria-label={t('lyrics.label')}
          onChange={(e) => setActiveText(e.target.value)}
          onScroll={(e) => {
            if (layerRef.current) layerRef.current.scrollTop = e.currentTarget.scrollTop
          }}
          className={cn(
            BOX,
            'scrollbar-none relative block h-[min(50dvh,26rem)] w-full resize-none bg-transparent text-transparent caret-foreground outline-none selection:bg-primary/25 selection:text-transparent placeholder:text-muted-foreground',
          )}
        />
      </div>
    </div>
  )
}

interface PlaybackStripProps {
  item: TrackTags
  onStamp: (seconds: number) => void
  disabled?: boolean
}

/** Mini transport for syncing: play this track, see the position, stamp the current line. */
function PlaybackStrip({ item, onStamp, disabled }: PlaybackStripProps) {
  const { t } = useTranslation('manage')
  // A song of the file (segment entry) times from its own start: only the whole track stamps.
  const isCurrent = usePlayer((s) => s.index >= 0 && s.queue[s.index]?.id === item.track.id && !s.queue[s.index]?.segment)
  const isPlaying = usePlayer((s) => s.isPlaying)
  const togglePlay = usePlayer((s) => s.togglePlay)
  const playTracks = usePlayer((s) => s.playTracks)
  const currentTime = usePlayback((s) => (isCurrent ? s.currentTime : 0))

  return (
    <div className="flex items-center gap-2 rounded-lg bg-muted/60 p-1.5 pl-2">
      <Button
        type="button"
        variant="ghost"
        size="icon-sm"
        aria-label={isCurrent && isPlaying ? t('common:actions.pause') : t('common:actions.play')}
        onClick={() => (isCurrent ? togglePlay() : playTracks([item.track], 0))}
      >
        {isCurrent && isPlaying ? <Pause fill="currentColor" /> : <Play fill="currentColor" />}
      </Button>
      <span className="tnum min-w-12 text-sm text-muted-foreground">
        {isCurrent ? formatLrcTimestamp(currentTime).slice(1, -1) : t('lyrics.notPlaying')}
      </span>
      <Button
        type="button"
        size="sm"
        variant="secondary"
        className="ml-auto"
        disabled={disabled || !isCurrent}
        title={isCurrent ? t('lyrics.stampHint') : t('lyrics.playToStamp')}
        onMouseDown={(e) => e.preventDefault() /* keep the textarea caret */}
        onClick={() => onStamp(usePlayback.getState().currentTime)}
      >
        <Clock />
        {t('lyrics.stamp')}
      </Button>
    </div>
  )
}
