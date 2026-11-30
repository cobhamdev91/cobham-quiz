<script setup lang="ts">
import { computed } from 'vue'
import { CheckCircle2, XCircle } from 'lucide-vue-next'
import { t } from '@/shared/i18n/vi'
import type { PublicQuestionItem, QuestionSubmission, TrueFalseContent } from '@/shared/types/api'

const props = defineProps<{
  question: PublicQuestionItem
  modelValue?: QuestionSubmission
  disabled?: boolean
}>()

const emit = defineEmits<{
  'update:modelValue': [value: QuestionSubmission]
}>()

const content = computed(() => props.question.content as TrueFalseContent)

const selectedValue = computed<boolean | null>(() => {
  if (props.modelValue && 'value' in props.modelValue) {
    return props.modelValue.value
  }
  return null
})

function choose(value: boolean): void {
  if (props.disabled) {
    return
  }
  emit('update:modelValue', { value })
}
</script>

<template>
  <fieldset class="space-y-4">
    <legend class="text-base font-semibold leading-relaxed text-slate-900">
      {{ content.text }}
    </legend>

    <div class="grid gap-3 sm:grid-cols-2">
      <button
        type="button"
        data-test="tf-true"
        :aria-pressed="selectedValue === true"
        :disabled="disabled"
        class="flex min-h-12 items-center justify-center gap-2 rounded-xl border px-4 py-3 text-sm font-semibold transition-colors disabled:cursor-not-allowed disabled:opacity-75"
        :class="
          selectedValue === true
            ? 'border-teal-700 bg-teal-50 text-teal-950 ring-2 ring-teal-200'
            : 'border-slate-200 bg-white text-slate-800 hover:border-teal-400'
        "
        @click="choose(true)"
      >
        <CheckCircle2 class="h-4 w-4 text-teal-700" aria-hidden="true" />
        <span>{{ t('question.renderer.trueLabel') }}</span>
      </button>

      <button
        type="button"
        data-test="tf-false"
        :aria-pressed="selectedValue === false"
        :disabled="disabled"
        class="flex min-h-12 items-center justify-center gap-2 rounded-xl border px-4 py-3 text-sm font-semibold transition-colors disabled:cursor-not-allowed disabled:opacity-75"
        :class="
          selectedValue === false
            ? 'border-teal-700 bg-teal-50 text-teal-950 ring-2 ring-teal-200'
            : 'border-slate-200 bg-white text-slate-800 hover:border-teal-400'
        "
        @click="choose(false)"
      >
        <XCircle class="h-4 w-4 text-rose-600" aria-hidden="true" />
        <span>{{ t('question.renderer.falseLabel') }}</span>
      </button>
    </div>
  </fieldset>
</template>

