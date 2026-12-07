import { ScanSearch } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Spinner } from '@/components/spinner'
import { Button } from '@/components/ui/button'
import { useStartScan } from '@/hooks/use-start-scan'
import { cn } from '@/lib/utils'

/**
 * "Full scan" of every library, offered after saving a setting that changes how tags are read, so
 * it reaches the songs already in the library (administrators). `onStarted` hides it again.
 */
export function FullScanButton({ onStarted, className }: { onStarted?: () => void; className?: string }) {
  const { t } = useTranslation('admin')
  const start = useStartScan()
  return (
    <Button
      type="button"
      variant="outline"
      size="sm"
      className={cn('max-md:h-11', className)}
      title={t('scan.fullScanHint')}
      disabled={start.isPending}
      onClick={() => start.mutate({ full: true }, { onSuccess: onStarted })}
    >
      {start.isPending ? <Spinner size="sm" className="text-current" /> : <ScanSearch />}
      {t('scan.fullScan')}
    </Button>
  )
}
