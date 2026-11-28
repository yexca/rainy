import { useTranslation } from 'react-i18next'

import { currentLocale } from '@/lib/i18n'

import { monthOf, yearOf, type ListeningRange } from './listening'

/** "September 2026" / "2026年9月". */
export function monthLabel(year: number, month: number): string {
  return new Intl.DateTimeFormat(currentLocale(), { year: 'numeric', month: 'long' }).format(new Date(year, month - 1, 1))
}

/** The display name of a Listening range: "30 days", "September 2026", "2025". */
export function useRangeLabel(): (range: ListeningRange) => string {
  const { t } = useTranslation('library')
  return (range) => {
    const month = monthOf(range)
    if (month) return monthLabel(month.year, month.month)
    const year = yearOf(range)
    return year !== null ? String(year) : t(`listening.ranges.${range}`)
  }
}
