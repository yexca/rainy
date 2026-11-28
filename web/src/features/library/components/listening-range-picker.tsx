import { ChevronDown, ChevronLeft, ChevronRight } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Drawer, DrawerContent, DrawerDescription, DrawerTitle, DrawerTrigger } from '@/components/ui/drawer'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { useIsMobile } from '@/hooks/use-media-query'
import { currentLocale } from '@/lib/i18n'
import { cn } from '@/lib/utils'

import {
  ROLLING_RANGES,
  calendarSpan,
  monthInSpan,
  monthOf,
  monthRange,
  stepRange,
  yearOf,
  type CalendarSpan,
  type ListeningRange,
} from '../lib/listening'
import { useRangeLabel } from '../lib/range-label'

/**
 * The Listening period control (§9.5a): the current period, which opens a panel (popover on
 * tablets and desktop, bottom sheet on phones) with the rolling periods and a year of months,
 * flanked by previous / next buttons while a calendar month or year is shown. Months and years
 * run from the first play to now (`firstPlayAt` 0 or unknown: the current one only).
 */
export function ListeningRangePicker({
  range,
  firstPlayAt,
  onChange,
}: {
  range: ListeningRange
  firstPlayAt: number
  onChange: (range: ListeningRange) => void
}) {
  const { t } = useTranslation('library')
  const isMobile = useIsMobile()
  const [open, setOpen] = useState(false)
  const labelOf = useRangeLabel()
  const span = useMemo(() => calendarSpan(firstPlayAt), [firstPlayAt])
  const unit = monthOf(range) ? 'Month' : yearOf(range) !== null ? 'Year' : null
  const pick = (next: ListeningRange) => {
    setOpen(false)
    if (next !== range) onChange(next)
  }

  const trigger = (
    <Button variant="outline" className="h-11 min-w-0 flex-1 justify-between gap-2 md:h-9 md:w-48 md:flex-none">
      <span className="truncate">
        <span className="sr-only">{t('listening.rangeLabel')}: </span>
        {labelOf(range)}
      </span>
      <ChevronDown className="text-muted-foreground" />
    </Button>
  )
  const panel = <RangePanel key={String(open)} range={range} span={span} onPick={pick} />

  const step = (delta: -1 | 1) => {
    const next = stepRange(range, delta, span)
    const Icon = delta < 0 ? ChevronLeft : ChevronRight
    const label = t(`listening.picker.${delta < 0 ? 'previous' : 'next'}${unit}`)
    return (
      <Button
        variant="ghost"
        size="icon"
        className="size-11 md:size-9"
        disabled={next === null}
        onClick={() => next && onChange(next)}
        aria-label={label}
        title={label}
      >
        <Icon />
      </Button>
    )
  }

  return (
    <div className="flex w-full items-center gap-1 md:w-auto">
      {unit ? step(-1) : null}
      {isMobile ? (
        <Drawer open={open} onOpenChange={setOpen}>
          <DrawerTrigger asChild>{trigger}</DrawerTrigger>
          <DrawerContent className="ui-chrome rounded-t-2xl border-none bg-background px-5 pt-2 pb-[calc(var(--safe-bottom)+1rem)]">
            <DrawerTitle className="sr-only">{t('listening.rangeLabel')}</DrawerTitle>
            <DrawerDescription className="sr-only">{t('listening.rangeLabel')}</DrawerDescription>
            <div className="pt-3">{panel}</div>
          </DrawerContent>
        </Drawer>
      ) : (
        <Popover open={open} onOpenChange={setOpen}>
          <PopoverTrigger asChild>{trigger}</PopoverTrigger>
          <PopoverContent aria-label={t('listening.rangeLabel')} align="end" sideOffset={8} className="w-80 rounded-xl p-3">
            {panel}
          </PopoverContent>
        </Popover>
      )}
      {unit ? step(1) : null}
    </div>
  )
}

const chip =
  'h-11 rounded-full border px-3.5 text-sm font-medium transition-colors outline-none focus-visible:ring-2 focus-visible:ring-ring/50 md:h-8'
const chipOff = 'border-border/70 hover:bg-accent'
const chipOn = 'border-primary bg-primary text-primary-foreground'

function RangePanel({
  range,
  span,
  onPick,
}: {
  range: ListeningRange
  span: CalendarSpan
  onPick: (range: ListeningRange) => void
}) {
  const { t } = useTranslation('library')
  const labelOf = useRangeLabel()
  const selectedMonth = monthOf(range)
  const selectedYear = selectedMonth?.year ?? yearOf(range)
  const lastYear = Math.floor(span.last / 12)
  // A month or year linked from elsewhere stays reachable even before the first play.
  const firstYear = Math.min(Math.floor(span.first / 12), selectedYear ?? lastYear)
  const [year, setYear] = useState(selectedYear ?? lastYear)
  const monthNames = useMemo(() => {
    const format = new Intl.DateTimeFormat(currentLocale(), { month: 'short' })
    return Array.from({ length: 12 }, (_, i) => format.format(new Date(2000, i, 1)))
  }, [])
  const wholeYear = yearOf(range) === year

  return (
    <div className="grid gap-4">
      <div className="flex flex-wrap gap-1.5">
        {ROLLING_RANGES.map((r) => (
          <button
            key={r}
            type="button"
            aria-pressed={range === r}
            onClick={() => onPick(r)}
            className={cn(chip, range === r ? chipOn : chipOff)}
          >
            {labelOf(r)}
          </button>
        ))}
      </div>

      <div className="grid gap-2 border-t pt-3">
        <div className="flex items-center justify-between gap-2">
          <div className="flex items-center">
            <Button
              variant="ghost"
              size="icon"
              className="size-11 md:size-8"
              disabled={year <= firstYear}
              onClick={() => setYear(year - 1)}
              aria-label={t('listening.picker.showPreviousYear')}
              title={t('listening.picker.showPreviousYear')}
            >
              <ChevronLeft />
            </Button>
            <span className="tnum w-14 text-center text-sm font-semibold" aria-live="polite">
              {year}
            </span>
            <Button
              variant="ghost"
              size="icon"
              className="size-11 md:size-8"
              disabled={year >= lastYear}
              onClick={() => setYear(year + 1)}
              aria-label={t('listening.picker.showNextYear')}
              title={t('listening.picker.showNextYear')}
            >
              <ChevronRight />
            </Button>
          </div>
          <button
            type="button"
            aria-pressed={wholeYear}
            aria-label={labelOf(`y${year}`)}
            onClick={() => onPick(`y${year}`)}
            className={cn(chip, wholeYear ? chipOn : chipOff)}
          >
            {t('listening.picker.wholeYear')}
          </button>
        </div>
        <div className="grid grid-cols-4 gap-1.5">
          {monthNames.map((name, i) => {
            const value = monthRange(year, i + 1)
            const selected = range === value
            return (
              <button
                key={value}
                type="button"
                aria-pressed={selected}
                aria-label={labelOf(value)}
                disabled={!selected && !monthInSpan(year, i + 1, span)}
                onClick={() => onPick(value)}
                className={cn(
                  'tnum h-11 rounded-md text-sm font-medium transition-colors outline-none focus-visible:ring-2 focus-visible:ring-ring/50 disabled:pointer-events-none disabled:text-muted-foreground/45 md:h-9',
                  selected ? 'bg-primary text-primary-foreground' : 'hover:bg-accent',
                )}
              >
                {name}
              </button>
            )
          })}
        </div>
      </div>
    </div>
  )
}
