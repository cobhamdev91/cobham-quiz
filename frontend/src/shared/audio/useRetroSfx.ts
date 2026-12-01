import { ref, type Ref } from 'vue'

/**
 * LocalStorage persistence key for the 8-bit chiptune audio mute preference.
 */
export const SFX_STORAGE_KEY = 'cobham.sfx.muted'

/**
 * Contract returned by {@link useRetroSfx}.
 */
export interface RetroSfxController {
  /** Shared mute state synced with localStorage (`false` = audio enabled). */
  isMuted: Ref<boolean>
  /** Toggle mute state, persist preference, and play confirmation blip on unmute. */
  toggleMute: () => void
  /** Short upward blip on tab switch or option selection. */
  playSelect: () => void
  /** Ascending 3-note arpeggio on correct answer or successful save/publish. */
  playSuccess: () => void
  /** Short descending buzz on wrong answer or validation/API error. */
  playError: () => void
  /** Light navigation cue on modal/CTA interaction. */
  playNav: () => void
}

type AudioContextConstructor = new () => AudioContext

function readInitialMutedState(): boolean {
  try {
    if (typeof window === 'undefined' || !window.localStorage) {
      return false
    }
    return window.localStorage.getItem(SFX_STORAGE_KEY) === '1'
  } catch {
    return false
  }
}

const sharedMuted = ref<boolean>(readInitialMutedState())
let sharedAudioContext: AudioContext | null = null

function writeMutedState(muted: boolean): void {
  try {
    if (typeof window !== 'undefined' && window.localStorage) {
      window.localStorage.setItem(SFX_STORAGE_KEY, muted ? '1' : '0')
    }
  } catch {
    // Ignore storage quota or private-mode security errors gracefully.
  }
}

function getAudioContext(): AudioContext | null {
  try {
    if (typeof window === 'undefined') {
      return null
    }
    if (sharedAudioContext) {
      if (sharedAudioContext.state === 'suspended') {
        void Promise.resolve(sharedAudioContext.resume()).catch(() => undefined)
      }
      return sharedAudioContext
    }
    const win = window as unknown as {
      AudioContext?: AudioContextConstructor
      webkitAudioContext?: AudioContextConstructor
    }
    const AudioCtor = win.AudioContext ?? win.webkitAudioContext
    if (!AudioCtor) {
      return null
    }
    const ctx = new AudioCtor()
    sharedAudioContext = ctx
    if (ctx.state === 'suspended') {
      void Promise.resolve(ctx.resume()).catch(() => undefined)
    }
    return ctx
  } catch {
    return null
  }
}

function scheduleTone(
  freqStart: number,
  freqEnd: number,
  durationSec: number,
  type: OscillatorType,
  peakGain: number,
  delaySec = 0,
): void {
  if (sharedMuted.value) {
    return
  }
  const ctx = getAudioContext()
  if (!ctx) {
    return
  }

  try {
    const startTime = ctx.currentTime + delaySec
    const endTime = startTime + durationSec
    const clampedGain = Math.min(peakGain, type === 'square' ? 0.05 : 0.07)

    const osc = ctx.createOscillator()
    const gain = ctx.createGain()

    osc.type = type
    osc.frequency.setValueAtTime(freqStart, startTime)
    if (freqEnd !== freqStart) {
      osc.frequency.linearRampToValueAtTime(freqEnd, endTime)
    }

    gain.gain.setValueAtTime(0.0001, startTime)
    gain.gain.linearRampToValueAtTime(clampedGain, startTime + Math.min(0.008, durationSec * 0.2))
    gain.gain.exponentialRampToValueAtTime(0.0001, endTime)

    osc.connect(gain)
    gain.connect(ctx.destination)

    osc.start(startTime)
    osc.stop(endTime)
  } catch {
    // Web Audio failure must never interrupt quiz or editor interactions.
  }
}

/**
 * Provides synthesized 8-bit GBA-style Web Audio sound effects with shared mute persistence.
 * Safe no-op in SSR or headless test environments lacking AudioContext.
 *
 * @returns Reactive mute flag, toggle handler, and chiptune cue triggers.
 */
export function useRetroSfx(): RetroSfxController {
  function playSelect(): void {
    scheduleTone(660, 880, 0.055, 'square', 0.045)
  }

  function playSuccess(): void {
    scheduleTone(523.25, 523.25, 0.06, 'triangle', 0.065, 0)
    scheduleTone(659.25, 659.25, 0.06, 'triangle', 0.065, 0.055)
    scheduleTone(783.99, 783.99, 0.08, 'triangle', 0.065, 0.11)
  }

  function playError(): void {
    scheduleTone(220, 155, 0.125, 'square', 0.05)
  }

  function playNav(): void {
    scheduleTone(480, 480, 0.035, 'triangle', 0.05)
  }

  function toggleMute(): void {
    const nextMuted = !sharedMuted.value
    sharedMuted.value = nextMuted
    writeMutedState(nextMuted)
    if (!nextMuted) {
      playSelect()
    }
  }

  return {
    isMuted: sharedMuted,
    toggleMute,
    playSelect,
    playSuccess,
    playError,
    playNav,
  }
}

/**
 * Resets module-level SFX singleton state for deterministic unit testing.
 */
export function __resetRetroSfxForTests(): void {
  sharedAudioContext = null
  sharedMuted.value = readInitialMutedState()
}
