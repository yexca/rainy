import { useSyncExternalStore } from 'react'

import { localDay } from './mix-period'
import { browserTimeZone } from './queries'

const CHECK_EVERY = 60_000

function subscribe(onChange: () => void): () => void {
  const timer = window.setInterval(onChange, CHECK_EVERY)
  document.addEventListener('visibilitychange', onChange)
  return () => {
    window.clearInterval(timer)
    document.removeEventListener('visibilitychange', onChange)
  }
}

const snapshot = () => `${localDay()} ${browserTimeZone()}`

export function useLocalDay(): { day: string; tz: string } {
  const [day, tz] = useSyncExternalStore(subscribe, snapshot).split(' ')
  return { day, tz }
}
