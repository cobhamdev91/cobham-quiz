<script setup lang="ts">
import { computed } from 'vue'
import CyberModal from '@/shared/components/CyberModal.vue'
import { t } from '@/shared/i18n/vi'

const props = withDefaults(
  defineProps<{
    open: boolean
    title: string
    message: string
    confirmLabel?: string
    cancelLabel?: string
    danger?: boolean
    busy?: boolean
  }>(),
  {
    confirmLabel: undefined,
    cancelLabel: undefined,
    danger: false,
    busy: false,
  },
)

const emit = defineEmits<{
  'update:open': [value: boolean]
  confirm: []
  cancel: []
}>()

const resolvedConfirm = computed(() => props.confirmLabel ?? t('common.confirm'))
const resolvedCancel = computed(() => props.cancelLabel ?? t('common.cancel'))

function handleCancel(): void {
  emit('cancel')
  emit('update:open', false)
}

function handleConfirm(): void {
  if (props.busy) {
    return
  }
  emit('confirm')
}
</script>

<template>
  <CyberModal :open="open" :title="title" max-width="sm" @update:open="(val) => emit('update:open', val)">
    <p class="text-sm leading-relaxed text-[var(--cb-px-muted)]">
      {{ message }}
    </p>

    <template #footer>
      <button
        type="button"
        data-testid="confirm-modal-cancel"
        :disabled="busy"
        class="cb-btn cb-btn-ghost min-h-11"
        @click="handleCancel"
      >
        {{ resolvedCancel }}
      </button>
      <button
        type="button"
        data-testid="confirm-modal-submit"
        :disabled="busy"
        class="cb-btn min-h-11"
        :class="danger ? 'cb-btn-danger' : 'cb-btn-primary'"
        @click="handleConfirm"
      >
        {{ resolvedConfirm }}
      </button>
    </template>
  </CyberModal>
</template>

