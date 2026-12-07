// Run with `pnpm test` (node --test).
// The live previews of Admin › Settings (rename pattern) and Maintenance › Groups (artist
// splitting) follow the server: these cases mirror internal/manage/pattern_test.go and
// internal/util/artists_test.go.
import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import { renderRenamePattern, type RenameValues } from '../src/features/admin/lib/rename-preview.ts'
import { splitArtists, splitSample } from '../src/features/manage/lib/artist-split.ts'

const empty: RenameValues = { title: '', artist: '', album: '', albumartist: '', genre: '', composer: '', track: 0, disc: 0, year: 0, multiDisc: false }
const base: RenameValues = {
  ...empty,
  title: 'Song Title',
  artist: 'Artist A',
  albumartist: 'Artist A',
  album: 'Album Title',
  genre: 'Pop',
  composer: 'Composer A',
  track: 1,
  disc: 1,
  year: 2024,
}
const multi: RenameValues = { ...base, multiDisc: true, disc: 2, track: 3 }
const DEFAULT = '{albumartist}/{album}/[{disc}-]{track:2} {title}'

describe('renderRenamePattern', () => {
  it('renders the default pattern, with the disc only for multi-disc albums', () => {
    assert.equal(renderRenamePattern(DEFAULT, base, 'flac'), 'Artist A/Album Title/01 Song Title.flac')
    assert.equal(renderRenamePattern(DEFAULT, multi, 'flac'), 'Artist A/Album Title/2-03 Song Title.flac')
    assert.equal(renderRenamePattern('[{disc:2}.]{track:3} {title}', multi, 'mp3'), '02.003 Song Title.mp3')
  })

  it('drops optional segments and folder levels whose tokens are empty', () => {
    assert.equal(renderRenamePattern('[{track:2} ]{title}', { ...empty, title: 'X' }, 'mp3'), 'X.mp3')
    assert.equal(renderRenamePattern('{artist}/[{year} - ]{album}/{title}', base, 'ogg'), 'Artist A/2024 - Album Title/Song Title.ogg')
    assert.equal(renderRenamePattern('{artist}/[{year} - ]{album}/{title}', { ...empty, artist: 'A', album: 'B', title: 'C' }, 'ogg'), 'A/B/C.ogg')
    assert.equal(renderRenamePattern('{genre}/{title}', { ...empty, title: 'x' }, 'mp3'), 'x.mp3')
    assert.equal(renderRenamePattern('[]{title}', base, 'mp3'), 'Song Title.mp3')
  })

  it('keeps values from creating folders and cleans each part like the server', () => {
    assert.equal(renderRenamePattern('{artist}/{title}', { ...empty, artist: 'EX/AMPLE', title: 'T.E.S.T.' }, 'mp3'), 'EX_AMPLE/T.E.S.T.mp3')
    assert.equal(renderRenamePattern('{title}', { ...empty, title: 'a<b>c:d"e|f?g*h\\i' }, 'mp3'), 'a_b_c_d_e_f_g_h_i.mp3')
    assert.equal(renderRenamePattern('{title}', { ...empty, title: 'a\tb\nc' }, 'mp3'), 'a_b_c.mp3')
    assert.equal(renderRenamePattern('{album}/{title}', { ...empty, album: 'Vol. 2...  ', title: '  x. ' }, 'mp3'), 'Vol. 2/x.mp3')
    assert.equal(renderRenamePattern('{album}/{title}', { ...empty, album: '..', title: 'x' }, 'mp3'), 'x.mp3')
    assert.equal(renderRenamePattern('{Artist} - {TITLE}', base, 'mp3'), 'Artist A - Song Title.mp3')
  })

  it('gives nothing for a pattern the server rejects or an empty file name', () => {
    for (const pattern of ['', '   ', 'plain text', '{title', 'title}', '{nope}', '[{title}', '{title}]', '[[{title}]]', '{title:2}', '{track:0}', '{track:x}', '{disc:10}']) {
      assert.equal(renderRenamePattern(pattern, base, 'mp3'), null, pattern)
    }
    assert.equal(renderRenamePattern('{title}', empty, 'mp3'), null)
  })
})

describe('splitArtists', () => {
  const seps = '/ & feat. 、 ,'

  it('splits on the separators, word separators only as whole words', () => {
    assert.deepEqual(splitArtists('Up/Down', '', ''), ['Up/Down'])
    assert.deepEqual(splitArtists('テスト歌手A、テスト歌手B', seps, ''), ['テスト歌手A', 'テスト歌手B'])
    assert.deepEqual(splitArtists('A feat. B', seps, ''), ['A', 'B'])
    assert.deepEqual(splitArtists('A (Feat. B)', seps, ''), ['A', 'B'])
    assert.deepEqual(splitArtists('A [feat. B & C]', seps, ''), ['A', 'B', 'C'])
    assert.deepEqual(splitArtists('Defeat.Me', seps, ''), ['Defeat.Me'])
    assert.deepEqual(splitArtists('(K)NoW_NAME', seps, ''), ['(K)NoW_NAME'])
    assert.deepEqual(splitArtists(' / ', seps, ''), [])
  })

  it('never splits a name kept whole where it fills a part', () => {
    const keep = ['Synthetic & Band', 'Up/Down', 'Wind, Rain & Fire', 'A & B', 'A & B & C'].join('\n')
    assert.deepEqual(splitArtists('Synthetic & Band', seps, keep), ['Synthetic & Band'])
    assert.deepEqual(splitArtists('synthetic & band feat. Guest', seps, keep), ['synthetic & band', 'Guest'])
    assert.deepEqual(splitArtists('Solo & Synthetic & Band', seps, keep), ['Solo', 'Synthetic & Band'])
    assert.deepEqual(splitArtists('Solo (feat. Synthetic & Band)', seps, keep), ['Solo', 'Synthetic & Band'])
    assert.deepEqual(splitArtists('Up/Down/Solo', seps, keep), ['Up/Down', 'Solo'])
    assert.deepEqual(splitArtists('A & B & C & D', seps, keep), ['A & B & C', 'D'])
    assert.deepEqual(splitArtists('Synthetic & Bandit', seps, keep), ['Synthetic', 'Bandit'])
    assert.deepEqual(splitArtists('New Synthetic & Band', seps, keep), ['New Synthetic', 'Band'])
    assert.deepEqual(splitArtists('Synthetic & Band', '', keep), ['Synthetic & Band'])
  })
})

describe('splitSample', () => {
  it('joins sample names with the configured separators, so each one shows in the preview', () => {
    assert.equal(splitSample('、 & feat.', ''), 'Artist A、Artist B & Artist C feat. Artist D')
    assert.deepEqual(splitArtists(splitSample('、 & feat.', ''), '、 & feat.', ''), ['Artist A', 'Artist B', 'Artist C', 'Artist D'])
  })

  it('shows the first name kept whole staying whole', () => {
    const sample = splitSample('& /', 'Example & Band\nUp/Down')
    assert.equal(sample, 'Artist A & Artist B / Example & Band')
    assert.deepEqual(splitArtists(sample, '& /', 'Example & Band\nUp/Down'), ['Artist A', 'Artist B', 'Example & Band'])
  })

  it('without separators, a tag naming several artists stays one artist', () => {
    const sample = splitSample('', '')
    assert.deepEqual(splitArtists(sample, '', ''), [sample])
  })
})
