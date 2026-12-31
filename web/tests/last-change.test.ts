import assert from 'node:assert/strict'
import { after, test, type TestContext } from 'node:test'
import { setImmediate } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'

import { createServer } from 'vite'

import type { PlayableTrack } from '../src/features/player/types.ts'

const vite = await createServer({
  configFile: false,
  root: fileURLToPath(new URL('..', import.meta.url)),
  resolve: { alias: { '@': fileURLToPath(new URL('../src', import.meta.url)) } },
  server: { middlewareMode: true, ws: false },
  optimizeDeps: { noDiscovery: true },
  appType: 'custom',
})
after(() => vite.close())

const { ApiError } = await vite.ssrLoadModule('/src/lib/api/client.ts')
const { api } = await vite.ssrLoadModule('/src/lib/api/endpoints.ts')
const { queryClient } = await vite.ssrLoadModule('/src/lib/query-client.ts')
const { usePlayback, usePlayer } = await vite.ssrLoadModule('/src/features/player/store.ts')
const { QueueSync } = await vite.ssrLoadModule('/src/features/player/engine/queue-sync.ts')
const { ProgramResume } = await vite.ssrLoadModule('/src/features/player/engine/program-resume.ts')

const MINUTE = 60_000
const track = (id: string, more = {}) => ({ id, title: id, duration: 240, genres: [], ...more }) as unknown as PlayableTrack
const snapshot = (queue: PlayableTrack[], index = 0) => ({ queue, index, shuffle: false, originalQueue: null })
const outdated = () => new ApiError(409, 'outdated', 'something newer is stored; read it again')
const offline = () => new ApiError(0, 'network', 'offline')

/** The clock stands still but for `pass`. */
function clock(t: TestContext) {
  t.mock.timers.enable({ apis: ['Date', 'setTimeout'], now: Date.UTC(2026, 0, 1) })
  return { pass: (ms: number) => t.mock.timers.setTime(Date.now() + ms) }
}

interface Save { positionMs: number; ageMs: number; player: string }

function queueSync(t: TestContext, answers: (() => unknown)[] = []) {
  const { pass } = clock(t)
  const sent: Save[] = []
  t.mock.method(api.queue, 'save', async (body: Save) => {
    sent.push(body)
    const error = answers.shift()?.()
    if (error) throw error
  })
  usePlayer.getState().restoreQueue(snapshot([track('a'), track('b')]))
  usePlayback.getState().update({ currentTime: 85 })
  const sync = new QueueSync()
  t.after(() => {
    sync.dispose()
    usePlayer.setState({ isPlaying: false })
  })
  sync.enable()
  const at = (currentTime: number) => usePlayback.getState().update({ currentTime })
  return { sync, sent, pass, at, ages: () => sent.map((body) => body.ageMs) }
}

test('a playing queue is new, a paused one is as old as its last sound', async (t) => {
  const { sync, sent, pass, at } = queueSync(t)
  usePlayer.setState({ isPlaying: true })
  at(90)
  sync.tick()
  await sync.flush()
  assert.deepEqual([sent[0].ageMs, sent[0].player], [0, 'web'])

  at(100)
  sync.tick()
  usePlayer.setState({ isPlaying: false })
  pass(10_000)
  sync.schedule() // the pause itself
  await sync.flush()
  assert.equal(sent[1].ageMs, 10_000)
})

test('a player that has stalled is as old as its last sound, though it means to play', async (t) => {
  const { sync, sent, pass, at } = queueSync(t)
  usePlayer.setState({ isPlaying: true })
  at(90)
  sync.tick()
  pass(20 * MINUTE)
  sync.schedule()
  await sync.flush()
  assert.equal(sent[0].ageMs, 20 * MINUTE)
})

test('a queue save that failed keeps the time of the change', async (t) => {
  const { sync, pass, at, ages } = queueSync(t, [offline, offline])
  at(200)
  sync.scheduleSeek()
  pass(10_000)
  await sync.flush()
  pass(5 * MINUTE)
  await sync.flush()
  pass(MINUTE)
  await sync.flush(true)
  assert.deepEqual(ages(), [10_000, 5 * MINUTE + 10_000, 6 * MINUTE + 10_000])
  await sync.flush() // saved: nothing more to send
  assert.equal(ages().length, 3)
})

test('an outdated queue is not sent again until this tab plays or changes it', async (t) => {
  const { sync, sent, pass, at, ages } = queueSync(t, [outdated])
  at(200)
  sync.scheduleSeek()
  pass(MINUTE)
  await sync.flush()
  assert.deepEqual(ages(), [MINUTE])
  await sync.flush(true)
  assert.equal(sent.length, 1)
  assert.deepEqual(usePlayer.getState().queue.map((entry: PlayableTrack) => entry.id), ['a', 'b'])

  // The same position again, now as the latest word.
  sync.scheduleSeek()
  await sync.flush()
  assert.deepEqual(ages(), [MINUTE, 0])
})

test('a change made while a save is on its way does not count as older than that save', async (t) => {
  const { sync, pass, at, ages } = queueSync(t)
  const slow = Promise.withResolvers<void>()
  const save = api.queue.save
  let first = true
  t.mock.method(api.queue, 'save', async (body: Save) => {
    await save(body)
    if (first) await slow.promise
    first = false
  })
  at(100)
  sync.scheduleSeek()
  const saving = sync.flush()
  pass(1_000)
  at(300)
  sync.scheduleSeek()
  pass(4_000)
  slow.resolve() // The server may have dated it anywhere in these 5 seconds.
  await saving
  pass(10_000)
  await sync.flush()
  assert.deepEqual(ages(), [0, 10_000])
})

test('suggestions and refreshed track data are no change of the user', async (t) => {
  const { sync, sent, pass, ages } = queueSync(t)
  const player = usePlayer.getState()
  usePlayer.setState({ infinite: true, repeat: 'off' })
  t.after(usePlayer.subscribe((state: unknown, prev: unknown) => sync.queueChanged(state, prev)))
  t.after(() => usePlayer.setState({ infinite: false }))

  // Nobody has touched the queue since the page opened, so another device's may be newer.
  player.appendAuto([track('s')])
  await sync.flush(true)
  assert.deepEqual([usePlayer.getState().queue.length, sent.length], [3, 0])

  player.addToQueue([track('c')])
  await sync.flush()
  pass(MINUTE)
  player.appendAuto([track('s2')])
  player.patchTrack('a', { starred: true })
  await sync.flush()
  player.clearAuto()
  await sync.flush()
  pass(MINUTE)
  player.next()
  await sync.flush()
  assert.deepEqual(ages(), [0, MINUTE, 0, 0])
})

interface BookmarkWrite { kind: 'save' | 'delete'; positionMs?: number; ageMs: number }

async function programResume(t: TestContext, answers: (() => unknown)[] = []) {
  const { pass } = clock(t)
  const sent: BookmarkWrite[] = []
  const answer = (write: BookmarkWrite) => {
    sent.push(write)
    const error = answers.shift()?.()
    if (error) throw error
  }
  t.mock.method(api.bookmarks, 'list', async () => [{ trackId: 'episode', positionMs: 300_000 }])
  t.mock.method(api.bookmarks, 'save', async (trackId: string, body: { positionMs: number; ageMs: number }) => {
    answer({ kind: 'save', ...body })
    return { trackId, positionMs: body.positionMs, comment: '', createdAt: 1, updatedAt: 1 }
  })
  t.mock.method(api.bookmarks, 'delete', async (_: string, params: { ageMs: number }) => answer({ kind: 'delete', ...params }))
  const invalidated: string[] = []
  t.mock.method(queryClient, 'invalidateQueries', async ({ queryKey }: { queryKey: string[] }) => { invalidated.push(queryKey.join('/')) })
  const resume = new ProgramResume()
  t.after(() => usePlayer.setState({ isPlaying: false }))
  await resume.enter(track('episode', { program: true, albumId: 'show', duration: 1800 }))
  return { resume, sent, pass, invalidated }
}

test('a progress save that failed keeps the time the position was reached', async (t) => {
  const { resume, sent, pass } = await programResume(t, [offline])
  usePlayer.setState({ isPlaying: true })
  resume.tick(600, true)
  usePlayer.setState({ isPlaying: false })
  resume.stopped(601)
  await setImmediate()
  pass(30 * MINUTE)
  resume.flush(true)
  await setImmediate()
  assert.deepEqual(sent, [
    { kind: 'save', positionMs: 601_000, ageMs: 0 },
    { kind: 'save', positionMs: 601_000, ageMs: 30 * MINUTE },
  ])
})

test('pausing an episode that has stalled does not make its position new', async (t) => {
  const { resume, sent, pass } = await programResume(t)
  usePlayer.setState({ isPlaying: true })
  resume.tick(600, true)
  pass(30 * MINUTE)
  usePlayer.setState({ isPlaying: false })
  resume.stopped(600)
  await setImmediate()
  assert.deepEqual(sent, [{ kind: 'save', positionMs: 600_000, ageMs: 30 * MINUTE }])
})

test('an outdated position is given up, and the newer one is read', async (t) => {
  const { resume, sent, pass, invalidated } = await programResume(t, [offline, outdated])
  resume.stopped(1790) // the end: clears the bookmark
  await setImmediate()
  pass(MINUTE)
  resume.flush(true)
  await setImmediate()
  assert.deepEqual(sent.map((write) => [write.kind, write.ageMs]), [['delete', 0], ['delete', MINUTE]])
  assert.deepEqual(invalidated, ['programs', 'albums/show'])
  pass(MINUTE)
  resume.flush()
  await setImmediate()
  assert.equal(sent.length, 2)

  usePlayer.setState({ isPlaying: true })
  resume.tick(900, true)
  await setImmediate()
  assert.deepEqual(sent[2], { kind: 'save', positionMs: 900_000, ageMs: 0 })
})
