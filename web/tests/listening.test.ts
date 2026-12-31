// Run with `pnpm test` (node --test).
import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import {
  calendarSpan,
  dayKey,
  groupByDay,
  heatLevel,
  isCalendarRange,
  isListeningRange,
  monthInSpan,
  monthOf,
  niceMax,
  rangePeriod,
  recapMonth,
  relativeDay,
  stepRange,
  weekdayOrder,
  yearInSpan,
} from '../src/features/library/lib/listening.ts'

const now = new Date(2026, 8, 30, 15, 30) // 30 Sep 2026, 15:30 local

describe('listening ranges', () => {
  it('names the period of the API', () => {
    assert.deepEqual((['7d', '30d', '90d', '12m', 'all', 'y2025', 'm2026-09'] as const).map(rangePeriod), [
      '7d',
      '30d',
      '90d',
      '12m',
      'all',
      '2025',
      '2026-09',
    ])
  })
  it('tells calendar months and years from rolling ranges', () => {
    assert.deepEqual(monthOf('m2026-02'), { year: 2026, month: 2 })
    assert.equal(monthOf('m2026-13'), null)
    assert.ok(isCalendarRange('m2026-09') && isCalendarRange('y2025') && !isCalendarRange('30d'))
  })
  it('accepts only known ranges', () => {
    assert.ok(isListeningRange('m2026-09'))
    assert.ok(!isListeningRange('m2026-9'))
    assert.ok(isListeningRange('90d'))
    assert.ok(isListeningRange('y2024'))
    assert.ok(!isListeningRange('y24'))
    assert.ok(!isListeningRange('1d'))
    assert.ok(!isListeningRange(null))
  })
})

describe('calendarSpan', () => {
  it('runs from the first play month to the current month, without a cap', () => {
    const span = calendarSpan(new Date(2020, 0, 15).getTime(), now)
    assert.ok(monthInSpan(2020, 1, span))
    assert.ok(!monthInSpan(2019, 12, span))
    assert.ok(monthInSpan(2026, 9, span))
    assert.ok(!monthInSpan(2026, 10, span))
    assert.ok(yearInSpan(2020, span) && yearInSpan(2026, span))
    assert.ok(!yearInSpan(2019, span) && !yearInSpan(2027, span))
  })

  it('holds only the current month without plays', () => {
    const span = calendarSpan(0, now)
    assert.ok(monthInSpan(2026, 9, span))
    assert.ok(!monthInSpan(2026, 8, span))
  })
})

describe('stepRange', () => {
  const span = calendarSpan(new Date(2025, 11, 31).getTime(), now)

  it('steps calendar months across a year boundary', () => {
    assert.equal(stepRange('m2026-01', -1, span), 'm2025-12')
    assert.equal(stepRange('m2025-12', 1, span), 'm2026-01')
  })

  it('stops at the first play and the current period', () => {
    assert.equal(stepRange('m2025-12', -1, span), null)
    assert.equal(stepRange('m2026-09', 1, span), null)
    assert.equal(stepRange('y2026', -1, span), 'y2025')
    assert.equal(stepRange('y2025', -1, span), null)
    assert.equal(stepRange('y2026', 1, span), null)
  })

  it('leaves rolling ranges without neighbours', () => {
    assert.equal(stepRange('30d', -1, span), null)
    assert.equal(stepRange('all', 1, span), null)
  })
})

describe('recapMonth', () => {
  it('offers last month during the first week of a month', () => {
    assert.equal(recapMonth(new Date(2026, 9, 1)), 'm2026-09')
    assert.equal(recapMonth(new Date(2026, 0, 7)), 'm2025-12')
    assert.equal(recapMonth(new Date(2026, 9, 8)), null)
  })
})

describe('chart scales', () => {
  it('rounds axis maxima up to 1, 2 or 5 × 10ⁿ', () => {
    assert.deepEqual([0, 1, 3, 7, 12, 20, 47, 101].map(niceMax), [1, 1, 5, 10, 20, 20, 50, 200])
  })
  it('shades the heatmap on a square-root scale', () => {
    assert.deepEqual([0, 1, 4, 16, 64].map((v) => heatLevel(v, 64)), [0, 1, 1, 2, 4])
    assert.equal(heatLevel(3, 0), 0)
  })
  it('orders weekdays from the locale’s first day', () => {
    assert.deepEqual(weekdayOrder(1), [0, 1, 2, 3, 4, 5, 6]) // Monday first
    assert.deepEqual(weekdayOrder(0), [6, 0, 1, 2, 3, 4, 5]) // Sunday first
    assert.deepEqual(weekdayOrder(6), [5, 6, 0, 1, 2, 3, 4]) // Saturday first
  })
})

describe('history grouping', () => {
  it('groups plays by local day and names today and yesterday', () => {
    const plays = [new Date(2026, 8, 30, 9), new Date(2026, 8, 30, 1), new Date(2026, 8, 29, 23), new Date(2026, 8, 20)].map((d) => ({
      at: d.getTime(),
    }))
    const groups = groupByDay(plays, (p) => p.at)
    assert.deepEqual(
      groups.map((g) => [g.key, g.items.length]),
      [
        ['2026-09-30', 2],
        ['2026-09-29', 1],
        ['2026-09-20', 1],
      ],
    )
    assert.equal(relativeDay(groups[0].key, now), 'today')
    assert.equal(relativeDay(groups[1].key, now), 'yesterday')
    assert.equal(relativeDay(groups[2].key, now), null)
    assert.equal(dayKey(new Date(2026, 0, 5).getTime()), '2026-01-05')
  })
})
