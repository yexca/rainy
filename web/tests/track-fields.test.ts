// Run with `pnpm test` (node --test).
import assert from 'node:assert/strict'
import { after, beforeEach, test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { createServer } from 'vite'

import type { PlayableTrack } from '../src/features/player/types.ts'
import type { TrackSegment } from '../src/lib/api/types.ts'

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
const globals: Record<string, unknown> = {
  localStorage: {
    getItem: (key: string) => data.get(key) ?? null,
    setItem: (key: string, value: string) => { data.set(key, value) },
    removeItem: (key: string) => { data.delete(key) },
  },
}
for (const [key, value] of Object.entries(globals)) Object.defineProperty(globalThis, key, { configurable: true, value })

const { formatQuality, trackQuality } = await vite.ssrLoadModule('/src/features/library/lib/format.ts')
const { radioToTrack } = await vite.ssrLoadModule('/src/features/library/lib/radio.ts')
const { loadQueue } = await vite.ssrLoadModule('/src/features/player/lib/queue-storage.ts')
const { planStream } = await vite.ssrLoadModule('/src/features/player/lib/stream.ts')
const { authQueryKey, queryClient } = await vite.ssrLoadModule('/src/lib/query-client.ts')
const { usePlayer } = await vite.ssrLoadModule('/src/features/player/store.ts')
const { usePlaybackPrefs } = await vite.ssrLoadModule('/src/features/player/prefs.ts')
const { segmentEntry } = await vite.ssrLoadModule('/src/features/player/types.ts')

// Every original plays natively, so only the limit decides about a conversion.
Object.defineProperty(globalThis, 'document', { configurable: true, value: { createElement: () => ({ canPlayType: () => 'probably' }) } })

beforeEach(() => {
  data.clear()
  queryClient.removeQueries({ queryKey: authQueryKey })
  usePlaybackPrefs.setState({ skipInstrumentals: true })
  usePlayer.getState().clearQueue()
})

function track(id: string, more: Partial<PlayableTrack> = {}): PlayableTrack {
  return {
    id, title: id, artist: 'Example Band', duration: 180, genres: [], suffix: 'mp3', codec: 'mp3', bitrate: 256, bitDepth: 0, sampleRate: 44_100,
    lossless: false, instrumental: false, program: false, ...more,
  } as unknown as PlayableTrack
}

const queued = (): string[] => usePlayer.getState().queue.map((t: PlayableTrack) => t.id)

test('a lossless file is labelled with its bit depth and sample rate, whatever file it is in', () => {
  const cd = { bitrate: 900, bitDepth: 16, lossless: true }
  assert.equal(trackQuality(track('a', { ...cd, suffix: 'flac', codec: 'flac' })), 'FLAC 16/44.1')
  assert.equal(trackQuality(track('a', { ...cd, suffix: 'm4a', codec: 'mp4/flac' })), 'FLAC 16/44.1')
  for (const [suffix, codec] of [['ogg', 'flac'], ['oga', 'ogg/flac']]) {
    assert.equal(trackQuality(track('a', { ...cd, suffix, codec })), 'FLAC 16/44.1', codec)
    assert.equal(formatQuality([track('a', { ...cd, suffix, codec })]), 'FLAC · 16-bit / 44.1 kHz', codec)
  }
  assert.equal(trackQuality(track('a', { ...cd, suffix: 'm4a', codec: 'mp4/alac' })), 'ALAC 16/44.1')

  assert.equal(trackQuality(track('a', { suffix: 'm4a', codec: 'mp4/aac', bitDepth: 16 })), 'AAC 256 kbps')
  assert.equal(trackQuality(track('a', { suffix: 'm4a', codec: 'mp4/ac3', bitDepth: 16 })), 'AC3 256 kbps')
  assert.equal(trackQuality(track('a', { suffix: 'ogg', codec: 'ogg/vorbis' })), 'OGG 256 kbps')
  assert.equal(formatQuality([track('a', { suffix: 'ogg', codec: 'ogg/vorbis' })]), 'OGG · 256 kbps')
})

test('an album is labelled with its most common format', () => {
  const flac = track('flac', { suffix: 'ogg', codec: 'flac', bitrate: 900, bitDepth: 16, lossless: true })
  const vorbis = track('vorbis', { suffix: 'ogg', codec: 'ogg/vorbis', bitrate: 192 })
  assert.equal(formatQuality([flac, vorbis, vorbis]), 'OGG · 192 kbps')
  assert.equal(formatQuality([vorbis, flac, flac]), 'FLAC · 16-bit / 44.1 kHz')
  assert.equal(formatQuality([]), '')
})

test('under a limit a lossless file is converted, also when its bit rate is low', () => {
  const prefs = { quality: '320', format: 'mp3' }
  assert.equal(planStream(track('a', { bitrate: 280, lossless: true }), prefs).transcoded, true)
  assert.equal(planStream(track('a', { bitrate: 280 }), prefs).transcoded, false)
  assert.equal(planStream(track('a', { bitrate: 280, lossless: true }), { ...prefs, quality: 'original' }).transcoded, false)
})

test('a list is queued without the songs the server calls instrumental', () => {
  // The title is not read here.
  const list = [track('a'), track('b', { instrumental: true }), track('c', { title: 'c (Instrumental)' })]
  usePlayer.getState().playTracks(list)
  assert.deepEqual(queued(), ['a', 'c'])
  usePlaybackPrefs.setState({ skipInstrumentals: false })
  usePlayer.getState().playTracks(list)
  assert.deepEqual(queued(), ['a', 'b', 'c'])
})

test('songs inside a file go by their own titles, and a radio station is neither', () => {
  const file = track('night', { title: 'Night (Karaoke)', instrumental: true, lossless: true })
  const segment = (position: number, instrumental: boolean): TrackSegment => ({
    position, startMs: position * 60_000, endMs: (position + 1) * 60_000, title: `Song ${position}`, artist: '', instrumental,
  })
  const entries: PlayableTrack[] = [segment(1, false), segment(2, true)].map((s) => segmentEntry(file, s, 'Song'))
  assert.deepEqual(entries.map((e) => [e.instrumental, e.lossless]), [[false, true], [true, true]])

  const station = radioToTrack({ id: 'r', name: 'Example (Karaoke)', streamUrl: 'https://radio.example.org/live', homepageUrl: '', createdAt: 1, updatedAt: 1 }, 'Live')
  assert.deepEqual([station.instrumental, station.lossless], [false, false])
})

test('entries of a queue saved without the fields count as neither', () => {
  const saved = [track('low', { suffix: 'flac', bitrate: 280 }), track('high', { suffix: 'flac', bitrate: 900 }), track('inst', { title: 'x (Instrumental)' })]
    .map(({ lossless: _l, instrumental: _i, ...rest }) => rest)
  data.set('rainy.queue', JSON.stringify({ v: 1, kind: 'full', userId: 'u', queue: saved, index: 0, shuffle: false, original: null }))
  const loaded = loadQueue()
  assert.equal(loaded.kind, 'full')
  const queue: PlayableTrack[] = loaded.snapshot.queue
  assert.deepEqual(queue.map((t) => [t.id, t.lossless, t.instrumental]), [['low', false, false], ['high', false, false], ['inst', false, false]])
  // The bit rate alone decides: what plays unconverted is within the limit.
  assert.deepEqual(queue.map((t) => planStream(t, { quality: '320', format: 'mp3' }).transcoded), [false, true, false])
  usePlayer.getState().restoreQueue(loaded.snapshot)
  assert.deepEqual(queued(), ['low', 'high', 'inst'])
})

test('a server that cannot convert is asked for the file as it is', () => {
  const lossless = track('a', { bitrate: 900, lossless: true })
  const plan = () => planStream(lossless, { quality: '128', format: 'mp3' }, 42)
  const server = (transcodeFormats: string[]) => queryClient.setQueryData(authQueryKey, { transcodeFormats })
  assert.deepEqual([plan().url, plan().offset], ['/api/v1/stream/a?format=mp3&bitrate=128&offset=42', 42])
  server(['mp3', 'opus', 'aac'])
  assert.equal(plan().transcoded, true)
  server([])
  assert.deepEqual(plan(), { url: '/api/v1/stream/a?format=raw', transcoded: false, live: false, offset: 0 })
})
