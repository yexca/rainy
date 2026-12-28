/**
 * Fetches the measured loudness of the entries that need it (docs/architecture/contract.md
 * §9.4), one at a time and in the order given, and remembers it. A request for a track that is
 * no longer wanted is aborted; a failed one is repeated once another track leads the list. When
 * the server is busy measuring another file, the lookup waits as long as it was told and then
 * asks for whichever track leads the list by then.
 *
 * The server may know a file's loudness without its sound span. It answers that at once, while the
 * span takes a measurement, so the lookup asks for the missing spans last.
 */
export class LoudnessLookup<Loudness extends { sound?: unknown }> {
  private readonly known = new Map<string, Loudness>()
  private readonly failed = new Set<string>()
  /** Tracks the server answered when asked for the span; one without a span has none to give. */
  private readonly askedSpan = new Set<string>()
  private wanted: readonly string[] = []
  /** Those of `wanted` whose sound span is needed too. */
  private spans: readonly string[] = []
  /** The track that led the last `want`; failures are repeated once another one leads. */
  private lead: string | undefined
  private running: { id: string; abort: AbortController } | null = null
  /** Set while waiting out a busy server. */
  private waiting: ReturnType<typeof setTimeout> | undefined
  private readonly fetch: (id: string, signal: AbortSignal, sound: boolean) => Promise<Loudness>
  private readonly onMeasured: (id: string) => void
  private readonly retryDelay: (error: unknown) => number | undefined

  /**
   * `fetch` asks for the sound span too when `sound` is set. `retryDelay` tells a busy server
   * from a failure: the milliseconds to wait before asking again, or undefined for a failure.
   */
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

  /**
   * The tracks to measure, most important first, and those of them whose sound span is needed
   * (replaces the previous lists).
   */
  want(ids: readonly string[], spans: readonly string[] = []): void {
    if (ids[0] !== this.lead) this.failed.clear()
    this.lead = ids[0]
    this.set(ids, spans)
  }

  /**
   * Starts nothing new (playback is paused): a running request for one of `ids` goes on, and any
   * other request, or a wait for a busy server, stops.
   */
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
