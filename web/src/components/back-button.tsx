import { ChevronLeft } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'

import { Button } from '@/components/ui/button'
import { useIsMobile } from '@/hooks/use-media-query'
import { cn } from '@/lib/utils'
import type { BackTarget } from '@/stores/ui'

/**
 * Back button of a page's top bar, or of the app header on phones (`useUI.headerTitle.back`):
 * history back, or the page `target.to` names; without history to go back through, `target.fallback`
 * (Home by default).
 */
export function BackButton({ target, className }: { target: BackTarget; className?: string }) {
  const { t } = useTranslation()
  const isMobile = useIsMobile()
  const navigate = useNavigate()

  const goBack = () => {
    if (target.to) {
      navigate(target.to)
      return
    }
    const idx = (window.history.state as { idx?: number } | null)?.idx ?? 0
    if (idx > 0) navigate(-1)
    else navigate(target.fallback ?? '/')
  }

  return (
    <Button
      variant="ghost"
      size="icon"
      onClick={goBack}
      aria-label={t('common:actions.back')}
      className={cn(
        '-ml-2 size-11 shrink-0 text-primary hover:bg-transparent hover:text-primary/80 md:-ml-1 md:size-8 md:text-foreground md:hover:bg-accent',
        className,
      )}
    >
      <ChevronLeft className="size-7 md:size-5" strokeWidth={isMobile ? 2 : 1.75} />
    </Button>
  )
}
