import { api } from '@/lib/api/endpoints'
import type { PlayEnd, PlayReport } from '@/lib/api/types'
import { isDemo } from '@/lib/demo'
import { queryClient } from '@/lib/query-client'
import { queryKeys } from '@/lib/query-keys'
import { registerBeforeSignOut } from '@/lib/session-reset'

import { endPlay, factsOf, noteListened, onPlayEnd } from '../lib/play-facts'
import { playOrigin } from '../lib/play-source'
import { usePlayer } from '../store'
import type { PlayableTrack } from '../types'
import { onLeavePage } from './engine-state'
import { PLAYER_NAME, PlayOutbox } from './play-outbox'

const MAX_TICK = 2

/** An entry played once, from its first sound to its end; repeating it starts another. */
interface Pass {
  id: string
  startedAt: number
  listened: number
  stored: number
  sent: number
}

export class PlayReporter {
  private entry: PlayableTrack | undefined
  private pass: Pass | null = null
  private lastTime = -1
  private readonly outbox = new PlayOutbox()
  private readonly cleanups: (() => void)[] = []

  start(entry?: PlayableTrack): void {
    this.entry = entry
    this.cleanups.push(
      onPlayEnd((end) => this.close(end)),
      registerBeforeSignOut(() => this.signOut()),
      onLeavePage(() => this.leave()),
    )
    if (!isDemo()) void this.outbox.flush()
  }

  dispose(): void {
    this.enter(undefined)
    for (const fn of this.cleanups.splice(0)) fn()
  }

  enter(entry: PlayableTrack | undefined): void {
    if (this.pass) endPlay(this.entry, 'other')
    this.entry = entry
    this.lastTime = -1
  }

  onPlaying(time: number): void {
    this.lastTime = time
    if (this.entry) this.pass ??= this.open(this.entry)
  }

  onTime(time: number, playing: boolean): void {
    const delta = time - this.lastTime
    const heard = playing && this.lastTime >= 0 && delta > 0 && delta <= MAX_TICK
    this.lastTime = time
    if (!this.entry || !heard) return
    this.pass ??= this.open(this.entry)
    this.pass.listened += delta
    noteListened(this.entry, this.pass.listened)
  }

  onSeek(time: number): void {
    this.lastTime = time
  }

  save(): void {
    const { entry, pass } = this
    if (!entry || !pass || !isReported(entry) || pass.listened <= pass.stored) return
    pass.stored = pass.listened
    this.outbox.hold(reportOf(entry, pass))
  }

  private leave(): void {
    const { entry, pass } = this
    if (!entry || !pass || !isReported(entry) || pass.listened <= pass.sent) return
    pass.sent = pass.stored = pass.listened
    this.outbox.leave(reportOf(entry, pass))
  }

  private open(entry: PlayableTrack): Pass {
    if (isReported(entry)) api.nowPlaying({ trackId: entry.id, player: PLAYER_NAME }).catch(() => undefined)
    return { id: newId(), startedAt: Date.now(), listened: 0, stored: 0, sent: 0 }
  }

  private close(end: PlayEnd): void {
    const { entry, pass } = this
    this.pass = null
    if (!entry || !pass || !isReported(entry)) return
    this.outbox.put({ ...reportOf(entry, pass), end: end === 'next' && !firstTurn(entry, pass) ? 'other' : end })
    const sent = this.outbox.flush()
    if (entry.program) void sent.then(() => showPlayed(entry))
  }

  private async signOut(): Promise<void> {
    usePlayer.getState().pause()
    if (this.pass) endPlay(this.entry, 'other')
    await this.outbox.signOut()
  }
}

/** An entry is skipped at most once, and not when an earlier pass of it ended or went further. */
function firstTurn(entry: PlayableTrack, pass: Pass): boolean {
  const { listened, end, earlier } = factsOf(entry)
  return !earlier && (!end || end === 'other') && listened <= pass.listened
}

function isReported(entry: PlayableTrack): boolean {
  return !entry.isRadio && !entry.segment && !isDemo()
}

function reportOf(entry: PlayableTrack, { id, startedAt, listened }: Pass): PlayReport {
  return { id, trackId: entry.id, startedAt, listened: Math.round(listened * 1000) / 1000, origin: playOrigin(entry) }
}

function showPlayed(entry: PlayableTrack): void {
  void queryClient.invalidateQueries({ queryKey: queryKeys.programs })
  void queryClient.invalidateQueries({ queryKey: queryKeys.album(entry.albumId) })
}

/** `crypto.randomUUID` needs HTTPS, which a server on a home network may not have. */
function newId(): string {
  return Array.from(crypto.getRandomValues(new Uint8Array(16)), (byte) => byte.toString(16).padStart(2, '0')).join('')
}
