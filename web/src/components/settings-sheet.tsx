import { Settings, X } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Drawer, DrawerClose, DrawerContent, DrawerDescription, DrawerHeader, DrawerTitle } from '@/components/ui/drawer'
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { useIsMobile } from '@/hooks/use-media-query'

/** The gear that opens a page's `SettingsSheet`, for `PageHeader`'s `navActions`. */
export function SettingsSheetButton({ label, onClick }: { label: string; onClick: () => void }) {
  return (
    <Button variant="ghost" size="icon" className="size-11 text-muted-foreground hover:text-foreground md:size-9" onClick={onClick} aria-label={label} title={label}>
      <Settings className="size-5 md:size-[18px]" />
    </Button>
  )
}

export interface SettingsSheetProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  title: ReactNode
  description?: ReactNode
  children: ReactNode
}

/**
 * The settings of a feature, opened beside the page that uses them (the gear in a page header):
 * a right-side sheet on tablets and desktop, a full-height drawer on phones. Dialogs opened from
 * inside it pass `dialogOnly` to `ResponsiveDialog`, so a phone never stacks two drawers.
 */
export function SettingsSheet({ open, onOpenChange, title, description, children }: SettingsSheetProps) {
  const { t } = useTranslation()
  const isMobile = useIsMobile()
  const describedBy = description ? {} : { 'aria-describedby': undefined }

  if (isMobile) {
    return (
      <Drawer open={open} onOpenChange={onOpenChange} handleOnly repositionInputs={false}>
        <DrawerContent
          {...describedBy}
          className="h-[calc(100dvh-var(--safe-top)-0.5rem)] data-[vaul-drawer-direction=bottom]:mt-0 data-[vaul-drawer-direction=bottom]:max-h-none data-[vaul-drawer-direction=bottom]:rounded-t-2xl [&>div:first-child]:mt-2 [&>div:first-child]:h-1.5 [&>div:first-child]:w-10"
        >
          <DrawerHeader className="flex-row items-start gap-3 text-left">
            <div className="grid min-w-0 flex-1 gap-1 text-left">
              <DrawerTitle className="text-[17px]">{title}</DrawerTitle>
              {description ? <DrawerDescription>{description}</DrawerDescription> : null}
            </div>
            <DrawerClose asChild>
              <Button variant="ghost" size="icon" className="-mt-1.5 -mr-2 size-11 shrink-0" aria-label={t('actions.close')}>
                <X className="size-5" />
              </Button>
            </DrawerClose>
          </DrawerHeader>
          <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain px-4 pb-[calc(var(--safe-bottom)+1.5rem)]">{children}</div>
        </DrawerContent>
      </Drawer>
    )
  }

  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent {...describedBy} side="right" className="w-full gap-0 sm:max-w-[560px]">
        <SheetHeader className="hairline-b px-6 pt-5 pr-12 pb-4">
          <SheetTitle className="text-lg">{title}</SheetTitle>
          {description ? <SheetDescription>{description}</SheetDescription> : null}
        </SheetHeader>
        <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain px-6 pt-5 pb-8">{children}</div>
      </SheetContent>
    </Sheet>
  )
}
