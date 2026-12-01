<script setup lang="ts">
import { computed } from 'vue'
import { t } from '@/shared/i18n/vi'
import type { FillBlankContent, FillBlankSegment, PublicQuestionItem, QuestionSubmission } from '@/shared/types/api'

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
  const out: FillBlankSegment[] = []
  const re = /\{\{([a-zA-Z0-9_-]+)\}\}/g
  let lastIdx = 0
  for (const match of tmpl.matchAll(re)) {
    const start = match.index ?? 0
    if (start > lastIdx) {
      out.push({ type: 'text', value: tmpl.slice(lastIdx, start) })
    }
    out.push({ type: 'blank', blankId: match[1] })
    lastIdx = start + match[0].length
  }
  if (lastIdx < tmpl.length) {
    out.push({ type: 'text', value: tmpl.slice(lastIdx) })
  }
  return out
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
    <p v-if="content.text" class="text-sm font-semibold text-[#475569]">{{ content.text }}</p>
    <div class="gba-panel-muted p-4 font-sans text-base leading-loose text-[#1E293B]">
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
          class="gba-input mx-1.5 inline-block w-40 border-[#2563EB] bg-[#FFFDF5] font-semibold"
          @input="(e) => updateBlank(seg.blankId!, e)"
        />
      </template>
    </div>
  </div>
</template>
