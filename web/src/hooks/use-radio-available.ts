import { useQuery } from '@tanstack/react-query'

import { programsQuery, radiosQuery } from '@/lib/radio-queries'

/**
 * Whether Radio has anything to show: a station or a program show. `false` while loading or
 * when `enabled` is off, so callers fall back to the layout without Radio.
 */
export function useRadioAvailable(enabled = true): boolean {
  const radios = useQuery({ ...radiosQuery(), enabled })
  const programs = useQuery({ ...programsQuery(), enabled })
  return enabled && ((radios.data?.length ?? 0) > 0 || (programs.data?.length ?? 0) > 0)
}
