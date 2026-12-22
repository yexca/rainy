import { X } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'

export interface HeaderFrameProps {
  /** The cover and what sits on it; an empty tile when left out. */
  cover?: ReactNode
  title: string
  /** Lines below the title. */
  children?: ReactNode
  onClose: () => void
}

/** Layout of the editor's header, shared with the host, which shows it while the editor loads. */
export function HeaderFrame({ cover, title, children, onClose }: HeaderFrameProps) {
  const { t } = useTranslation()
  return (
    <header className="flex items-start gap-4 px-4 pt-4 pb-4 sm:px-5 sm:pt-5">
      <div className="relative shrink-0">{cover ?? <div className="size-20 rounded-lg bg-muted sm:size-22" />}</div>
      <div className="grid min-w-0 flex-1 gap-1 self-center">
        <h2 id="tag-editor-title" className="text-[17px] leading-snug font-semibold tracking-tight [overflow-wrap:anywhere] sm:text-lg">
          {title}
        </h2>
        {children}
      </div>
      <Button variant="ghost" size="icon" onClick={onClose} aria-label={t('actions.close')} className="-mt-1 -mr-2 max-sm:size-11">
        <X className="size-5" />
      </Button>
    </header>
  )
}
