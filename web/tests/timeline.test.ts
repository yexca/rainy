import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import { dateSpan, hasEpisodeDates, offersTimeline, parseTrackDate, timelineOrder } from '../src/features/library/lib/timeline.ts'

const song = (date: string, year = 0) => ({ date, year })

describe('album timeline', () => {
  it('reads the tag date forms the server accepts', () => {
    assert.deepEqual(parseTrackDate('2016-10-22'), { year: 2016, month: 10, day: 22 })
    assert.deepEqual(parseTrackDate('2019.4.4'), { year: 2019, month: 4, day: 4 })
    assert.deepEqual(parseTrackDate('20240420'), { year: 2024, month: 4, day: 20 })
    assert.deepEqual(parseTrackDate('2012年1月11日'), { year: 2012, month: 1, day: 11 })
    assert.deepEqual(parseTrackDate('2023-05-04T10:00:00Z'), { year: 2023, month: 5, day: 4 })
    assert.deepEqual(parseTrackDate('2018-05'), { year: 2018, month: 5, day: 0 })
    assert.equal(parseTrackDate('2023-02-30'), null)
    assert.equal(parseTrackDate('2023-05/04'), null)
    assert.equal(parseTrackDate('unknown'), null)
  })

  it('offers the timeline only when the songs carry their own days', () => {
    // Uploads of one year, each with its own day.
    assert.equal(offersTimeline([song('2018-05-29'), song('2018-07-01'), song('2018-11-11')]), true)
    // An album whose songs share its release date, or carry the year alone.
    assert.equal(offersTimeline([song('2018-05-29'), song('2018-05-29'), song('2018-05-29')]), false)
    assert.equal(offersTimeline([song('2018', 2018), song('2019', 2019), song('2020', 2020)]), false)
    // A reissue with one bonus track of another day.
    const reissue = [...Array.from({ length: 9 }, () => song('2010-01-01')), song('2015-06-01')]
    assert.equal(offersTimeline(reissue), false)
    // Too many songs without a day.
    assert.equal(offersTimeline([song('2018-05-29'), song('2018-07-01'), song(''), song('')]), false)
    assert.equal(offersTimeline([song('2018-05-29')]), false)
  })

  it('spans the earliest and latest dates whatever the song order', () => {
    const span = dateSpan([song('2017-05-07'), song('2016-10-22'), song(''), song('2021', 2021)])
    assert.deepEqual(span, { first: { year: 2016, month: 10, day: 22 }, last: { year: 2021, month: 0, day: 0 } })
    assert.equal(dateSpan([song('')]), null)
    assert.equal(hasEpisodeDates([song('2019', 2019), song('2019-04')]), true)
    assert.equal(hasEpisodeDates([song('2019', 2019)]), false)
  })

  it('prefers a full date over a year or month alone at either end', () => {
    const span = dateSpan([song('2021', 2021), song('2021-03-01'), song('2022-05-05'), song('2022-05'), song('2021-06')])
    assert.deepEqual(span, { first: { year: 2021, month: 3, day: 1 }, last: { year: 2022, month: 5, day: 5 } })
    // A year alone is still the end when no date within it is fuller.
    const yearEnd = dateSpan([song('2020-01-01'), song('2023', 2023)])
    assert.deepEqual(yearEnd?.last, { year: 2023, month: 0, day: 0 })
  })

  it('orders songs by date, keeping each year together and undated songs last', () => {
    const titled = (title: string, date: string, year = 0) => ({ title, date, year })
    const order = timelineOrder([
      titled('a', '2018-07-01'),
      titled('b', ''),
      titled('c', '2018-05-29'),
      titled('d', '2019-01-02'),
      titled('e', '2018', 2018),
      titled('f', '2018-05-29'),
      titled('g', ''),
    ])
    assert.deepEqual(order.map((t) => t.title), ['e', 'c', 'f', 'a', 'd', 'b', 'g'])
  })
})
