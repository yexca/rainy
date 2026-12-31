import { X } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { formatNumber } from '@/lib/format'
import { cn } from '@/lib/utils'

export interface SelectionBarProps {
  count: number
  onClear: () => void
  leading?: ReactNode
  extra?: ReactNode
  wrap?: boolean
  children: ReactNode
  className?: string
}

export function SelectionBar({ count, onClear, leading, extra, wrap, children, className }: SelectionBarProps) {
  const { t } = useTranslation('manage')
  return (
    <div
      role="toolbar"
      aria-label={t('selection.toolbar')}
      className={cn('flex min-h-12 items-center gap-2', wrap && 'flex-wrap gap-y-1 py-1.5', className)}
    >
      {leading}
      <Button
        variant="ghost"
        size="icon"
        className="size-8 shrink-0 text-muted-foreground max-sm:size-10"
        onClick={onClear}
        aria-label={t('selection.clear')}
        title={t('selection.clear')}
      >
        <X />
      </Button>
      <p className={cn('tnum flex flex-1 items-center text-sm', wrap ? 'min-w-fit' : 'min-w-0 truncate')}>
        <span className="font-medium">{t('selection.count', { count, formatted: formatNumber(count) })}</span>
        {extra}
      </p>
      <div className="ml-auto flex shrink-0 items-center gap-1">{children}</div>
    </div>
  )
}
