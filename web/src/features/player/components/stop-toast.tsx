import { Undo2 } from 'lucide-react'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import i18n from '@/lib/i18n'

import { STOP_TOAST_ID } from '../lib/stop-timer'
import { usePlayer } from '../store'
import { useStopTimer } from '../stop-timer'

/**
 * Says why the auto-stop timer stopped the music, until it is closed or playback resumes, with an
 * undo button that resumes playback (as in `skipped-toast.tsx`).
 */
export function announceStop(part: 'sleep' | 'idle'): void {
  const { idle } = useStopTimer.getState()
  const message =
    part === 'idle'
      ? i18n.t('player:timer.stoppedIdle', { time: i18n.t('common:duration.minutes', { minutes: idle.minutes }) })
      : i18n.t('player:timer.stoppedSleep')
  const label = i18n.t('player:timer.resume')
  toast(message, {
    id: STOP_TOAST_ID,
    duration: Infinity,
    closeButton: true,
    action: (
      <Button
        variant="ghost"
        size="icon"
        className="-my-3 -mr-2 ml-auto size-11"
        aria-label={label}
        title={label}
        // Playback starting dismisses the toast (engine/stop-timer.ts).
        onClick={() => usePlayer.getState().play()}
      >
        <Undo2 />
      </Button>
    ),
  })
}
