import { defineComponent } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { useClipboard } from './useClipboard'

const ClipboardHarness = defineComponent({
  props: {
    delayMs: {
      type: Number,
      default: 1500,
    },
  },
  setup(props) {
    return useClipboard(props.delayMs)
  },
  template: '<div />',
})

describe('useClipboard', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    vi.restoreAllMocks()
  })

  afterEach(() => {
    vi.useRealTimers()
    vi.unstubAllGlobals()
  })

  it('uses navigator.clipboard.writeText and auto-clears copiedKey after timeout', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    vi.stubGlobal('navigator', { clipboard: { writeText } })

    const wrapper = mount(ClipboardHarness, { props: { delayMs: 1500 } })

    const ok = await wrapper.vm.copyText('http://192.168.1.50/rooms/AB12CD', 'lan')
    expect(ok).toBe(true)
    expect(writeText).toHaveBeenCalledWith('http://192.168.1.50/rooms/AB12CD')
    expect(wrapper.vm.copiedKey).toBe('lan')

    vi.advanceTimersByTime(1500)
    expect(wrapper.vm.copiedKey).toBeNull()
    wrapper.unmount()
  })

  it('falls back to document.execCommand copy when navigator.clipboard is unavailable over HTTP LAN', async () => {
    vi.stubGlobal('navigator', {})
    const execMock = vi.fn().mockReturnValue(true)
    Object.defineProperty(document, 'execCommand', {
      value: execMock,
      configurable: true,
      writable: true,
    })

    const wrapper = mount(ClipboardHarness, { props: { delayMs: 1200 } })

    const ok = await wrapper.vm.copyText('ABC123', 'code')
    expect(ok).toBe(true)
    expect(execMock).toHaveBeenCalledWith('copy')
    expect(wrapper.vm.copiedKey).toBe('code')

    wrapper.unmount()
  })
})
