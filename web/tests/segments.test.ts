// Run with `pnpm test` (node --test).
import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import { checkRows, formatClock, parseClock, parseTimeline, rowKey, rowsOf, sameSegments, type SegmentRow } from '../src/features/manage/lib/segments.ts'
import type { Track } from '../src/lib/api/types.ts'

const row = (start: string, end: string, title = ''): SegmentRow => ({ key: rowKey(), start, end, title, artist: '' })

describe('segment clock times', () => {
  it('parses h:mm:ss, m:ss, fractions, full-width colons and plain seconds', () => {
    assert.equal(parseClock('1:02:03'), 3_723_000)
    assert.equal(parseClock('03:21'), 201_000)
    assert.equal(parseClock('3:21.5'), 201_500)
    assert.equal(parseClock('3：21'), 201_000)
    assert.equal(parseClock('90'), 90_000)
    for (const bad of ['', '3:60', 'a:00', '1:2:3:4']) assert.equal(parseClock(bad), null, bad)
  })

  it('formats with tenths only when they are not zero', () => {
    assert.equal(formatClock(201_000), '3:21')
    assert.equal(formatClock(3_723_400), '1:02:03.4')
  })
})

describe('pasted timelines', () => {
  it('reads songs, artists, ranges and list markers; ends run to the next song', () => {
    const rows = parseTimeline(
      ['Setlist', '1. 00:03:21 First Song / Original Artist', '03:21~07:45 duplicate start is dropped', '•12:00 - Second', '1:02:03 Last － x'].join('\n'),
      4_000_000,
    )
    assert.deepEqual(
      rows.map(({ start, end, title, artist }) => ({ start, end, title, artist })),
      [
        { start: '3:21', end: '12:00', title: 'First Song', artist: 'Original Artist' },
        { start: '12:00', end: '1:02:03', title: 'Second', artist: '' },
        { start: '1:02:03', end: '1:06:40', title: 'Last － x', artist: '' },
      ],
    )
  })

  it('keeps an explicit end inside the next start', () => {
    const rows = parseTimeline('00:10 A\n00:50 B', 100_000)
    assert.equal(rows[0].end, '0:50')
    assert.equal(parseTimeline('00:10-00:40 A\n00:50 B', 100_000)[0].end, '0:40')
  })
})

describe('row checks', () => {
  it('accepts ordered rows and flags bad ones', () => {
    const ok = checkRows([row('0:00', '1:00', ' A '), row('1:30', '2:00.4')], 120_000)
    assert.equal(ok.problems.size, 0)
    assert.deepEqual(ok.segments, [
      { startMs: 0, endMs: 60_000, title: 'A', artist: '' },
      { startMs: 90_000, endMs: 120_000, title: '', artist: '' },
    ])
    const bad = checkRows([row('x', '1:00'), row('0:10', '0:10.5'), row('1:00', '1:30'), row('1:20', '1:50'), row('1:55', '9:00')], 120_000)
    assert.deepEqual([...bad.problems.entries()], [[0, 'start'], [1, 'short'], [3, 'overlap'], [4, 'outside']])
  })

  it('keeps the exact times of indexed songs that were not changed', () => {
    // A sheet's frame times (1/75 s) show as tenths; editing one song must not move the others.
    const indexed = [
      { position: 1, startMs: 201_493, endMs: 300_013, title: 'A', artist: '', instrumental: false },
      { position: 2, startMs: 300_013, endMs: 400_000, title: 'B', artist: '', instrumental: false },
    ]
    const rows = rowsOf(indexed)
    assert.equal(rows[0].start, '3:21.5')
    assert.equal(sameSegments(rows, indexed), true)
    const edited = rows.map((r, i) => (i === 1 ? { ...r, title: 'B (edit)', end: '6:30' } : r))
    assert.deepEqual(
      checkRows(edited, 500_000).segments.map(({ startMs, endMs }) => [startMs, endMs]),
      [[201_493, 300_013], [300_013, 390_000]],
    )
  })

  it('flags songs past the 99 a cue sheet holds', () => {
    const many = Array.from({ length: 100 }, (_, i) => row(formatClock(i * 2000), formatClock(i * 2000 + 1500)))
    assert.deepEqual([...checkRows(many, 300_000).problems.entries()], [[99, 'tooMany']])
  })
})

describe('segment entry times', () => {
  it('maps the file position the server queue keeps back into the song, or to its start outside it', async () => {
    const { entryTime, fileTime } = await import('../src/features/player/types.ts')
    const track = { id: 't' } as unknown as Track
    const entry = { segment: { position: 2, start: 600, end: 840, track } }
    assert.equal(entryTime(entry, 660), 60)
    assert.equal(fileTime(entry as never, entryTime(entry, 660)), 660)
    assert.equal(entryTime(entry, 30), 0)
    assert.equal(entryTime(entry, 900), 0)
    assert.equal(entryTime(undefined, 42), 42)
  })
})
