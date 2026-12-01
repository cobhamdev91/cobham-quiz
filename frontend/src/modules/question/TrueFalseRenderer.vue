<script setup lang="ts">
import { computed } from 'vue'
import { CheckCircle2, XCircle } from 'lucide-vue-next'
import PixelIcon from '@/shared/components/PixelIcon.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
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

const { playSelect } = useRetroSfx()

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
  playSelect()
  emit('update:modelValue', { value })
}
</script>

<template>
  <fieldset class="space-y-4">
    <legend class="font-sans text-base font-semibold leading-relaxed text-[#1E293B] sm:text-lg">
      {{ content.text }}
    </legend>

    <div class="grid gap-3 sm:grid-cols-2">
      <button
        type="button"
        data-test="tf-true"
        :aria-pressed="selectedValue === true"
        :disabled="disabled"
        class="flex min-h-12 items-center justify-center gap-2 border-[3px] px-4 py-3 font-pixel text-lg font-bold tracking-[0.02em] transition-transform duration-75 disabled:cursor-not-allowed disabled:opacity-75"
        :class="
          selectedValue === true
            ? 'border-[#15803D] bg-[#DCFCE7] text-[#14532D] shadow-[3px_3px_0_#15803D]'
            : 'border-[#1E293B] bg-[#FFFDF5] text-[#1E293B] shadow-[3px_3px_0_#1E293B] hover:bg-[#FEF9E7]'
        "
        @click="choose(true)"
      >
        <PixelIcon v-if="selectedValue === true" name="cursor" size="sm" data-pixel-cursor="true" class="text-[#15803D]" />
        <CheckCircle2 class="h-4 w-4 text-[#15803D]" :stroke-width="2.25" aria-hidden="true" />
        <span>{{ t('question.renderer.trueLabel') }}</span>
      </button>

      <button
        type="button"
        data-test="tf-false"
        :aria-pressed="selectedValue === false"
        :disabled="disabled"
        class="flex min-h-12 items-center justify-center gap-2 border-[3px] px-4 py-3 font-pixel text-lg font-bold tracking-[0.02em] transition-transform duration-75 disabled:cursor-not-allowed disabled:opacity-75"
        :class="
          selectedValue === false
            ? 'border-[#DC2626] bg-[#FEE2E2] text-[#991B1B] shadow-[3px_3px_0_#DC2626]'
            : 'border-[#1E293B] bg-[#FFFDF5] text-[#1E293B] shadow-[3px_3px_0_#1E293B] hover:bg-[#FEF9E7]'
        "
        @click="choose(false)"
      >
        <PixelIcon v-if="selectedValue === false" name="cursor" size="sm" data-pixel-cursor="true" class="text-[#DC2626]" />
        <XCircle class="h-4 w-4 text-[#DC2626]" :stroke-width="2.25" aria-hidden="true" />
        <span>{{ t('question.renderer.falseLabel') }}</span>
      </button>
    </div>
  </fieldset>
</template>
