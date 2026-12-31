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
  fade: number
  sleepFor(minutes: number): void
  sleepAtTrackEnd(): void
  extend(minutes: number): void
  cancelSleep(): void
  setIdle(on: boolean): void
  setIdleMinutes(minutes: number): void
  touch(): void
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
      // `sanitizeTimer` reads version 1 too.
      migrate: (persisted) => persisted as StopTimerState,
      merge: (persisted, current) => ({ ...current, ...sanitizeTimer(persisted) }),
    },
  ),
)
