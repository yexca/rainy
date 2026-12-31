// Run with `pnpm test` (node --test).
import assert from 'node:assert/strict'
import { after, beforeEach, test, type TestContext } from 'node:test'
import { setImmediate } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'

import { createServer } from 'vite'

import type { PlayableTrack } from '../src/features/player/types.ts'
import type { PlayReport } from '../src/lib/api/types.ts'

const vite = await createServer({
  configFile: false,
  root: fileURLToPath(new URL('..', import.meta.url)),
  resolve: { alias: { '@': fileURLToPath(new URL('../src', import.meta.url)) } },
  server: { middlewareMode: true, ws: false },
  optimizeDeps: { noDiscovery: true },
  appType: 'custom',
})
after(() => vite.close())

const data = new Map<string, string>()
const storage = {
  refuses: false,
  get length() { return data.size },
  key: (i: number) => [...data.keys()][i] ?? null,
  getItem: (key: string) => data.get(key) ?? null,
  setItem(key: string, value: string) {
    if (storage.refuses) throw new DOMException('', 'QuotaExceededError')
    data.set(key, value)
  },
  removeItem: (key: string) => { data.delete(key) },
}
Object.defineProperty(globalThis, 'localStorage', { configurable: true, value: storage })

const { api } = await vite.ssrLoadModule('/src/lib/api/endpoints.ts')
const { ApiError } = await vite.ssrLoadModule('/src/lib/api/client.ts')
const { authQueryKey, queryClient } = await vite.ssrLoadModule('/src/lib/query-client.ts')
const { runBeforeSignOut } = await vite.ssrLoadModule('/src/lib/session-reset.ts')
const { PlayReporter } = await vite.ssrLoadModule('/src/features/player/engine/play-reporter.ts')

// After the modules: some of them style a real page when they load.
const browser = new EventTarget()
Object.defineProperty(globalThis, 'window', { configurable: true, value: browser })
Object.defineProperty(globalThis, 'document', { configurable: true, value: new EventTarget() })

const signIn = (id: string) => queryClient.setQueryData(authQueryKey, { user: { id } })
const stored = () => [...data.entries()].filter(([key]) => key.startsWith('rainy.plays.'))
const offline = () => new ApiError(0, 'network', 'Failed to fetch')

beforeEach(() => {
  data.clear()
  storage.refuses = false
  signIn('u1')
})

function song(id: string, more: Partial<PlayableTrack> = {}): PlayableTrack {
  return { id, title: id, duration: 180, origin: 'user', ...more } as unknown as PlayableTrack
}

/** A server that takes every report until `server.answer` says otherwise. */
function serve(t: TestContext) {
  const server = { answer: async (): Promise<unknown> => ({ results: [] }) }
  const requests: PlayReport[][] = []
  t.mock.method(api, 'plays', ({ plays }: { plays: PlayReport[] }) => {
    requests.push(plays)
    return server.answer()
  })
  t.mock.method(api, 'nowPlaying', async () => undefined)
  return {
    server,
    requests,
    ids: () => requests.map((plays) => plays.map((play) => play.trackId)),
  }
}

/** The part of the player that reports, in a page of its own. `close` is a page that is gone without a word. */
function openPage(t: TestContext) {
  const reporter = new PlayReporter()
  reporter.start()
  const page = {
    reporter,
    play(entry: PlayableTrack, seconds: number) {
      reporter.enter(entry)
      reporter.onPlaying(0)
      for (let time = 1; time <= seconds; time++) reporter.onTime(time, true)
      reporter.save()
    },
    close: () => { for (const fn of reporter.cleanups.splice(0)) fn() },
  }
  t.after(page.close)
  return page
}

test('reports that did not arrive go with the next one, or are sent by the next page, the oldest first', async (t) => {
  const { server, ids, requests } = serve(t)
  server.answer = () => Promise.reject(offline())
  const page = openPage(t)
  page.play(song('a'), 10)
  page.play(song('b'), 20)
  await setImmediate()
  assert.deepEqual(ids(), [['a']])
  page.play(song('c'), 30)
  await setImmediate()
  assert.deepEqual(ids().at(-1), ['a', 'b'])
  page.close()

  server.answer = async () => ({ results: [] })
  openPage(t)
  await setImmediate()
  assert.deepEqual(ids().at(-1), ['a', 'b', 'c'])
  assert.deepEqual(requests.at(-1)?.map(({ listened, end }) => [listened, end]), [[10, 'other'], [20, 'other'], [30, undefined]])
  assert.deepEqual(stored(), [])
})

test('the answer decides what is sent again', async (t) => {
  const answers: [string, () => Promise<unknown>, boolean][] = [
    ['accepted', async () => ({ results: [] }), false],
    ['refused', () => Promise.reject(new ApiError(400, 'bad_request', '')), false],
    ['signed out', () => Promise.reject(new ApiError(401, 'unauthorized', '')), true],
    ['too many requests', () => Promise.reject(new ApiError(429, 'rate_limited', '')), true],
    ['broken server', () => Promise.reject(new ApiError(502, 'unavailable', '')), true],
    ['another page', async () => '<html>', true],
  ]
  for (const [name, answer, kept] of answers) {
    await t.test(name, async (t) => {
      data.clear()
      const { server } = serve(t)
      server.answer = answer
      const page = openPage(t)
      page.play(song('a'), 10)
      page.reporter.enter(undefined)
      await setImmediate()
      assert.equal(stored().length, kept ? 1 : 0)
    })
  }
})

test('a play that another tab sent before its end is reported to the end by its own', async (t) => {
  const { requests, ids } = serve(t)
  const first = openPage(t)
  first.play(song('a'), 10)
  // The second tab finds the play that goes on in the first and sends it as far as it got.
  const second = openPage(t)
  await setImmediate()
  assert.deepEqual([ids(), stored()], [[['a']], []])
  second.close()

  for (let time = 11; time <= 100; time++) first.reporter.onTime(time, true)
  first.reporter.enter(undefined)
  await setImmediate()
  const last = requests.at(-1)?.[0]
  assert.deepEqual([last?.id, last?.listened, last?.end], [requests[0][0].id, 100, 'other'])
  assert.deepEqual(stored(), [])
})

test('a play that goes on while its report is on the way keeps its newer one', async (t) => {
  const { server } = serve(t)
  const answer = Promise.withResolvers<unknown>()
  const page = openPage(t)
  page.play(song('a'), 10)
  server.answer = () => answer.promise
  browser.dispatchEvent(new Event('pagehide'))
  page.reporter.onTime(11, true)
  page.reporter.save()
  answer.resolve({ results: [] })
  await setImmediate()
  assert.deepEqual(stored().map(([, text]) => (JSON.parse(text) as PlayReport).listened), [11])
})

test('at most 200 reports wait, the newest, and go 100 at a time', async (t) => {
  const { server, ids } = serve(t)
  t.mock.timers.enable({ apis: ['Date'], now: 1000 })
  server.answer = () => Promise.reject(offline())
  const page = openPage(t)
  for (let i = 0; i < 205; i++) {
    t.mock.timers.tick(1000)
    page.play(song(`s${i}`), 1)
  }
  page.reporter.enter(undefined)
  await setImmediate()
  assert.equal(stored().length, 200)
  page.close()
  server.answer = async () => ({ results: [] })
  openPage(t)
  for (let i = 0; i < 4; i++) await setImmediate()
  const [one, two] = ids().slice(-2)
  assert.deepEqual([one.length, one[0], two.length, two.at(-1)], [100, 's5', 100, 's204'])
  assert.deepEqual(stored(), [])
})

test('without storage reports wait in the page', async (t) => {
  const { server, ids } = serve(t)
  storage.refuses = true
  server.answer = () => Promise.reject(offline())
  const page = openPage(t)
  page.play(song('a'), 10)
  page.play(song('b'), 10)
  await setImmediate()
  server.answer = async () => ({ results: [] })
  page.reporter.enter(undefined)
  await setImmediate()
  assert.deepEqual(ids().at(-1), ['a', 'b'])
})

test('reports are sent for the user who listened only', async (t) => {
  const { server, ids } = serve(t)
  server.answer = () => Promise.reject(new ApiError(401, 'unauthorized', ''))
  const page = openPage(t)
  page.play(song('a'), 10)
  page.reporter.enter(undefined)
  await setImmediate()
  page.close()

  server.answer = async () => ({ results: [] })
  signIn('u2')
  const other = openPage(t)
  other.play(song('b'), 10)
  other.reporter.enter(undefined)
  await setImmediate()
  assert.deepEqual(ids().slice(1), [['b']])
  other.close()

  signIn('u1')
  openPage(t)
  await setImmediate()
  assert.deepEqual(ids().at(-1), ['a'])
})

test('signing out sends what is left and stores nothing, even when the server does not answer', async (t) => {
  for (const answers of [true, false]) {
    await t.test(answers ? 'answered' : 'no answer', async (t) => {
      const { server, requests } = serve(t)
      t.mock.timers.enable({ apis: ['setTimeout'] })
      if (!answers) server.answer = () => new Promise(() => undefined)
      const page = openPage(t)
      page.play(song('a'), 10)
      let done = false
      const leaving = runBeforeSignOut().then(() => { done = true })
      await setImmediate()
      assert.deepEqual(requests[0].map(({ trackId, end }) => [trackId, end]), [['a', 'other']])
      assert.equal(done, answers)
      t.mock.timers.tick(3000)
      await leaving
      assert.deepEqual(stored(), [])
    })
  }
})

test('a show is read again once the play of its episode arrived', async (t) => {
  const { server } = serve(t)
  const answer = Promise.withResolvers<unknown>()
  server.answer = () => answer.promise
  queryClient.setQueryData(['albums', 'show'], { id: 'show' })
  const page = openPage(t)
  page.play(song('episode', { program: true, albumId: 'show' }), 100)
  page.reporter.enter(undefined)
  await setImmediate()
  assert.equal(queryClient.getQueryState(['albums', 'show']).isInvalidated, false)
  answer.resolve({ results: [] })
  await setImmediate()
  assert.equal(queryClient.getQueryState(['albums', 'show']).isInvalidated, true)
})
