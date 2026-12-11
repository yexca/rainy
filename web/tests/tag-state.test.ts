// Run with `pnpm test` (node --test). Synthetic tracks and tags only.
import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import type { TagMap, TrackTags } from '../src/lib/api/types.ts'
import { FIELD_BY_ID, FIELD_OF_KEY, HIDDEN_RAW_KEYS } from '../src/features/manage/lib/tag-fields.ts'
import {
  buildTagEdits,
  changeField,
  fieldChoices,
  reviewTagChanges,
  revertTrackKeys,
  setField,
  setFieldValues,
  setRawKey,
  trackField,
} from '../src/features/manage/lib/tag-state.ts'

function item(id: string, tags: TagMap, suffix = 'flac'): TrackTags {
  return { track: { id, suffix }, tags, file: { format: suffix } } as unknown as TrackTags
}

const album = [
  item('t1', { TITLE: ['One'], ALBUM: ['Synthetic'], GENRE: ['Pop'], TRACKNUMBER: ['1'], DATE: ['2020'] }),
  item('t2', { TITLE: ['Two'], ALBUM: ['Synthetic'], GENRE: ['Pop'], TRACKNUMBER: ['2'], DATE: ['2020'] }),
  item('t3', { TITLE: ['Three'], ALBUM: ['Synthetic'], GENRE: ['Rock'], TRACKNUMBER: ['3'], DATE: ['2021'], MOOD: ['calm'] }),
]

describe('FIELD_OF_KEY', () => {
  it('links a total key to its total field, so the raw table opens that input', () => {
    assert.equal(FIELD_OF_KEY.get('TRACKNUMBER'), 'trackNumber')
    assert.equal(FIELD_OF_KEY.get('TRACKTOTAL'), 'trackTotal')
    assert.equal(FIELD_OF_KEY.get('TOTALDISCS'), 'discTotal')
  })
})

describe('fieldChoices', () => {
  it('lists the distinct values with their track counts, most common first', () => {
    assert.deepEqual(fieldChoices(album, {}, FIELD_BY_ID.genre), [
      { value: 'Pop', count: 2 },
      { value: 'Rock', count: 1 },
    ])
  })

  it('offers no picker when the tracks hold more values than the limit', () => {
    assert.equal(fieldChoices(album, {}, FIELD_BY_ID.title, 2), null)
  })
})

describe('shared fields', () => {
  it('writes a picked value only to the tracks that differ', () => {
    const edits = setField(album, {}, FIELD_BY_ID.genre, 'Rock')
    assert.deepEqual(buildTagEdits(album, edits), [
      { trackId: 't1', tags: { GENRE: ['Rock'] } },
      { trackId: 't2', tags: { GENRE: ['Rock'] } },
    ])
  })

  it('leaves differing values alone when a shared field is emptied', () => {
    const edited = setField(album, {}, FIELD_BY_ID.date, '2022')
    assert.deepEqual(buildTagEdits(album, changeField(album, edited, FIELD_BY_ID.date, '')), [])
  })
})

describe('track list', () => {
  it('edits one track at a time and reverts that track only', () => {
    let edits = setFieldValues(album, {}, { t2: { title: 'Deux' }, t3: { trackNumber: '7' } })
    assert.deepEqual(trackField(album[1], edits, FIELD_BY_ID.title), { value: 'Deux', dirty: true })
    assert.deepEqual(trackField(album[0], edits, FIELD_BY_ID.title), { value: 'One', dirty: false })
    edits = revertTrackKeys(edits, 't2', FIELD_BY_ID.title.keys)
    assert.deepEqual(buildTagEdits(album, edits), [{ trackId: 't3', tags: { TRACKNUMBER: ['7'] } }])
  })
})

describe('reviewTagChanges', () => {
  it('reports per-track field changes with the number of tracks affected', () => {
    const edits = setFieldValues(album, {}, { t1: { title: 'Uno' }, t2: { title: 'Dos' } })
    assert.deepEqual(reviewTagChanges(album, edits, HIDDEN_RAW_KEYS), [
      { field: 'title', from: { value: '', mixed: true }, to: { value: '', mixed: true }, tracks: 2 },
    ])
  })

  it('reports a shared value change from its common original', () => {
    const edits = setField(album, {}, FIELD_BY_ID.album, 'Renamed')
    assert.deepEqual(reviewTagChanges(album, edits, HIDDEN_RAW_KEYS), [
      { field: 'album', from: { value: 'Synthetic', mixed: false }, to: { value: 'Renamed', mixed: false }, tracks: 3 },
    ])
  })

  it('lists the track total once even when it is written into the track number key', () => {
    const mp3 = [item('m1', { TRACKNUMBER: ['1'] }, 'mp3')]
    const edits = setField(mp3, {}, FIELD_BY_ID.trackTotal, '9')
    assert.deepEqual(buildTagEdits(mp3, edits), [{ trackId: 'm1', tags: { TRACKNUMBER: ['1/9'] } }])
    assert.deepEqual(
      reviewTagChanges(mp3, edits, HIDDEN_RAW_KEYS).map((c) => c.field),
      ['trackTotal'],
    )
  })

  it('lists a key a field edit cleans up even when no field value changes', () => {
    const flac = [item('f1', { TRACKNUMBER: ['3'], TRACKTOTAL: ['12'], TOTALTRACKS: ['12'] })]
    // Writing the same number drops the duplicate total, which saving would write.
    const edits = setField(flac, {}, FIELD_BY_ID.trackNumber, '3')
    assert.deepEqual(buildTagEdits(flac, edits), [{ trackId: 'f1', tags: { TOTALTRACKS: [] } }])
    assert.deepEqual(reviewTagChanges(flac, edits, HIDDEN_RAW_KEYS), [
      { key: 'TOTALTRACKS', from: { value: '12', mixed: false }, to: { value: '', mixed: false }, tracks: 1 },
    ])
  })

  it('reports deleted and added raw keys that no field edits', () => {
    let edits = setRawKey(album, {}, 'MOOD', [])
    edits = setRawKey(album, edits, 'ISRC', ['XX-ZZZ-00-00001'])
    assert.deepEqual(reviewTagChanges(album, edits, HIDDEN_RAW_KEYS), [
      { key: 'ISRC', from: { value: '', mixed: false }, to: { value: 'XX-ZZZ-00-00001', mixed: false }, tracks: 3 },
      { key: 'MOOD', from: { value: '', mixed: true }, to: { value: '', mixed: false }, tracks: 1 },
    ])
  })
})
