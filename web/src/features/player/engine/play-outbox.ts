import { isApiError } from '@/lib/api/client'
import { api } from '@/lib/api/endpoints'
import type { PlayReport } from '@/lib/api/types'

import { currentUserId } from './engine-state'

const PREFIX = 'rainy.plays.'
const BATCH = 100
const MAX_WAITING = 200
const SIGN_OUT_WAIT_MS = 3000

export const PLAYER_NAME = 'web'

interface Waiting {
  key: string
  text: string
  report: PlayReport
}

/** One storage key per play: tabs that share the storage cannot overwrite each other's. */
export class PlayOutbox {
  /** Beside the storage, which a browser may refuse. */
  private readonly own = new Map<string, string>()
  private held = ''
  private flushing = Promise.resolve()
  private running = false
  private again = false

  /** Stores the play that goes on, in case the page never gets to report its end. */
  hold(report: PlayReport): void {
    this.held = keyOf(report)
    write(this.held, JSON.stringify(report))
  }

  put(report: PlayReport): void {
    const key = keyOf(report)
    const text = JSON.stringify(report)
    if (key === this.held) this.held = ''
    this.own.set(key, text)
    write(key, text)
    for (const oldest of this.waiting().slice(0, -MAX_WAITING)) this.forget(oldest)
  }

  /** The page may be gone before an answer: what is stored is sent again by the next one. */
  leave(report: PlayReport): void {
    this.hold(report)
    const sent = { key: this.held, text: JSON.stringify(report) }
    void deliver([report], true).then((settled) => {
      if (settled) this.forget(sent)
    })
  }

  flush(): Promise<void> {
    this.again = true
    if (!this.running) this.flushing = this.run()
    return this.flushing
  }

  async signOut(): Promise<void> {
    let timer: ReturnType<typeof setTimeout> | undefined
    await Promise.race([
      this.flush(),
      new Promise<void>((resolve) => {
        timer = setTimeout(resolve, SIGN_OUT_WAIT_MS)
      }),
    ])
    clearTimeout(timer)
    this.held = ''
    this.own.clear()
    for (const key of storedKeys()) remove(key)
  }

  private async run(): Promise<void> {
    this.running = true
    try {
      while (this.again) {
        this.again = false
        const waiting = this.waiting()
        for (let i = 0; i < waiting.length; i += BATCH) {
          const batch = waiting.slice(i, i + BATCH)
          if (!(await deliver(batch.map((w) => w.report)))) return
          for (const sent of batch) this.forget(sent)
        }
      }
    } finally {
      this.running = false
    }
  }

  private waiting(): Waiting[] {
    const texts = new Map(storedKeys().map((key) => [key, read(key)]))
    for (const [key, text] of this.own) if (key.startsWith(userPrefix())) texts.set(key, text)
    texts.delete(this.held)
    const out: Waiting[] = []
    for (const [key, text] of texts) {
      const report = parse(text)
      if (report) out.push({ key, text, report })
      else remove(key)
    }
    return out.sort((a, b) => a.report.startedAt - b.report.startedAt)
  }

  /** Not a report that says more by now. */
  private forget({ key, text }: Pick<Waiting, 'key' | 'text'>): void {
    if (this.own.get(key) === text) this.own.delete(key)
    if (read(key) === text) remove(key)
  }
}

/** False: to be sent again later. */
async function deliver(plays: PlayReport[], keepalive = false): Promise<boolean> {
  try {
    const { results } = await api.plays({ player: PLAYER_NAME, plays }, { keepalive })
    return Array.isArray(results)
  } catch (error) {
    return isApiError(error) && error.isClientError && error.status !== 401 && error.status !== 429
  }
}

function userPrefix(): string {
  return `${PREFIX}${currentUserId()}.`
}

function keyOf(report: PlayReport): string {
  return userPrefix() + report.id
}

function parse(text: string): PlayReport | null {
  try {
    const report = JSON.parse(text) as Partial<PlayReport> | null
    const whole =
      typeof report?.id === 'string' &&
      typeof report.trackId === 'string' &&
      typeof report.startedAt === 'number' &&
      typeof report.listened === 'number'
    return whole ? (report as PlayReport) : null
  } catch {
    return null
  }
}

function storedKeys(): string[] {
  const prefix = userPrefix()
  const keys: string[] = []
  try {
    for (let i = 0; i < localStorage.length; i++) {
      const key = localStorage.key(i)
      if (key?.startsWith(prefix)) keys.push(key)
    }
  } catch {
    // storage unavailable
  }
  return keys
}

function read(key: string): string {
  try {
    return localStorage.getItem(key) ?? ''
  } catch {
    return ''
  }
}

function write(key: string, text: string): void {
  try {
    localStorage.setItem(key, text)
  } catch {
    // storage unavailable or full
  }
}

function remove(key: string): void {
  try {
    localStorage.removeItem(key)
  } catch {
    // storage unavailable
  }
}
