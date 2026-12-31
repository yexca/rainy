export type ListeningRange = '7d' | '30d' | '90d' | '12m' | 'all' | `y${number}` | `m${number}-${string}`

export const ROLLING_RANGES = ['7d', '30d', '90d', '12m', 'all'] as const

export interface RangeBounds {
  from: number
  to: number
}

function startOfDay(now: Date, daysBack: number): Date {
  return new Date(now.getFullYear(), now.getMonth(), now.getDate() - daysBack)
}

export function rangeBounds(range: ListeningRange, now: Date = new Date()): RangeBounds {
  switch (range) {
    case '7d':
      return { from: startOfDay(now, 6).getTime(), to: 0 }
    case '30d':
      return { from: startOfDay(now, 29).getTime(), to: 0 }
    case '90d':
      return { from: startOfDay(now, 89).getTime(), to: 0 }
    case '12m':
      return { from: new Date(now.getFullYear(), now.getMonth() - 11, 1).getTime(), to: 0 }
    case 'all':
      return { from: 0, to: 0 }
  }
  const month = monthOf(range)
  if (month) return { from: new Date(month.year, month.month - 1, 1).getTime(), to: new Date(month.year, month.month, 1).getTime() }
  const year = yearOf(range)
  if (year === null) return { from: 0, to: 0 }
  return { from: new Date(year, 0, 1).getTime(), to: new Date(year + 1, 0, 1).getTime() }
}

export function yearOf(range: string): number | null {
  const m = /^y(\d{4})$/.exec(range)
  return m ? Number(m[1]) : null
}

export function monthOf(range: string): { year: number; month: number } | null {
  const m = /^m(\d{4})-(\d{2})$/.exec(range)
  if (!m) return null
  const month = Number(m[2])
  return month >= 1 && month <= 12 ? { year: Number(m[1]), month } : null
}

export function monthRange(year: number, month: number): ListeningRange {
  return `m${year}-${String(month).padStart(2, '0')}`
}

export function isCalendarRange(range: string): boolean {
  return monthOf(range) !== null || yearOf(range) !== null
}

export function isListeningRange(value: string | null | undefined): value is ListeningRange {
  if (!value) return false
  return (ROLLING_RANGES as readonly string[]).includes(value) || yearOf(value) !== null || monthOf(value) !== null
}

export interface CalendarSpan {
  first: number
  last: number
}

function monthIndex(d: Date): number {
  return d.getFullYear() * 12 + d.getMonth()
}

export function calendarSpan(firstPlayAt: number, now: Date = new Date()): CalendarSpan {
  const last = monthIndex(now)
  return { first: firstPlayAt > 0 ? Math.min(monthIndex(new Date(firstPlayAt)), last) : last, last }
}

export function monthInSpan(year: number, month: number, span: CalendarSpan): boolean {
  const i = year * 12 + month - 1
  return i >= span.first && i <= span.last
}

export function yearInSpan(year: number, span: CalendarSpan): boolean {
  return year >= Math.floor(span.first / 12) && year <= Math.floor(span.last / 12)
}

export function stepRange(range: ListeningRange, delta: -1 | 1, span: CalendarSpan): ListeningRange | null {
  const month = monthOf(range)
  if (month) {
    const i = month.year * 12 + month.month - 1 + delta
    return i >= span.first && i <= span.last ? monthRange(Math.floor(i / 12), (i % 12) + 1) : null
  }
  const year = yearOf(range)
  if (year === null) return null
  return yearInSpan(year + delta, span) ? `y${year + delta}` : null
}

export function rangeDays(range: ListeningRange, firstPlayAt: number, now: Date = new Date()): { from: Date; to: Date } | null {
  if (isCalendarRange(range)) return null
  const to = startOfDay(now, 0)
  if (range === 'all') {
    if (!(firstPlayAt > 0)) return null
    const first = new Date(firstPlayAt)
    return { from: new Date(first.getFullYear(), first.getMonth(), first.getDate()), to }
  }
  return { from: new Date(rangeBounds(range, now).from), to }
}

export function recapMonth(now: Date = new Date(), days = 7): ListeningRange | null {
  if (now.getDate() > days) return null
  const last = new Date(now.getFullYear(), now.getMonth() - 1, 1)
  return monthRange(last.getFullYear(), last.getMonth() + 1)
}

export function busiestTimes(clock: readonly (readonly number[])[]): { weekday: number; hour: number } | null {
  let total = 0
  let weekday = 0
  let best = -1
  const hours = Array.from({ length: 24 }, () => 0)
  clock.forEach((row, d) => {
    const sum = row.reduce((a, b) => a + b, 0)
    total += sum
    if (sum > best) {
      best = sum
      weekday = d
    }
    row.forEach((v, h) => {
      hours[h] += v
    })
  })
  if (total === 0) return null
  return { weekday, hour: hours.indexOf(Math.max(...hours)) }
}

export function percentChange(current: number, previous: number | null | undefined): number | null {
  if (previous === null || previous === undefined || previous <= 0) return null
  return Math.round(((current - previous) / previous) * 100)
}

export function niceMax(max: number): number {
  if (!(max > 1)) return 1
  const base = 10 ** Math.floor(Math.log10(max))
  for (const step of [1, 2, 5]) {
    if (step * base >= max) return step * base
  }
  return 10 * base
}

export function heatLevel(value: number, max: number): 0 | 1 | 2 | 3 | 4 {
  if (!(value > 0) || !(max > 0)) return 0
  const level = Math.ceil(Math.sqrt(value / max) * 4)
  return Math.min(4, Math.max(1, level)) as 1 | 2 | 3 | 4
}

export function dayKey(ms: number): string {
  const d = new Date(ms)
  const mm = String(d.getMonth() + 1).padStart(2, '0')
  const dd = String(d.getDate()).padStart(2, '0')
  return `${d.getFullYear()}-${mm}-${dd}`
}

export function relativeDay(key: string, now: Date = new Date()): 'today' | 'yesterday' | null {
  if (key === dayKey(now.getTime())) return 'today'
  if (key === dayKey(startOfDay(now, 1).getTime())) return 'yesterday'
  return null
}

export function groupByDay<T>(items: readonly T[], at: (item: T) => number): { key: string; items: T[] }[] {
  const out: { key: string; items: T[] }[] = []
  for (const item of items) {
    const key = dayKey(at(item))
    const last = out[out.length - 1]
    if (last && last.key === key) last.items.push(item)
    else out.push({ key, items: [item] })
  }
  return out
}

export function weekdayOrder(firstDay: number): number[] {
  const startIso = (((firstDay + 6) % 7) + 7) % 7
  return Array.from({ length: 7 }, (_, i) => (startIso + i) % 7)
}
