/** A moment in the playing file the engine acts at: a segment's end, or the start of the next entry. */

/** The cue is hit this close to its time (s). */
const SLACK = 0.05
/** The same for a precise one, whose timer first comes that much earlier (s), to look at the position again. */
const PRECISE_SLACK = 0.004
const LOOK_AGAIN = 0.03
/** Within this many seconds of it a timer hits it precisely. */
const TIMER_WINDOW = 1.5

export class Cue {
  private timer: ReturnType<typeof setTimeout> | undefined

  /**
   * Whether the cue, `remaining` seconds of the file away, is due. `timeupdate` alone would miss it by
   * up to ~250 ms, so shortly before it a timer calls `check` on time; with `precise`, to a few ms.
   */
  due(remaining: number, playbackRate: number, check: () => void, precise = false): boolean {
    if (remaining <= (precise ? PRECISE_SLACK : SLACK)) {
      this.clear()
      return true
    }
    if (remaining < TIMER_WINDOW && this.timer === undefined) {
      const wait = precise && remaining > 2 * LOOK_AGAIN ? remaining - LOOK_AGAIN : remaining
      this.timer = setTimeout(() => {
        this.timer = undefined
        check()
      }, (wait * 1000) / (playbackRate > 0 ? playbackRate : 1))
    }
    return false
  }

  clear(): void {
    clearTimeout(this.timer)
    this.timer = undefined
  }
}
