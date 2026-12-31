import { create } from 'zustand'

export interface WebKitAudioElement extends HTMLAudioElement {
  webkitShowPlaybackTargetPicker?: () => void
  webkitCurrentPlaybackTargetIsWireless?: boolean
}

export const useAirPlay = create<{ available: boolean }>()(() => ({ available: false }))

let activePicker: (() => void) | null = null

export function showAirPlayPicker(): void {
  activePicker?.()
}

export function setAirPlayPicker(picker: () => void, active: boolean): void {
  if (active) activePicker = picker
  else if (activePicker === picker) activePicker = null
}

export function playsOnAirPlay(el: HTMLAudioElement): boolean {
  return (el as WebKitAudioElement).webkitCurrentPlaybackTargetIsWireless === true
}

export function watchAirPlay(el: HTMLAudioElement): void {
  el.addEventListener('webkitplaybacktargetavailabilitychanged', (event) => {
    const availability = (event as Event & { availability?: string }).availability
    useAirPlay.setState({ available: availability === 'available' })
  })
}
