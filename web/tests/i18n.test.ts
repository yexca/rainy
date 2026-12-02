// Run with `pnpm test` (node --test).
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { describe, it } from 'node:test'

import { LANGUAGES, NAMESPACES, resolveLanguage, resolveLocale } from '../src/lib/i18n-locales.ts'

function flatten(obj: Record<string, unknown>, prefix = ''): Map<string, unknown> {
  const out = new Map<string, unknown>()
  for (const [k, v] of Object.entries(obj)) {
    const key = prefix ? `${prefix}.${k}` : k
    if (v && typeof v === 'object' && !Array.isArray(v)) {
      for (const [ck, cv] of flatten(v as Record<string, unknown>, key)) out.set(ck, cv)
    } else {
      out.set(key, v)
    }
  }
  return out
}

const placeholders = (s: string) => [...s.matchAll(/\{\{[^}]+\}\}/g)].map((m) => m[0]).sort()
const tags = (s: string) => [...s.matchAll(/<\/?[a-zA-Z0-9_-]+\s*\/?>/g)].map((m) => m[0]).sort()
const renameTokens = (s: string) => [...s.matchAll(/(?<!\{)\{[a-zA-Z0-9_]+\}(?!\})/g)].map((m) => m[0]).sort()

function loadLocale(lng: string, ns: string): Map<string, unknown> {
  const file = new URL(`../src/locales/${lng}/${ns}.json`, import.meta.url)
  return flatten(JSON.parse(readFileSync(file, 'utf8')) as Record<string, unknown>)
}

describe('language and locale resolution', () => {
  it('resolves supported languages and regional variants with English fallback', () => {
    assert.equal(resolveLanguage('zh'), 'zh')
    assert.equal(resolveLanguage('zh-CN'), 'zh')
    assert.equal(resolveLanguage('zh-Hans-CN'), 'zh')
    assert.equal(resolveLanguage('ja'), 'ja')
    assert.equal(resolveLanguage('ja-JP'), 'ja')
    assert.equal(resolveLanguage('JA-jp'), 'ja')
    assert.equal(resolveLanguage('en'), 'en')
    assert.equal(resolveLanguage('en-US'), 'en')
    assert.equal(resolveLanguage('fr-FR'), 'en')
    assert.equal(resolveLanguage(''), 'en')
    assert.equal(resolveLanguage(undefined), 'en')
  })

  it('maps languages to BCP-47 tags for document lang and Intl formatters', () => {
    assert.equal(resolveLocale('zh'), 'zh-CN')
    assert.equal(resolveLocale('zh-TW'), 'zh-CN')
    assert.equal(resolveLocale('ja'), 'ja')
    assert.equal(resolveLocale('ja-JP'), 'ja')
    assert.equal(resolveLocale('en'), 'en')
    assert.equal(resolveLocale('de'), 'en')
  })
})

describe('locale bundles', () => {
  it('ships every namespace for every declared language', () => {
    for (const { code } of LANGUAGES) {
      for (const ns of NAMESPACES) {
        const map = loadLocale(code, ns)
        assert.ok(map.size > 0, `${code}/${ns}.json should not be empty`)
      }
    }
  })

  it('keeps Japanese translations in exact key, placeholder, and tag parity with English', () => {
    for (const ns of NAMESPACES) {
      const en = loadLocale('en', ns)
      const ja = loadLocale('ja', ns)
      const missing = [...en.keys()].filter((k) => !ja.has(k))
      const extra = [...ja.keys()].filter((k) => !en.has(k))
      assert.deepEqual(missing, [], `ja/${ns}.json missing keys`)
      assert.deepEqual(extra, [], `ja/${ns}.json has extra keys`)

      for (const [key, enVal] of en) {
        const jaVal = ja.get(key)
        assert.equal(Array.isArray(jaVal), Array.isArray(enVal), `ja/${ns}.json ${key} type mismatch`)
        if (Array.isArray(enVal)) {
          assert.equal((jaVal as unknown[]).length, enVal.length, `ja/${ns}.json ${key} array length mismatch`)
          for (const item of jaVal as unknown[]) {
            assert.equal(typeof item, 'string')
            assert.ok((item as string).trim().length > 0, `ja/${ns}.json ${key} has empty array item`)
          }
          continue
        }
        assert.equal(typeof jaVal, 'string')
        assert.ok((jaVal as string).trim().length > 0, `ja/${ns}.json ${key} is empty`)
        assert.deepEqual(placeholders(jaVal as string), placeholders(enVal as string), `ja/${ns}.json ${key} placeholder mismatch`)
        assert.deepEqual(tags(jaVal as string), tags(enVal as string), `ja/${ns}.json ${key} tag mismatch`)
        assert.deepEqual(renameTokens(jaVal as string), renameTokens(enVal as string), `ja/${ns}.json ${key} token mismatch`)
      }
    }
  })
})
