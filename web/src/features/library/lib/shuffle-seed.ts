// The largest seed the server takes.
const MAX_SEED = 0xffff_ffff

export function newShuffleSeed(): number {
  return crypto.getRandomValues(new Uint32Array(1))[0] || 1
}

export function parseShuffleSeed(value: string | null): number | undefined {
  if (!value || !/^[1-9]\d{0,9}$/.test(value)) return undefined
  const seed = Number(value)
  return seed <= MAX_SEED ? seed : undefined
}
