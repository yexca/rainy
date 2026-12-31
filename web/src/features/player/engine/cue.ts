const SLACK = 0.05
const PRECISE_SLACK = 0.004
/** A precise cue's timer comes this much early (s), to read the position once more. */
const LOOK_AGAIN = 0.03
const TIMER_WINDOW = 1.5

export class Cue {
  private timer: ReturnType<typeof setTimeout> | undefined

  /** `timeupdate` alone would miss the cue by up to ~250 ms. */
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
