export class LoudnessLookup<Loudness extends { sound?: unknown }> {
  private readonly known = new Map<string, Loudness>()
  private readonly failed = new Set<string>()
  private readonly askedSpan = new Set<string>()
  private wanted: readonly string[] = []
  private spans: readonly string[] = []
  private lead: string | undefined
  private running: { id: string; abort: AbortController } | null = null
  private waiting: ReturnType<typeof setTimeout> | undefined
  private readonly fetch: (id: string, signal: AbortSignal, sound: boolean) => Promise<Loudness>
  private readonly onMeasured: (id: string) => void
  private readonly retryDelay: (error: unknown) => number | undefined

  constructor(
    fetch: (id: string, signal: AbortSignal, sound: boolean) => Promise<Loudness>,
    onMeasured: (id: string) => void,
    retryDelay: (error: unknown) => number | undefined = () => undefined,
  ) {
    this.fetch = fetch
    this.onMeasured = onMeasured
    this.retryDelay = retryDelay
  }

  get(id: string): Loudness | undefined {
    return this.known.get(id)
  }

  want(ids: readonly string[], spans: readonly string[] = []): void {
    if (ids[0] !== this.lead) this.failed.clear()
    this.lead = ids[0]
    this.set(ids, spans)
  }

  keep(ids: readonly string[]): void {
    this.set(this.running && ids.includes(this.running.id) ? [this.running.id] : [], [])
  }

  private set(ids: readonly string[], spans: readonly string[]): void {
    this.wanted = ids
    this.spans = spans
    if (this.running && !ids.includes(this.running.id)) {
      this.running.abort.abort()
      this.running = null
    }
    if (ids.length === 0) {
      clearTimeout(this.waiting)
      this.waiting = undefined
    }
    this.next()
  }

  private next(): void {
    if (this.running || this.waiting !== undefined) return
    const open = this.wanted.filter((i) => !this.failed.has(i))
    const unknown = open.find((i) => !this.known.has(i))
    const id = unknown ?? open.find((i) => this.lacksSpan(i))
    if (id === undefined) return
    const sound = unknown === undefined
    const run = { id, abort: new AbortController() }
    this.running = run
    let delay: number | undefined
    this.fetch(id, run.abort.signal, sound)
      .then(
        (loudness) => {
          this.known.set(id, loudness)
          if (sound) this.askedSpan.add(id)
          if (this.running === run) this.onMeasured(id)
        },
        (error: unknown) => {
          if (this.running !== run) return
          delay = this.retryDelay(error)
          if (delay === undefined) this.failed.add(id)
        },
      )
      .finally(() => {
        if (this.running !== run) return
        this.running = null
        if (delay === undefined) {
          this.next()
          return
        }
        this.waiting = setTimeout(() => {
          this.waiting = undefined
          this.next()
        }, delay)
      })
  }

  private lacksSpan(id: string): boolean {
    return this.spans.includes(id) && !this.askedSpan.has(id) && this.known.get(id)?.sound === undefined
  }
}
