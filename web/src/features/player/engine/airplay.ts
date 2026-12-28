/** AirPlay (Safari): whether a device is available, and the picker of the engine that plays. */
import { create } from 'zustand'

export interface WebKitAudioElement extends HTMLAudioElement {
  webkitShowPlaybackTargetPicker?: () => void
  webkitCurrentPlaybackTargetIsWireless?: boolean
}

/** AirPlay availability (Safari). */
export const useAirPlay = create<{ available: boolean }>()(() => ({ available: false }))

let activePicker: (() => void) | null = null

/** Open the AirPlay device picker (Safari only). */
export function showAirPlayPicker(): void {
  activePicker?.()
}

/** The running engine's picker; `null` clears it only while `picker` is still the active one. */
export function setAirPlayPicker(picker: () => void, active: boolean): void {
  if (active) activePicker = picker
  else if (activePicker === picker) activePicker = null
}

/** Whether an element plays on an AirPlay device, which plays one element at a time. */
export function playsOnAirPlay(el: HTMLAudioElement): boolean {
  return (el as WebKitAudioElement).webkitCurrentPlaybackTargetIsWireless === true
}

/** Follow an element's AirPlay availability events. */
export function watchAirPlay(el: HTMLAudioElement): void {
  el.addEventListener('webkitplaybacktargetavailabilitychanged', (event) => {
    const availability = (event as Event & { availability?: string }).availability
    useAirPlay.setState({ available: availability === 'available' })
  })
}
