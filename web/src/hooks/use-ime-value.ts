import { useRef, useState, type CompositionEvent } from 'react'

import { IME_IDLE, stepIme, type ImeEvent, type ImeState } from '@/lib/ime'

export function useImeValue(value: string, onChange: (value: string) => void) {
  // A ref: composition and input events can arrive within one render.
  const state = useRef<ImeState>(IME_IDLE)
  const [draft, setDraft] = useState<string | null>(null)

  const dispatch = (event: ImeEvent) => {
    const step = stepIme(state.current, event)
    state.current = step.state
    setDraft(step.state.draft)
    if (step.commit !== undefined && step.commit !== value) onChange(step.commit)
  }

  return {
    value: draft ?? value,
    isComposing: () => state.current.composing,
    change: (next: string, nativeEvent?: Event) =>
      dispatch({ type: 'input', value: next, isComposing: !!(nativeEvent as InputEvent | undefined)?.isComposing }),
    handlers: {
      onCompositionStart: (event: CompositionEvent<HTMLInputElement>) =>
        dispatch({ type: 'start', value: event.currentTarget.value }),
      onCompositionEnd: (event: CompositionEvent<HTMLInputElement>) =>
        dispatch({ type: 'end', value: event.currentTarget.value }),
    },
  }
}
