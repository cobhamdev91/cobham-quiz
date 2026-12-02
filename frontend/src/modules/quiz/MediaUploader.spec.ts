import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import MediaUploader from './MediaUploader.vue'
import { useQuizStore } from '@/shared/stores/quizStore'
import { t } from '@/shared/i18n/vi'

describe('MediaUploader', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.restoreAllMocks()
  })

  it('rejects unsupported MIME types client-side without calling upload API', async () => {
    const quizStore = useQuizStore()
    const uploadSpy = vi.spyOn(quizStore, 'uploadMedia')

    const wrapper = mount(MediaUploader, { props: { modelValue: [] } })
    const input = wrapper.get('input[type="file"]')
    const badFile = new File(['hello'], 'notes.txt', { type: 'text/plain' })
    Object.defineProperty(input.element, 'files', { value: [badFile], configurable: true })
    await input.trigger('change')
    await flushPromises()

    expect(uploadSpy).not.toHaveBeenCalled()
    expect(wrapper.find('[role="alert"]').text()).toContain(t('ERR_MEDIA_UNSUPPORTED_TYPE'))
  })

  it('rejects files larger than 10 MB client-side and accepts valid image uploads', async () => {
    const quizStore = useQuizStore()
    const uploadSpy = vi.spyOn(quizStore, 'uploadMedia').mockResolvedValue({
      id: 'm-1',
      contentType: 'image/png',
      sizeBytes: 128,
      url: '/media/m-1',
      createdAt: '2026-12-01T10:00:00Z',
    })

    const wrapper = mount(MediaUploader, { props: { modelValue: [] } })
    const input = wrapper.get('input[type="file"]')

    const oversized = new File([new Uint8Array(10)], 'huge.png', { type: 'image/png' })
    Object.defineProperty(oversized, 'size', { value: 11 * 1024 * 1024 })
    Object.defineProperty(input.element, 'files', { value: [oversized], configurable: true })
    await input.trigger('change')
    await flushPromises()

    expect(uploadSpy).not.toHaveBeenCalled()
    expect(wrapper.find('[role="alert"]').text()).toContain(t('ERR_MEDIA_TOO_LARGE'))

    const valid = new File([new Uint8Array([0x89, 0x50, 0x4e, 0x47])], 'diagram.png', { type: 'image/png' })
    Object.defineProperty(input.element, 'files', { value: [valid], configurable: true })
    await input.trigger('change')
    await flushPromises()

    expect(uploadSpy).toHaveBeenCalledTimes(1)
    expect(wrapper.emitted('update:modelValue')?.[0]?.[0]).toEqual([
      { mediaId: 'm-1', type: 'image/png', url: '/media/m-1', alt: 'diagram.png' },
    ])
  })
})

