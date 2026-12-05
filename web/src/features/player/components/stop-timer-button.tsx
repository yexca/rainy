import { ChevronDown, Clock, Minus, Moon, Music, Plus, SlidersHorizontal, Timer } from 'lucide-react'
import { useEffect, useId, useState, type ComponentProps, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { formatDuration } from '@/lib/format'
import { currentLocale } from '@/lib/i18n'
import { cn } from '@/lib/utils'

import {
  CUSTOM_DEFAULT_MINUTES,
  endsOnItsOwn,
  EXTEND_MINUTES,
  idleOptions,
  remainingSeconds,
  SLEEP_MINUTES,
  STOP_TOAST_ID,
  stepMinutes,
  TIMER_MAX_MINUTES,
  CUSTOM_MIN_MINUTES,
  type SleepTimer,
} from '../lib/stop-timer'
import { useCurrentTrack, usePlayback } from '../store'
import { useStopTimer } from '../stop-timer'
import { ModeToggle } from './transport'

/**
 * Auto-stop timer (§9.4): one button that opens the timer panel. While a sleep timer runs the
 * button shows the minutes left (or a note for "at the end of this song"); while only "When
 * you're away" is on it is tinted. `sheet`: phone Now Playing and floating window action row,
 * `stage`: desktop full-screen header. The bottom bar opens the same panel
 * (`<TimerPanelContent/>`) from its options menu and its own button (`bar-options.tsx`).
 */
export function StopTimerButton({ tone, className }: { tone: 'sheet' | 'stage'; className?: string }) {
  const { t } = useTranslation('player')
  const active = useStopTimer((s) => s.sleep !== null || s.idle.on)
  const label = t('timer.title')

  return (
    <Popover
      onOpenChange={(open) => {
        // The "stopped playback" message sits where the panel opens, and the panel says more.
        if (open) toast.dismiss(STOP_TOAST_ID)
      }}
    >
      <PopoverTrigger asChild>
        <ModeToggle
          tone="sheet"
          active={active}
          aria-label={label}
          title={label}
          className={cn(tone === 'stage' ? 'size-10 rounded-full hover:bg-white/10' : 'size-11', className)}
        >
          <TimerGlyph iconClassName={tone === 'sheet' ? 'size-[22px]' : 'size-[18px]'} textClassName={tone === 'sheet' ? 'text-[13px]' : 'text-xs'} />
        </ModeToggle>
      </PopoverTrigger>
      <TimerPanelContent side={tone === 'stage' ? 'bottom' : 'top'} />
    </Popover>
  )
}

/**
 * What a timer button shows: the time left on a sleep timer (`24m`, `45s`), a note for "at the
 * end of this song", otherwise the timer icon. `withIcon` puts a moon before the time (the bar).
 */
export function TimerGlyph({ iconClassName, textClassName, withIcon = false }: { iconClassName: string; textClassName: string; withIcon?: boolean }) {
  const { t } = useTranslation('player')
  const sleep = useStopTimer((s) => s.sleep)
  const now = useNow(sleep?.kind === 'time')
  if (sleep?.kind === 'track') return <Music aria-hidden className={iconClassName} strokeWidth={1.9} />
  if (sleep?.kind !== 'time') return <Timer aria-hidden className={iconClassName} strokeWidth={1.9} />
  const seconds = remainingSeconds(sleep.endsAt, now)
  const text =
    seconds >= 60 ? t('timer.shortMinutes', { minutes: Math.ceil(seconds / 60) }) : t('timer.shortSeconds', { seconds })
  return (
    <>
      {withIcon ? <Moon aria-hidden className={iconClassName} strokeWidth={1.9} /> : null}
      <span aria-hidden className={cn('tnum leading-none font-semibold', textClassName)}>
        {text}
      </span>
    </>
  )
}

/** The timer panel inside a `PopoverContent` aligned to the end of its trigger or anchor. */
export function TimerPanelContent(props: ComponentProps<typeof PopoverContent>) {
  const { t } = useTranslation('player')
  return (
    <PopoverContent aria-label={t('timer.title')} align="end" sideOffset={8} className="w-72 rounded-xl p-2" {...props}>
      <TimerPanel />
    </PopoverContent>
  )
}

/** `Date.now()`, every second while `active`. */
function useNow(active: boolean): number {
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    if (!active) return
    const tick = () => setNow(Date.now())
    // Catch up at once: the last tick may be long ago.
    const first = window.setTimeout(tick, 0)
    const id = window.setInterval(tick, 1000)
    return () => {
      window.clearTimeout(first)
      window.clearInterval(id)
    }
  }, [active])
  return now
}

function TimerPanel() {
  const sleep = useStopTimer((s) => s.sleep)
  const [changing, setChanging] = useState(false)

  return (
    <div className="grid gap-1">
      {sleep ? <SleepStatus sleep={sleep} changing={changing} onToggleChange={() => setChanging(!changing)} /> : null}
      {!sleep || changing ? <SleepOptions onPicked={() => setChanging(false)} /> : null}
      <div className="mx-2 my-1 border-t" />
      <IdleRow />
    </div>
  )
}

/** A running sleep timer: the time left, when it stops, "+10 min", "Turn off", "Change time". */
function SleepStatus({ sleep, changing, onToggleChange }: { sleep: SleepTimer; changing: boolean; onToggleChange: () => void }) {
  const { t } = useTranslation('player')
  const cancel = useStopTimer((s) => s.cancelSleep)
  const extend = useStopTimer((s) => s.extend)
  const track = useCurrentTrack()
  const now = useNow(sleep.kind === 'time')
  const songLeft = usePlayback((s) => (s.duration > 0 ? s.duration - s.currentTime : null))

  let big: string
  let detail: string
  if (sleep.kind === 'time') {
    big = formatDuration(remainingSeconds(sleep.endsAt, now))
    const clock = new Intl.DateTimeFormat(currentLocale(), { hour: 'numeric', minute: '2-digit' }).format(sleep.endsAt)
    detail = t('timer.stopsAt', { time: clock })
  } else {
    big = songLeft === null ? '–:––' : formatDuration(Math.ceil(songLeft))
    detail = track ? t('timer.whenEnds', { title: track.title }) : t('timer.atTrackEnd')
  }

  return (
    <>
      <div className="grid gap-3 px-2 pt-1.5 pb-1">
        <div className="min-w-0">
          <p className="tnum text-3xl leading-tight font-semibold">{big}</p>
          <p className="truncate text-sm text-muted-foreground">{detail}</p>
        </div>
        <div className="flex gap-1.5">
          {sleep.kind === 'time' ? (
            <Button variant="outline" className="h-11 flex-1 md:h-9" onClick={() => extend(EXTEND_MINUTES)}>
              {t('timer.extend', { time: t('common:duration.minutes', { minutes: EXTEND_MINUTES }) })}
            </Button>
          ) : null}
          <Button variant="outline" className="h-11 flex-1 md:h-9" onClick={cancel}>
            {t('timer.off')}
          </Button>
        </div>
      </div>
      <PanelRow
        icon={<ChevronDown className={cn('transition-transform', !changing && '-rotate-90')} />}
        aria-expanded={changing}
        onClick={onToggleChange}
        className="text-muted-foreground"
      >
        {t('timer.change')}
      </PanelRow>
    </>
  )
}

/** The ways to stop: at the end of this song, after a preset time, or after a custom time. */
function SleepOptions({ onPicked }: { onPicked: () => void }) {
  const { t } = useTranslation('player')
  const sleepFor = useStopTimer((s) => s.sleepFor)
  const sleepAtTrackEnd = useStopTimer((s) => s.sleepAtTrackEnd)
  const track = useCurrentTrack()
  const [custom, setCustom] = useState<number | null>(null)
  const time = (minutes: number) => t('common:duration.minutes', { minutes })
  const pick = (start: () => void) => {
    start()
    onPicked()
  }

  return (
    <div role="group" aria-label={t('timer.stopPlayback')} className="grid">
      <p className="px-2 pt-1 pb-1.5 text-xs font-medium text-muted-foreground">{t('timer.stopPlayback')}</p>
      {/* A live stream never ends. */}
      <PanelRow icon={<Music />} disabled={!endsOnItsOwn(track)} onClick={() => pick(sleepAtTrackEnd)}>
        {t('timer.atTrackEnd')}
      </PanelRow>
      {SLEEP_MINUTES.map((minutes) => (
        <PanelRow key={minutes} icon={<Clock />} onClick={() => pick(() => sleepFor(minutes))}>
          {t('timer.inTime', { time: time(minutes) })}
        </PanelRow>
      ))}
      {custom === null ? (
        <PanelRow icon={<SlidersHorizontal />} onClick={() => setCustom(CUSTOM_DEFAULT_MINUTES)} className="text-muted-foreground">
          {t('timer.custom')}
        </PanelRow>
      ) : (
        <div className="flex items-center gap-1.5 px-1 py-1">
          <Button
            variant="ghost"
            size="icon"
            className="size-11 md:size-9"
            aria-label={t('timer.less')}
            disabled={custom <= CUSTOM_MIN_MINUTES}
            onClick={() => setCustom((m) => stepMinutes(m ?? CUSTOM_DEFAULT_MINUTES, -1))}
          >
            <Minus />
          </Button>
          <output aria-live="polite" className="tnum min-w-0 flex-1 text-center text-sm font-medium">
            {time(custom)}
          </output>
          <Button
            variant="ghost"
            size="icon"
            className="size-11 md:size-9"
            aria-label={t('timer.more')}
            disabled={custom >= TIMER_MAX_MINUTES}
            onClick={() => setCustom((m) => stepMinutes(m ?? CUSTOM_DEFAULT_MINUTES, 1))}
          >
            <Plus />
          </Button>
          <Button className="h-11 md:h-9" onClick={() => pick(() => sleepFor(custom))}>
            {t('timer.start')}
          </Button>
        </div>
      )}
    </div>
  )
}

/** "When you're away": a switch and its time, independent of the sleep timer. */
function IdleRow() {
  const { t } = useTranslation('player')
  const on = useStopTimer((s) => s.idle.on)
  const minutes = useStopTimer((s) => s.idle.minutes)
  const setIdle = useStopTimer((s) => s.setIdle)
  const setIdleMinutes = useStopTimer((s) => s.setIdleMinutes)
  const id = useId()
  const options = idleOptions(minutes)

  return (
    <div className="flex items-center gap-3 px-2 pb-1">
      <div className="min-w-0 flex-1">
        <label htmlFor={id} className="block text-sm">
          {t('timer.idle')}
        </label>
        <Select value={String(minutes)} onValueChange={(value) => setIdleMinutes(Number(value))}>
          <SelectTrigger
            size="sm"
            aria-label={t('timer.idleTime')}
            className="-ml-1 h-8 gap-1 border-0 bg-transparent px-1 text-xs text-muted-foreground shadow-none dark:bg-transparent"
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {options.map((m) => (
              <SelectItem key={m} value={String(m)}>
                {t('timer.idleAfter', { time: t('common:duration.minutes', { minutes: m }) })}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
      <Switch id={id} checked={on} onCheckedChange={setIdle} />
    </div>
  )
}

function PanelRow({ icon, children, className, ...props }: ComponentProps<'button'> & { icon: ReactNode }) {
  return (
    <button
      type="button"
      {...props}
      className={cn(
        'flex h-11 items-center gap-3 rounded-md px-2 text-left text-sm transition-colors outline-none hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring/50 disabled:pointer-events-none disabled:opacity-40 md:h-9 [&_svg]:size-4 [&_svg]:shrink-0 [&_svg]:text-muted-foreground',
        className,
      )}
    >
      {icon}
      <span className="min-w-0 flex-1 truncate">{children}</span>
    </button>
  )
}
