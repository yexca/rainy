import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import { dateSpan, offersTimeline, timelineOrder } from '../src/features/library/lib/timeline.ts'

const song = (releaseDate: string) => ({ releaseDate })

describe('album timeline', () => {
  it('offers the timeline only when the songs carry their own days', () => {
    // Uploads of one year, each with its own day.
    assert.equal(offersTimeline([song('2018-05-29'), song('2018-07-01'), song('2018-11-11')]), true)
    // An album whose songs share its release date, or carry the year alone.
    assert.equal(offersTimeline([song('2018-05-29'), song('2018-05-29'), song('2018-05-29')]), false)
    assert.equal(offersTimeline([song('2018'), song('2019'), song('2020')]), false)
    // A reissue with one bonus track of another day.
    const reissue = [...Array.from({ length: 9 }, () => song('2010-01-01')), song('2015-06-01')]
    assert.equal(offersTimeline(reissue), false)
    // Too many songs without a day.
    assert.equal(offersTimeline([song('2018-05-29'), song('2018-07-01'), song(''), song('')]), false)
    assert.equal(offersTimeline([song('2018-05-29')]), false)
  })

  it('spans the earliest and latest dates whatever the song order', () => {
    const span = dateSpan([song('2017-05-07'), song('2016-10-22'), song(''), song('2021')])
    assert.deepEqual(span, { first: '2016-10-22', last: '2021' })
    assert.equal(dateSpan([song('')]), null)
  })

  it('prefers a full date over a year or month alone at either end', () => {
    const span = dateSpan([song('2021'), song('2021-03-01'), song('2022-05-05'), song('2022-05'), song('2021-06')])
    assert.deepEqual(span, { first: '2021-03-01', last: '2022-05-05' })
    // A year alone is still the end when no date within it is fuller.
    assert.equal(dateSpan([song('2020-01-01'), song('2023')])?.last, '2023')
  })

  it('orders songs by date, keeping each year together and undated songs last', () => {
    const titled = (title: string, releaseDate: string) => ({ title, releaseDate })
    const order = timelineOrder([
      titled('a', '2018-07-01'),
      titled('b', ''),
      titled('c', '2018-05-29'),
      titled('d', '2019-01-02'),
      titled('e', '2018'),
      titled('f', '2018-05-29'),
      titled('g', ''),
    ])
    assert.deepEqual(order.map((t) => t.title), ['e', 'c', 'f', 'a', 'd', 'b', 'g'])
  })
})
