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

export default function ServerSettingsPage() {
  const header = useSectionHeader(ADMIN_SECTION)
  const { tab: param } = useParams()
  const [searchParams] = useSearchParams()
  const { hash } = useLocation()
  const legacy = searchParams.get('tab')
  const settings = useQuery(settingsQuery)
  const loaded = !!settings.data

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
