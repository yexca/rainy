/** A playing tab notes the time several times a second, or about once when it is in the background. */
const PLAYING_GAP_MS = 5_000
/** Two requests sent in a row may arrive closer together than what they report happened. */
const SETTLE_MS = 1_000

/** How long ago something last changed; 0 while it is playing, unless the sound has stalled or the computer slept. */
export function changeAge(changedAt: number, playing: boolean, now: number): number {
  const age = Math.max(0, now - changedAt)
  return age < (playing ? PLAYING_GAP_MS : SETTLE_MS) ? 0 : age
}
