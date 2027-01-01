import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Segmented } from '@/components/segmented'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import {
  canControlVolume,
  canPlayFormat,
  clampLongTrackMinutes,
  idleOptions,
  MAX_LONG_TRACK_MINUTES,
  MIN_LONG_TRACK_MINUTES,
  saveSkipPrefs,
  usePlaybackPrefs,
  useStopTimer,
} from '@/features/player/settings-api'
import { usePlayer } from '@/features/player/store'
import type { ReplayGainMode, StreamQuality, TranscodeFormat } from '@/features/player/types'
import { errorMessage } from '@/lib/errors'
import { formatNumber } from '@/lib/format'
import { isIOS } from '@/lib/platform'

import { SettingsRow, SettingsSection } from './settings-ui'

function mbPerHour(kbps: number): number {
  return Math.round((kbps * 3600) / 8 / 1000)
}

export function PlaybackSection() {
  const { t } = useTranslation('settings')
  const quality = usePlaybackPrefs((s) => s.quality)
  const format = usePlaybackPrefs((s) => s.format)
  const replayGain = usePlaybackPrefs((s) => s.replayGain)
  const preloadNext = usePlaybackPrefs((s) => s.preloadNext)
  const smartCrossfade = usePlaybackPrefs((s) => s.smartCrossfade)
  const lyricsTranslation = usePlaybackPrefs((s) => s.lyricsTranslation)
  const setPrefs = usePlaybackPrefs((s) => s.setPrefs)
  const infinite = usePlayer((s) => s.infinite)
  const toggleInfinite = usePlayer((s) => s.toggleInfinite)
  const awayOn = useStopTimer((s) => s.idle.on)
  const awayMinutes = useStopTimer((s) => s.idle.minutes)
  const setAway = useStopTimer((s) => s.setIdle)
  const setAwayMinutes = useStopTimer((s) => s.setIdleMinutes)
  const volumeControl = canControlVolume()
  const crossfadeSupported = volumeControl && !isIOS
  const opusSupported = canPlayFormat('opus')

  const qualityHint =
    quality === 'original'
      ? t('playback.qualityOriginalHint')
      : t('playback.qualityHint', { mb: formatNumber(mbPerHour(Number(quality))) })

  const qualities: { value: StreamQuality; label: string }[] = [
    { value: 'original', label: t('playback.original') },
    { value: '320', label: '320' },
    { value: '192', label: '192' },
    { value: '128', label: '128' },
  ]
  const formats: { value: TranscodeFormat; label: string; disabled?: boolean }[] = [
    { value: 'mp3', label: 'MP3' },
    { value: 'aac', label: 'AAC' },
    { value: 'opus', label: 'Opus' },
  ]
  const gains: { value: ReplayGainMode; label: string }[] = [
    { value: 'off', label: t('playback.rgOff') },
    { value: 'track', label: t('playback.rgTrack') },
    { value: 'album', label: t('playback.rgAlbum') },
  ]

  return (
    <SettingsSection id="playback" title={t('playback.title')} footer={t('playback.footer')}>
      <SettingsRow label={t('playback.quality')} description={qualityHint} stacked>
        <Segmented label={t('playback.quality')} value={quality} onChange={(v) => setPrefs({ quality: v })} options={qualities} />
      </SettingsRow>
      <SettingsRow
        label={t('playback.format')}
        description={format === 'opus' && !opusSupported ? t('playback.opusUnsupported') : t('playback.formatHint')}
        stacked
      >
        <Segmented label={t('playback.format')} value={format} onChange={(v) => setPrefs({ format: v })} options={formats} />
      </SettingsRow>
      <SettingsRow
        label={t('playback.replayGain')}
        description={volumeControl ? t('playback.replayGainHint') : t('playback.replayGainUnsupported')}
        stacked
      >
        <Segmented
          label={t('playback.replayGain')}
          value={volumeControl ? replayGain : 'off'}
          onChange={(v) => setPrefs({ replayGain: v })}
          options={gains}
          disabled={!volumeControl}
        />
      </SettingsRow>
      <SettingsRow
        label={t('playback.gapless')}
        description={isIOS ? t('playback.gaplessUnsupported') : t('playback.gaplessHint')}
        htmlFor="settings-gapless"
      >
        <Switch
          id="settings-gapless"
          checked={preloadNext && !isIOS}
          disabled={isIOS}
          onCheckedChange={(checked) => setPrefs({ preloadNext: checked })}
        />
      </SettingsRow>
      <SettingsRow
        label={t('playback.crossfade')}
        description={crossfadeSupported ? t('playback.crossfadeHint') : t('playback.crossfadeUnsupported')}
        htmlFor="settings-crossfade"
      >
        <Switch
          id="settings-crossfade"
          checked={smartCrossfade && crossfadeSupported}
          disabled={!crossfadeSupported}
          onCheckedChange={(checked) => setPrefs({ smartCrossfade: checked })}
        />
      </SettingsRow>
      <SettingsRow label={t('playback.infinite')} description={t('playback.infiniteHint')} htmlFor="settings-infinite">
        <Switch id="settings-infinite" checked={infinite} onCheckedChange={(checked) => checked !== infinite && toggleInfinite()} />
      </SettingsRow>
      <SettingsRow label={t('playback.away')} description={t('playback.awayHint')} htmlFor="settings-away">
        <Switch id="settings-away" checked={awayOn} onCheckedChange={setAway} />
      </SettingsRow>
      {awayOn ? (
        <SettingsRow label={t('playback.awayMinutes')} htmlFor="settings-away-minutes">
          <Select value={String(awayMinutes)} onValueChange={(value) => setAwayMinutes(Number(value))}>
            <SelectTrigger id="settings-away-minutes" className="h-11 w-32 md:h-9">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {idleOptions(awayMinutes).map((m) => (
                <SelectItem key={m} value={String(m)}>
                  {t('common:duration.minutes', { minutes: m })}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </SettingsRow>
      ) : null}
      <SettingsRow
        label={t('playback.lyricsTranslation')}
        description={t('playback.lyricsTranslationHint')}
        htmlFor="settings-lyrics-translation"
      >
        <Switch
          id="settings-lyrics-translation"
          checked={lyricsTranslation}
          onCheckedChange={(checked) => setPrefs({ lyricsTranslation: checked })}
        />
      </SettingsRow>
    </SettingsSection>
  )
}

export function SkippingSection() {
  const { t } = useTranslation('settings')
  const skipLongTracks = usePlaybackPrefs((s) => s.skipLongTracks)
  const longTrackMinutes = usePlaybackPrefs((s) => s.longTrackMinutes)
  const skipInstrumentals = usePlaybackPrefs((s) => s.skipInstrumentals)
  const save = (patch: Parameters<typeof saveSkipPrefs>[0]) => {
    saveSkipPrefs(patch).catch((error: unknown) => toast.error(errorMessage(error, t)))
  }

  return (
    <SettingsSection id="skipping" title={t('skipping.title')} footer={t('skipping.footer')}>
      <SettingsRow
        label={t('skipping.skipLong')}
        description={t('skipping.skipLongHint', { minutes: longTrackMinutes })}
        htmlFor="settings-skip-long"
      >
        <Switch
          id="settings-skip-long"
          checked={skipLongTracks}
          onCheckedChange={(checked) => save({ skipLongTracks: checked })}
        />
      </SettingsRow>
      {skipLongTracks ? (
        <SettingsRow
          label={t('skipping.longMinutes')}
          description={t('skipping.longMinutesHint', { min: MIN_LONG_TRACK_MINUTES, max: MAX_LONG_TRACK_MINUTES })}
          htmlFor="settings-long-minutes"
        >
          {/* Keyed, so the field resets to the clamped value after an edit. */}
          <LongMinutesInput
            key={longTrackMinutes}
            value={longTrackMinutes}
            unit={t('skipping.minutesUnit')}
            onCommit={(minutes) => save({ longTrackMinutes: minutes })}
          />
        </SettingsRow>
      ) : null}
      <SettingsRow
        label={t('skipping.skipInstrumentals')}
        description={t('skipping.skipInstrumentalsHint')}
        htmlFor="settings-skip-instrumentals"
      >
        <Switch
          id="settings-skip-instrumentals"
          checked={skipInstrumentals}
          onCheckedChange={(checked) => save({ skipInstrumentals: checked })}
        />
      </SettingsRow>
    </SettingsSection>
  )
}

function LongMinutesInput({ value, unit, onCommit }: { value: number; unit: string; onCommit: (minutes: number) => void }) {
  const [draft, setDraft] = useState(String(value))

  const commit = () => {
    const minutes = clampLongTrackMinutes(draft === '' ? Number.NaN : Number(draft), value)
    setDraft(String(minutes))
    if (minutes !== value) onCommit(minutes)
  }
  const onSubmit = (event: FormEvent) => {
    event.preventDefault()
    commit()
  }

  return (
    <form onSubmit={onSubmit} className="flex items-center gap-2">
      <Input
        id="settings-long-minutes"
        value={draft}
        onChange={(event) => setDraft(event.target.value.replace(/\D/g, '').slice(0, 3))}
        onBlur={commit}
        inputMode="numeric"
        autoComplete="off"
        enterKeyHint="done"
        className="tnum h-11 w-20 text-right md:h-9"
      />
      <span className="text-sm text-muted-foreground">{unit}</span>
    </form>
  )
}
