// Run with `pnpm test` (node --test).
import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import { isInstrumental, isInstrumentalTitle } from '../src/features/player/lib/instrumentals.ts'

describe('isInstrumentalTitle', () => {
  it('finds version markers in brackets, between dashes or tildes, and after a separator', () => {
    for (const title of [
      'Song (Instrumental)',
      'Song (instrumental ver.)',
      'Song [Inst.]',
      'Song (Inst)',
      'Song (TV Size Inst.)',
      'Song (Off Vocal Ver.)',
      'Song (off-vocal)',
      'Song -Instrumental-',
      'Song ~off vocal~',
      'Song 〜Off Vocal〜',
      'Song – Instrumental',
      'Song - Karaoke Version',
      'Song / off vocal',
      'Song (Original Karaoke)',
      'Song (Backing Track)',
      'Song (No Vocals)',
      'Song (Without Vocal)',
      'Song (Vocal Off)',
      'Song (MR)',
      'Song (Remastered) [Instrumental]',
      'Song (TV Size) - Instrumental',
      'Ｓｏｎｇ（Ｉｎｓｔｒｕｍｅｎｔａｌ）',
      '歌名 (伴奏)',
      '歌名（伴奏版）',
      '歌名【纯伴奏】',
      '歌名 - 伴奏',
      '歌名伴奏',
      '歌名 伴奏版',
      '歌名 (无人声版)',
      '歌名 (卡拉OK)',
      '曲名 (オリジナル・カラオケ)',
      '曲名 -off vocal-',
      '曲名 (オフボーカル)',
      '曲名 (インストゥルメンタル)',
      '曲名カラオケ版',
      '曲名 インスト ver.',
      '노래 (반주)',
      'Song Off Vocal',
      'Song Instrumental Ver.',
      'Song (Inst. [TV Size])',
      'Song [Off Vocal (Short)]',
      'Song (Instrumental Ver. 2)',
      'Song (Karaoke, Remastered)',
    ]) {
      assert.equal(isInstrumentalTitle(title), true, title)
    }
  })

  it('leaves titles alone that only look similar', () => {
    for (const title of [
      'Song',
      'Instrumental',
      '(Instrumental)',
      '伴奏',
      'Instrumental (Live)',
      'Karaoke (feat. Someone)',
      'Song Instrumental',
      'Example Karaoke',
      'Song (Instant Mix)',
      'Song (Acoustic)',
      'Song (TV Size)',
      'Song (Remix)',
      'Song (A Cappella)',
      'Mr. Example (Remix)',
      'Song (Mr. Edit)',
      'X-Ray - Y',
      '无伴奏合唱',
      '歌名 (无伴奏)',
      '纯音乐',
      '歌名 (纯音乐版)',
      // Ordinary titles that end in a marker word, and markers inside a name or credit.
      '曲名カラオケ',
      'ひとりカラオケ',
      '曲名インストゥルメンタル',
      'Song (feat. Karaoke Kid)',
      'Song (with The Instrumentals)',
      'Song (Live) - Instrumental Hall',
    ]) {
      assert.equal(isInstrumentalTitle(title), false, title)
    }
  })
})

describe('isInstrumental', () => {
  it('never counts radio or program episodes', () => {
    assert.equal(isInstrumental({ title: 'Song (Instrumental)' }), true)
    assert.equal(isInstrumental({ title: 'Song (Instrumental)', isRadio: true }), false)
    assert.equal(isInstrumental({ title: 'Song (Instrumental)', program: true }), false)
  })
})
