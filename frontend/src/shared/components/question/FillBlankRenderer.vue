<script setup lang="ts">
import { computed } from 'vue'
import { parseBlankSegments } from './blankTokens'
import { t } from '@/shared/i18n/vi'
import type { FillBlankContent, FillBlankSegment, PublicQuestionItem, QuestionSubmission } from '@/shared/types/index'

const props = defineProps<{
  question: PublicQuestionItem
  modelValue?: QuestionSubmission
  disabled?: boolean
}>()

const emit = defineEmits<{
  'update:modelValue': [value: QuestionSubmission]
}>()

const content = computed(() => props.question.content as FillBlankContent)

const segments = computed<FillBlankSegment[]>(() => {
  if (Array.isArray(content.value.segments) && content.value.segments.length > 0) {
    return content.value.segments
  }
  const tmpl = content.value.template || content.value.text || ''
  return parseBlankSegments(tmpl)
})

const blankValues = computed<Record<string, string>>(() => {
  if (props.modelValue && 'blanks' in props.modelValue) {
    return props.modelValue.blanks
  }
  return {}
})

function updateBlank(blankId: string, event: Event): void {
  if (props.disabled) {
    return
  }
  const target = event.target as HTMLInputElement
  emit('update:modelValue', {
    blanks: {
      ...blankValues.value,
      [blankId]: target.value,
    },
  })
}
</script>

<template>
  <div class="space-y-3">
    <p v-if="content.text" class="text-sm font-semibold text-[var(--cb-muted)]">{{ content.text }}</p>
    <div class="cb-panel-recessed p-4 text-base leading-loose text-[var(--cb-text)]">
      <template v-for="(seg, idx) in segments" :key="idx">
        <span v-if="seg.type === 'text'">{{ seg.value }}</span>
        <input
          v-else-if="seg.blankId"
          type="text"
          :data-blank-id="seg.blankId"
          :aria-label="seg.blankId"
          :value="blankValues[seg.blankId] ?? ''"
          :disabled="disabled"
          :placeholder="t('question.renderer.blankPlaceholder')"
          class="cb-input mx-1.5 inline-block w-40 border-[var(--cb-info-border)] font-semibold"
          @input="(e) => updateBlank(seg.blankId!, e)"
        />
      </template>
    </div>
  </div>
</template>

