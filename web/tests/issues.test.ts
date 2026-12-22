// Run with `pnpm test` (node --test).
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { describe, it } from 'node:test'

import { issueMessage } from '../src/features/manage/lib/issues.ts'
import type { Issue, Track } from '../src/lib/api/types.ts'

const track = (over: Partial<Track> = {}) =>
  ({ id: 't', title: 'Song', artist: 'Singer', album: 'Album', path: 'Singer/Song.mp3', discNumber: 1, trackNumber: 2, ...over }) as Track
const issue = (over: Partial<Issue>): Issue => ({ key: 'k', type: 'missing_tags', message: 'English text', tracks: [track()], ...over })

describe('issueMessage', () => {
  it('names the tags as editor fields, and keeps a key the editor does not have', () => {
    assert.deepEqual(issueMessage(issue({ fields: ['TITLE', 'TRACKNUMBER'] })), {
      key: 'missing_tags',
      fields: [{ id: 'title' }, { id: 'trackNumber' }],
    })
    assert.deepEqual(issueMessage(issue({ type: 'encoding', encoding: 'GBK', fields: ['ALBUMARTIST', 'MOOD'] })), {
      key: 'encoding',
      values: { encoding: 'GBK' },
      fields: [{ id: 'albumArtist' }, { key: 'MOOD' }],
    })
  })

  it('says what the repeated songs of an album share', () => {
    const tracks = [track(), track({ id: 'u' })]
    const shared = (over: Partial<Issue>) => issueMessage(issue({ type: 'album_duplicates', tracks, ...over }))
    assert.deepEqual(shared({ shared: 'title' }), { key: 'sharedTitle', values: { count: 2, title: 'Song' } })
    assert.deepEqual(shared({ shared: 'number' }), { key: 'sharedDiscTrack', values: { count: 2, disc: 1, track: 2 } })
    assert.deepEqual(shared({ shared: 'number', tracks: tracks.map((tr) => ({ ...tr, discNumber: 0 })) }), {
      key: 'sharedTrack',
      values: { count: 2, track: 2 },
    })
    assert.deepEqual(shared({ shared: 'either' }), { key: 'sharedEither', values: { count: 2 } })
  })

  it('has wording in every language for every issue, with the values it is given', () => {
    const pair = [track(), track({ id: 'u' })]
    const issues: Issue[] = [
      issue({ fields: ['TITLE'] }),
      issue({}),
      issue({ type: 'encoding', encoding: 'GBK', fields: ['TITLE'] }),
      issue({ type: 'no_cover' }),
      issue({ type: 'missing_files' }),
      issue({ type: 'duplicates', tracks: pair }),
      issue({ type: 'album_duplicates', shared: 'title', tracks: pair }),
      issue({ type: 'album_duplicates', shared: 'number', tracks: pair }),
      issue({ type: 'album_duplicates', shared: 'number', tracks: pair.map((tr) => ({ ...tr, discNumber: 0 })) }),
      issue({ type: 'album_duplicates', shared: 'either', tracks: pair }),
    ]
    for (const lng of ['en', 'zh', 'ja']) {
      const file = new URL(`../src/locales/${lng}/manage.json`, import.meta.url)
      const texts = (JSON.parse(readFileSync(file, 'utf8')) as { doctor: { message: Record<string, string> } }).doctor.message
      for (const is of issues) {
        const { key, values, fields } = issueMessage(is)
        const text = values && 'count' in values ? texts[`${key}_other`] : texts[key]
        assert.ok(text, `${lng} doctor.message.${key}`)
        const used = [...text.matchAll(/\{\{(\w+)\}\}/g)].map((m) => m[1]).sort()
        assert.deepEqual(used, [...Object.keys(values ?? {}), ...(fields ? ['fields'] : [])].sort(), `${lng} doctor.message.${key} values`)
      }
    }
  })
})
