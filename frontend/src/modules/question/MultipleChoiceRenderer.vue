<script setup lang="ts">
import { computed } from 'vue'
import { Check } from 'lucide-vue-next'
import { t } from '@/shared/i18n/vi'
import type { ChoiceQuestionContent, PublicQuestionItem, QuestionSubmission } from '@/shared/types/api'

const props = defineProps<{
  question: PublicQuestionItem
  modelValue?: QuestionSubmission
  disabled?: boolean
}>()

const emit = defineEmits<{
  'update:modelValue': [value: QuestionSubmission]
}>()

const content = computed(() => props.question.content as ChoiceQuestionContent)

const selectedIds = computed(() => {
  if (props.modelValue && 'selectedOptionIds' in props.modelValue) {
    return props.modelValue.selectedOptionIds
  }
  return []
})

function isSelected(optionId: string): boolean {
  return selectedIds.value.includes(optionId)
}

function toggleOption(optionId: string): void {
  if (props.disabled) {
    return
  }
  const next = isSelected(optionId)
    ? selectedIds.value.filter((id) => id !== optionId)
    : [...selectedIds.value, optionId]
  emit('update:modelValue', { selectedOptionIds: next })
}
</script>

<template>
  <fieldset class="space-y-4">
    <legend class="text-base font-semibold leading-relaxed text-slate-900">
      {{ content.text }}
    </legend>
    <p class="text-xs font-medium text-teal-800">{{ t('question.renderer.multipleHint') }}</p>

    <div class="grid gap-2.5 sm:grid-cols-2">
      <button
        v-for="opt in content.options"
        :key="opt.id"
        type="button"
        role="checkbox"
        :aria-checked="isSelected(opt.id)"
        :disabled="disabled"
        class="flex min-h-11 w-full items-start gap-3 rounded-xl border px-4 py-3 text-left text-sm transition-colors disabled:cursor-not-allowed disabled:opacity-75"
        :class="
          isSelected(opt.id)
            ? 'border-teal-700 bg-teal-50 font-semibold text-teal-950 ring-2 ring-teal-200'
            : 'border-slate-200 bg-white text-slate-800 hover:border-teal-400 hover:bg-slate-50'
        "
        @click="toggleOption(opt.id)"
      >
        <span
          class="mt-0.5 inline-flex h-5 w-5 shrink-0 items-center justify-center rounded border"
          :class="isSelected(opt.id) ? 'border-teal-700 bg-teal-700 text-white' : 'border-slate-300 bg-white'"
        >
          <Check v-if="isSelected(opt.id)" class="h-3.5 w-3.5" aria-hidden="true" />
        </span>
        <div class="flex-1 space-y-2">
          <span class="block leading-snug">{{ opt.text }}</span>
          <img
            v-if="opt.media?.url && opt.media.type.startsWith('image/')"
            :src="opt.media.url"
            :alt="opt.media.alt || opt.text"
            class="max-h-36 rounded-lg border border-slate-200 object-contain"
          />
        </div>
      </button>
    </div>
  </fieldset>
</template>

