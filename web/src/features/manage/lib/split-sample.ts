const SAMPLE_NAMES = ['Artist A', 'Artist B', 'Artist C', 'Artist D']

export function splitSample(separators: string, keptWhole: string): string {
  const seps = separators.split(/\s+/).filter(Boolean).slice(0, 3)
  const kept = keptWhole
    .split('\n')
    .map((name) => name.trim())
    .find(Boolean)
  if (seps.length === 0) return 'Artist A、Artist B feat. Artist C'
  const names = SAMPLE_NAMES.slice(0, seps.length + 1)
  if (kept) names[names.length - 1] = kept
  // CJK punctuation takes no spaces around it.
  const join = (sep: string) => (/^[\u3000-\u303f\uff00-\uffef]+$/u.test(sep) ? sep : ` ${sep} `)
  return names.reduce((sample, name, i) => (i === 0 ? name : sample + join(seps[i - 1]) + name), '')
}
