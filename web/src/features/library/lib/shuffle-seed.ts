/**
 * The seed of a list in random order. The server gives every page of a seeded list from one
 * order, so scrolling reaches each item once and a refetch keeps the order. The seed lives in
 * the URL: going back or reloading shows the same order, a visit without one draws a new one.
 */

/** Largest seed the server takes (seeds are integers from 1). */
const MAX_SEED = 0xffff_ffff

export function newShuffleSeed(): number {
  return crypto.getRandomValues(new Uint32Array(1))[0] || 1
}

/** The seed in a URL parameter, or `undefined` when it is missing or not one the server takes. */
export function parseShuffleSeed(value: string | null): number | undefined {
  if (!value || !/^[1-9]\d{0,9}$/.test(value)) return undefined
  const seed = Number(value)
  return seed <= MAX_SEED ? seed : undefined
}
