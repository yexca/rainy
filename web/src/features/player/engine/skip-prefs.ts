import { QueryObserver, queryOptions } from '@tanstack/react-query'

import { api } from '@/lib/api/endpoints'
import type { Preferences } from '@/lib/api/types'
import { isDemo } from '@/lib/demo'
import { queryClient } from '@/lib/query-client'
import { queryKeys } from '@/lib/query-keys'
import { registerSessionReset } from '@/lib/session-reset'

import { DEFAULT_PLAYBACK_PREFS, skipPrefsOf, usePlaybackPrefs, type SkipPrefs } from '../prefs'

const preferencesQuery = queryOptions({
  queryKey: queryKeys.preferences,
  queryFn: ({ signal }) => api.me.preferences.get({ signal }),
  staleTime: 60_000,
  refetchOnWindowFocus: true,
})

// The next user of this browser starts from the defaults until their own arrive.
registerSessionReset(() => usePlaybackPrefs.getState().setPrefs(skipPrefsOf(DEFAULT_PLAYBACK_PREFS)))

function show(stored: Preferences): void {
  const { unsaved, setPrefs } = usePlaybackPrefs.getState()
  if (unsaved && stored.updatedAt === 0) setPrefs(unsaved)
  else setPrefs({ ...skipPrefsOf(stored), unsaved: null })
}

let saving = 0
let lastSave: Promise<unknown> = Promise.resolve()
let before: SkipPrefs | undefined

/** What this browser had chosen goes along, unless the account has a choice of its own. */
async function change(patch: Partial<SkipPrefs>): Promise<void> {
  const { unsaved, setPrefs } = usePlaybackPrefs.getState()
  // Asked anew: what is cached may be from before a choice made on another device.
  let stored = unsaved ? await api.me.preferences.get() : undefined
  const changes = stored?.updatedAt === 0 ? { ...unsaved, ...patch } : patch
  if (!stored || Object.keys(changes).length > 0) stored = await api.me.preferences.update(changes)
  setPrefs({ unsaved: null })
  // A fetch still in flight may answer with what the account had before.
  await queryClient.cancelQueries({ queryKey: queryKeys.preferences })
  queryClient.setQueryData(queryKeys.preferences, stored)
}

/** Applies at once. Rejects when the account could not be changed, with what it has applied again. */
export async function saveSkipPrefs(patch: Partial<SkipPrefs>): Promise<void> {
  const { setPrefs } = usePlaybackPrefs.getState()
  if (saving === 0) before = skipPrefsOf(usePlaybackPrefs.getState())
  setPrefs(patch)
  if (isDemo()) return
  saving++
  try {
    // One at a time: requests under way together may arrive in another order.
    const save = lastSave.then(() => change(patch))
    lastSave = save.catch(() => undefined)
    await save
    void queryClient.invalidateQueries({ queryKey: queryKeys.picks })
  } finally {
    saving--
    if (saving === 0) {
      const stored = queryClient.getQueryData<Preferences>(queryKeys.preferences)
      if (stored) show(stored)
      else if (before) setPrefs(before)
    }
  }
}

/** Keeps what the player skips the same as in the user's account, which other devices change too. */
export class SkipPrefsSync {
  private unsubscribe: (() => void) | undefined

  start(): void {
    if (isDemo()) return
    const observer = new QueryObserver(queryClient, preferencesQuery)
    this.unsubscribe = observer.subscribe(({ data }) => this.receive(data))
    this.receive(observer.getCurrentResult().data)
  }

  dispose(): void {
    this.unsubscribe?.()
  }

  private receive(stored: Preferences | undefined): void {
    if (!stored || saving > 0) return
    show(stored)
    // Fails quietly: the browser keeps them for the next start.
    if (usePlaybackPrefs.getState().unsaved) saveSkipPrefs({}).catch(() => undefined)
  }
}
