// Run with `pnpm test` (node --test).
import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import { timelineAlbumStore } from '../src/features/library/lib/timeline-albums.ts'

const KEY = 'rainy.library.timelineAlbums'

function memoryStorage(initial: Record<string, string> = {}) {
  const data = new Map(Object.entries(initial))
  return {
    data,
    getItem: (key: string) => data.get(key) ?? null,
    setItem: (key: string, value: string) => void data.set(key, value),
    removeItem: (key: string) => void data.delete(key),
  }
}

describe('album layout', () => {
  it('remembers the timeline per album, the most recent choice last', () => {
    const storage = memoryStorage({ [KEY]: '["album-a"]' })
    const store = timelineAlbumStore(() => storage)
    assert.equal(store.has('album-a'), true)
    store.set('album-b', 'timeline')
    store.set('album-a', 'timeline')
    assert.equal(storage.data.get(KEY), '["album-b","album-a"]')
    store.set('album-b', 'album')
    store.set('album-a', 'album')
    assert.equal(store.has('album-a'), false)
    assert.equal(storage.data.has(KEY), false)
  })

  it('switches and notifies even when storage refuses reads and writes', () => {
    const broken = {
      getItem: () => {
        throw new Error('SecurityError')
      },
      setItem: () => {
        throw new Error('QuotaExceededError')
      },
      removeItem: () => {
        throw new Error('SecurityError')
      },
    }
    const store = timelineAlbumStore(() => broken)
    let notified = 0
    store.subscribe(() => notified++)
    assert.equal(store.has('album-a'), false)
    store.set('album-a', 'timeline')
    assert.equal(store.has('album-a'), true)
    assert.equal(notified, 1)
    store.set('album-a', 'album')
    assert.equal(store.has('album-a'), false)
    assert.equal(notified, 2)
  })

  it('works without storage and ignores a malformed value', () => {
    const none = timelineAlbumStore(() => null)
    none.set('album-a', 'timeline')
    assert.equal(none.has('album-a'), true)
    const malformed = timelineAlbumStore(() => memoryStorage({ [KEY]: '{"album-a":true}' }))
    assert.equal(malformed.has('album-a'), false)
  })

  it('reads storage again after another tab changes it', () => {
    const storage = memoryStorage()
    const store = timelineAlbumStore(() => storage)
    assert.equal(store.has('album-a'), false)
    storage.data.set(KEY, '["album-a"]')
    assert.equal(store.has('album-a'), false)
    store.reload()
    assert.equal(store.has('album-a'), true)
  })
})
