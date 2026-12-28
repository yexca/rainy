/** A moment in the playing file the engine acts at: a segment's end, or the start of a crossfade. */

/** The cue is hit this close to its time (s). */
const SLACK = 0.05
/** Within this many seconds of it a timer hits it precisely. */
const TIMER_WINDOW = 1.5

export class Cue {
  private timer: ReturnType<typeof setTimeout> | undefined

  /**
   * Whether the cue, `remaining` seconds of the file away, is due. `timeupdate` alone would miss it by
   * up to ~250 ms, so shortly before it a timer calls `check` on time.
   */
  due(remaining: number, playbackRate: number, check: () => void): boolean {
    if (remaining <= SLACK) {
      this.clear()
      return true
    }
    if (remaining < TIMER_WINDOW && this.timer === undefined) {
      this.timer = setTimeout(() => {
        this.timer = undefined
        check()
      }, (remaining * 1000) / (playbackRate > 0 ? playbackRate : 1))
    }
    return false
  }

  clear(): void {
    clearTimeout(this.timer)
    this.timer = undefined
  }
}
