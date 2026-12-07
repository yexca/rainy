import { useQuery } from '@tanstack/react-query'
import { useEffect } from 'react'
import { Navigate, useLocation, useParams, useSearchParams } from 'react-router'

import { ErrorState } from '@/components/error-state'
import { Page } from '@/components/page'
import { PageHeader } from '@/components/page-header'
import { PageLoader } from '@/components/spinner'
import { ADMIN_SECTION } from '@/layouts/nav'
import { SectionTabs } from '@/layouts/section-tabs'
import { useSectionHeader } from '@/layouts/use-section-header'
import { settingsQuery } from '@/lib/admin-queries'

import { ScrobblingSettings } from '../components/scrobbling-settings'
import { SettingsForm } from '../components/settings-form'
import { movedSettingsPath } from '../lib/settings-redirect'

/**
 * Admin › Settings, one page: Metadata, Streaming & downloads and Organizing files (one form with
 * a Save bar), then Scrobbling (saved per control). Each group has an id for `#metadata`,
 * `#streaming`, `#organize` and `#scrobbling` links. Settings that belong to one feature live
 * beside it instead; their old paths redirect (`movedSettingsPath`).
 */
export default function ServerSettingsPage() {
  const header = useSectionHeader(ADMIN_SECTION)
  const { tab: param } = useParams()
  const [searchParams] = useSearchParams()
  const { hash } = useLocation()
  const legacy = searchParams.get('tab')
  // Background refetches (library events invalidate `admin` queries) must not reset edits:
  // the form copies the first loaded value and only resets itself after saving.
  const settings = useQuery(settingsQuery)
  const loaded = !!settings.data

  // `#<group>` links scroll there once the groups are on the page.
  useEffect(() => {
    if (!loaded || hash.length < 2) return
    const id = requestAnimationFrame(() => document.getElementById(hash.slice(1))?.scrollIntoView({ block: 'start' }))
    return () => cancelAnimationFrame(id)
  }, [loaded, hash])

  const moved = param ?? legacy
  if (moved !== undefined && moved !== null) return <Navigate to={movedSettingsPath(moved)} replace />

  return (
    <Page centered>
      <PageHeader {...header}>
        <SectionTabs section={ADMIN_SECTION} />
      </PageHeader>

      {settings.data ? (
        <div className="grid gap-8">
          <SettingsForm initial={settings.data} />
          <ScrobblingSettings />
        </div>
      ) : settings.isError ? (
        <ErrorState error={settings.error} onRetry={() => void settings.refetch()} retrying={settings.isFetching} />
      ) : (
        <PageLoader />
      )}
    </Page>
  )
}
