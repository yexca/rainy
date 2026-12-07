import { useTranslation } from 'react-i18next'

import { Page } from '@/components/page'
import { PageHeader } from '@/components/page-header'
import { SettingsSheet, SettingsSheetButton } from '@/components/settings-sheet'
import { useAuth } from '@/hooks/use-auth'
import { ADD_SECTION } from '@/layouts/nav'
import { useSectionHeader } from '@/layouts/use-section-header'

import { AddBar } from '../components/add-bar'
import { AddTabs } from '../components/add-tabs'
import { LinkDownload } from '../components/link-download'
import { YtdlpSettings } from '../components/ytdlp-settings'
import { useDestinationTarget } from '../lib/destination'
import { useSettingsSheet } from '../lib/settings-sheet'

/**
 * Add › Links: download the audio of YouTube, bilibili and SoundCloud links with yt-dlp into the
 * destination shared with Upload and Online. Jobs run on the server. Administrators set yt-dlp up
 * in the page's settings sheet (the gear, `?settings=1`).
 */
export default function LinksPage() {
  const { t } = useTranslation('manage')
  const { isAdmin } = useAuth()
  const header = useSectionHeader(ADD_SECTION)
  const target = useDestinationTarget()
  const [settingsOpen, setSettingsOpen] = useSettingsSheet(isAdmin)

  return (
    <Page centered>
      <PageHeader
        {...header}
        navActions={isAdmin ? <SettingsSheetButton label={t('ytdlp.settingsTitle')} onClick={() => setSettingsOpen(true)} /> : null}
      >
        <AddTabs />
      </PageHeader>

      <div className="grid gap-6">
        <AddBar review />
        <LinkDownload
          libraryId={target.libraryId}
          dir={target.dir}
          invalidDir={target.invalidDir}
          review={target.review}
          onOpenSettings={isAdmin ? () => setSettingsOpen(true) : undefined}
        />
      </div>

      {isAdmin ? (
        <SettingsSheet open={settingsOpen} onOpenChange={setSettingsOpen} title={t('ytdlp.settingsTitle')}>
          <YtdlpSettings />
        </SettingsSheet>
      ) : null}
    </Page>
  )
}
