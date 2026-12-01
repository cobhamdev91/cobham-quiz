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
    <label :for="`sa-${question.id}`" class="block font-sans text-base font-semibold leading-relaxed text-[#1E293B] sm:text-lg">
      {{ content.text }}
    </label>
    <input
      :id="`sa-${question.id}`"
      type="text"
      :value="textValue"
      :disabled="disabled"
      :placeholder="content.placeholder || t('question.renderer.shortAnswerPlaceholder')"
      class="gba-input"
      @input="onInput"
    />
  </div>
</template>
