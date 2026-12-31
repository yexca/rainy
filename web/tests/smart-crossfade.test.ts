// Run with `pnpm test` (node --test).
import assert from 'node:assert/strict'
import { after, beforeEach, test, type TestContext } from 'node:test'
import { setImmediate } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'

import { createServer } from 'vite'

import { fadeOutGain, followsOnAlbum, planTransition, type TransitionSong } from '../src/features/player/lib/transition.ts'
import type { PlayableTrack } from '../src/features/player/types.ts'
import type { PlayReport, SoundSpan } from '../src/lib/api/types.ts'

// ---- when the next song starts ------------------------------------------------------------------

const song = (over: Partial<TransitionSong> = {}): TransitionSong => ({
  duration: 200, albumId: '', discNumber: 1, trackNumber: 1, program: false, ...over,
})
const sound = (start: number, rise: number, fall: number, end: number): SoundSpan => ({ start, rise, fall, end })
const full = sound(0, 0, 200, 200)

test('the next song starts under a fade-out, and after the last sound of a song that stops at once', () => {
  // Faded to half as loud at 190 s, silent from 195 s.
  assert.deepEqual(planTransition(song(), sound(0, 0, 190, 195), song(), full), { start: 0, cue: { at: 190, end: 195 } })
  assert.deepEqual(planTransition(song(), sound(0, 0, 195, 195), song(), full), { start: 0, cue: { at: 195, end: 195 } })
})

test('the silence a song opens with is skipped, but none of its first sound', () => {
  const plan = planTransition(song(), sound(0, 0, 195, 195), song(), sound(3, 3, 200, 200))
  assert.equal(plan?.start, 2.9)
})

test('a fade-in goes under a fade-out of the same length, never under a song at full level', () => {
  const at = (fall: number, rise: number) => planTransition(song(), sound(0, 0, fall, 190), song(), sound(1, rise, 200, 200))?.cue?.at
  assert.equal(at(188, 7), 186) // 2 s of fade-out and as much of the fade-in
  assert.equal(at(186, 7), 183) // at most 3 s of it
  assert.equal(at(186, 2), 185) // a short one whole
  assert.equal(at(190, 7), 190)
})

test('songs play together for at most 8 seconds and a quarter of either', () => {
  assert.equal(planTransition(song(), sound(0, 0, 180, 195), song(), full)?.cue?.at, 187)
  assert.equal(planTransition(song(), sound(0, 0, 180, 195), song({ duration: 20 }), undefined)?.cue?.at, 190)
  assert.equal(planTransition(song({ duration: 16 }), sound(0, 0, 8, 16), song(), full)?.cue?.at, 12)
})

test('what is not measured, or silent, changes nothing', () => {
  const silent = sound(200, 200, 200, 200)
  assert.equal(planTransition(song(), undefined, song(), undefined), null)
  assert.equal(planTransition(song(), silent, song(), silent), null)
  assert.deepEqual(planTransition(song(), undefined, song(), sound(3, 3, 9, 9)), { start: 2.9, cue: null })
  assert.deepEqual(planTransition(song(), sound(0, 0, 190, 195), song(), silent), { start: 0, cue: { at: 190, end: 195 } })
  // The file is shorter than when it was measured.
  assert.equal(planTransition(song(), sound(0, 0, 250, 250), song(), full, 200)?.cue?.at, 200)
})

test('consecutive songs of an album, radio, episodes, and parts of a file play as they are', () => {
  const a = song({ albumId: 'al', trackNumber: 3 })
  assert.equal(followsOnAlbum(a, song({ albumId: 'al', trackNumber: 4 })), true)
  assert.equal(followsOnAlbum(a, song({ albumId: 'al', trackNumber: 1, discNumber: 2 })), true)
  assert.equal(followsOnAlbum(a, song({ albumId: 'al', trackNumber: 0 })), true)
  assert.equal(followsOnAlbum(a, song({ albumId: 'al', trackNumber: 5 })), false)
  assert.equal(followsOnAlbum(a, song({ albumId: 'al', trackNumber: 4, discNumber: 2 })), false)
  assert.equal(followsOnAlbum(a, song({ albumId: 'other', trackNumber: 4 })), false)
  const fade = sound(0, 0, 190, 195)
  for (const other of [{ isRadio: true }, { program: true }, { segment: {} }]) {
    assert.equal(planTransition(song(), fade, song(other), fade), null)
    assert.equal(planTransition(song(other), fade, song(), fade), null)
  }
  assert.equal(planTransition(a, fade, song({ albumId: 'al', trackNumber: 4 }), fade), null)
})

test('the song that ends fades from full volume to none', () => {
  assert.deepEqual([-1, 0, 0.5, 1, 2].map((p) => Number(fadeOutGain(p).toFixed(3))), [1, 1, 0.707, 0, 0])
})

// ---- the engine -----------------------------------------------------------------------------------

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
  muted = false
  volume = 1
  readyState = 0
  currentTime = 0
  duration = Number.NaN
  playbackRate = 1
  refuses = false
  bufferedTo = 0
  loads = 0
  private source: string | null = null

  get buffered() { return { length: this.bufferedTo > 0 ? 1 : 0, start: () => 0, end: () => this.bufferedTo } }
  get src() { return this.source ?? '' }
  set src(url: string) {
    this.source = url
    this.load()
  }
  setAttribute() {}
  getAttribute(name: string) { return name === 'src' ? this.source : null }
  hasAttribute(name: string) { return name === 'src' && this.source !== null }
  removeAttribute(name: string) { if (name === 'src') this.source = null }
  load() {
    this.loads++
    this.readyState = 0
    this.currentTime = 0
    this.bufferedTo = 0
    this.paused = true
  }
  play() {
    if (this.refuses) return Promise.reject(new DOMException('', 'NotAllowedError'))
    this.paused = false
    this.ended = false
    return Promise.resolve()
  }
  pause() { this.paused = true }
  remove() {}
  canPlayType() { return 'maybe' }

  emit(type: string) { this.dispatchEvent(new Event(type)) }
  /** Enough of the source arrived to play it. */
  buffer(seconds = 30) {
    this.readyState = 4
    this.duration = 180
    this.bufferedTo = seconds
    this.emit('loadedmetadata')
  }
  progress(time: number) {
    this.currentTime = time
    this.emit('timeupdate')
  }
  finish() {
    this.ended = true
    this.paused = true
    this.emit('ended')
  }
}

let elements: FakeAudio[] = []
const data = new Map<string, string>()
const globals: Record<string, unknown> = {
  localStorage: {
    getItem: (key: string) => data.get(key) ?? null,
    setItem: (key: string, value: string) => { data.set(key, value) },
    removeItem: (key: string) => { data.delete(key) },
  },
  HTMLMediaElement: { HAVE_NOTHING: 0, HAVE_METADATA: 1, HAVE_FUTURE_DATA: 3 },
  MediaError: { MEDIA_ERR_ABORTED: 1, MEDIA_ERR_NETWORK: 2, MEDIA_ERR_DECODE: 3 },
}
for (const [key, value] of Object.entries(globals)) Object.defineProperty(globalThis, key, { configurable: true, value })

const { api } = await vite.ssrLoadModule('/src/lib/api/endpoints.ts')
const { usePlayback, usePlayer } = await vite.ssrLoadModule('/src/features/player/store.ts')
const { usePlaybackPrefs } = await vite.ssrLoadModule('/src/features/player/prefs.ts')
const { useStopTimer } = await vite.ssrLoadModule('/src/features/player/stop-timer.ts')
const { PlayerEngine } = await vite.ssrLoadModule('/src/features/player/engine/engine.ts')

// The modules are loaded without them, as in the other tests: browser features count as missing.
Object.defineProperty(globalThis, 'window', {
  configurable: true,
  value: Object.assign(new EventTarget(), { setTimeout: () => 0, clearTimeout() {} }),
})
Object.defineProperty(globalThis, 'document', {
  configurable: true,
  value: Object.assign(new EventTarget(), {
    visibilityState: 'visible',
    body: { appendChild(el: FakeAudio) { elements.push(el) } },
    createElement: () => new FakeAudio(),
  }),
})

function track(id: string, over: Partial<PlayableTrack> = {}): PlayableTrack {
  return { id, title: id, duration: 180, genres: [], suffix: 'mp3', codec: 'mp3', bitrate: 320, albumId: id, trackNumber: 1, discNumber: 1, rgTrackGain: null, rgAlbumGain: null, ...over } as unknown as PlayableTrack
}

/** Half as loud at 170 s, silent from 174 s; and 2 s of silence before a hard start. */
const SOUNDS: Record<string, SoundSpan> = { fades: sound(0, 0, 170, 174), late: sound(2, 2, 180, 180), stops: sound(0, 0, 174, 174), old: sound(0, 0, 170, 174) }
/** The server knows the loudness of this song alone until it is asked for the span. */
const LOUDNESS_ONLY = 'old'

beforeEach(() => {
  elements = []
  data.clear()
  usePlayer.setState({ queue: [], index: -1, isPlaying: false, repeat: 'off', shuffle: false, volume: 1, muted: false, infinite: false })
  usePlaybackPrefs.setState({ quality: 'original', preloadNext: true, replayGain: 'off', smartCrossfade: true })
  useStopTimer.getState().cancelSleep()
})

/** Plays `queue` from its first song, whose sounds are measured, on a clock moved by hand. */
async function play(t: TestContext, queue: PlayableTrack[]) {
  let now = 1000
  t.mock.method(performance, 'now', () => now)
  t.mock.timers.enable({ apis: ['setInterval', 'setTimeout'] })
  const measured: string[] = []
  t.mock.method(api, 'loudness', async (id: string, params: { sound?: boolean } = {}) => {
    measured.push(params.sound ? `${id} sound` : id)
    const known = SOUNDS[id] && (id !== LOUDNESS_ONLY || params.sound)
    return { gain: -6, peak: 1, ...(known ? { sound: SOUNDS[id] } : {}) }
  })
  for (const [group, method] of [['queue', 'save'], ['queue', 'get'], ['', 'nowPlaying']] as const) {
    const owner = group ? api[group] : api
    if (typeof owner?.[method] === 'function') t.mock.method(owner, method, async () => undefined)
  }
  t.mock.method(api, 'plays', async () => ({ results: [] }))
  const engine = new PlayerEngine()
  t.after(() => engine.dispose())
  engine.start()
  await setImmediate()
  const [first, second] = elements
  usePlayer.setState({ queue, index: 0, isPlaying: true })
  first.buffer(180)
  first.emit('playing')
  for (let i = 0; i < 4; i++) await setImmediate()
  return {
    first, second, measured,
    wait(seconds: number) {
      now += seconds * 1000
      t.mock.timers.tick(seconds * 1000)
    },
  }
}

const index = () => usePlayer.getState().index

test('the next song starts under the fade-out, without its silence, and the first plays on until it is silent', async (t) => {
  const { first, second, measured, wait } = await play(t, [track('fades'), track('late'), track('x')])
  assert.deepEqual(measured, ['fades', 'late'])
  first.progress(140)
  assert.equal(second.src, '')
  first.progress(151) // 20 s before the crossfade, not before the end of the file
  assert.match(second.src, /late/)
  second.buffer()
  first.progress(169.9)
  assert.equal(index(), 0)
  wait(0.05) // the cue timer
  assert.equal(index(), 0)
  first.currentTime = 170
  wait(0.1)
  assert.equal(index(), 1)
  assert.deepEqual([first.paused, second.paused, second.currentTime], [false, false, 1.9])
  assert.equal(usePlayback.getState().currentTime, 1.9)
  second.emit('playing')

  wait(2)
  assert.ok(first.volume > 0.65 && first.volume < 0.75, `half way at ${first.volume}`)
  assert.equal(second.volume, 1)
  usePlayer.getState().setVolume(0.5)
  wait(0.04)
  assert.ok(first.volume < 0.2, 'the fade follows the volume')
  wait(2)
  assert.deepEqual([first.paused, first.src], [true, ''])
  assert.equal(second.paused, false)

  // The element is free for the song after next.
  second.progress(165)
  assert.match(first.src, /\/x\?/)
})

test('a song whose loudness alone is known passes into the next one too, and its span is measured last', async (t) => {
  const { first, second, measured } = await play(t, [track('old'), track('late')])
  assert.deepEqual(measured, ['old', 'late', 'old sound'])
  first.progress(160)
  second.buffer()
  first.progress(170)
  assert.deepEqual([index(), first.paused, second.currentTime], [1, false, 1.9])
})

test('without the crossfade, the loudness the server knows is enough', async (t) => {
  usePlaybackPrefs.setState({ smartCrossfade: false, replayGain: 'track' })
  const { measured } = await play(t, [track('old'), track('late')])
  assert.deepEqual(measured, ['old', 'late'])
})

test('a converted stream starts at the first sound: only the server can skip into it', async (t) => {
  usePlaybackPrefs.setState({ quality: '128' })
  const { first, second } = await play(t, [track('fades'), track('late')])
  first.progress(160)
  assert.match(second.src, /late\?.*offset=1\.9/)
  second.buffer(0.2) // all WebKit tells of a stream it does not play yet
  first.progress(170)
  assert.deepEqual([index(), second.currentTime, usePlayback.getState().currentTime], [1, 0, 1.9])
  second.progress(1)
  assert.equal(usePlayback.getState().currentTime, 2.9)
})

test('when the browser refuses to start the next song beside the first, it plays in place of it', async (t) => {
  const { first, second } = await play(t, [track('fades'), track('late')])
  first.progress(160)
  second.buffer()
  second.refuses = true
  first.progress(170)
  for (let i = 0; i < 4; i++) await setImmediate()
  assert.match(first.src, /late/)
  first.buffer()
  assert.deepEqual([first.currentTime, first.paused, first.volume, second.src], [1.9, false, 1, ''])
  assert.equal(usePlayer.getState().isPlaying, true)
})

test('a song that stops at once is followed after its last sound', async (t) => {
  const { first, second, wait } = await play(t, [track('stops'), track('late')])
  first.progress(160)
  second.buffer()
  first.progress(173.9)
  assert.equal(index(), 0)
  first.progress(174)
  assert.equal(index(), 1)
  wait(0.2)
  assert.equal(first.src, '')
})

test('pausing, seeking and skipping during the crossfade leave only the current song', async (t) => {
  for (const act of [
    () => usePlayer.getState().pause(),
    () => usePlayback.getState().seek(10),
    () => usePlayer.getState().next(),
  ]) {
    await t.test(String(act), async (t) => {
      elements = []
      const { first, second } = await play(t, [track('fades'), track('late'), track('x')])
      first.progress(160)
      second.buffer()
      first.progress(170)
      assert.equal(first.paused, false)
      act()
      assert.deepEqual([first.paused, first.src], [true, ''])
    })
  }
})

test('moving on while the songs play together skips neither, and later the current one', async (t) => {
  const moves = { next: () => usePlayer.getState().next(), jump: () => usePlayer.getState().jumpTo(2) }
  for (const [name, move] of Object.entries(moves)) {
    for (const [when, seconds, end] of [['during', 2, 'other'], ['after', 5, 'next']] as const) {
      await t.test(`${name} ${when} the crossfade`, async (t) => {
        elements = []
        const { first, second, wait } = await play(t, [track('fades'), track('late'), track('x')])
        first.progress(160)
        second.buffer()
        first.progress(170)
        second.emit('playing')
        wait(seconds)
        move()
        assert.equal(index(), 2)
        await setImmediate()
        const reports = api.plays.mock.calls.flatMap((c: { arguments: [{ plays: PlayReport[] }] }) => c.arguments[0].plays)
        assert.deepEqual(reports.map((r: PlayReport) => [r.trackId, r.end]), [['fades', 'finished'], ['late', end]])
      })
    }
  }
})

test('a next song that is late starts once it is buffered, or when the file ends', async (t) => {
  const { first, second } = await play(t, [track('fades'), track('late')])
  first.progress(160)
  first.progress(171)
  assert.equal(index(), 0)
  second.buffer()
  first.progress(171.2)
  assert.equal(index(), 1)
  assert.equal(first.paused, false)
})

test('after a song that is not measured the next one still starts without its silence', async (t) => {
  const { first, second } = await play(t, [track('unknown'), track('late')])
  first.progress(161)
  second.buffer()
  first.progress(179)
  assert.equal(index(), 0)
  first.finish()
  assert.deepEqual([index(), second.currentTime, second.paused, first.src], [1, 1.9, false, ''])
})

test('songs follow each other as they are when the crossfade is off, on an album, on AirPlay, or before the sleep timer', async (t) => {
  const cases: [string, () => void, Partial<PlayableTrack>][] = [
    ['off', () => usePlaybackPrefs.setState({ smartCrossfade: false }), {}],
    ['album', () => undefined, { albumId: 'fades', trackNumber: 2 }],
    ['airplay', () => undefined, {}],
    ['sleep', () => useStopTimer.setState({ sleep: { kind: 'track' } }), {}],
  ]
  for (const [name, setup, over] of cases) {
    await t.test(name, async (t) => {
      elements = []
      setup()
      const { first, second, measured } = await play(t, [track('fades'), track('late', over)])
      assert.equal(measured.length, name === 'off' ? 0 : 2)
      if (name === 'airplay') Object.assign(first, { webkitCurrentPlaybackTargetIsWireless: true })
      first.progress(161)
      second.buffer()
      first.progress(172)
      assert.equal(index(), 0)
      first.finish()
      assert.equal(index(), 1)
      assert.equal(second.currentTime, 0)
    })
    usePlaybackPrefs.setState({ smartCrossfade: true })
    useStopTimer.getState().cancelSleep()
  }
})

test('playing loads the second element too: Safari lets it start later only after a click', async (t) => {
  const { second } = await play(t, [track('fades'), track('late')])
  assert.equal(second.loads, 1)
})

// ---- gapless playback -------------------------------------------------------------------------------

/** What the engine assumes an element takes to be heard, and starts it earlier by (seconds). */
const LEAD = 0.09

/** Plays `queue` without the crossfade up to 1 s before the end of the first song, with the next one buffered. */
async function nearEnd(t: TestContext, queue: PlayableTrack[]) {
  usePlaybackPrefs.setState({ smartCrossfade: false })
  const player = await play(t, queue)
  player.first.progress(165)
  player.second.buffer()
  player.first.progress(179)
  return player
}

test('without a crossfade the next song starts just before the file ends, and the first plays to its end', async (t) => {
  const { first, second, wait } = await nearEnd(t, [track('a'), track('b')])
  first.currentTime = 180 - LEAD - 0.01
  wait(1 - LEAD - 0.01)
  assert.equal(index(), 0)
  first.currentTime = 180 - LEAD
  wait(0.01)
  assert.deepEqual([index(), first.paused, second.paused], [1, false, false])
  wait(0.08)
  assert.equal(first.volume, 1, 'it does not get quieter')
  first.finish()
  wait(0.05)
  assert.deepEqual([index(), first.src, second.paused], [1, '', false])
})

test('consecutive songs of an album are gapless beside the crossfade too', async (t) => {
  const { first, second, wait } = await play(t, [track('fades'), track('late', { albumId: 'fades', trackNumber: 2 })])
  first.progress(165)
  second.buffer()
  first.progress(179)
  first.currentTime = 180 - LEAD
  wait(1 - LEAD)
  assert.deepEqual([index(), first.paused, second.currentTime], [1, false, 0])
})

test('the next song starts as much earlier as the one before took to be heard', async (t) => {
  const { first, second, wait } = await nearEnd(t, [track('a'), track('b'), track('c')])
  first.currentTime = 180 - LEAD
  wait(1 - LEAD)
  first.finish()
  wait(0.2) // the delay of this device
  for (let time = 0; time < 3; time += 0.25) {
    second.progress(time)
    wait(0.25)
  }
  second.progress(165)
  first.buffer()
  second.progress(179.75)
  assert.equal(index(), 1)
  second.progress(179.79) // 0.21 s before the end
  assert.equal(index(), 2)
})

test('one position that is off by some milliseconds does not start the next song early', async (t) => {
  const { first, wait } = await nearEnd(t, [track('a'), track('b')])
  for (let at = 176; at < 179.7; at += 0.25) {
    first.progress(at)
    wait(0.25)
  }
  // 179.75 s by the clock.
  first.currentTime = 180 - LEAD
  wait(0.14)
  assert.equal(index(), 0, '20 ms early')
  wait(0.025)
  assert.equal(index(), 1)
})

test('a song whose end is not known for certain, or where playback may stop, is waited for', async (t) => {
  const cases: [string, (first: FakeAudio) => void, Partial<PlayableTrack>?][] = [
    ['switched off', () => usePlaybackPrefs.setState({ preloadNext: false })],
    ['a stream still being converted', (first) => { first.duration = Infinity }],
    ['a length that was only estimated', (first) => { first.duration = 178 }],
    ['the sleep timer stops here', () => useStopTimer.setState({ sleep: { kind: 'track' } })],
    ['AirPlay', (first) => { Object.assign(first, { webkitCurrentPlaybackTargetIsWireless: true }) }],
    ['a program episode follows', () => undefined, { program: true }],
  ]
  for (const [name, setup, over] of cases) {
    await t.test(name, async (t) => {
      elements = []
      const { first } = await nearEnd(t, [track('a'), track('b', over)])
      setup(first)
      first.progress(179.99)
      assert.equal(index(), 0)
      first.finish()
      assert.equal(index(), 1)
    })
    usePlaybackPrefs.setState({ preloadNext: true })
    useStopTimer.getState().cancelSleep()
  }
})

test('the next song of the same file plays on without a seek when it starts where the last one ends', async (t) => {
  const part = (position: number, start: number, end: number) => track('set', { duration: end - start, segment: { position, start, end } as PlayableTrack['segment'] })
  const { first } = await play(t, [part(1, 0, 60), part(2, 60, 120), part(3, 125, 170)])
  let seeks = 0
  let time = 0
  Object.defineProperty(first, 'currentTime', { get: () => time, set: (value: number) => { seeks++; time = value } })
  const at = (value: number) => { time = value; first.emit('timeupdate') }
  at(59.97)
  assert.deepEqual([index(), seeks, first.paused], [1, 0, false])
  at(75)
  assert.equal(usePlayback.getState().currentTime, 15)
  at(120)
  assert.deepEqual([index(), seeks, time], [2, 1, 125], 'a talk in between is skipped')
})
