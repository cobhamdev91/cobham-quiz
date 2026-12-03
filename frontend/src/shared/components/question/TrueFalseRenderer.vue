<script setup lang="ts">
import { computed } from 'vue'
import { Button, PixelIcon } from '@cobham/ui-vue'
import { CheckCircle2, XCircle } from 'lucide-vue-next'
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
    <legend class="text-base font-bold leading-relaxed text-[var(--cb-text)] sm:text-lg">
      {{ content.text }}
    </legend>

    <div class="grid gap-3 sm:grid-cols-2">
      <Button
        data-test="tf-true"
        :variant="selectedValue === true ? 'primary' : 'secondary'"
        :aria-pressed="selectedValue === true"
        :disabled="disabled"
        class="min-h-12 text-base font-extrabold tracking-wide"
        :class="selectedValue === true ? 'shadow-[inset_0_1px_0_var(--cb-primary-solid),3px_3px_0_var(--cb-border-lo)]' : ''"
        @click="choose(true)"
      >
        <PixelIcon
          v-if="selectedValue === true"
          name="cursor"
          :size="16"
          data-pixel-cursor="true"
        />
        <CheckCircle2
          class="h-4 w-4"
          :class="selectedValue === true ? 'text-[var(--cb-primary-solid-fg)]' : 'text-[var(--cb-primary-fg)]'"
          :stroke-width="2.25"
          aria-hidden="true"
        />
        <span>{{ t('question.renderer.trueLabel') }}</span>
      </Button>

      <Button
        data-test="tf-false"
        :variant="selectedValue === false ? 'danger' : 'secondary'"
        :aria-pressed="selectedValue === false"
        :disabled="disabled"
        class="min-h-12 text-base font-extrabold tracking-wide"
        :class="selectedValue === false ? 'shadow-[inset_0_1px_0_var(--cb-danger-border),3px_3px_0_var(--cb-border-lo)]' : ''"
        @click="choose(false)"
      >
        <PixelIcon
          v-if="selectedValue === false"
          name="cursor"
          :size="16"
          data-pixel-cursor="true"
        />
        <XCircle
          class="h-4 w-4"
          :class="selectedValue === false ? 'text-[var(--cb-danger-solid-fg)]' : 'text-[var(--cb-danger-fg)]'"
          :stroke-width="2.25"
          aria-hidden="true"
        />
        <span>{{ t('question.renderer.falseLabel') }}</span>
      </Button>
    </div>
  </fieldset>
</template>

