// Run with `pnpm test` (node --test).
import assert from 'node:assert/strict'
import { after, test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { createServer } from 'vite'

import { pwaOptions } from '../pwa.config.ts'

const vite = await createServer({
  configFile: false,
  root: fileURLToPath(new URL('..', import.meta.url)),
  resolve: { alias: { '@': fileURLToPath(new URL('../src', import.meta.url)) } },
  server: { middlewareMode: true, ws: false },
  optimizeDeps: { noDiscovery: true },
  appType: 'custom',
})
after(() => vite.close())

const { api } = await vite.ssrLoadModule('/src/lib/api/endpoints.ts')
const { coverUrl } = await vite.ssrLoadModule('/src/lib/cover.ts')
const { browserTimeZone } = await vite.ssrLoadModule('/src/features/library/lib/queries.ts')

test('v1 serves everything but library management and administration', async (t) => {
  const asked: string[] = []
  t.mock.method(globalThis, 'fetch', async (url: string) => {
    asked.push(url)
    return new Response(null, { status: 204 })
  })
  await api.albums.list({ sort: 'name', limit: 5 })
  await api.manage.trash.list()
  await api.admin.users.list()
  assert.deepEqual(asked, ['/api/v1/albums?sort=name&limit=5', '/api/manage/trash', '/api/admin/users'])
  assert.deepEqual(
    [api.eventsUrl(), api.streamUrl('a', { format: 'raw' }), api.downloadUrl('a'), api.playlists.exportUrl('p'), api.manage.pictureUrl('a', 2)],
    ['/api/v1/events', '/api/v1/stream/a?format=raw', '/api/v1/download/a', '/api/v1/playlists/p/export', '/api/manage/tracks/a/picture?v=2'],
  )
})

test('the service worker keeps covers of both paths and nothing else', () => {
  const [rule, ...others] = pwaOptions.workbox?.runtimeCaching ?? []
  assert.equal(others.length, 0)
  const matches = rule.urlPattern as (at: { url: URL; sameOrigin: boolean }) => boolean
  const caches = (path: string, sameOrigin = true) => matches({ url: new URL(path, 'https://music.example.com'), sameOrigin })
  assert.equal(caches(coverUrl('al-1', 128)), true)
  assert.equal(caches('/api/cover/al-1?size=128'), true)
  for (const path of ['/api/v1/stream/cover', '/api/v1/events', '/api/v1/covers', '/api/v2/cover/al-1', '/x/api/cover/al-1']) {
    assert.equal(caches(path), false, path)
  }
  assert.equal(caches('/api/v1/cover/al-1', false), false)

  const denied = (path: string) => pwaOptions.workbox?.navigateFallbackDenylist?.some((rule) => rule.test(path))
  assert.equal(denied('/api/v1/playlists/p/export') && denied('/api/playlists/p/export'), true)
  assert.equal(denied('/albums'), false)
})

test('a time zone that no server knows is left out', (t) => {
  let timeZone = ''
  t.mock.method(Intl, 'DateTimeFormat', () => ({ resolvedOptions: () => ({ timeZone }) }))
  for (const [named, sent] of [['Asia/Tokyo', 'Asia/Tokyo'], ['UTC', 'UTC'], ['Etc/Unknown', ''], ['+08:00', ''], ['', '']]) {
    timeZone = named
    assert.equal(browserTimeZone(), sent, named)
  }
})
