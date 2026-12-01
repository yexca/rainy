// Run with `pnpm test` (node --test). Synthetic tracks and lyrics only.
import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import {
  audioFilename,
  initialLyricsDraft,
  lyricsDirtyState,
  lyricsResolution,
  lyricsSaveSteps,
  sidecarFilename,
  transferLyrics,
} from '../src/features/manage/lib/lyrics-draft.ts'

function track(overrides: Partial<Parameters<typeof initialLyricsDraft>[0]> = {}) {
  return {
    lyrics: '',
    lrc: null as string | null,
    lrcFile: '',
    lrcShared: false,
    lyricsPriority: 'lrc' as const,
    file: { path: 'Artist/Album/01 Demo Song.flac' },
    ...overrides,
  }
}

describe('initialLyricsDraft', () => {
  it('focuses the effective source when both embedded and sidecar lyrics exist', () => {
    const lrcFirst = initialLyricsDraft(
      track({ lyrics: 'embedded', lrc: '[00:01.00]sidecar', lrcFile: '01 Demo Song.lrc', lyricsPriority: 'lrc' }),
    )
    assert.deepEqual(lrcFirst, { active: 'lrc', embedded: 'embedded', lrc: '[00:01.00]sidecar' })

    const embeddedFirst = initialLyricsDraft(
      track({ lyrics: 'embedded', lrc: '[00:01.00]sidecar', lrcFile: '01 Demo Song.lrc', lyricsPriority: 'embedded' }),
    )
    assert.deepEqual(embeddedFirst, { active: 'embedded', embedded: 'embedded', lrc: '[00:01.00]sidecar' })
  })

  it('focuses whichever source has content, defaulting to embedded when both are empty', () => {
    assert.equal(initialLyricsDraft(track({ lyrics: 'only embedded' })).active, 'embedded')
    assert.equal(initialLyricsDraft(track({ lrc: '[00:01.00]only lrc', lrcFile: '01 Demo Song.lrc' })).active, 'lrc')
    assert.equal(initialLyricsDraft(track()).active, 'embedded')
  })
})

describe('lyricsResolution', () => {
  it('reports the effective file and whether the viewed source is shadowed', () => {
    const item = track({
      lyrics: 'embedded',
      lrc: '[00:01.00]sidecar',
      lrcFile: '01 Demo Song.LRC',
      lyricsPriority: 'lrc',
    })
    const draft = initialLyricsDraft(item)
    const onLrc = lyricsResolution(item, draft)
    assert.equal(onLrc.bothExist, true)
    assert.equal(onLrc.effective, 'lrc')
    assert.equal(onLrc.shadowed, false)
    assert.equal(onLrc.effectiveFile, '01 Demo Song.LRC')

    const onEmbedded = lyricsResolution(item, { ...draft, active: 'embedded' })
    assert.equal(onEmbedded.effective, 'lrc')
    assert.equal(onEmbedded.shadowed, true)
    assert.equal(onEmbedded.effectiveFile, '01 Demo Song.LRC')
  })

  it('respects embedded priority and derives default filenames', () => {
    const item = track({
      lyrics: 'embedded',
      lrc: '[00:01.00]sidecar',
      lyricsPriority: 'embedded',
    })
    const onLrc = lyricsResolution(item, { active: 'lrc', embedded: 'embedded', lrc: '[00:01.00]sidecar' })
    assert.equal(onLrc.effective, 'embedded')
    assert.equal(onLrc.shadowed, true)
    assert.equal(onLrc.effectiveFile, '01 Demo Song.flac')
    assert.equal(audioFilename(item), '01 Demo Song.flac')
    assert.equal(sidecarFilename(item), '01 Demo Song.lrc')
  })
})

describe('lyricsDirtyState and lyricsSaveSteps', () => {
  it('tracks independent dirty states and orders writes before removals', () => {
    const item = track({ lrc: '[00:01.00]sidecar', lrcFile: '01 Demo Song.lrc' })
    const init = initialLyricsDraft(item)
    assert.deepEqual(lyricsDirtyState(item, init), { embedded: false, lrc: false, any: false })

    // Move .lrc to embedded: embedded must be written before .lrc is removed.
    const moved = transferLyrics(init, 'lrc', false)
    assert.equal(moved.active, 'embedded')
    assert.equal(moved.embedded, '[00:01.00]sidecar')
    assert.equal(moved.lrc, '')
    assert.deepEqual(lyricsDirtyState(item, moved), { embedded: true, lrc: true, any: true })
    assert.deepEqual(lyricsSaveSteps(item, moved), [
      { target: 'embedded', text: '[00:01.00]sidecar' },
      { target: 'lrc', text: '' },
    ])

    // Shared .lrc copies without removing the sidecar.
    const copied = transferLyrics(init, 'lrc', true)
    assert.equal(copied.lrc, '[00:01.00]sidecar')
    assert.deepEqual(lyricsSaveSteps(item, copied), [{ target: 'embedded', text: '[00:01.00]sidecar' }])
  })

  it('moves embedded to .lrc with write-before-clear ordering', () => {
    const item = track({ lyrics: '[00:02.00]embedded' })
    const moved = transferLyrics(initialLyricsDraft(item), 'embedded', false)
    assert.equal(moved.active, 'lrc')
    assert.deepEqual(lyricsSaveSteps(item, moved), [
      { target: 'lrc', text: '[00:02.00]embedded' },
      { target: 'embedded', text: '' },
    ])
  })
})
