import assert from 'node:assert/strict'
import { after, beforeEach, test, type TestContext } from 'node:test'
import { fileURLToPath } from 'node:url'

import { createServer } from 'vite'

import type { Track } from '../src/lib/api/types.ts'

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
const { queryKeys } = await vite.ssrLoadModule('/src/lib/query-keys.ts')
const { removePlaylistRow, savePlaylistTracks, shownVersion } = await vite.ssrLoadModule('/src/features/library/lib/playlist-saves.ts')

const KEY = queryKeys.playlist('p')
const track = (id: string) => ({ id, duration: 60 }) as unknown as Track
const versionOf = (ids: readonly string[]) => `v:${ids.join('')}`
const detail = (ids: string) => ({
  id: 'p', name: 'Mix', songCount: ids.length, duration: ids.length * 60, version: versionOf([...ids]), tracks: [...ids].map(track), readonly: false,
})
const onScreen = () => queryClient.getQueryData(KEY)
const rows = () => onScreen().tracks.map((entry: Track) => entry.id).join('')
const remove = (position: number) => removePlaylistRow(queryClient, 'p', position, shownVersion(onScreen()))

beforeEach(() => queryClient.clear())

/** A playlist on a server that answers when told to; `lose` loses the next answer, `fail` the next request. */
function server(t: TestContext, ids: string) {
  const state = { ids: [...ids], lose: false, fail: false, held: undefined as Promise<void> | undefined, refused: 0 }
  const write = async (ifVersion: string, change: () => void) => {
    await state.held
    if (state.fail) {
      state.fail = false
      throw new ApiError(0, 'network', 'offline')
    }
    if (ifVersion !== versionOf(state.ids)) {
      state.refused++
      throw new ApiError(409, 'outdated', 'something newer is stored; read it again')
    }
    change()
    if (state.lose) {
      state.lose = false
      throw new ApiError(0, 'network', 'offline')
    }
    const { tracks: _, readonly: __, ...saved } = detail(state.ids.join(''))
    return saved
  }
  t.mock.method(api.playlists, 'get', async () => detail(state.ids.join('')))
  t.mock.method(api.playlists, 'removeTracks', (_: string, positions: number[], ifVersion: string) =>
    write(ifVersion, () => { state.ids = state.ids.filter((_, i) => !positions.includes(i)) }))
  t.mock.method(api.playlists, 'setTracks', (_: string, trackIds: string[], ifVersion: string) =>
    write(ifVersion, () => { state.ids = [...trackIds] }))
  queryClient.setQueryData(KEY, detail(ids))
  return state
}

test('rows removed in quick succession are the rows on screen', async (t) => {
  const playlist = server(t, 'abcab')
  const hold = Promise.withResolvers<void>()
  playlist.held = hold.promise
  const first = remove(0)
  await new Promise(setImmediate)
  assert.equal(rows(), 'bcab')
  const second = remove(0)
  await new Promise(setImmediate)
  assert.equal(rows(), 'cab')
  hold.resolve()
  assert.deepEqual(await Promise.all([first, second]), ['saved', 'saved'])
  assert.equal(playlist.ids.join(''), 'cab')
  assert.deepEqual([rows(), shownVersion(onScreen()), onScreen().songCount], ['cab', 'v:cab', 3])
  assert.equal(queryClient.getQueryState(KEY).isInvalidated, true)
})

test('a removal from a list that changed elsewhere removes nothing and shows the latest', async (t) => {
  const playlist = server(t, 'abc')
  playlist.ids = [...'xabc']
  const hold = Promise.withResolvers<void>()
  playlist.held = hold.promise
  const first = remove(0)
  await new Promise(setImmediate)
  const second = remove(0)
  await new Promise(setImmediate)
  hold.resolve()
  assert.deepEqual(await Promise.all([first, second]), ['changed', 'dropped'])
  assert.deepEqual([playlist.ids.join(''), rows(), shownVersion(onScreen())], ['xabc', 'xabc', 'v:xabc'])
})

test('a removal is dropped when the one before it was not saved', async (t) => {
  const playlist = server(t, 'abc')
  const hold = Promise.withResolvers<void>()
  playlist.held = hold.promise
  playlist.fail = true
  const first = remove(0)
  await new Promise(setImmediate)
  const second = remove(0)
  await new Promise(setImmediate)
  assert.equal(rows(), 'c')
  hold.resolve()
  await assert.rejects(first, /offline/)
  assert.equal(await second, 'dropped')
  assert.deepEqual([playlist.ids.join(''), rows(), shownVersion(onScreen())], ['abc', 'abc', 'v:abc'])
})

test('removing a row again after its answer was lost does not take the next one', async (t) => {
  const playlist = server(t, 'aab')
  playlist.lose = true
  await assert.rejects(remove(0), /offline/)
  assert.equal(rows(), 'aab')
  assert.equal(await remove(0), 'saved')
  assert.deepEqual([playlist.ids.join(''), rows(), shownVersion(onScreen()), playlist.refused], ['ab', 'ab', 'v:ab', 1])
})

test('an edited list is saved over the version it was made from, not over a newer one', async (t) => {
  const playlist = server(t, 'abc')
  const opened = shownVersion(onScreen())
  const edited = [...'cba'].map(track)
  assert.equal(await savePlaylistTracks(queryClient, 'p', edited, opened), 'saved')
  assert.deepEqual([playlist.ids.join(''), rows(), shownVersion(onScreen())], ['cba', 'cba', 'v:cba'])

  // The same edit again: the playlist already is that way.
  assert.equal(await savePlaylistTracks(queryClient, 'p', edited, opened), 'saved')
  playlist.ids = [...'cbad']
  assert.equal(await savePlaylistTracks(queryClient, 'p', [...'bca'].map(track), 'v:cba'), 'changed')
  assert.deepEqual([playlist.ids.join(''), rows(), shownVersion(onScreen())], ['cbad', 'cbad', 'v:cbad'])
})
