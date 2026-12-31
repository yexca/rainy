import { useQuery } from '@tanstack/react-query'
import { useEffect } from 'react'

import { radioAvailable } from '@/lib/radio-available'
import { programsQuery, radiosQuery } from '@/lib/radio-queries'
import { useUI } from '@/stores/ui'

export function useRadioAvailable(enabled = true): boolean {
  const radios = useQuery({ ...radiosQuery(), enabled })
  const programs = useQuery({ ...programsQuery(), enabled })
  const remembered = useUI((s) => s.radioTab)
  const setRadioTab = useUI((s) => s.setRadioTab)
  const known = enabled ? radioAvailable(radios.data, programs.data) : null

  useEffect(() => {
    if (known !== null) setRadioTab(known)
  }, [known, setRadioTab])

  return enabled && (known ?? remembered)
}
