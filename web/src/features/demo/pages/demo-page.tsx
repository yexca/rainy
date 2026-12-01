import { ShieldCheck, Smartphone } from 'lucide-react'
import { Trans, useTranslation } from 'react-i18next'

import { ErrorState } from '@/components/error-state'
import { Page } from '@/components/page'
import { PageHeader } from '@/components/page-header'
import { Spinner } from '@/components/spinner'

import { CreditsList } from '../components/credits-list'
import { DemoNotice, NoticePoint } from '../components/demo-notice'
import { useDemoInfo } from '../use-demo-info'

/** `/demo` (demo servers only): the welcome notice again, how to try a Subsonic app, and the music credits. */
export default function DemoPage() {
  const { t } = useTranslation('demo')
  const info = useDemoInfo()
  return (
    <Page centered>
      <PageHeader title={t('page.title')} back />
      <div className="grid max-w-2xl gap-10 pb-4">
        <DemoNotice contact={info.data?.contact ?? ''}>
          <NoticePoint icon={Smartphone} title={t('page.subsonicTitle')}>
            <Trans t={t} i18nKey="page.subsonic" components={{ code: <code className="rounded bg-muted px-1 py-0.5 font-mono text-[0.9em] text-foreground" /> }} />
          </NoticePoint>
          <NoticePoint icon={ShieldCheck} title={t('page.privacyTitle')}>
            {t('page.privacy')}
          </NoticePoint>
        </DemoNotice>
        <section aria-labelledby="demo-credits">
          <h2 id="demo-credits" className="border-b pb-2.5 text-base font-semibold">
            {t('credits.title')}
          </h2>
          {info.data ? (
            <CreditsList credits={info.data.credits} className="pt-4" />
          ) : info.isError ? (
            <ErrorState error={info.error} title={t('credits.error')} onRetry={() => void info.refetch()} size="compact" />
          ) : (
            <div className="grid place-items-center py-10">
              <Spinner />
            </div>
          )}
        </section>
      </div>
    </Page>
  )
}
