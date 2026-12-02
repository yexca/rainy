/**
 * Fetches the measured loudness of the entries that need it (docs/architecture/contract.md
 * §9.4), one at a time and in the order given, and remembers it. A request for a track that is
 * no longer wanted is aborted; a failed one is repeated once another track leads the list.
 */
export class LoudnessLookup<Loudness> {
  private readonly known = new Map<string, Loudness>()
  private readonly failed = new Set<string>()
  private wanted: readonly string[] = []
  private running: { id: string; abort: AbortController } | null = null
  private readonly fetch: (id: string, signal: AbortSignal) => Promise<Loudness>
  private readonly onMeasured: (id: string) => void

  constructor(fetch: (id: string, signal: AbortSignal) => Promise<Loudness>, onMeasured: (id: string) => void) {
    this.fetch = fetch
    this.onMeasured = onMeasured
  }

  get(id: string): Loudness | undefined {
    return this.known.get(id)
  }

  /** The tracks to measure, most important first (replaces the previous list). */
  want(ids: readonly string[]): void {
    if (ids[0] !== this.wanted[0]) this.failed.clear()
    this.wanted = ids
    if (this.running && !ids.includes(this.running.id)) {
      this.running.abort.abort()
      this.running = null
    }
    this.next()
  }

  private next(): void {
    if (this.running) return
    const id = this.wanted.find((i) => !this.known.has(i) && !this.failed.has(i))
    if (id === undefined) return
    const run = { id, abort: new AbortController() }
    this.running = run
    this.fetch(id, run.abort.signal)
      .then(
        (loudness) => {
          this.known.set(id, loudness)
          if (this.running === run) this.onMeasured(id)
        },
        () => {
          if (this.running === run) this.failed.add(id)
        },
      )
      .finally(() => {
        if (this.running !== run) return
        this.running = null
        this.next()
      })
  }
}
