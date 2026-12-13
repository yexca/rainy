import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { CornerDownRight, RotateCcw } from 'lucide-react'
import { useState, type ReactNode } from 'react'
import { Controller, useForm, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { z } from 'zod'

import { FullScanButton } from '@/components/full-scan-button'
import { OutboundNotice } from '@/components/outbound-notice'
import { Segmented } from '@/components/segmented'
import { Spinner } from '@/components/spinner'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { DEFAULT_RENAME_PATTERN, adminKeys } from '@/lib/admin-queries'
import { api } from '@/lib/api/endpoints'
import type { Settings } from '@/lib/api/types'
import { errorMessage } from '@/lib/errors'
import { queryKeys } from '@/lib/query-keys'
import { RENAME_TOKENS } from '@/lib/rename-tokens'
import { cn } from '@/lib/utils'

import { renderRenamePattern } from '../lib/rename-preview'
import { CoverFilesInput } from './cover-files-input'

const BITRATES = [96, 128, 160, 192, 256, 320] as const

/**
 * The settings this form edits. The others live beside their features and save on their own:
 * scanning on Admin › Libraries, artist splitting on Maintenance › Groups, link downloads and
 * online music in the settings sheets of Add › Links and Add › Online, scrobbling below the form.
 */
const schema = z.object({
  genreSeparators: z.string().max(16),
  ignoredArticles: z.string().max(500),
  coverArtFiles: z.string().trim().min(1, 'settings.validation.required'),
  lyricsPriority: z.enum(['lrc', 'embedded']),
  transcodeFormat: z.enum(['mp3', 'opus', 'aac']),
  transcodeBitrate: z.number().int().min(32).max(320),
  renamePattern: z.string().trim().min(1, 'settings.validation.required').regex(/\{[a-z]+(:\d+)?\}/, 'settings.validation.pattern'),
  organizeByTags: z.boolean(),
  reviewDownloads: z.boolean(),
  fixEncodingOnScan: z.boolean(),
  enableDownloads: z.boolean(),
  onlineMetadata: z.boolean(),
  onlineMetadataChinaIp: z.boolean(),
})

type FormValues = z.infer<typeof schema>
const FIELDS = Object.keys(schema.shape) as (keyof FormValues)[]

/** Fields read while scanning: songs already in the library follow a change after a full scan. */
const SCAN_FIELDS: readonly (keyof FormValues)[] = ['genreSeparators', 'ignoredArticles', 'fixEncodingOnScan']

/** The form's fields of `settings`. */
function formValues(settings: Settings): FormValues {
  return Object.fromEntries(FIELDS.map((key) => [key, settings[key]])) as FormValues
}

/**
 * Server settings: metadata, streaming and downloads, organizing files, with one Save bar.
 * Initialised once from `initial`; background refetches never overwrite edits, and only the
 * fields changed here are sent, so settings saved elsewhere meanwhile are kept.
 */
export function SettingsForm({ initial }: { initial: Settings }) {
  const { t } = useTranslation('admin')
  const queryClient = useQueryClient()
  const {
    register,
    control,
    handleSubmit,
    reset,
    setValue,
    formState: { errors, isDirty, dirtyFields },
  } = useForm<FormValues>({ resolver: zodResolver(schema), defaultValues: formValues(initial) })
  const onlineMetadata = useWatch({ control, name: 'onlineMetadata' })
  const renamePattern = useWatch({ control, name: 'renamePattern' })
  // A setting read while scanning was saved: offer the full scan that applies it.
  const [rescan, setRescan] = useState(false)

  const save = useMutation({
    mutationFn: (values: FormValues) => {
      // Send only what changed (partial update).
      const patch: Partial<Settings> = {}
      for (const key of Object.keys(dirtyFields) as (keyof FormValues)[]) {
        ;(patch as Record<string, unknown>)[key] = values[key]
      }
      return api.admin.settings.update(patch)
    },
    onSuccess: (saved) => {
      if (SCAN_FIELDS.some((key) => dirtyFields[key])) setRescan(true)
      queryClient.setQueryData(adminKeys.settings, saved)
      // The auth status says whether this user may download, which follows enableDownloads.
      if (dirtyFields.enableDownloads) void queryClient.invalidateQueries({ queryKey: queryKeys.auth })
      void queryClient.invalidateQueries({ queryKey: queryKeys.managePlacement })
      void queryClient.invalidateQueries({ queryKey: ['lyrics'] })
      reset(formValues(saved))
      toast.success(t('settings.saved'))
    },
    onError: (error) => toast.error(errorMessage(error, t)),
  })

  const err = (key: string | undefined) => (key ? t(key, { defaultValue: key }) : undefined)
  const sample = {
    title: t('settings.renameSample.title'),
    artist: t('settings.renameSample.artist'),
    albumartist: t('settings.renameSample.artist'),
    album: t('settings.renameSample.album'),
    genre: t('settings.renameSample.genre'),
    composer: t('settings.renameSample.composer'),
    track: 1,
    disc: 1,
    year: 2024,
    multiDisc: false,
  }
  const preview = renderRenamePattern(renamePattern, sample, 'flac')

  return (
    <form onSubmit={handleSubmit((v) => save.mutate(v))} className="grid gap-8" noValidate>
      <Section
        id="metadata"
        title={t('settings.sections.metadata')}
        action={rescan ? <FullScanButton onStarted={() => setRescan(false)} className="md:h-7" /> : null}
      >
        <Row id="genre-separators" label={t('settings.fields.genreSeparators')} error={err(errors.genreSeparators?.message)}>
          <Input id="genre-separators" className="font-mono sm:w-48 sm:justify-self-end" autoComplete="off" spellCheck={false} {...register('genreSeparators')} />
        </Row>
        <Row id="ignored-articles" label={t('settings.fields.ignoredArticles')} error={err(errors.ignoredArticles?.message)}>
          <Input
            id="ignored-articles"
            placeholder={t('settings.placeholders.ignoredArticles')}
            autoComplete="off"
            spellCheck={false}
            {...register('ignoredArticles')}
          />
        </Row>
        <Row id="cover-files" label={t('settings.fields.coverArtFiles')} error={err(errors.coverArtFiles?.message)}>
          <Controller
            control={control}
            name="coverArtFiles"
            render={({ field }) => <CoverFilesInput id="cover-files" value={field.value} onChange={field.onChange} invalid={!!errors.coverArtFiles} />}
          />
        </Row>
        <Row label={t('settings.fields.lyricsPriority')} hint={t('settings.hints.lyricsPriority')}>
          <Controller
            control={control}
            name="lyricsPriority"
            render={({ field }) => (
              <Segmented
                label={t('settings.fields.lyricsPriority')}
                value={field.value}
                onChange={field.onChange}
                className="sm:justify-self-end"
                options={[
                  { value: 'lrc', label: t('settings.lyricsPriority.lrc') },
                  { value: 'embedded', label: t('settings.lyricsPriority.embedded') },
                ]}
              />
            )}
          />
        </Row>
        <Row id="fix-encoding" label={t('settings.fields.fixEncodingOnScan')} hint={t('settings.hints.fixEncodingOnScan')} inline>
          <Controller
            control={control}
            name="fixEncodingOnScan"
            render={({ field }) => <Switch id="fix-encoding" checked={field.value} onCheckedChange={field.onChange} />}
          />
        </Row>
        <Row
          id="online-metadata"
          label={t('settings.fields.onlineMetadata')}
          inline
          footer={<OutboundNotice when={t('settings.outbound.onlineMetadata')} services={['netease', 'qqmusic', 'kugou', 'kuwo', 'itunes', 'musicbrainz']} />}
        >
          <Controller
            control={control}
            name="onlineMetadata"
            render={({ field }) => <Switch id="online-metadata" checked={field.value} onCheckedChange={field.onChange} />}
          />
        </Row>
        <Row id="china-ip" label={t('settings.fields.onlineMetadataChinaIp')} description={t('settings.help.onlineMetadataChinaIp')} inline>
          <Controller
            control={control}
            name="onlineMetadataChinaIp"
            render={({ field }) => <Switch id="china-ip" checked={field.value} onCheckedChange={field.onChange} disabled={!onlineMetadata} />}
          />
        </Row>
      </Section>

      <Section id="streaming" title={t('settings.sections.streaming')}>
        <Row label={t('settings.fields.transcoding')} hint={t('settings.hints.transcoding')}>
          <div className="flex gap-2 sm:justify-self-end">
            <Controller
              control={control}
              name="transcodeFormat"
              render={({ field }) => (
                <Select value={field.value} onValueChange={field.onChange}>
                  <SelectTrigger className="min-w-0 flex-1 sm:w-32 sm:flex-none" aria-label={t('settings.fields.transcodeFormat')}>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="mp3">MP3</SelectItem>
                    <SelectItem value="opus">Opus</SelectItem>
                    <SelectItem value="aac">AAC</SelectItem>
                  </SelectContent>
                </Select>
              )}
            />
            <Controller
              control={control}
              name="transcodeBitrate"
              render={({ field }) => (
                <Select value={String(field.value)} onValueChange={(v) => field.onChange(Number(v))}>
                  <SelectTrigger className="min-w-0 flex-1 sm:w-32 sm:flex-none" aria-label={t('settings.fields.transcodeBitrate')}>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {!BITRATES.includes(field.value as (typeof BITRATES)[number]) ? (
                      <SelectItem value={String(field.value)}>{field.value} kbps</SelectItem>
                    ) : null}
                    {BITRATES.map((b) => (
                      <SelectItem key={b} value={String(b)}>
                        {b} kbps
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              )}
            />
          </div>
        </Row>
        <Row id="enable-downloads" label={t('settings.fields.enableDownloads')} inline>
          <Controller
            control={control}
            name="enableDownloads"
            render={({ field }) => <Switch id="enable-downloads" checked={field.value} onCheckedChange={field.onChange} />}
          />
        </Row>
      </Section>

      <Section id="organize" title={t('settings.sections.organize')}>
        <Row id="organize-by-tags" label={t('settings.fields.organizeByTags')} hint={t('settings.hints.organizeByTags')} inline>
          <Controller
            control={control}
            name="organizeByTags"
            render={({ field }) => <Switch id="organize-by-tags" checked={field.value} onCheckedChange={field.onChange} />}
          />
        </Row>
        <Row id="review-downloads" label={t('settings.fields.reviewDownloads')} hint={t('settings.hints.reviewDownloads')} inline>
          <Controller
            control={control}
            name="reviewDownloads"
            render={({ field }) => <Switch id="review-downloads" checked={field.value} onCheckedChange={field.onChange} />}
          />
        </Row>
        <Row id="rename-pattern" label={t('settings.fields.renamePattern')} error={err(errors.renamePattern?.message)} stacked>
          <div className="grid gap-2">
            <div className="flex gap-2">
              <Input id="rename-pattern" className="font-mono" autoComplete="off" autoCapitalize="none" spellCheck={false} {...register('renamePattern')} />
              <Button
                type="button"
                variant="ghost"
                size="icon"
                className="max-md:size-11"
                aria-label={t('settings.resetPattern')}
                title={t('settings.resetPattern')}
                onClick={() => setValue('renamePattern', DEFAULT_RENAME_PATTERN, { shouldDirty: true, shouldValidate: true })}
              >
                <RotateCcw />
              </Button>
            </div>
            {preview ? (
              <p className="flex items-start gap-1.5 text-xs text-muted-foreground" aria-live="polite">
                <CornerDownRight className="mt-px size-3.5 shrink-0" strokeWidth={1.75} aria-hidden />
                <span className="sr-only">{t('settings.renamePreview')}</span>
                <span className="min-w-0 font-mono break-all text-foreground/80">{preview}</span>
              </p>
            ) : null}
            <p className="flex flex-wrap gap-1">
              {RENAME_TOKENS.map((token) => (
                <code key={token} className="rounded bg-muted px-1.5 py-0.5 text-[11px] text-muted-foreground">
                  {token}
                </code>
              ))}
            </p>
          </div>
        </Row>
      </Section>

      <div
        className={cn(
          'sticky bottom-[calc(var(--tabbar-h)+var(--miniplayer-h)+var(--safe-bottom)+1rem)] z-20 flex items-center justify-end gap-2 transition-opacity md:bottom-[calc(var(--player-clearance)+max(1rem,var(--mascot-reserve)))]',
          isDirty ? 'opacity-100' : 'pointer-events-none opacity-0',
        )}
        aria-hidden={!isDirty}
      >
        <div className="glass flex items-center gap-2 rounded-2xl border p-2 shadow-lg">
          <span className="px-2 text-sm text-muted-foreground">{t('settings.unsaved')}</span>
          <Button type="button" variant="ghost" onClick={() => reset()} disabled={save.isPending}>
            {t('settings.discard')}
          </Button>
          <Button type="submit" disabled={save.isPending}>
            {save.isPending ? <Spinner size="sm" className="text-current" /> : null}
            {t('common:actions.save')}
          </Button>
        </div>
      </div>
    </form>
  )
}

function Section({ id, title, action, children }: { id: string; title: string; action?: ReactNode; children: ReactNode }) {
  return (
    <section id={id} className="grid scroll-mt-24 gap-2">
      <div className="flex min-h-7 items-end gap-2 px-1">
        <h2 className="min-w-0 flex-1 text-xs font-medium tracking-wide text-muted-foreground uppercase">{title}</h2>
        {action}
      </div>
      <div className="divide-y rounded-xl border">{children}</div>
    </section>
  )
}

function Row({
  id,
  label,
  hint,
  description,
  error,
  inline,
  stacked,
  footer,
  children,
}: {
  /** The control's id, so the label names it. */
  id?: string
  label: string
  /** One line of explanation that is still useful, as the label's tooltip. */
  hint?: string
  /** A visible line under the label: only warnings about consequences. */
  description?: string
  error?: string
  /** Control stays on the right even on phones (switches). */
  inline?: boolean
  /** Control always below the label. */
  stacked?: boolean
  /** Full width below the label and control, such as what an outbound switch contacts. */
  footer?: ReactNode
  children: ReactNode
}) {
  return (
    <div
      className={cn(
        'grid gap-3 p-4',
        inline ? 'grid-cols-[minmax(0,1fr)_auto] items-center' : stacked ? '' : 'sm:grid-cols-[minmax(0,1fr)_minmax(0,1.1fr)] sm:items-center',
      )}
    >
      <div className="grid gap-0.5">
        <Label htmlFor={id} title={hint} className="text-sm font-medium">
          {label}
        </Label>
        {description ? <p className="text-xs text-muted-foreground">{description}</p> : null}
      </div>
      <div className="grid gap-1.5">
        {children}
        {error ? <p className="text-xs text-destructive">{error}</p> : null}
      </div>
      {footer ? <div className={cn(!stacked && 'col-span-full')}>{footer}</div> : null}
    </div>
  )
}
