// Run with `pnpm test` (node --test).
import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

import {
  dueTimer,
  endsOnItsOwn,
  expireTimer,
  extendSleep,
  fadeFactor,
  IDLE_OFF,
  idleOptions,
  nextDeadline,
  remainingSeconds,
  sanitizeTimer,
  setIdle,
  setIdleMinutes,
  sleepFor,
  songSecondsLeft,
  stepMinutes,
  TIMER_OFF,
  touchIdle,
  type StopTimer,
} from '../src/features/player/lib/stop-timer.ts'

const MIN = 60_000

/** The deadline of a time sleep timer. */
function endsAt(sleep: ReturnType<typeof extendSleep>): number | undefined {
  return sleep?.kind === 'time' ? sleep.endsAt : undefined
}

describe('sleepFor and extendSleep', () => {
  it('stops the picked time from now', () => {
    assert.deepEqual(sleepFor(30, 1000), { kind: 'time', minutes: 30, endsAt: 1000 + 30 * MIN })
  })

  it('adds time to the deadline, counting from now once it is past', () => {
    assert.equal(endsAt(extendSleep(sleepFor(30, 0), 10, 5 * MIN)), 40 * MIN)
    assert.equal(endsAt(extendSleep({ kind: 'time', minutes: 1, endsAt: MIN }, 10, 2 * MIN)), 12 * MIN)
  })

  it('leaves "at the end of this song" and no timer alone', () => {
    const track = { kind: 'track' } as const
    assert.equal(extendSleep(track, 10, 0), track)
    assert.equal(extendSleep(null, 10, 0), null)
  })
})

describe('idle', () => {
  it('counts from when it is turned on and stops counting when turned off', () => {
    const on = setIdle(IDLE_OFF, true, 1000)
    assert.deepEqual(on, { on: true, minutes: 30, endsAt: 1000 + 30 * MIN })
    assert.deepEqual(setIdle(on, false, 2000), { on: false, minutes: 30, endsAt: null })
  })

  it('restarts a running count with a new time and only stores it while off', () => {
    assert.equal(setIdleMinutes(setIdle(IDLE_OFF, true, 0), 15, 10 * MIN).endsAt, 25 * MIN)
    assert.deepEqual(setIdleMinutes(IDLE_OFF, 15, 10 * MIN), { on: false, minutes: 15, endsAt: null })
  })

  it('restarts the count on activity and keeps it for activity in quick succession', () => {
    const idle = setIdle(IDLE_OFF, true, 0)
    assert.equal(touchIdle(idle, 10 * MIN).endsAt, 40 * MIN)
    assert.equal(touchIdle(idle, 4000), idle)
    assert.equal(touchIdle(IDLE_OFF, 10 * MIN), IDLE_OFF)
  })

  it('counts again after it stopped playback', () => {
    const waiting = expireTimer({ sleep: null, idle: setIdle(IDLE_OFF, true, 0) }, 'idle').idle
    assert.deepEqual(waiting, { on: true, minutes: 30, endsAt: null })
    assert.equal(touchIdle(waiting, 60 * MIN).endsAt, 90 * MIN)
  })
})

describe('dueTimer and expireTimer', () => {
  const both: StopTimer = { sleep: sleepFor(15, 0), idle: setIdle(IDLE_OFF, true, 0) }

  it('reports whichever deadline passed first, the sleep timer before idle', () => {
    assert.equal(dueTimer(both, 14 * MIN), null)
    assert.equal(dueTimer(both, 15 * MIN), 'sleep')
    assert.equal(dueTimer({ ...both, sleep: null }, 30 * MIN), 'idle')
    assert.equal(dueTimer({ sleep: { kind: 'track' }, idle: IDLE_OFF }, Number.MAX_SAFE_INTEGER), null)
  })

  it('ends only the part that stopped playback', () => {
    assert.deepEqual(expireTimer(both, 'sleep'), { sleep: null, idle: both.idle })
    assert.deepEqual(expireTimer(both, 'idle'), { sleep: both.sleep, idle: { ...both.idle, endsAt: null } })
  })

  it('wakes for the earliest deadline', () => {
    assert.equal(nextDeadline(both), 15 * MIN)
    assert.equal(nextDeadline({ sleep: { kind: 'track' }, idle: both.idle }), 30 * MIN)
    assert.equal(nextDeadline(TIMER_OFF), null)
  })
})

describe('fadeFactor', () => {
  it('fades over the last ten seconds', () => {
    assert.equal(fadeFactor(null), 1)
    assert.equal(fadeFactor(30), 1)
    assert.equal(fadeFactor(5), 0.5)
    assert.equal(fadeFactor(-1), 0)
  })
})

describe('sanitizeTimer', () => {
  it('restores "When you\'re away" without a deadline and never a sleep timer', () => {
    assert.deepEqual(sanitizeTimer({ idle: { on: true, minutes: 60, endsAt: 123 }, sleep: { kind: 'track' } }), {
      sleep: null,
      idle: { on: true, minutes: 60, endsAt: null },
    })
    assert.deepEqual(sanitizeTimer({ idle: { on: false, minutes: 7 } }), { sleep: null, idle: { on: false, minutes: 7, endsAt: null } })
  })

  it('reads the version 1 shape', () => {
    assert.deepEqual(sanitizeTimer({ mode: 'idle', minutes: 45 }), { sleep: null, idle: { on: true, minutes: 45, endsAt: null } })
    assert.deepEqual(sanitizeTimer({ mode: 'sleep', minutes: 30 }), TIMER_OFF)
  })

  it('drops anything invalid', () => {
    for (const minutes of [0, 7.5, 5000, '30']) {
      assert.deepEqual(sanitizeTimer({ idle: { on: true, minutes } }), TIMER_OFF, String(minutes))
    }
    assert.deepEqual(sanitizeTimer(null), TIMER_OFF)
  })
})

describe('stepMinutes', () => {
  it('steps by 5 up to an hour, then by 15, within 5 minutes and a day', () => {
    assert.equal(stepMinutes(20, 1), 25)
    assert.equal(stepMinutes(60, 1), 75)
    assert.equal(stepMinutes(75, -1), 60)
    assert.equal(stepMinutes(60, -1), 55)
    assert.equal(stepMinutes(5, -1), 5)
    assert.equal(stepMinutes(1440, 1), 1440)
  })
})

describe('idleOptions', () => {
  it('offers the presets plus a saved time that is not one of them', () => {
    assert.deepEqual(idleOptions(30), [15, 30, 45, 60, 90, 120])
    assert.deepEqual(idleOptions(7), [7, 15, 30, 45, 60, 90, 120])
  })
})

describe('remainingSeconds', () => {
  it('rounds up and never goes below zero', () => {
    assert.equal(remainingSeconds(10_000, 0), 10)
    assert.equal(remainingSeconds(10_000, 9_001), 1)
    assert.equal(remainingSeconds(10_000, 12_000), 0)
  })
})

describe('endsOnItsOwn', () => {
  it('lets "At the end of this song" stop a song, not a live stream or nothing', () => {
    assert.equal(endsOnItsOwn({}), true)
    assert.equal(endsOnItsOwn({ isRadio: true }), false)
    assert.equal(endsOnItsOwn(undefined), false)
  })
})

describe('songSecondsLeft', () => {
  const song = { currentTime: 100, duration: 160, playing: true, positionAt: 0, playingSince: 0, now: 0 }

  it('runs the position on between updates while playing', () => {
    assert.equal(songSecondsLeft({ ...song, positionAt: 1_000, now: 3_000 }), 58)
    assert.equal(songSecondsLeft({ ...song, playing: false, positionAt: 1_000, now: 3_000 }), 60)
  })

  it('does not count a pause as played time', () => {
    // The last position arrived before a five-minute pause; playback resumed a moment ago.
    const resumed = songSecondsLeft({ ...song, positionAt: 0, playingSince: 5 * MIN, now: 5 * MIN + 500 })
    assert.equal(resumed, 59.5)
  })

  it('has no answer without a duration', () => {
    assert.equal(songSecondsLeft({ ...song, duration: 0 }), null)
    assert.equal(songSecondsLeft({ ...song, duration: Number.POSITIVE_INFINITY }), null)
  })
})
