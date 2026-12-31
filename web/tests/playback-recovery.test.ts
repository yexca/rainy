import assert from 'node:assert/strict'
import { after, beforeEach, test, type TestContext } from 'node:test'
import { setImmediate } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'

import { toast } from 'sonner'
import { createServer } from 'vite'

import { probeDelay, recoveryStep, serverStateOf, type PlaybackFailure } from '../src/features/player/lib/connection-loss.ts'
import type { PlayableTrack } from '../src/features/player/types.ts'
import type { PlayReport } from '../src/lib/api/types.ts'

const NETWORK = 2
const DECODE = 3
const UNSUPPORTED = 4 // also what browsers report for a refused connection

// ---- decisions --------------------------------------------------------------------------------

test('only an answer from the server says that the file is at fault', () => {
  assert.equal(serverStateOf(401), 'signedOut')
  for (const status of [400, 403, 404, 429]) assert.equal(serverStateOf(status), 'ready', String(status))
  // No answer, an answer that is not ours (a page with status 200), and a proxy whose backend is down.
  for (const status of [undefined, 0, 200, 500, 502, 503, 504]) assert.equal(serverStateOf(status), 'unreachable', String(status))
})

test('a failed entry is waited for, tried once more, or skipped', () => {
  const failure: PlaybackFailure = { key: 'q1', time: 60, undecodable: false, live: false }
  const step = recoveryStep
  assert.equal(step('unreachable', failure, false, null), 'wait')
  assert.equal(step('unreachable', { ...failure, undecodable: true }, true, null), 'wait')
  assert.equal(step('signedOut', failure, true, null), 'stop')
  assert.equal(step('ready', failure, true, { key: 'q1', time: 60 }), 'reload')

  assert.equal(step('ready', failure, false, null), 'reload')
  assert.equal(step('ready', failure, false, { key: 'q1', time: 58 }), 'skip')
  assert.equal(step('ready', failure, false, { key: 'q1', time: 20 }), 'reload', 'it played on since the last reload')
  assert.equal(step('ready', failure, false, { key: 'q0', time: 60 }), 'reload')
  assert.equal(step('ready', { ...failure, undecodable: true }, false, null), 'skip')
  assert.equal(step('ready', { ...failure, live: true }, false, null), 'skip')
})

test('an unreachable server is asked less and less often, at least every 15 seconds', () => {
  assert.deepEqual([0, 1, 2, 3, 4, 50].map((n) => probeDelay(n, 1)), [1000, 2000, 4000, 8000, 15_000, 15_000])
  assert.equal(probeDelay(0, 0), 500)
  assert.equal(probeDelay(50, 0), 7500)
})

// ---- the engine -------------------------------------------------------------------------------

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

class FakeAudio extends EventTarget {
  paused = true
  ended = false
  volume = 1
  readyState = 0
  currentTime = 0
  duration = Number.NaN
  playbackRate = 1
  buffered = { length: 0 }
  error: { code: number } | null = null
  /** Every source set, to count loads. */
  readonly sources: string[] = []
  rejectPlay: (error: unknown) => void = () => undefined
  private source: string | null = null

  get src() { return this.source ?? '' }
  set src(url: string) {
    this.source = url
    this.sources.push(url)
    this.load()
  }
  setAttribute() {}
  getAttribute(name: string) { return name === 'src' ? this.source : null }
  hasAttribute(name: string) { return name === 'src' && this.source !== null }
  removeAttribute(name: string) { if (name === 'src') this.source = null }
  load() {
    this.readyState = 0
    this.currentTime = 0
    this.duration = Number.NaN
    this.error = null
  }
  play() {
    this.paused = false
    return new Promise<void>((_resolve, reject) => { this.rejectPlay = reject })
  }
  pause() { this.paused = true }
  remove() {}
  canPlayType() { return 'maybe' }

  emit(type: string) { this.dispatchEvent(new Event(type)) }
  /** The source loads and plays. */
  begin(duration = 180) {
    // Browsers report a new source's 0 before its metadata.
    this.emit('timeupdate')
    this.readyState = 4
    this.duration = duration
    this.emit('loadedmetadata')
    this.emit('playing')
  }
  progress(time: number) {
    this.currentTime = time
    this.emit('timeupdate')
  }
  fail(code = UNSUPPORTED) {
    this.error = { code }
    this.emit('error')
  }
}

const elements: FakeAudio[] = []
const page = Object.assign(new EventTarget(), { setTimeout: () => 0, clearTimeout() {} })
const doc = Object.assign(new EventTarget(), {
  visibilityState: 'visible',
  body: { appendChild() {} },
  createElement() {
    const el = new FakeAudio()
    elements.push(el)
    return el
  },
})
const data = new Map<string, string>()
const globals: Record<string, unknown> = {
  localStorage: {
    getItem: (key: string) => data.get(key) ?? null,
    setItem: (key: string, value: string) => { data.set(key, value) },
    removeItem: (key: string) => { data.delete(key) },
  },
  HTMLMediaElement: { HAVE_NOTHING: 0, HAVE_METADATA: 1 },
  MediaError: { MEDIA_ERR_ABORTED: 1, MEDIA_ERR_NETWORK: NETWORK, MEDIA_ERR_DECODE: DECODE },
}
for (const [key, value] of Object.entries(globals)) Object.defineProperty(globalThis, key, { configurable: true, value })

const { api } = await vite.ssrLoadModule('/src/lib/api/endpoints.ts')
const { ApiError } = await vite.ssrLoadModule('/src/lib/api/client.ts')
const { usePlayback, usePlayer } = await vite.ssrLoadModule('/src/features/player/store.ts')
const { usePlaybackPrefs } = await vite.ssrLoadModule('/src/features/player/prefs.ts')
const { useStopTimer } = await vite.ssrLoadModule('/src/features/player/stop-timer.ts')
const { PlayerEngine } = await vite.ssrLoadModule('/src/features/player/engine/engine.ts')
const { queryClient } = await vite.ssrLoadModule('/src/lib/query-client.ts')
const { StopTimerEngine } = await vite.ssrLoadModule('/src/features/player/engine/stop-timer.ts')
const { factsOf } = await vite.ssrLoadModule('/src/features/player/lib/play-facts.ts')

// The modules are loaded without them, as in the other tests: browser features count as missing.
Object.defineProperty(globalThis, 'window', { configurable: true, value: page })
Object.defineProperty(globalThis, 'document', { configurable: true, value: doc })

beforeEach(() => {
  elements.length = 0
  usePlaybackPrefs.setState({ quality: 'original', preloadNext: true, replayGain: 'off' })
})

function track(id: string, more: Partial<PlayableTrack> = {}): PlayableTrack {
  return { id, title: id, duration: 180, genres: [], suffix: 'mp3', codec: 'mp3', bitrate: 256, bitDepth: 0, ...more } as unknown as PlayableTrack
}

const offline = () => new ApiError(0, 'network', 'Failed to fetch')

/** A playing engine whose server answers as `server.answer` says. */
async function player(t: TestContext, queue: PlayableTrack[]) {
  t.mock.timers.enable({ apis: ['setTimeout'] })
  const server = { answer: (): Promise<unknown> => Promise.resolve({ id: 'listener' }) }
  const probes = t.mock.method(api.me, 'get', () => server.answer())
  t.mock.method(api.queue, 'save', async () => undefined)
  const reports: (PlayReport & { keepalive?: boolean })[] = []
  t.mock.method(api, 'plays', async ({ plays }: { plays: PlayReport[] }, { keepalive }: { keepalive?: boolean } = {}) => {
    reports.push(...plays.map((play) => (keepalive ? { ...play, keepalive } : play)))
    return { results: [] }
  })
  const announced: string[] = []
  t.mock.method(api, 'nowPlaying', async ({ trackId }: { trackId: string }) => { announced.push(trackId) })
  const errors = t.mock.method(toast, 'error', () => 'player-error')
  const dismissals = t.mock.method(toast, 'dismiss', () => 'player-error')

  usePlayer.setState({ repeat: 'off', infinite: false })
  usePlayer.getState().restoreQueue({ queue, index: 0, shuffle: false, originalQueue: null })
  usePlayback.getState().update({ currentTime: 0, duration: 0, buffering: false })
  const engine = new PlayerEngine()
  engine.start()
  await setImmediate()
  let disposed = false
  const dispose = () => {
    if (!disposed) engine.dispose()
    disposed = true
  }
  t.after(dispose)
  usePlayer.getState().play()

  return {
    server,
    probes,
    errors,
    dismissals,
    dispose,
    /** The plays reported so far. */
    reports,
    /** They, as `song seconds end`. */
    told: () => reports.map(({ trackId, listened, end }) => [trackId, listened, end].filter((v) => v !== undefined).join(' ')),
    announced,
    el: elements[0],
    spare: elements[1],
    goDown: () => { server.answer = () => Promise.reject(offline()) },
    comeBack: () => { server.answer = () => Promise.resolve({ id: 'listener' }) },
    /** Longer than any wait between two questions. */
    async wait() {
      t.mock.timers.tick(15_000)
      await setImmediate()
    },
    state() {
      const { queue: entries, index, isPlaying } = usePlayer.getState()
      return { id: entries[index]?.id, isPlaying, time: usePlayback.getState().currentTime }
    },
  }
}

test('a stopped server keeps the song and its position, and playback goes on when it returns', async (t) => {
  const p = await player(t, [track('a'), track('b'), track('c')])
  p.el.begin()
  p.el.progress(73)
  p.goDown()
  p.el.fail(NETWORK)
  assert.equal(usePlayback.getState().buffering, true)
  await setImmediate()
  for (let i = 0; i < 5; i++) await p.wait()

  assert.deepEqual(p.state(), { id: 'a', isPlaying: true, time: 73 })
  assert.equal(p.el.sources.length, 1, 'nothing is loaded while the server is away')
  assert.equal(p.errors.mock.callCount(), 1, 'the listener is told once')
  assert.equal(p.dismissals.mock.callCount(), 0)

  p.comeBack()
  await p.wait()
  assert.equal(p.el.sources.length, 2)
  p.el.begin()
  assert.equal(p.el.currentTime, 73)
  assert.deepEqual(p.state(), { id: 'a', isPlaying: true, time: 73 })
  assert.equal(p.dismissals.mock.callCount(), 1)
  const asked = p.probes.mock.callCount()
  await p.wait()
  assert.equal(p.probes.mock.callCount(), asked, 'a server that answers is left alone')
})

test('a refused connection at the start of a song does not skip it', async (t) => {
  const p = await player(t, [track('a'), track('b')])
  p.goDown()
  p.el.fail(UNSUPPORTED)
  await setImmediate()
  await p.wait()
  assert.deepEqual(p.state(), { id: 'a', isPlaying: true, time: 0 })
})

test('songs that cannot be played are skipped, and playback stops after three in a row', async (t) => {
  const p = await player(t, ['a', 'b', 'c', 'd'].map((id) => track(id)))
  const seen: string[] = []
  for (let i = 0; i < 6; i++) {
    seen.push(p.state().id)
    p.el.fail(UNSUPPORTED)
    await setImmediate()
  }
  assert.deepEqual(seen, ['a', 'a', 'b', 'b', 'c', 'c'], 'one more try each, in case the connection was only interrupted')
  assert.deepEqual(p.state(), { id: 'c', isPlaying: false, time: 0 })
  assert.equal(p.errors.mock.callCount(), 3)
  assert.equal(usePlayback.getState().buffering, false)
})

// ---- what is told of each play ----------------------------------------------------------------

const factsOfQueue = () => usePlayer.getState().queue.map((entry: PlayableTrack) => factsOf(entry))

/** Restores a queue once the engine runs, as at startup, and plays it. */
function restoreAndPlay(queue: PlayableTrack[]) {
  usePlayer.getState().restoreQueue({ queue, index: 0, shuffle: false, originalQueue: null })
  usePlayer.getState().play()
}

/** Plays from `from` to `to` seconds in ticks like a browser's. */
function listen(el: FakeAudio, from: number, to: number) {
  for (let time = from; time <= to; time++) el.progress(time)
}

test('a play tells what was really listened to, and that the listener moved on', async (t) => {
  const p = await player(t, ['a', 'b', 'c', 'd'].map((id) => track(id)))
  p.el.begin()
  listen(p.el, 0, 10)
  usePlayback.getState().seek(100)
  listen(p.el, 100, 115)
  usePlayer.getState().next()
  p.el.begin()
  listen(p.el, 0, 31)
  usePlayer.getState().patchTrack('b', { starred: true })
  usePlayer.getState().next()
  await setImmediate()
  assert.deepEqual(p.told(), ['a 25 next', 'b 31 next'])

  // Going back is not moving on, and a song skipped before can still be listened to.
  p.el.begin()
  listen(p.el, 0, 5)
  usePlayer.getState().prev()
  listen(p.el, 0, 1)
  usePlayer.getState().prev()
  assert.deepEqual(p.told().slice(2), ['c 6 other'])
  usePlayer.getState().jumpTo(0)
  p.el.begin()
  listen(p.el, 0, 31)
  usePlayer.getState().jumpTo(3)
  assert.deepEqual(factsOfQueue().map(({ listened }: { listened: number }) => listened), [31, 31, 6, 0])
})

test('a play is reported when it ends, and as far as it got when the page is left', async (t) => {
  const p = await player(t, [track('a'), track('b')])
  const leave = () => page.dispatchEvent(new Event('pagehide'))
  const started = Date.now()
  p.el.begin()
  leave()
  listen(p.el, 0, 100)
  assert.deepEqual([p.told(), p.announced], [[], ['a']])
  leave()
  doc.visibilityState = 'hidden'
  t.after(() => { doc.visibilityState = 'visible' })
  doc.dispatchEvent(new Event('visibilitychange'))
  assert.deepEqual(p.told(), ['a 100'], 'told once, though the page is hidden and closed')
  listen(p.el, 101, 180)
  p.el.emit('ended')
  assert.deepEqual(p.told(), ['a 100', 'a 180 finished'])
  const [first, last] = p.reports
  assert.deepEqual([first.keepalive, last.keepalive, first.id], [true, undefined, last.id])
  assert.ok(first.startedAt >= started && first.startedAt <= Date.now() && first.startedAt === last.startedAt)
})

test('every pass of a repeated song is a play of its own', async (t) => {
  const p = await player(t, [track('a'), track('b')])
  usePlayer.setState({ repeat: 'one' })
  p.el.begin()
  for (let pass = 0; pass < 2; pass++) {
    listen(p.el, 0, 180)
    p.el.emit('ended')
    p.el.emit('playing')
  }
  listen(p.el, 0, 5)
  usePlayer.getState().next()
  await setImmediate()
  assert.deepEqual(p.told(), ['a 180 finished', 'a 180 finished', 'a 5 other'], 'the last pass is no skip: it was heard before')
  assert.equal(new Set(p.reports.map(({ id }) => id)).size, 3)
  assert.deepEqual(p.announced, ['a', 'a', 'a'])
})

test('a song that goes on after a reload, or gives way to another queue, was not skipped', async (t) => {
  data.set('rainy.queue', JSON.stringify({ v: 1, kind: 'full', userId: '', queue: [track('a'), track('b')], index: 0, shuffle: false, original: null }))
  data.set('rainy.queue.position', JSON.stringify({ id: 'a', index: 0, time: 10 }))
  t.after(() => data.clear())
  const p = await player(t, [])
  assert.deepEqual(p.state(), { id: 'a', isPlaying: true, time: 10 })
  p.el.begin()
  listen(p.el, 11, 15)
  usePlayer.getState().next()
  p.el.begin()
  listen(p.el, 0, 5)
  usePlayer.getState().playTracks([track('c')], undefined, { from: '/songs' })
  await setImmediate()
  assert.deepEqual(p.told(), ['a 5 other', 'b 5 other'])
})

test('songs that never sounded, stations and songs of a longer file are not reported, and a song is skipped once', async (t) => {
  const file = track('file', { duration: 3600 })
  const p = await player(t, [])
  restoreAndPlay([
    track('a'), track('b'), track('c'), track('d'),
    track('station', { isRadio: true, streamUrlOverride: 'https://radio.example.org/live' }),
    track('episode', { program: true }),
    track('song', { segment: { position: 1, start: 600, end: 780, track: file } }),
    track('e'),
  ])
  p.el.begin()
  listen(p.el, 0, 10)
  usePlayer.getState().patchTrack('a', { starred: true })
  usePlayer.getState().next() // a: skipped
  usePlayer.getState().next() // b: never started to play
  p.el.begin()
  listen(p.el, 0, 40)
  usePlayer.getState().next() // c: listened to, but no play yet
  p.el.begin()
  p.el.fail(DECODE) // d: cannot be played
  await setImmediate()
  assert.equal(p.state().id, 'station')
  for (const next of ['episode', 'song', 'e']) {
    p.el.begin(next === 'song' ? 3600 : 180)
    usePlayer.getState().next()
    assert.equal(p.state().id, next)
  }
  assert.deepEqual(p.told(), ['a 10 next', 'c 40 next', 'd 0 other', 'episode 0 next'])

  usePlayer.getState().jumpTo(0)
  p.el.begin()
  usePlayer.getState().jumpTo(7)
  await setImmediate()
  assert.deepEqual(p.told().slice(4), ['a 0 other'], 'skipped again: known already')
})

test('a demo server is told nothing', async (t) => {
  const { authQueryKey, queryClient } = await vite.ssrLoadModule('/src/lib/query-client.ts')
  queryClient.setQueryData(authQueryKey, { demo: true })
  t.after(() => queryClient.removeQueries({ queryKey: authQueryKey }))
  const p = await player(t, [])
  restoreAndPlay([track('a'), track('b')])
  p.el.begin()
  usePlayer.getState().next()
  p.el.begin()
  listen(p.el, 0, 100)
  page.dispatchEvent(new Event('pagehide'))
  usePlayer.getState().clearQueue()
  assert.deepEqual([p.told(), p.announced, [...data.keys()].filter((key) => key.startsWith('rainy.plays'))], [[], [], []])
})

test('a play carries how its song got into the queue', async (t) => {
  const p = await player(t, [])
  restoreAndPlay([track('restored')])
  const playThrough = () => {
    p.el.begin()
    listen(p.el, 0, 95)
  }
  playThrough()
  usePlayer.getState().playTracks([track('chosen')], undefined, { from: '/songs' })
  playThrough()
  usePlayer.getState().playTracks([track('daily')], undefined, { from: '/daily', origin: 'mix' })
  playThrough()
  usePlayer.setState({ infinite: true })
  t.after(() => usePlayer.setState({ infinite: false }))
  usePlayer.getState().appendAuto([track('suggested')])
  usePlayer.getState().next()
  playThrough()
  p.el.emit('ended')
  await setImmediate()
  assert.deepEqual(p.reports.map(({ trackId, origin }) => [trackId, origin]), [
    ['restored', undefined], ['chosen', 'user'], ['daily', 'mix'], ['suggested', 'auto'],
  ])
})

test('a song of a longer file is timed like any other', async (t) => {
  const file = track('file', { duration: 3600 })
  const song = (position: number, start: number) => track('song', { segment: { position, start, end: start + 180, track: file } })
  const p = await player(t, [song(1, 600), song(2, 780), track('c')])
  p.el.begin(3600)
  listen(p.el, 600, 631)
  usePlayer.getState().next()
  usePlayer.getState().next()
  assert.deepEqual(factsOfQueue(), [{ listened: 31, end: 'next' }, { listened: 0, end: 'next' }, { listened: 0 }])
})

test('a song that ends or fails was not skipped', async (t) => {
  const p = await player(t, ['a', 'b', 'c', 'd'].map((id) => track(id)))
  p.el.begin()
  usePlayback.getState().seek(178)
  p.el.emit('ended')
  p.el.begin()
  p.el.fail(DECODE)
  await setImmediate()
  assert.equal(p.state().id, 'c')
  p.el.begin()
  useStopTimer.setState({ sleep: { kind: 'track' } })
  p.el.emit('ended')
  assert.deepEqual(p.state(), { id: 'd', isPlaying: false, time: 0 })
  assert.deepEqual(factsOfQueue().map(({ end }: { end?: string }) => end), ['finished', 'other', 'finished', undefined])
  assert.deepEqual(p.told(), ['a 0 finished', 'b 0 other', 'c 0 finished'])
})

test('damaged audio data is skipped without another try', async (t) => {
  const p = await player(t, [track('a'), track('b')])
  p.el.begin()
  p.el.fail(DECODE)
  await setImmediate()
  assert.equal(p.state().id, 'b')
  assert.equal(p.el.sources.length, 2)
})

test('a short interruption is retried where the song stopped', async (t) => {
  const p = await player(t, [track('a'), track('b')])
  p.el.begin()
  p.el.progress(73)
  p.el.fail(NETWORK)
  await setImmediate()
  p.el.begin()
  assert.deepEqual(p.state(), { id: 'a', isPlaying: true, time: 73 })
  assert.equal(p.el.currentTime, 73)
  assert.equal(p.errors.mock.callCount(), 0)
})

test('an expired session stops playback instead of skipping', async (t) => {
  const p = await player(t, [track('a'), track('b')])
  p.server.answer = () => Promise.reject(new ApiError(401, 'unauthorized', 'Sign in'))
  p.el.fail()
  await setImmediate()
  assert.deepEqual(p.state(), { id: 'a', isPlaying: false, time: 0 })
  assert.equal(p.errors.mock.callCount(), 0)
  assert.equal(usePlayback.getState().buffering, false)
})

const supersede: Record<string, { act: () => void; id: string; isPlaying: boolean; loads: number }> = {
  'a pause': { act: () => usePlayer.getState().pause(), id: 'a', isPlaying: false, loads: 1 },
  'another song': { act: () => usePlayer.getState().next(), id: 'b', isPlaying: true, loads: 2 },
  'the stop timer': {
    act: () => {
      useStopTimer.setState({ sleep: { kind: 'time', minutes: 1, endsAt: Date.now() - 1 } })
      usePlayback.getState().update({ buffered: 1 })
    },
    id: 'a',
    isPlaying: false,
    loads: 1,
  },
}
for (const [name, { act, id, isPlaying, loads }] of Object.entries(supersede)) {
  for (const during of ['the first question', 'the wait']) {
    test(`${name} during ${during} wins over a late answer`, async (t) => {
      const p = await player(t, [track('a'), track('b')])
      const stopTimer = new StopTimerEngine()
      stopTimer.start()
      t.after(() => stopTimer.dispose())
      p.el.begin()
      p.el.progress(40)
      const late = Promise.withResolvers<unknown>()
      if (during === 'the wait') {
        p.goDown()
        p.el.fail()
        await setImmediate()
        p.server.answer = () => late.promise
        await p.wait()
      } else {
        p.server.answer = () => late.promise
        p.el.fail()
      }
      const asked = p.probes.mock.callCount()
      act()
      late.resolve({ id: 'listener' })
      await setImmediate()
      await p.wait()
      const state = p.state()
      assert.deepEqual({ id: state.id, isPlaying: state.isPlaying }, { id, isPlaying })
      assert.equal(state.time, id === 'a' ? 40 : 0)
      assert.equal(p.el.sources.length, loads)
      assert.equal(p.probes.mock.callCount(), asked)
      assert.equal(usePlayback.getState().buffering, isPlaying)
    })
  }
}

test('playing again after a pause while the server was away starts at the position kept', async (t) => {
  const p = await player(t, [track('a'), track('b')])
  p.el.begin()
  p.el.progress(40)
  p.goDown()
  p.el.fail()
  await setImmediate()
  usePlayer.getState().pause()
  assert.equal(p.dismissals.mock.callCount(), 1)
  p.comeBack()
  usePlayer.getState().play()
  p.el.begin()
  assert.deepEqual(p.state(), { id: 'a', isPlaying: true, time: 40 })
  assert.equal(p.el.currentTime, 40)
})

test('refused autoplay after the connection returns leaves the song paused', async (t) => {
  const p = await player(t, [track('a'), track('b')])
  p.el.begin()
  p.el.progress(40)
  p.goDown()
  p.el.fail()
  await setImmediate()
  p.comeBack()
  await p.wait()
  p.el.rejectPlay(new DOMException('No gesture', 'NotAllowedError'))
  await setImmediate()
  assert.deepEqual(p.state(), { id: 'a', isPlaying: false, time: 40 })
  assert.equal(p.dismissals.mock.callCount(), 1)
  // The next press plays the source that is already there.
  usePlayer.getState().play()
  p.el.begin()
  assert.equal(p.el.currentTime, 40)
  assert.equal(p.el.sources.length, 2)
})

test('a seek while waiting decides where playback goes on, in a song of a file and a transcoded stream too', async (t) => {
  const file = track('file', { duration: 3600 })
  const p = await player(t, [track('song', { segment: { position: 1, start: 600, end: 780, track: file } }), track('b')])
  p.el.begin(3600)
  assert.equal(p.el.currentTime, 600)
  p.el.progress(630)
  assert.equal(p.state().time, 30)
  p.goDown()
  p.el.fail(NETWORK)
  await setImmediate()
  usePlayback.getState().seek(90)
  usePlaybackPrefs.setState({ quality: '128', format: 'mp3' })
  p.comeBack()
  await p.wait()
  assert.match(p.el.src, /offset=690\b/)
  p.el.begin(Infinity)
  assert.deepEqual(p.state(), { id: 'song', isPlaying: true, time: 90 })
})

test('radio waits for a lost connection, but a station that fails on its own is skipped', async (t) => {
  const station = track('station', { isRadio: true, duration: 0, streamUrlOverride: 'https://radio.example/live' })
  const p = await player(t, [station, track('b')])
  p.el.begin(Infinity)
  p.el.progress(500)
  p.goDown()
  p.el.fail(NETWORK)
  await setImmediate()
  p.comeBack()
  await p.wait()
  assert.deepEqual(p.el.sources, ['https://radio.example/live', 'https://radio.example/live'])
  p.el.begin(Infinity)
  p.el.fail(NETWORK)
  await setImmediate()
  assert.equal(p.state().id, 'b')
})

test('one question at a time: signs that the connection is back only shorten the wait', async (t) => {
  const p = await player(t, [track('a')])
  p.goDown()
  p.el.fail()
  await setImmediate()
  assert.equal(p.probes.mock.callCount(), 1)
  const pending = Promise.withResolvers<unknown>()
  p.server.answer = () => pending.promise
  for (let i = 0; i < 5; i++) {
    page.dispatchEvent(new Event('online'))
    doc.dispatchEvent(new Event('visibilitychange'))
  }
  assert.equal(p.probes.mock.callCount(), 2)
  p.dispose()
  assert.equal(p.dismissals.mock.callCount(), 1)
  page.dispatchEvent(new Event('online'))
  pending.reject(offline())
  await setImmediate()
  await p.wait()
  assert.equal(p.probes.mock.callCount(), 2)
})

test('a server that does not answer in time counts as unreachable', async (t) => {
  const p = await player(t, [track('a'), track('b')])
  p.probes.mock.mockImplementation((options: { signal: AbortSignal }) => new Promise((_resolve, reject) => {
    options.signal.addEventListener('abort', () => reject(new DOMException('Aborted', 'AbortError')))
  }))
  p.el.fail()
  await setImmediate()
  assert.equal(p.errors.mock.callCount(), 0)
  await p.wait()
  assert.equal(p.errors.mock.callCount(), 1)
  assert.equal(p.state().id, 'a')
})

test('a failed preload leaves the current song alone and is not repeated', async (t) => {
  const p = await player(t, [track('a'), track('b')])
  p.el.begin()
  p.el.progress(165)
  assert.equal(p.spare.sources.length, 1)
  p.goDown()
  p.spare.fail()
  for (const time of [165.25, 165.5, 165.75]) p.el.progress(time)
  assert.equal(p.spare.sources.length, 1)
  assert.equal(p.probes.mock.callCount(), 0)
  // The server is still away when its turn comes: it is waited for like any other entry.
  p.el.ended = true
  p.el.emit('ended')
  p.el.fail()
  await setImmediate()
  await p.wait()
  assert.deepEqual(p.state(), { id: 'b', isPlaying: true, time: 0 })
})

test('an episode reached while the server was away starts at its bookmark, not over it', async (t) => {
  let bookmarks = (): Promise<unknown[]> => Promise.reject(offline())
  t.mock.method(api.bookmarks, 'list', () => bookmarks())
  const saves = t.mock.method(api.bookmarks, 'save', async () => undefined)
  const clears = t.mock.method(api.bookmarks, 'delete', async () => undefined)
  const p = await player(t, [track('a'), track('episode', { program: true, duration: 3600 })])
  p.el.begin()
  p.goDown()
  usePlayer.getState().next()
  p.el.fail()
  await setImmediate()
  await p.wait()
  assert.equal(p.state().id, 'episode')

  // Paused and started again by hand once the server is back.
  usePlayer.getState().pause()
  p.comeBack()
  bookmarks = () => Promise.resolve([{ trackId: 'episode', positionMs: 1_200_000 }])
  usePlayer.getState().play()
  await setImmediate()
  p.el.begin(3600)
  assert.equal(p.el.currentTime, 1200)
  assert.deepEqual(p.state(), { id: 'episode', isPlaying: true, time: 1200 })
  assert.equal(clears.mock.callCount(), 0)
  for (const call of saves.mock.calls) assert.equal((call.arguments as unknown[])[1], 1_200_000)
})

test('an episode starts at the bookmark its cached show has, and saving moves the one the page shows', async (t) => {
  const key = ['albums', 'show']
  const bookmark = (trackId: string, positionMs: number) => ({ trackId, positionMs })
  const show = { id: 'show', program: true, tracks: [{ id: 'other' }, { id: 'episode' }], bookmarks: [bookmark('other', 9000), bookmark('episode', 600_000)] }
  queryClient.setQueryData(key, show, { updatedAt: 1000 })
  t.after(() => queryClient.clear())
  t.mock.method(api.bookmarks, 'list', async () => [bookmark('episode', 600_000)])
  t.mock.method(api.bookmarks, 'save', async (id: string, body: { positionMs: number }) => bookmark(id, body.positionMs))
  t.mock.method(api.bookmarks, 'delete', async () => undefined)
  const p = await player(t, [track('a'), track('episode', { program: true, duration: 3600, albumId: 'show' })])
  const pauseAt = async (time: number) => {
    usePlayer.getState().play()
    p.el.progress(time)
    usePlayer.getState().pause()
    await setImmediate()
  }
  p.el.begin()
  usePlayer.getState().next()
  p.el.begin(3600)
  assert.equal(p.el.currentTime, 600, 'before the server told the position')
  await setImmediate()

  await pauseAt(700)
  assert.deepEqual(queryClient.getQueryData(key), { ...show, bookmarks: [bookmark('other', 9000), bookmark('episode', 700_000)] })
  assert.equal(queryClient.getQueryState(key).dataUpdatedAt, 1000, 'the rest of the show is as old as before')

  // The end removes the bookmark and may add a play, so the show is read again.
  await pauseAt(3590)
  assert.equal(queryClient.getQueryState(key).isInvalidated, true)
  await pauseAt(800)
  assert.equal(queryClient.getQueryState(key).isInvalidated, true, 'a save does not pass for that read')
})
