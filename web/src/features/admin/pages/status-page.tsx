import { Page } from '@/components/page'
import { PageHeader } from '@/components/page-header'
import { ADMIN_SECTION } from '@/layouts/nav'
import { SectionTabs } from '@/layouts/section-tabs'
import { useSectionHeader } from '@/layouts/use-section-header'

import { SystemInfo } from '../components/system-info'

/** Admin › Status (`/admin/status`): versions, ffmpeg, data sizes and the cover cache. */
export default function StatusPage() {
  const header = useSectionHeader(ADMIN_SECTION)
  return (
    <Page centered>
      <PageHeader {...header}>
        <SectionTabs section={ADMIN_SECTION} />
      </PageHeader>
      <SystemInfo />
    </Page>
  )
}
