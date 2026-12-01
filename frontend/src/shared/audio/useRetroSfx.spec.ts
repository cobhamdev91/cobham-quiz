import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  __resetRetroSfxForTests,
  SFX_STORAGE_KEY,
  useRetroSfx,
} from './useRetroSfx'

describe('useRetroSfx', () => {
  beforeEach(() => {
    localStorage.clear()
    __resetRetroSfxForTests()
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('defaults to unmuted when localStorage key is absent or invalid', () => {
    const first = useRetroSfx()
    expect(first.isMuted.value).toBe(false)

    localStorage.setItem(SFX_STORAGE_KEY, 'bad-value')
    __resetRetroSfxForTests()

    const second = useRetroSfx()
    expect(second.isMuted.value).toBe(false)
  })

  it('loads muted state when localStorage key equals "1"', () => {
    localStorage.setItem(SFX_STORAGE_KEY, '1')
    __resetRetroSfxForTests()

    const { isMuted } = useRetroSfx()
    expect(isMuted.value).toBe(true)
  })

  it('flips shared reactive state across instances and persists mute state', () => {
    const first = useRetroSfx()
    const second = useRetroSfx()

    first.toggleMute()
    expect(first.isMuted.value).toBe(true)
    expect(second.isMuted.value).toBe(true)
    expect(localStorage.getItem(SFX_STORAGE_KEY)).toBe('1')

    second.toggleMute()
    expect(first.isMuted.value).toBe(false)
    expect(second.isMuted.value).toBe(false)
    expect(localStorage.getItem(SFX_STORAGE_KEY)).toBe('0')
  })

  it('acts as a safe no-op when AudioContext is unavailable', () => {
    vi.stubGlobal('AudioContext', undefined)
    vi.stubGlobal('webkitAudioContext', undefined)

    const sfx = useRetroSfx()
    expect(() => {
      sfx.playSelect()
      sfx.playSuccess()
      sfx.playError()
      sfx.playNav()
    }).not.toThrow()
  })

  it('schedules soft chiptune tones when AudioContext exists and tolerates resume failures', () => {
    const gainSetCalls: number[] = []
    const oscillatorFreqs: number[] = []
    let stoppedCount = 0

    class MockAudioContext {
      state: AudioContextState = 'suspended'
      currentTime = 0
      destination = {} as AudioDestinationNode

      resume = vi.fn().mockRejectedValue(new Error('autoplay blocked'))

      createOscillator() {
        return {
          type: 'sine' as OscillatorType,
          frequency: {
            setValueAtTime: (freq: number) => {
              oscillatorFreqs.push(freq)
            },
            linearRampToValueAtTime: vi.fn(),
          },
          connect: vi.fn(),
          start: vi.fn(),
          stop: vi.fn(() => {
            stoppedCount += 1
          }),
        }
      }

      createGain() {
        return {
          gain: {
            setValueAtTime: vi.fn(),
            linearRampToValueAtTime: (gain: number) => {
              if (gain > 0.001) {
                gainSetCalls.push(gain)
              }
            },
            exponentialRampToValueAtTime: vi.fn(),
          },
          connect: vi.fn(),
        }
      }
    }

    vi.stubGlobal('AudioContext', MockAudioContext)

    const sfx = useRetroSfx()
    expect(() => {
      sfx.playSelect()
      sfx.playSuccess()
      sfx.playError()
      sfx.playNav()
    }).not.toThrow()

    expect(oscillatorFreqs.length).toBeGreaterThanOrEqual(5)
    expect(stoppedCount).toBeGreaterThanOrEqual(5)
    for (const gain of gainSetCalls) {
      expect(gain).toBeLessThanOrEqual(0.07)
    }

    // Muted calls should skip scheduling new tones
    const countBeforeMute = stoppedCount
    sfx.toggleMute()
    sfx.playSuccess()
    expect(stoppedCount).toBe(countBeforeMute)
  })
})
