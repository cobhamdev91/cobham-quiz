<script setup lang="ts">
import { t } from '@/shared/i18n/vi'

defineProps<{
  correctValue: boolean
}>()

const emit = defineEmits<{
  'update:correctValue': [value: boolean]
}>()
</script>

<template>
  <div class="cb-panel-recessed flex flex-wrap gap-3 p-4">
    <label class="flex min-h-11 cursor-pointer items-center gap-2 border-2 border-[var(--cb-primary-border)] bg-[var(--cb-primary-bg)] px-4 py-2 text-sm font-bold text-[var(--cb-primary-fg)]">
      <input
        type="radio"
        :checked="correctValue === true"
        class="h-4 w-4 accent-[var(--cb-primary-solid)]"
        @change="emit('update:correctValue', true)"
      />
      <span>{{ t('question.renderer.trueLabel') }}</span>
    </label>

    <label class="flex min-h-11 cursor-pointer items-center gap-2 border-2 border-[var(--cb-danger-border)] bg-[var(--cb-danger-bg)] px-4 py-2 text-sm font-bold text-[var(--cb-danger-fg)]">
      <input
        type="radio"
        :checked="correctValue === false"
        class="h-4 w-4 accent-[var(--cb-danger-border)]"
        @change="emit('update:correctValue', false)"
      />
      <span>{{ t('question.renderer.falseLabel') }}</span>
    </label>
  </div>
</template>

