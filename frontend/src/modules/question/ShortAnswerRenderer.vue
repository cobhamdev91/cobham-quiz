<script setup lang="ts">
import { computed } from 'vue'
import { t } from '@/shared/i18n/vi'
import type { PublicQuestionItem, QuestionSubmission, ShortAnswerContent } from '@/shared/types/api'

const props = defineProps<{
  question: PublicQuestionItem
  modelValue?: QuestionSubmission
  disabled?: boolean
}>()

const emit = defineEmits<{
  'update:modelValue': [value: QuestionSubmission]
}>()

const content = computed(() => props.question.content as ShortAnswerContent)

const textValue = computed(() => {
  if (props.modelValue && 'text' in props.modelValue) {
    return props.modelValue.text
  }
  return ''
})

function onInput(event: Event): void {
  if (props.disabled) {
    return
  }
  const target = event.target as HTMLInputElement
  emit('update:modelValue', { text: target.value })
}
</script>

<template>
  <div class="space-y-3">
    <label :for="`sa-${question.id}`" class="block text-base font-semibold leading-relaxed text-slate-900">
      {{ content.text }}
    </label>
    <input
      :id="`sa-${question.id}`"
      type="text"
      :value="textValue"
      :disabled="disabled"
      :placeholder="content.placeholder || t('question.renderer.shortAnswerPlaceholder')"
      class="min-h-11 w-full rounded-xl border border-slate-300 bg-white px-4 py-2.5 text-sm text-slate-900 focus:border-teal-600 focus:outline-none focus:ring-2 focus:ring-teal-100 disabled:bg-slate-100"
      @input="onInput"
    />
  </div>
</template>

