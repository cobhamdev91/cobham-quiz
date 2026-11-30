<script setup lang="ts">
import { computed } from 'vue'
import { CheckCircle2 } from 'lucide-vue-next'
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

const selectedId = computed(() => {
  if (props.modelValue && 'selectedOptionId' in props.modelValue) {
    return props.modelValue.selectedOptionId
  }
  return ''
})

function selectOption(optionId: string): void {
  if (props.disabled) {
    return
  }
  emit('update:modelValue', { selectedOptionId: optionId })
}
</script>

<template>
  <fieldset class="space-y-4">
    <legend class="text-base font-semibold leading-relaxed text-slate-900">
      {{ content.text }}
    </legend>

    <div class="grid gap-2.5 sm:grid-cols-2">
      <button
        v-for="opt in content.options"
        :key="opt.id"
        type="button"
        role="radio"
        :aria-checked="selectedId === opt.id"
        :disabled="disabled"
        class="flex min-h-11 w-full items-start gap-3 rounded-xl border px-4 py-3 text-left text-sm transition-colors disabled:cursor-not-allowed disabled:opacity-75"
        :class="
          selectedId === opt.id
            ? 'border-teal-700 bg-teal-50 font-semibold text-teal-950 ring-2 ring-teal-200'
            : 'border-slate-200 bg-white text-slate-800 hover:border-teal-400 hover:bg-slate-50'
        "
        @click="selectOption(opt.id)"
      >
        <span
          class="mt-0.5 inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-md font-mono text-xs font-bold uppercase"
          :class="selectedId === opt.id ? 'bg-teal-700 text-white' : 'bg-slate-100 text-slate-700'"
        >
          {{ opt.id }}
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
        <CheckCircle2 v-if="selectedId === opt.id" class="mt-0.5 h-4 w-4 shrink-0 text-teal-700" aria-hidden="true" />
      </button>
    </div>
  </fieldset>
</template>

