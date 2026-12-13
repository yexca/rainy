import { useQuery } from '@tanstack/react-query'
import { useDeferredValue, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { CoverArt } from '@/components/cover-art'
import { Spinner } from '@/components/spinner'
import { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList } from '@/components/ui/command'
import { useImeValue } from '@/hooks/use-ime-value'

import { entityPickerQuery } from '../queries'

/**
 * A searchable list of artists with songs; picking one calls `onPick`. It sits in a dialog itself (a popover would fall
 * outside the phone sheet and close it).
 */
export function ArtistPicker({
  onPick,
  placeholder,
}: {
  onPick: (artist: { id: string; name: string }) => void
  placeholder: string
}) {
  const { t } = useTranslation('manage')
  const [search, setSearch] = useState('')
  const searchIme = useImeValue(search, setSearch)
  const q = useDeferredValue(search.trim())
  const artists = useQuery(entityPickerQuery('artist', q))

  return (
    <Command shouldFilter={false} className="rounded-md border">
      <CommandInput
        value={searchIme.value}
        onValueChange={(next) => searchIme.change(next)}
        {...searchIme.handlers}
        placeholder={placeholder}
        aria-label={placeholder}
        autoFocus
      />
      <CommandList className="max-h-72">
        {artists.isPending ? (
          <div className="flex justify-center py-6">
            <Spinner size="sm" />
          </div>
        ) : (
          <CommandEmpty>{t('filters.noResults')}</CommandEmpty>
        )}
        <CommandGroup>
          {(artists.data ?? []).map((artist) => (
            <CommandItem
              key={artist.id}
              value={artist.id}
              onSelect={() => onPick({ id: artist.id, name: artist.name })}
              className="min-h-11 md:min-h-9"
            >
              <CoverArt coverArt={artist.coverArt} size={28} shape="circle" flat />
              <span className="min-w-0 flex-1 truncate">{artist.name}</span>
            </CommandItem>
          ))}
        </CommandGroup>
      </CommandList>
    </Command>
  )
}
