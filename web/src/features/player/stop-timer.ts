/**
 * Auto-stop timer state (docs/architecture/contract.md §9.4): set from the timer panel
 * (`components/stop-timer-button.tsx`) and Settings → Playback, run by `engine/stop-timer.ts`.
 * Only "When you're away" (`idle`) is persisted (per browser).
 *
 *   const sleep = useStopTimer((s) => s.sleep)   // {kind: 'time', endsAt} | {kind: 'track'} | null
 */
import { create } from 'zustand'
import { createJSONStorage, persist } from 'zustand/middleware'

import {
  expireTimer,
  extendSleep,
  sanitizeTimer,
  setIdle,
  setIdleMinutes,
  sleepFor,
  TIMER_OFF,
  touchIdle,
  type IdleTimer,
  type StopTimer,
} from './lib/stop-timer'

export interface StopTimerState extends StopTimer {
  /** Volume factor of the fade-out before a stop (1 = none); set by the engine, not persisted. */
  fade: number
  /** Stop `minutes` from now, replacing a running sleep timer. */
  sleepFor(minutes: number): void
  /** Stop at the end of the song that is playing. */
  sleepAtTrackEnd(): void
  /** Add `minutes` to a running time sleep timer. */
  extend(minutes: number): void
  cancelSleep(): void
  setIdle(on: boolean): void
  setIdleMinutes(minutes: number): void
  /** The user did something: the idle count starts again from now. */
  touch(): void
  /** That part stopped playback (called by the engine). */
  expire(part: 'sleep' | 'idle'): void
  setFade(fade: number): void
}

export const useStopTimer = create<StopTimerState>()(
  persist(
    (set) => ({
      ...TIMER_OFF,
      fade: 1,
      sleepFor: (minutes) => set({ sleep: sleepFor(minutes, Date.now()) }),
      sleepAtTrackEnd: () => set({ sleep: { kind: 'track' } }),
      extend: (minutes) => set((s) => ({ sleep: extendSleep(s.sleep, minutes, Date.now()) })),
      cancelSleep: () => set({ sleep: null }),
      setIdle: (on) => set((s) => ({ idle: setIdle(s.idle, on, Date.now()) })),
      setIdleMinutes: (minutes) => set((s) => ({ idle: setIdleMinutes(s.idle, minutes, Date.now()) })),
      touch: () =>
        set((s) => {
          const idle = touchIdle(s.idle, Date.now())
          return idle === s.idle ? s : { idle }
        }),
      expire: (part) => set((s) => expireTimer(s, part)),
      setFade: (fade) => set((s) => (s.fade === fade ? s : { fade })),
    }),
    {
      name: 'rainy.stop-timer',
      version: 2,
      storage: createJSONStorage(() => localStorage),
      partialize: (s): { idle: Pick<IdleTimer, 'on' | 'minutes'> } => ({ idle: { on: s.idle.on, minutes: s.idle.minutes } }),
      // Version 1 stored `{mode, minutes}`; `sanitizeTimer` reads both shapes.
      migrate: (persisted) => persisted as StopTimerState,
      merge: (persisted, current) => ({ ...current, ...sanitizeTimer(persisted) }),
    },
  ),
)
