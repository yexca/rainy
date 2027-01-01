import assert from 'node:assert/strict'
import { after, test } from 'node:test'
import { setImmediate } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'

import { createServer } from 'vite'

import type { PlayableTrack } from '../src/features/player/types.ts'
import type { NextInput } from '../src/lib/api/types.ts'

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
  t.mock.method(api.recommend, 'next', (_query: unknown, options?: { signal?: AbortSignal }) => new Promise<{ tracks: PlayableTrack[] }>((resolve) => {
    requests.push({ signal: options?.signal, resolve: (tracks) => resolve({ tracks }) })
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

/** Each song with how it ended, and `?` where the time it was heard is not known. */
function ends({ queue, current }: NextInput): string[] {
  return queue.map(({ trackId, end, listened }, i) =>
    `${i === current ? '>' : ''}${trackId}${listened === undefined ? '?' : ''}${end ? ` ${end}` : ''}`)
}

test('a request tells how each song ended, and a skip asks at most once', async (t) => {
  const { InfiniteRefill } = await vite.ssrLoadModule('/src/features/player/engine/infinite.ts')
  const { usePlaybackPrefs } = await vite.ssrLoadModule('/src/features/player/prefs.ts')
  const requests: NextInput[] = []
  t.mock.method(api.recommend, 'next', async (query: NextInput) => {
    requests.push(query)
    return { tracks: [] } // nothing found: the queue stays as it is
  })
  const suggestions = ['s1', 's2', 's3', 's4', 's5'].map((id) => ({ ...track(id), autoAdded: true }))
  usePlayer.getState().restoreQueue(snapshot([track('a'), track('b'), ...suggestions]))
  usePlayer.setState({ infinite: true, repeat: 'off' })
  const refill = new InfiniteRefill()
  t.after(() => {
    refill.dispose()
    usePlayer.setState({ infinite: false })
    usePlaybackPrefs.getState().resetPrefs()
  })
  refill.start()
  const player = usePlayer.getState()

  player.onTrackEnded() // a
  player.onTrackEnded() // b
  player.next() // s1
  player.next() // s2
  await setImmediate()
  assert.deepEqual(requests.map(ends), [['a finished', 'b finished', 's1 next', 's2 next', '>s3', 's4', 's5']])
  assert.deepEqual(requests[0].queue.map(({ origin }) => origin), [undefined, undefined, 'auto', 'auto', 'auto', 'auto', 'auto'])
  assert.deepEqual([requests[0].limit, requests[0].similarTo, requests[0].filter], [10, null, { skipLongTracks: true, longTrackMinutes: 10, skipInstrumentals: true }])
  usePlaybackPrefs.getState().setPrefs({ skipInstrumentals: false, skipLongTracks: false })

  // Changes that are not a move in the queue ask nothing.
  player.setVolume(0.5)
  player.patchTrack('s2', { starred: true })
  await setImmediate()
  assert.equal(requests.length, 1)

  player.next() // s3
  await setImmediate()
  player.next() // s4
  await setImmediate()
  assert.equal(requests.length, 3)
  for (let i = 0; i < 3; i++) player.next() // s5, the last: stays there, waiting for more
  await setImmediate()
  assert.equal(usePlayer.getState().index, 6)
  assert.equal(requests.length, 3)
  assert.deepEqual(ends(requests[2]), ['a finished', 'b finished', 's1 next', 's2 next', 's3 next', 's4 next', '>s5'])
  assert.deepEqual(requests[2].filter, { skipLongTracks: false, longTrackMinutes: 10, skipInstrumentals: false })
})

test('after a reload it is not known how long the songs before the current one were heard', async (t) => {
  const { InfiniteRefill } = await vite.ssrLoadModule('/src/features/player/engine/infinite.ts')
  const requests: NextInput[] = []
  t.mock.method(api.recommend, 'next', async (query: NextInput) => {
    requests.push(query)
    return { tracks: [] }
  })
  const refill = new InfiniteRefill()
  usePlayer.setState({ infinite: true, repeat: 'off' })
  t.after(() => {
    refill.dispose()
    usePlayer.setState({ infinite: false })
  })
  usePlayer.getState().restoreQueue(snapshot([track('a'), { ...track('s1'), autoAdded: true }, track('b')], 2))
  refill.start()
  await setImmediate()
  assert.deepEqual(requests.map(ends), [['a?', 's1?', '>b']])
})

test('similar songs follow the chosen one until other songs are played, whatever infinite mode does', async (t) => {
  const { InfiniteRefill } = await vite.ssrLoadModule('/src/features/player/engine/infinite.ts')
  const requests: (NextInput & { signal?: AbortSignal; resolve: (songs: PlayableTrack[]) => void })[] = []
  t.mock.method(api.recommend, 'next', (query: NextInput, options?: { signal?: AbortSignal }) =>
    new Promise<{ tracks: PlayableTrack[] }>((resolve) => {
      requests.push({ ...query, signal: options?.signal, resolve: (tracks) => resolve({ tracks }) })
    }))
  const player = usePlayer.getState()
  const queued = () => usePlayer.getState().queue.map((entry: PlayableTrack) => entry.id)
  player.restoreQueue(snapshot([track('before'), track('x'), track('after')], 1))
  usePlayer.setState({ infinite: false, repeat: 'all' })
  const refill = new InfiniteRefill()
  t.after(() => {
    refill.dispose()
    player.clearQueue()
  })
  refill.start()
  const entry = usePlayer.getState().queue[1]

  // The current song plays on: only what follows it is replaced.
  player.playSimilar(track('x'))
  assert.deepEqual(queued(), ['before', 'x'])
  assert.equal(usePlayer.getState().queue[1], entry)
  assert.deepEqual([usePlayer.getState().index, usePlayer.getState().isPlaying, usePlayer.getState().repeat], [1, true, 'off'])
  requests[0].resolve(['a', 'b', 'c'].map(track))
  await setImmediate()
  assert.deepEqual(queued(), ['before', 'x', 'a', 'b', 'c'])
  assert.deepEqual([requests.length, ends(requests[0]), requests[0].similarTo], [1, ['before?', '>x'], 'x'])

  // Another song replaces the queue, and the request for the one before is given up.
  player.playSimilar(track('a'))
  player.playSimilar(track('y'))
  assert.equal(requests[1].signal?.aborted, true)
  requests[1].resolve([track('late')])
  requests[2].resolve([track('d')])
  await setImmediate()
  assert.deepEqual(queued(), ['y', 'd'])
  assert.equal(usePlayer.getState().infinite, false)

  player.playTracks([track('z')])
  assert.equal(usePlayer.getState().similarTo, null)
  await setImmediate()
  assert.deepEqual(queued(), ['z'])
})

test('stopping similar songs drops those that have not played, and leaves the current one', () => {
  const player = usePlayer.getState()
  player.playSimilar(track('x'))
  player.appendAuto(['a', 'b'].map(track))
  player.addToQueue([track('mine')])
  player.next()
  player.stopSimilar()
  const { queue, index, similarTo, isPlaying } = usePlayer.getState()
  assert.deepEqual([queue.map((entry: PlayableTrack) => entry.id), index, similarTo, isPlaying], [['x', 'mine'], 1, null, true])
  player.clearQueue()
})

test('similar songs go on after a reload', async (t) => {
  const { restorePlayerQueue } = await vite.ssrLoadModule('/src/features/player/engine/restore.ts')
  const { saveQueue } = await vite.ssrLoadModule('/src/features/player/lib/queue-storage.ts')
  t.after(() => {
    data.clear()
    usePlayer.getState().clearQueue()
  })
  for (const similarTo of [{ id: 'x', title: 'X' }, null]) {
    saveQueue({ ...snapshot([track('x')]), similarTo }, '')
    usePlayer.getState().clearQueue()
    await restorePlayerQueue(new AbortController().signal, () => false)
    assert.deepEqual(usePlayer.getState().similarTo, similarTo)
  }
})

test('a song restored in its middle counts as heard up to there', async (t) => {
  const { restorePlayerQueue } = await vite.ssrLoadModule('/src/features/player/engine/restore.ts')
  const { savePosition, saveQueue } = await vite.ssrLoadModule('/src/features/player/lib/queue-storage.ts')
  const { factsOf } = await vite.ssrLoadModule('/src/features/player/lib/play-facts.ts')
  t.after(() => data.clear())
  for (const position of [130, 10]) {
    const queue = [track('a'), track('b')]
    saveQueue(snapshot(queue), '')
    savePosition(queue[0], 0, position)
    usePlayer.getState().clearQueue()
    await restorePlayerQueue(new AbortController().signal, () => false)
    usePlayer.getState().next()
    assert.deepEqual(factsOf(usePlayer.getState().queue[0]), { listened: position, earlier: true, end: 'next' })
  }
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
      { trackIds: ['song'], segments: [0], currentId: 'song', currentIndex: 0, positionMs: 87_000, ageMs: 0, player: 'web' },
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
