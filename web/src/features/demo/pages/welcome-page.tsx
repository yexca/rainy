import { ScrollText } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useLocation, useNavigate } from 'react-router'

import { AuthCard } from '@/components/auth-card'
import { ErrorState } from '@/components/error-state'
import { ResponsiveDialog } from '@/components/responsive-dialog'
import { Spinner } from '@/components/spinner'
import { Button } from '@/components/ui/button'
import { acceptDemoNotice } from '@/lib/demo'
import { redirectTarget } from '@/lib/navigation'

import { CreditsList } from '../components/credits-list'
import { DemoNotice } from '../components/demo-notice'
import { useDemoInfo } from '../use-demo-info'

/**
 * `/welcome` (demo servers only): the notice a visitor reads before the library opens. Entering
 * remembers it in this browser and goes on to the page the visitor first asked for.
 */
export default function WelcomePage() {
  const { t } = useTranslation('demo')
  const navigate = useNavigate()
  const location = useLocation()
  const info = useDemoInfo()
  const [creditsOpen, setCreditsOpen] = useState(false)

  const enter = () => {
    acceptDemoNotice()
    void navigate(redirectTarget(location.state), { replace: true })
  }

  return (
    <AuthCard title={t('welcome.title')} subtitle={t('welcome.subtitle')} className="max-w-[440px]">
      <DemoNotice contact={info.data?.contact ?? ''} />
      <div className="mt-7 grid gap-2">
        <Button size="lg" className="h-11 w-full rounded-xl text-[15px]" onClick={enter}>
          {t('welcome.enter')}
        </Button>
        <Button variant="ghost" size="lg" className="h-11 w-full rounded-xl text-[15px]" onClick={() => setCreditsOpen(true)}>
          <ScrollText aria-hidden />
          {t('welcome.credits')}
        </Button>
      </div>
      <ResponsiveDialog open={creditsOpen} onOpenChange={setCreditsOpen} title={t('credits.title')} size="lg">
        {info.data ? (
          <CreditsList credits={info.data.credits} className="pb-4" />
        ) : info.isError ? (
          <ErrorState error={info.error} title={t('credits.error')} onRetry={() => void info.refetch()} size="compact" />
        ) : (
          <div className="grid place-items-center py-10">
            <Spinner />
          </div>
        )}
      </ResponsiveDialog>
    </AuthCard>
  )
}
