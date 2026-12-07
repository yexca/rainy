import { useQuery } from '@tanstack/react-query'

import { ADD_SECTION, REVIEW_PATH } from '@/layouts/nav'
import { SectionTabs } from '@/layouts/section-tabs'

import { stagingCountQuery } from '../queries'

/** Tabs of the Add section (Upload / Links / Online / Review); Review carries the number of downloads waiting. */
export function AddTabs({ className }: { className?: string }) {
  const waiting = useQuery(stagingCountQuery).data ?? 0
  return <SectionTabs section={ADD_SECTION} badges={{ [REVIEW_PATH]: waiting }} className={className} />
}
