// Run with `pnpm test` (node --test).
import assert from 'node:assert/strict'
import { after, afterEach, beforeEach, test, type TestContext } from 'node:test'
import { setTimeout } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'

import { createServer } from 'vite'

import type { Preferences } from '../src/lib/api/types.ts'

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
Object.defineProperty(globalThis, 'localStorage', {
  configurable: true,
  value: {
    getItem: (key: string) => data.get(key) ?? null,
    setItem: (key: string, value: string) => { data.set(key, value) },
    removeItem: (key: string) => { data.delete(key) },
  },
})

const { api } = await vite.ssrLoadModule('/src/lib/api/endpoints.ts')
const { authQueryKey, queryClient } = await vite.ssrLoadModule('/src/lib/query-client.ts')
const { runSessionReset } = await vite.ssrLoadModule('/src/lib/session-reset.ts')
const { usePlaybackPrefs } = await vite.ssrLoadModule('/src/features/player/prefs.ts')
const { saveSkipPrefs, SkipPrefsSync } = await vite.ssrLoadModule('/src/features/player/engine/skip-prefs.ts')

type Skips = Omit<Preferences, 'updatedAt'>
const DEFAULTS: Skips = { skipLongTracks: true, longTrackMinutes: 10, skipInstrumentals: true }

/** What the browser has after a start with these saved prefs. */
async function startWith(state: Record<string, unknown>, version: number): Promise<void> {
  data.set('rainy.playback', JSON.stringify({ state, version }))
  await usePlaybackPrefs.persist.rehydrate()
}

const shown = (): Skips => {
  const { skipLongTracks, longTrackMinutes, skipInstrumentals } = usePlaybackPrefs.getState()
  return { skipLongTracks, longTrackMinutes, skipInstrumentals }
}

/** An account; `refuses` makes it refuse changes, `silent` give no answer, and `delay` answer later. */
function account(t: TestContext, stored: Partial<Preferences> = {}) {
  const server = {
    prefs: { ...DEFAULTS, updatedAt: 0, ...stored } as Preferences,
    refuses: false,
    silent: false,
    delay: 0,
    changes: [] as Partial<Skips>[],
  }
  t.mock.method(api.me.preferences, 'get', async () => {
    const answer = { ...server.prefs }
    if (server.silent) throw new Error('silent')
    if (server.delay > 0) await setTimeout(server.delay)
    return answer
  })
  t.mock.method(api.me.preferences, 'update', async (patch: Partial<Skips>) => {
    server.changes.push(patch)
    await setTimeout(5)
    if (server.refuses) throw new Error('refused')
    server.prefs = { ...server.prefs, ...patch, updatedAt: server.prefs.updatedAt + 1 }
    return { ...server.prefs }
  })
  return server
}

let sync: { start(): void; dispose(): void } | undefined
async function open(): Promise<void> {
  sync = new SkipPrefsSync()
  sync!.start()
  await setTimeout(40)
}

beforeEach(async () => {
  queryClient.clear()
  queryClient.setQueryData(authQueryKey, { demo: false })
  await startWith({ ...DEFAULTS, unsaved: null }, 2)
})
afterEach(() => { sync?.dispose(); sync = undefined })

test('the account decides what the player skips', async (t) => {
  const server = account(t, { skipLongTracks: false, longTrackMinutes: 20, updatedAt: 5 })
  await open()
  assert.deepEqual(shown(), { skipLongTracks: false, longTrackMinutes: 20, skipInstrumentals: true })
  assert.deepEqual(server.changes, [])
})

test('what this browser had chosen goes to an account without a choice, once', async (t) => {
  await startWith({ quality: '192', ...DEFAULTS, longTrackMinutes: 25, skipInstrumentals: false }, 1)
  const chosen = { skipLongTracks: true, longTrackMinutes: 25, skipInstrumentals: false }
  runSessionReset() // signing in clears what the last user had, but not this
  const server = account(t)
  server.refuses = true
  await open()
  assert.deepEqual([server.changes, shown()], [[chosen], chosen], 'kept while the account cannot be changed')
  sync?.dispose()

  server.refuses = false
  queryClient.removeQueries({ queryKey: ['preferences'] })
  await open()
  assert.deepEqual([server.changes.length, server.prefs.updatedAt, shown()], [2, 1, chosen])
  assert.equal(usePlaybackPrefs.getState().unsaved, null)
  assert.equal(usePlaybackPrefs.getState().quality, '192')
})

test('an account with a choice keeps it, and a browser with the defaults sends nothing', async (t) => {
  await startWith({ ...DEFAULTS, skipInstrumentals: false }, 1)
  let server = account(t, { updatedAt: 3 })
  await open()
  assert.deepEqual([server.changes, shown(), usePlaybackPrefs.getState().unsaved], [[], DEFAULTS, null])
  sync?.dispose()

  t.mock.restoreAll()
  queryClient.removeQueries({ queryKey: ['preferences'] })
  await startWith({ ...DEFAULTS }, 1)
  server = account(t)
  await open()
  assert.deepEqual([server.changes, shown()], [[], DEFAULTS])
})

test('changes apply at once, reach the account in order, and refresh the picks', async (t) => {
  const server = account(t)
  await open()
  queryClient.setQueryData(['random', 'picks'], { quick: [] })
  const saves = [saveSkipPrefs({ skipInstrumentals: false }), saveSkipPrefs({ longTrackMinutes: 30 }), saveSkipPrefs({ skipInstrumentals: true })]
  const now = { skipLongTracks: true, longTrackMinutes: 30, skipInstrumentals: true }
  assert.deepEqual(shown(), now)
  await saves[0]
  assert.deepEqual(shown(), now, 'an answer does not undo the changes after it')
  await Promise.all(saves)
  assert.deepEqual(server.changes, [{ skipInstrumentals: false }, { longTrackMinutes: 30 }, { skipInstrumentals: true }])
  assert.deepEqual([shown(), server.prefs.updatedAt], [now, 3])
  assert.equal(queryClient.getQueryState(['random', 'picks'])?.isInvalidated, true)
})

test('a change the account refuses is undone', async (t) => {
  const server = account(t, { longTrackMinutes: 20, updatedAt: 1 })
  server.refuses = true
  await assert.rejects(saveSkipPrefs({ skipLongTracks: false })) // before the account answered
  assert.deepEqual(shown(), DEFAULTS)
  await open()
  await assert.rejects(saveSkipPrefs({ skipLongTracks: false }))
  assert.deepEqual(shown(), { ...DEFAULTS, longTrackMinutes: 20 })
})

test('a first change keeps the other choices of this browser', async (t) => {
  await startWith({ ...DEFAULTS, longTrackMinutes: 25 }, 1)
  const server = account(t)
  await Promise.all([saveSkipPrefs({ longTrackMinutes: 40 }), saveSkipPrefs({ skipInstrumentals: false })])
  assert.deepEqual(server.prefs, { skipLongTracks: true, longTrackMinutes: 40, skipInstrumentals: false, updatedAt: 2 })
})

test('a first change leaves the choice of the account as it is', async (t) => {
  await startWith({ ...DEFAULTS, longTrackMinutes: 25 }, 1)
  const server = account(t, { skipInstrumentals: false, updatedAt: 3 })
  server.silent = true
  await assert.rejects(saveSkipPrefs({ skipLongTracks: false }))
  assert.deepEqual(server.changes, [], 'nothing is sent while the choice of the account is unknown')
  assert.equal(usePlaybackPrefs.getState().unsaved?.longTrackMinutes, 25)

  server.silent = false
  server.delay = 30
  sync = new SkipPrefsSync()
  sync!.start()
  await saveSkipPrefs({ skipLongTracks: false }) // before the account answered
  const now = { skipLongTracks: false, longTrackMinutes: 10, skipInstrumentals: false }
  assert.deepEqual([server.changes, server.prefs], [[{ skipLongTracks: false }], { ...now, updatedAt: 4 }])
  assert.deepEqual([shown(), usePlaybackPrefs.getState().unsaved], [now, null])
})

test('what this browser had chosen gives way to a choice made elsewhere since', async (t) => {
  await startWith({ ...DEFAULTS, longTrackMinutes: 25 }, 1)
  const server = account(t)
  server.refuses = true
  await open()
  assert.equal(server.changes.length, 1)

  server.refuses = false
  server.prefs = { ...DEFAULTS, skipInstrumentals: false, updatedAt: 3 }
  await queryClient.refetchQueries({ queryKey: ['preferences'] })
  await setTimeout(40)
  assert.deepEqual([server.changes.length, server.prefs.updatedAt], [1, 3])
  assert.deepEqual([shown(), usePlaybackPrefs.getState().unsaved], [{ ...DEFAULTS, skipInstrumentals: false }, null])
})

test('an answer from before a change does not undo it', async (t) => {
  const server = account(t, { updatedAt: 1 })
  await open()
  server.delay = 30
  const save = saveSkipPrefs({ skipInstrumentals: false })
  await setTimeout(1)
  const refetch = queryClient.refetchQueries({ queryKey: ['preferences'] }) // the page got the focus back
  await save
  await refetch
  await setTimeout(60)
  assert.deepEqual([server.prefs.skipInstrumentals, shown().skipInstrumentals], [false, false])
})

test('the account still decides after a refused change that came before its answer', async (t) => {
  const server = account(t, { skipLongTracks: false, longTrackMinutes: 30, updatedAt: 2 })
  server.refuses = true
  server.delay = 30
  sync = new SkipPrefsSync()
  sync!.start()
  await assert.rejects(saveSkipPrefs({ skipInstrumentals: false }))
  await setTimeout(60)
  assert.deepEqual(shown(), { skipLongTracks: false, longTrackMinutes: 30, skipInstrumentals: true })
})

test('the next user starts from the defaults, and a demo keeps changes to the browser', async (t) => {
  const server = account(t)
  await saveSkipPrefs({ skipLongTracks: false })
  runSessionReset()
  assert.deepEqual(shown(), DEFAULTS)

  queryClient.setQueryData(authQueryKey, { demo: true })
  await open()
  await saveSkipPrefs({ skipInstrumentals: false })
  assert.deepEqual([shown().skipInstrumentals, server.changes.length], [false, 1])
})
