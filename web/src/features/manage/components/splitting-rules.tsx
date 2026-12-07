import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { CornerDownRight } from 'lucide-react'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { FullScanButton } from '@/components/full-scan-button'
import { Spinner } from '@/components/spinner'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'
import { useAuth } from '@/hooks/use-auth'
import { adminKeys, settingsQuery } from '@/lib/admin-queries'
import { api } from '@/lib/api/endpoints'
import type { Settings } from '@/lib/api/types'
import { errorMessage } from '@/lib/errors'

import { splitArtists, splitSample } from '../lib/artist-split'

type Rules = Pick<Settings, 'artistSeparators' | 'artistSplitExceptions'>

/**
 * Maintenance › Groups, administrators: how one artist tag splits into several artists — the
 * separators and the names they never split (groups often need one), with a live preview on a
 * synthetic tag. Only these two settings are sent, with their own Save, so other settings edited
 * elsewhere are never overwritten; once saved, a full scan applies them to the library.
 */
export function SplittingRules() {
  const { isAdmin } = useAuth()
  const settings = useQuery({ ...settingsQuery, enabled: isAdmin })
  if (!isAdmin || !settings.data) return null
  return <RulesForm initial={settings.data} />
}

/** Copies the first loaded values; background refetches of the settings never reset edits. */
function RulesForm({ initial }: { initial: Rules }) {
  const { t } = useTranslation('manage')
  const queryClient = useQueryClient()
  const [saved, setSaved] = useState<Rules>({ artistSeparators: initial.artistSeparators, artistSplitExceptions: initial.artistSplitExceptions })
  const [separators, setSeparators] = useState(saved.artistSeparators)
  const [keptWhole, setKeptWhole] = useState(saved.artistSplitExceptions)
  // Saved rules reach songs already in the library with a full scan.
  const [rescan, setRescan] = useState(false)
  const dirty = separators !== saved.artistSeparators || keptWhole !== saved.artistSplitExceptions
  const sample = splitSample(separators, keptWhole)
  const parts = splitArtists(sample, separators, keptWhole)

  const save = useMutation({
    mutationFn: () => {
      const patch: Partial<Rules> = {}
      if (separators !== saved.artistSeparators) patch.artistSeparators = separators
      if (keptWhole !== saved.artistSplitExceptions) patch.artistSplitExceptions = keptWhole
      return api.admin.settings.update(patch)
    },
    onSuccess: (next) => {
      queryClient.setQueryData(adminKeys.settings, next)
      // The server normalizes both (spaces, duplicate names); show what it kept.
      setSaved({ artistSeparators: next.artistSeparators, artistSplitExceptions: next.artistSplitExceptions })
      setSeparators(next.artistSeparators)
      setKeptWhole(next.artistSplitExceptions)
      setRescan(true)
      toast.success(t('groups.rules.saved'))
    },
    onError: (error) => toast.error(errorMessage(error, t)),
  })

  const submit = (event: FormEvent) => {
    event.preventDefault()
    if (dirty && !save.isPending) save.mutate()
  }

  return (
    <section className="mt-10 grid gap-3" aria-labelledby="splitting-rules-heading">
      <h2 id="splitting-rules-heading" className="text-base font-semibold">
        {t('groups.rules.title')}
      </h2>
      <form onSubmit={submit} className="divide-y rounded-xl border" noValidate>
        <div className="grid gap-3 p-4 sm:grid-cols-[minmax(0,1fr)_minmax(0,1.1fr)] sm:items-center">
          <Label htmlFor="artist-separators" title={t('groups.rules.separatorsHint')} className="text-sm font-medium">
            {t('groups.rules.separators')}
          </Label>
          <Input
            id="artist-separators"
            value={separators}
            onChange={(event) => setSeparators(event.target.value)}
            placeholder={t('groups.rules.separatorsPlaceholder')}
            maxLength={64}
            className="font-mono sm:w-48 sm:justify-self-end"
            autoComplete="off"
            spellCheck={false}
          />
        </div>
        <div className="grid gap-3 p-4">
          <Label htmlFor="kept-whole" className="text-sm font-medium">
            {t('groups.rules.keptWhole')}
          </Label>
          <Textarea
            id="kept-whole"
            value={keptWhole}
            onChange={(event) => setKeptWhole(event.target.value)}
            placeholder={t('groups.rules.keptWholePlaceholder')}
            maxLength={4000}
            rows={4}
            className="max-h-60"
            autoComplete="off"
            spellCheck={false}
          />
        </div>
        <div className="grid gap-1.5 p-4 text-sm" aria-live="polite">
          <p className="break-words text-muted-foreground">
            <span className="sr-only">{t('groups.rules.preview')} </span>
            {sample}
          </p>
          <div className="flex items-start gap-1.5">
            <CornerDownRight className="mt-1 size-3.5 shrink-0 text-muted-foreground" strokeWidth={1.75} aria-hidden />
            <ul className="flex min-w-0 flex-wrap gap-1" aria-label={t('groups.rules.previewResult', { count: parts.length })}>
              {parts.map((name) => (
                <li key={name} className="rounded-md bg-muted px-1.5 py-0.5 text-xs font-medium break-words">
                  {name}
                </li>
              ))}
            </ul>
          </div>
        </div>
        <div className="flex flex-wrap items-center justify-end gap-2 p-3">
          {rescan && !dirty ? <FullScanButton className="mr-auto" onStarted={() => setRescan(false)} /> : null}
          {dirty ? (
            <Button
              type="button"
              variant="ghost"
              className="max-md:h-11"
              disabled={save.isPending}
              onClick={() => {
                setSeparators(saved.artistSeparators)
                setKeptWhole(saved.artistSplitExceptions)
              }}
            >
              {t('groups.rules.discard')}
            </Button>
          ) : null}
          <Button type="submit" className="max-md:h-11" disabled={!dirty || save.isPending}>
            {save.isPending ? <Spinner size="sm" className="text-current" /> : null}
            {t('common:actions.save')}
          </Button>
        </div>
      </form>
    </section>
  )
}
