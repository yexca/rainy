import { Undo2 } from 'lucide-react'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import i18n from '@/lib/i18n'

const TOAST_ID = 'queue-skipped'

/** Says how many songs a queue action left out, with an undo button that puts them back. */
export function toastSkipped(message: string, undo: () => void): void {
  const label = i18n.t('player:skipped.undo')
  toast(message, {
    id: TOAST_ID,
    action: (
      <Button
        variant="ghost"
        size="icon"
        className="-my-3 -mr-2 ml-auto size-11"
        aria-label={label}
        title={label}
        onClick={() => {
          undo()
          toast.dismiss(TOAST_ID)
        }}
      >
        <Undo2 />
      </Button>
    ),
  })
}
