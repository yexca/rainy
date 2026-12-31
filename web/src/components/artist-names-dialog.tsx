import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Loader2 } from 'lucide-react'
import { useId, useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { MultiValueInput } from '@/components/multi-value-input'
import { ResponsiveDialog } from '@/components/responsive-dialog'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { api } from '@/lib/api/endpoints'
import type { Artist, ArtistAliases } from '@/lib/api/types'
import { errorMessage } from '@/lib/errors'
import { LIBRARY_QUERY_ROOTS } from '@/lib/query-keys'


export type ArtistNamesTarget = Pick<Artist, 'id' | 'name'> & { names: ArtistAliases | null }

export interface ArtistNamesDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  artist: ArtistNamesTarget
  onSaved?: () => void
}

export function ArtistNamesDialog({ open, onOpenChange, artist, onSaved }: ArtistNamesDialogProps) {
  const { t } = useTranslation()
  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('library:artist.namesDialog.title', { name: artist.name })}
      description={t('library:artist.namesDialog.description', { name: artist.names?.name ?? artist.name })}
    >
      {open ? (
        <NamesForm
          artist={artist}
          onDone={() => onOpenChange(false)}
          onSaved={() => {
            onOpenChange(false)
            onSaved?.()
          }}
        />
      ) : null}
    </ResponsiveDialog>
  )
}

function NamesForm({ artist, onDone, onSaved }: { artist: ArtistNamesTarget; onDone: () => void; onSaved: () => void }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const id = useId()
  const own = artist.names?.name ?? artist.name
  const [names, setNames] = useState<string[]>(() => [...(artist.names?.aliases ?? [])])
  const [display, setDisplay] = useState(artist.names?.display ?? own)
  const options = [own, ...names].filter(
    (name, i, all) => all.findIndex((other) => other.toLowerCase() === name.toLowerCase()) === i,
  )
  const shown = options.find((name) => name.toLowerCase() === display.toLowerCase()) ?? own

  const save = useMutation({
    mutationFn: () => api.manage.setArtistAliases(artist.id, names, shown === own ? '' : shown),
    onSuccess: () => {
      toast.success(t('library:toast.namesSaved'))
      void queryClient.invalidateQueries({ predicate: (query) => LIBRARY_QUERY_ROOTS.has(String(query.queryKey[0])) })
      onSaved()
    },
    onError: (error) => toast.error(errorMessage(error, t)),
  })

  const onSubmit = (event: FormEvent) => {
    event.preventDefault()
    if (!save.isPending) save.mutate()
  }

  return (
    <form onSubmit={onSubmit} className="flex flex-col gap-5" noValidate>
      <div className="grid gap-2">
        <Label htmlFor={`${id}-names`}>{t('library:artist.namesDialog.label')}</Label>
        <MultiValueInput
          id={`${id}-names`}
          values={names}
          onChange={setNames}
          placeholder={t('library:artist.namesDialog.placeholder')}
          addPlaceholder={t('library:artist.namesDialog.add')}
          splitComma
          autoFocus
        />
      </div>
      <div className="grid gap-2">
        <Label htmlFor={`${id}-display`}>{t('library:artist.namesDialog.display')}</Label>
        <Select value={shown} onValueChange={setDisplay} disabled={options.length < 2}>
          <SelectTrigger id={`${id}-display`} className="w-full max-sm:h-11">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {options.map((name) => (
              <SelectItem key={name} value={name}>
                {name}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
      <div className="flex flex-col-reverse gap-2 pb-1 sm:flex-row sm:justify-end">
        <Button type="button" variant="outline" onClick={onDone} className="h-11 md:h-9">
          {t('common:actions.cancel')}
        </Button>
        <Button type="submit" disabled={save.isPending} className="h-11 md:h-9">
          {save.isPending ? <Loader2 className="animate-spin" aria-hidden /> : null}
          {t('common:actions.save')}
        </Button>
      </div>
    </form>
  )
}
