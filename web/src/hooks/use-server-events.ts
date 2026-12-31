import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useRef } from 'react'

import { api } from '@/lib/api/endpoints'
import type { ServerEvent } from '@/lib/api/types'
import { libraryEventAffects } from '@/lib/query-keys'

export type ServerEventType = ServerEvent['type']
export type ServerEventHandler = (data: unknown) => void

const EVENT_TYPES: readonly ServerEventType[] = ['scan', 'library', 'nowPlaying']
const MIN_DELAY = 1_000
const MAX_DELAY = 30_000

const listeners = new Map<ServerEventType, Set<ServerEventHandler>>()
const reconnectListeners = new Set<() => void>()

let source: EventSource | null = null
let connections = 0
let attempt = 0
let retryTimer: ReturnType<typeof setTimeout> | undefined
let wasOpen = false

function dispatch(type: ServerEventType, raw: string): void {
  let data: unknown = null
  if (raw) {
    try {
      data = JSON.parse(raw)
    } catch {
      data = raw
    }
  }
  for (const handler of listeners.get(type) ?? []) {
    try {
      handler(data)
    } catch (error) {
      console.error(`[events] "${type}" handler failed`, error)
    }
  }
}

function scheduleReconnect(): void {
  if (connections === 0 || retryTimer !== undefined) return
  const base = Math.min(MAX_DELAY, MIN_DELAY * 2 ** attempt)
  const delay = base / 2 + Math.random() * (base / 2)
  attempt += 1
  retryTimer = setTimeout(() => {
    retryTimer = undefined
    open()
  }, delay)
}

function open(): void {
  if (connections === 0 || source || typeof EventSource === 'undefined') return
  const es = new EventSource(api.eventsUrl())
  source = es
  for (const type of EVENT_TYPES) {
    es.addEventListener(type, (event) => dispatch(type, (event as MessageEvent<string>).data))
  }
  es.onopen = () => {
    attempt = 0
    if (wasOpen) for (const fn of reconnectListeners) fn()
    wasOpen = true
  }
  // Takes over from the browser's own retry, which gives up after an HTTP error.
  es.onerror = () => {
    es.close()
    if (source === es) source = null
    scheduleReconnect()
  }
}

function close(): void {
  clearTimeout(retryTimer)
  retryTimer = undefined
  source?.close()
  source = null
  attempt = 0
  wasOpen = false
}

function onVisibilityChange(): void {
  if (document.visibilityState !== 'visible' || connections === 0 || source) return
  clearTimeout(retryTimer)
  retryTimer = undefined
  attempt = 0
  open()
}

function connect(): () => void {
  connections += 1
  if (connections === 1) {
    document.addEventListener('visibilitychange', onVisibilityChange)
    open()
  }
  return () => {
    connections -= 1
    if (connections === 0) {
      document.removeEventListener('visibilitychange', onVisibilityChange)
      close()
    }
  }
}

function subscribe(type: ServerEventType, handler: ServerEventHandler): () => void {
  let set = listeners.get(type)
  if (!set) {
    set = new Set()
    listeners.set(type, set)
  }
  set.add(handler)
  return () => {
    set.delete(handler)
  }
}

function eventReason(data: unknown): string | undefined {
  const reason = (data as { reason?: unknown } | null)?.reason
  return typeof reason === 'string' ? reason : undefined
}

export function useServerEvents(): void {
  const queryClient = useQueryClient()

  useEffect(() => {
    const invalidateLibrary = (reason?: string) => {
      void queryClient.invalidateQueries({ predicate: (query) => libraryEventAffects(reason, query.queryKey) })
    }
    const onReconnect = () => invalidateLibrary()
    const unsubscribe = subscribe('library', (data) => invalidateLibrary(eventReason(data)))
    reconnectListeners.add(onReconnect)
    const disconnect = connect()
    return () => {
      unsubscribe()
      reconnectListeners.delete(onReconnect)
      disconnect()
    }
  }, [queryClient])
}

export function useServerEvent(type: ServerEventType, handler: ServerEventHandler): void {
  const handlerRef = useRef(handler)
  useEffect(() => {
    handlerRef.current = handler
  })
  useEffect(() => subscribe(type, (data) => handlerRef.current(data)), [type])
}
