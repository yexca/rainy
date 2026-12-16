import assert from 'node:assert/strict'
import { after, test } from 'node:test'
import { setImmediate } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'

import { createServer } from 'vite'

import type { PlayableTrack } from '../src/features/player/types.ts'

// Load the actual player modules with the app's alias and TSX resolution.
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
  getItem: (key: string) => data.get(key) ?? null,
  setItem: (key: string, value: string) => { data.set(key, value) },
  removeItem: (key: string) => { data.delete(key) },
}

function replaceGlobal(key: string, value: unknown): () => void {
  const descriptor = Object.getOwnPropertyDescriptor(globalThis, key)
  Object.defineProperty(globalThis, key, { configurable: true, value })
  return () => {
    if (descriptor) Object.defineProperty(globalThis, key, descriptor)
    else Reflect.deleteProperty(globalThis, key)
  }
}

const restoreStorage = replaceGlobal('localStorage', storage)
after(restoreStorage)

const { api } = await vite.ssrLoadModule('/src/lib/api/endpoints.ts')
const { usePlayback, usePlayer } = await vite.ssrLoadModule('/src/features/player/store.ts')

function track(id: string): PlayableTrack {
  return { id, title: id, duration: 180, genres: [] } as unknown as PlayableTrack
}

function snapshot(queue: PlayableTrack[], index = 0) {
  return { queue, index, shuffle: false, originalQueue: null }
}

test('infinite mode requests fresh suggestions after being turned off and back on', async (t) => {
  const { InfiniteRefill } = await vite.ssrLoadModule('/src/features/player/engine/infinite.ts')
  const requests: { signal?: AbortSignal; resolve: (songs: PlayableTrack[]) => void }[] = []
  t.mock.method(api.recommend, 'mix', (_query: unknown, options?: { signal?: AbortSignal }) => new Promise<PlayableTrack[]>((resolve) => {
    requests.push({ signal: options?.signal, resolve })
  }))

  usePlayer.getState().restoreQueue(snapshot([track('seed')]))
  usePlayer.setState({ infinite: false, repeat: 'off' })
  const toggle = () => usePlayer.getState().toggleInfinite()
  const queued = () => usePlayer.getState().queue.map((entry: PlayableTrack) => entry.id)
  const refill = new InfiniteRefill()
  t.after(() => refill.dispose())
  refill.start()

  toggle()
  assert.equal(requests.length, 1)
  toggle()
  assert.equal(requests[0].signal?.aborted, true)
  toggle()
  assert.equal(requests.length, 2)

  requests[0].resolve([track('expired')])
  await setImmediate()
  assert.deepEqual(queued(), ['seed'])
  assert.equal(requests[1].signal?.aborted, false)
  requests[1].resolve(['a', 'b', 'c', 'd'].map(track))
  await setImmediate()
  assert.deepEqual(queued(), ['seed', 'a', 'b', 'c', 'd'])

  toggle()
  assert.deepEqual(queued(), ['seed'])
  toggle()
  assert.equal(requests.length, 3)
})

test('leaving the page after a paused seek flushes the new position', async (t) => {
  const { PlayerEngine } = await vite.ssrLoadModule('/src/features/player/engine/engine.ts')
  class IdleAudio extends EventTarget {
    paused = true
    volume = 1
    setAttribute() {}
    hasAttribute() { return false }
    pause() {}
    remove() {}
  }
  const page = new EventTarget()
  const restoreWindow = replaceGlobal('window', page)
  const restoreDocument = replaceGlobal('document', Object.assign(new EventTarget(), {
    body: { appendChild() {} },
    createElement: () => new IdleAudio(),
  }))
  const saves = t.mock.method(api.queue, 'save', async () => undefined)
  const engine = new PlayerEngine()
  try {
    usePlayer.getState().restoreQueue(snapshot([track('song')]))
    usePlayback.getState().update({ currentTime: 85, duration: 180 })
    engine.start()
    await setImmediate()

    page.dispatchEvent(new Event('pagehide'))
    assert.equal(saves.mock.callCount(), 0)
    usePlayback.getState().seek(87)
    assert.equal(saves.mock.callCount(), 0)
    page.dispatchEvent(new Event('pagehide'))
    assert.equal(saves.mock.callCount(), 1)
    assert.deepEqual(saves.mock.calls[0].arguments, [
      { trackIds: ['song'], segments: [0], currentId: 'song', currentIndex: 0, positionMs: 87_000 },
      { keepalive: true },
    ])
  } finally {
    engine.dispose()
    restoreDocument()
    restoreWindow()
  }
})

for (const outcome of ['acknowledged', 'response lost'] as const) {
  test(`the last paused seek is saved after a pending request (${outcome})`, async (t) => {
    const { QueueSync } = await vite.ssrLoadModule('/src/features/player/engine/queue-sync.ts')
    const sent: { positionMs: number; keepalive?: boolean }[] = []
    const first = Promise.withResolvers<void>()
    t.mock.method(api.queue, 'save', (body: { positionMs: number }, options?: { keepalive?: boolean }) => {
      sent.push({ positionMs: body.positionMs, keepalive: options?.keepalive })
      return sent.length === 1 ? first.promise : Promise.resolve()
    })

    usePlayer.getState().restoreQueue(snapshot([track('song')]))
    usePlayback.getState().update({ currentTime: 85 })
    const sync = new QueueSync()
    t.after(() => sync.dispose())
    sync.enable()

    usePlayback.getState().update({ currentTime: 87 })
    sync.scheduleSeek()
    const inFlight = sync.flush()
    assert.deepEqual(sent, [{ positionMs: 87_000, keepalive: false }])

    usePlayback.getState().update({ currentTime: 85 })
    sync.scheduleSeek()
    const pageHide = sync.flush(true)
    void sync.flush() // An additional flush must preserve the pending keepalive.
    assert.equal(sent.length, 1)
    if (outcome === 'acknowledged') first.resolve()
    else first.reject(new Error('Mock connection closed after saving'))
    await Promise.all([inFlight, pageHide])
    assert.deepEqual(sent, [
      { positionMs: 87_000, keepalive: false },
      { positionMs: 85_000, keepalive: true },
    ])
  })
}

test('saving a compact mixed queue preserves the second occurrence and its position', async (t) => {
  const { loadQueue, savePosition, saveQueue } = await vite.ssrLoadModule('/src/features/player/lib/queue-storage.ts')
  const save = storage.setItem
  t.mock.method(storage, 'setItem', (key: string, value: string) => {
    if (key === 'rainy.queue' && JSON.parse(value).kind === 'full') {
      throw new DOMException('Storage is full', 'QuotaExceededError')
    }
    save(key, value)
  })

  const song = track('song')
  const queue = [song, { ...track('radio'), isRadio: true }, { ...song }]
  saveQueue(snapshot(queue, 2), 'listener')
  savePosition(queue[2], 2, 87)
  assert.deepEqual(loadQueue(), {
    kind: 'ids', userId: 'listener', ids: ['song', 'song'], segments: [0, 0], index: 1, position: 87,
  })

  // Legacy compact snapshots still use their saved index for the position.
  data.set('rainy.queue', JSON.stringify({ v: 1, kind: 'ids', userId: 'listener', ids: ['song'], index: 0 }))
  savePosition(song, 0, 23)
  assert.deepEqual(loadQueue(), {
    kind: 'ids', userId: 'listener', ids: ['song'], segments: undefined, index: 0, position: 23,
  })
})
