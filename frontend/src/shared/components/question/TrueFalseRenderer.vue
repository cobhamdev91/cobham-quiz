<script setup lang="ts">
import { computed } from 'vue'
import { CheckCircle2, XCircle } from 'lucide-vue-next'
import PixelIcon from '@/shared/components/PixelIcon.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { t } from '@/shared/i18n/vi'
import type { PublicQuestionItem, QuestionSubmission, TrueFalseContent } from '@/shared/types/index'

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
    <legend class="text-base font-bold leading-relaxed text-[var(--cb-px-text)] sm:text-lg">
      {{ content.text }}
    </legend>

    <div class="grid gap-3 sm:grid-cols-2">
      <button
        type="button"
        data-test="tf-true"
        :aria-pressed="selectedValue === true"
        :disabled="disabled"
        class="cb-btn min-h-12 text-base font-extrabold tracking-wide"
        :class="
          selectedValue === true
            ? 'cb-btn-primary shadow-[inset_0_1px_0_var(--cb-px-emerald),3px_3px_0_var(--cb-px-border-lo)]'
            : 'cb-btn-secondary'
        "
        @click="choose(true)"
      >
        <PixelIcon
          v-if="selectedValue === true"
          name="cursor"
          size="sm"
          data-pixel-cursor="true"
          class="text-[var(--cb-px-emerald)]"
        />
        <CheckCircle2 class="h-4 w-4 text-[var(--cb-px-emerald)]" :stroke-width="2.25" aria-hidden="true" />
        <span>{{ t('question.renderer.trueLabel') }}</span>
      </button>

      <button
        type="button"
        data-test="tf-false"
        :aria-pressed="selectedValue === false"
        :disabled="disabled"
        class="cb-btn min-h-12 text-base font-extrabold tracking-wide"
        :class="
          selectedValue === false
            ? 'cb-btn-danger shadow-[inset_0_1px_0_var(--cb-px-crimson-border),3px_3px_0_var(--cb-px-border-lo)]'
            : 'cb-btn-secondary'
        "
        @click="choose(false)"
      >
        <PixelIcon
          v-if="selectedValue === false"
          name="cursor"
          size="sm"
          data-pixel-cursor="true"
          class="text-[var(--cb-px-crimson)]"
        />
        <XCircle class="h-4 w-4 text-[var(--cb-px-crimson)]" :stroke-width="2.25" aria-hidden="true" />
        <span>{{ t('question.renderer.falseLabel') }}</span>
      </button>
    </div>
  </fieldset>
</template>

