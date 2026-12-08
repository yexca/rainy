import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'

import { MultiValueInput } from '@/components/multi-value-input'
import { api } from '@/lib/api/endpoints'
import { queryKeys } from '@/lib/query-keys'

import { MULTI_SEPARATOR, splitMulti } from '../lib/tag-fields'

export interface GenreInputProps {
  id?: string
  /** `"Rock; Pop"` */
  value: string
  onChange: (value: string) => void
  placeholder?: string
  disabled?: boolean
}

/** Multi-value genre editor with suggestions from the library's genres. */
export function GenreInput({ id, value, onChange, placeholder, disabled }: GenreInputProps) {
  const { t } = useTranslation('manage')
  const genres = useQuery({
    queryKey: queryKeys.genres,
    queryFn: ({ signal }) => api.genres({ signal }),
    staleTime: 5 * 60_000,
  })

  return (
    <MultiValueInput
      id={id}
      values={splitMulti(value)}
      onChange={(values) => onChange(values.join(MULTI_SEPARATOR))}
      placeholder={placeholder}
      addPlaceholder={t('editor.addGenre')}
      suggestions={(genres.data ?? []).map((g) => g.name)}
      splitComma
      disabled={disabled}
    />
  )
}
