import { MessageSquareQuote, PictureInPicture, Settings2, Timer } from 'lucide-react'
import { useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Popover, PopoverAnchor, PopoverTrigger } from '@/components/ui/popover'

import { usePlayerDock } from '../dock'
import { useBarLyricsSupported } from '../hooks/use-bar-lyric'
import { STOP_TOAST_ID } from '../lib/stop-timer'
import { pipLyricsSupport, togglePipLyrics, usePipLyrics } from '../pip/pip-lyrics'
import { useStopTimer } from '../stop-timer'
import { useCurrentTrack } from '../store'
import { DockModeItems } from './dock-mode-menu'
import { TimerGlyph, TimerPanelContent } from './stop-timer-button'
import { ModeToggle } from './transport'

export function BarOptions({ onMenuOpenChange }: { onMenuOpenChange?: (open: boolean) => void }) {
  const { t } = useTranslation('player')
  const [pipSupported] = useState(() => pipLyricsSupport() !== null)
  const pipOpen = usePipLyrics((s) => s.mode !== null)
  const barLyricsSupported = useBarLyricsSupported()
  const barLyrics = usePlayerDock((s) => s.barLyrics)
  const setBarLyrics = usePlayerDock((s) => s.setBarLyrics)
  const timerOn = useStopTimer((s) => s.sleep !== null || s.idle.on)
  const hasTrack = !!useCurrentTrack()
  const [panelOpen, setPanelOpen] = useState(false)
  const menuButton = useRef<HTMLButtonElement>(null)
  const panelPending = useRef(false)
  const panelFromMenu = useRef(false)
  const interactedOutside = useRef(false)
  const timerLabel = t('timer.title')

  const focusMenuButton = () => menuButton.current?.focus()

  const onMenuChange = (open: boolean) => {
    if (!open && panelPending.current) return
    onMenuOpenChange?.(open)
  }

  const openPanel = (fromMenu: boolean) => {
    panelFromMenu.current = fromMenu
    toast.dismiss(STOP_TOAST_ID)
    setPanelOpen(true)
  }

  const onPanelChange = (open: boolean) => {
    if (open) openPanel(false)
    else setPanelOpen(false)
    onMenuOpenChange?.(open)
  }

  return (
    <Popover open={panelOpen} onOpenChange={onPanelChange}>
      <PopoverAnchor asChild>
        <div className="flex items-center gap-0.5">
          {pipOpen ? (
            <ModeToggle
              tone="bar"
              active
              aria-label={t('pip.close')}
              className="size-8 rounded-md"
              onClick={() => {
                togglePipLyrics()
                focusMenuButton()
              }}
            >
              <PictureInPicture className="size-[18px]" strokeWidth={1.9} />
            </ModeToggle>
          ) : null}

          {timerOn ? (
            <PopoverTrigger asChild>
              <ModeToggle tone="bar" active aria-label={timerLabel} className="flex h-8 min-w-8 items-center gap-1 rounded-md px-1.5">
                <TimerGlyph iconClassName="size-[16px]" textClassName="text-xs" withIcon />
              </ModeToggle>
            </PopoverTrigger>
          ) : null}

          <DropdownMenu onOpenChange={onMenuChange}>
            <DropdownMenuTrigger asChild>
              <ModeToggle ref={menuButton} tone="bar" active={false} aria-label={t('options')} className="size-8 rounded-md">
                <Settings2 className="size-[18px]" strokeWidth={1.9} />
              </ModeToggle>
            </DropdownMenuTrigger>
            <DropdownMenuContent
              side="top"
              align="end"
              className="min-w-56"
              onCloseAutoFocus={(event) => {
                if (!panelPending.current) return
                // Open the panel only now: the menu returning focus to its button would close it.
                event.preventDefault()
                panelPending.current = false
                openPanel(true)
              }}
            >
              <DockModeItems />
              <DropdownMenuSeparator />
              {barLyricsSupported ? (
                <DropdownMenuCheckboxItem checked={barLyrics} onCheckedChange={setBarLyrics}>
                  <MessageSquareQuote className="text-muted-foreground" strokeWidth={1.75} />
                  {t('lyrics.inBar')}
                </DropdownMenuCheckboxItem>
              ) : null}
              {pipSupported ? (
                <DropdownMenuCheckboxItem
                  checked={pipOpen}
                  disabled={!hasTrack && !pipOpen}
                  onCheckedChange={() => togglePipLyrics()}
                >
                  <PictureInPicture className="text-muted-foreground" strokeWidth={1.75} />
                  {t('pip.open')}
                </DropdownMenuCheckboxItem>
              ) : null}
              <DropdownMenuItem
                inset
                aria-haspopup="dialog"
                onSelect={() => {
                  panelPending.current = true
                }}
              >
                <Timer strokeWidth={1.75} />
                {timerLabel}
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </PopoverAnchor>
      <TimerPanelContent
        side="top"
        onInteractOutside={() => {
          interactedOutside.current = true
        }}
        onCloseAutoFocus={(event) => {
          const outside = interactedOutside.current
          interactedOutside.current = false
          // Radix returns focus to the timer button; without one, the menu button takes it.
          if (!panelFromMenu.current && timerOn) return
          event.preventDefault()
          if (!outside) focusMenuButton()
        }}
      />
    </Popover>
  )
}
