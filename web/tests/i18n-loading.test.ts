// The languages loaded on demand: startup, switching, and chunks that cannot be loaded.
import assert from 'node:assert/strict'
import { after, beforeEach, test } from 'node:test'
import { fileURLToPath } from 'node:url'

import type { i18n as I18n } from 'i18next'
import { toast } from 'sonner'
import { createServer } from 'vite'

/** Languages whose chunk fails to load, or waits until released. */
const broken = new Set<string>()
const held = new Map<string, Promise<void>>()

const vite = await createServer({
  configFile: false,
  root: fileURLToPath(new URL('..', import.meta.url)),
  resolve: { alias: { '@': fileURLToPath(new URL('../src', import.meta.url)) } },
  server: { middlewareMode: true, ws: false },
  optimizeDeps: { noDiscovery: true },
  // Bundled, so every load() below starts with a fresh i18next instance.
  ssr: { noExternal: ['i18next'] },
  appType: 'custom',
  plugins: [
    {
      name: 'test:locale-chunks',
      async load(id) {
        const lng = /\/locales\/(\w+)\.ts$/.exec(id)?.[1]
        if (!lng) return
        await held.get(lng)
        if (broken.has(lng)) throw new Error(`${lng} is gone`)
      },
    },
  ],
})
after(() => vite.close())

const data = new Map<string, string>()
Object.defineProperty(globalThis, 'localStorage', {
  configurable: true,
  value: {
    getItem: (key: string) => data.get(key) ?? null,
    setItem: (key: string, value: string) => { data.set(key, value) },
    removeItem: (key: string) => { data.delete(key) },
  },
})
Object.defineProperty(globalThis, 'window', { configurable: true, value: globalThis })
// sonner dismisses a toast in the next frame.
Object.defineProperty(globalThis, 'requestAnimationFrame', { configurable: true, value: (run: () => void) => setTimeout(run) })

interface App {
  i18n: I18n
  i18nReady: Promise<void>
  currentLanguage: () => string
  setLanguage: (lng: string) => Promise<void>
}

/** A page load with the saved language `saved`. */
async function load(saved: string): Promise<App> {
  data.clear()
  data.set('rainy.lang', saved)
  vite.moduleGraph.invalidateAll()
  const app = await vite.ssrLoadModule('/src/lib/i18n.ts')
  return { i18n: app.default, i18nReady: app.i18nReady, currentLanguage: app.currentLanguage, setLanguage: app.setLanguage }
}

const cancel = (i18n: I18n) => i18n.t('common:actions.cancel')

beforeEach(() => {
  broken.clear()
  held.clear()
})

test('is ready in the saved language, without loading the others', async () => {
  const { i18n, i18nReady, currentLanguage } = await load('ja')
  await i18nReady
  assert.equal(currentLanguage(), 'ja')
  assert.equal(cancel(i18n), 'キャンセル')
  assert.equal(i18n.hasResourceBundle('zh', 'common'), false)
})

test('starts in English and keeps the saved choice when its chunk is gone', async () => {
  broken.add('zh')
  const { i18n, i18nReady, currentLanguage } = await load('zh')
  await i18nReady
  assert.equal(currentLanguage(), 'en')
  assert.equal(cancel(i18n), 'Cancel')
  assert.equal(data.get('rainy.lang'), 'zh')
})

test('switches and saves only once the strings are there', async () => {
  const { i18n, i18nReady, setLanguage } = await load('en')
  await i18nReady
  let release = () => {}
  held.set('zh', new Promise((resolve) => { release = resolve }))
  const switched = setLanguage('zh')
  assert.equal(i18n.language, 'en')
  assert.equal(data.get('rainy.lang'), 'en')
  i18n.on('languageChanged', () => assert.equal(cancel(i18n), '取消'))
  release()
  await switched
  assert.equal(cancel(i18n), '取消')
  assert.equal(data.get('rainy.lang'), 'zh')
})

test('stays in the current language when the new one cannot be loaded, and can retry', async () => {
  const { i18n, i18nReady, setLanguage } = await load('en')
  await i18nReady
  broken.add('ja')
  await setLanguage('ja')
  assert.equal(i18n.language, 'en')
  assert.equal(data.get('rainy.lang'), 'en')
  assert.ok(toast.getToasts().some((entry) => 'title' in entry && entry.title === "Couldn't load 日本語"))

  broken.clear()
  await setLanguage('ja')
  assert.equal(cancel(i18n), 'キャンセル')
})

test('the last language picked wins over a slower one', async () => {
  const { i18n, i18nReady, setLanguage } = await load('en')
  await i18nReady
  let release = () => {}
  held.set('zh', new Promise((resolve) => { release = resolve }))
  const slow = setLanguage('zh')
  await setLanguage('ja')
  release()
  await slow
  assert.equal(i18n.language, 'ja')
  assert.equal(data.get('rainy.lang'), 'ja')
})
