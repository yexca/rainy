import type { DisplayLine, TimedWord } from '@/lib/lyrics/bilingual'
import { cn } from '@/lib/utils'

import { useActiveIndex } from '../hooks/use-active-index'

/** How long a word lights up when the lyrics do not say when it ends (ms). */
const UNKNOWN_END_MS = 400

/**
 * The text of the line being sung: with timed words, each lights up while it is sung and the
 * words to come are dimmed. Mount it for that line only.
 */
export function SungText({ line }: { line: DisplayLine }) {
  return line.words ? <SungWords words={line.words} /> : line.text
}

function SungWords({ words }: { words: readonly TimedWord[] }) {
  const current = useActiveIndex(words)
  return words.map((word, i) => (
    <span
      key={i}
      className={cn('transition-opacity duration-150 ease-linear motion-reduce:transition-none', i > current && 'opacity-45')}
      style={i === current ? { transitionDuration: `${word.end < 0 ? UNKNOWN_END_MS : word.end - word.start}ms` } : undefined}
    >
      {word.text}
    </span>
  ))
}
