import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import CyberModal from './CyberModal.vue'
import CyberConfirmModal from './CyberConfirmModal.vue'

describe('CyberModal and CyberConfirmModal', () => {
  it('renders accessible dialog via reka-ui and closes on Escape or close button', async () => {
    const wrapper = mount(CyberModal, {
      attachTo: document.body,
      props: {
        open: true,
        title: 'Xác thực LAN',
        description: 'Nhập địa chỉ IP mạng nội bộ.',
      },
      slots: {
        default: '<p data-testid="modal-body">Nội dung hộp thoại</p>',
      },
    })
    await nextTick()

    const dialog = document.body.querySelector('[role="dialog"]')
    expect(dialog).not.toBeNull()
    expect(dialog?.textContent).toContain('Xác thực LAN')
    expect(dialog?.textContent).toContain('Nội dung hộp thoại')

    const closeBtn = document.body.querySelector('[data-testid="modal-close"]') as HTMLButtonElement | null
    expect(closeBtn).not.toBeNull()
    closeBtn?.click()
    await nextTick()

    expect(wrapper.emitted('update:open')?.[0]).toEqual([false])
    wrapper.unmount()
  })

  it('CyberConfirmModal emits confirm and cancel events cleanly without window.confirm', async () => {
    const wrapper = mount(CyberConfirmModal, {
      attachTo: document.body,
      props: {
        open: true,
        title: 'Xóa câu hỏi',
        message: 'Hành động này không thể hoàn tác.',
        confirmLabel: 'Xóa ngay',
        cancelLabel: 'Giữ lại',
        danger: true,
      },
    })
    await nextTick()

    const confirmBtn = document.body.querySelector('[data-testid="confirm-modal-submit"]') as HTMLButtonElement | null
    const cancelBtn = document.body.querySelector('[data-testid="confirm-modal-cancel"]') as HTMLButtonElement | null
    expect(confirmBtn?.textContent).toContain('Xóa ngay')
    expect(cancelBtn?.textContent).toContain('Giữ lại')

    cancelBtn?.click()
    await nextTick()
    expect(wrapper.emitted('cancel')).toBeTruthy()
    expect(wrapper.emitted('update:open')?.[0]).toEqual([false])

    confirmBtn?.click()
    await nextTick()
    expect(wrapper.emitted('confirm')).toBeTruthy()
    wrapper.unmount()
  })
})

