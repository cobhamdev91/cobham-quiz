<script setup lang="ts">
import { computed } from 'vue'
import { Check } from 'lucide-vue-next'
import PixelIcon from '@/shared/components/PixelIcon.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { getMediaKind, resolveSafeOptionMedia } from '@/shared/utils/media'
import { t } from '@/shared/i18n/vi'
import type { ChoiceQuestionContent, PublicQuestionItem, QuestionSubmission } from '@/shared/types/index'

const props = defineProps<{
  question: PublicQuestionItem
  modelValue?: QuestionSubmission
  disabled?: boolean
}>()

const emit = defineEmits<{
  'update:modelValue': [value: QuestionSubmission]
}>()

const { playSelect } = useRetroSfx()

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
  playSelect()
  const next = isSelected(optionId)
    ? selectedIds.value.filter((id) => id !== optionId)
    : [...selectedIds.value, optionId]
  emit('update:modelValue', { selectedOptionIds: next })
}
</script>

<template>
  <fieldset class="space-y-4">
    <legend class="text-base font-bold leading-relaxed text-[var(--cb-px-text)] sm:text-lg">
      {{ content.text }}
    </legend>
    <p class="text-xs font-bold uppercase tracking-wide text-[var(--cb-px-cyan)]">
      {{ t('question.renderer.multipleHint') }}
    </p>

    <div class="grid gap-3 sm:grid-cols-2">
      <button
        v-for="opt in content.options"
        :key="opt.id"
        type="button"
        role="checkbox"
        :aria-checked="isSelected(opt.id)"
        :disabled="disabled"
        class="flex min-h-12 w-full items-start gap-3 border-2 px-4 py-3 text-left text-sm transition-colors duration-75 disabled:cursor-not-allowed disabled:opacity-70"
        :class="
          isSelected(opt.id)
            ? 'border-[var(--cb-px-cyan)] bg-[var(--cb-px-cyan-bg)] font-semibold text-[var(--cb-px-text)] shadow-[inset_0_1px_0_var(--cb-px-cyan),3px_3px_0_var(--cb-px-border-lo)]'
            : 'border-[var(--cb-px-border-steel)] bg-[var(--cb-px-bg-card)] text-[var(--cb-px-text)] shadow-[2px_2px_0_var(--cb-px-border-lo)] hover:border-[var(--cb-px-border-hi)] hover:bg-[var(--cb-px-bg-hover)]'
        "
        @click="toggleOption(opt.id)"
      >
        <PixelIcon
          v-if="isSelected(opt.id)"
          name="cursor"
          size="sm"
          data-pixel-cursor="true"
          class="cb-cursor-blink mt-1 text-[var(--cb-px-cyan)]"
        />
        <span
          class="mt-0.5 inline-flex h-5 w-5 shrink-0 items-center justify-center border border-[var(--cb-px-border-steel)]"
          :class="
            isSelected(opt.id)
              ? 'border-[var(--cb-px-cyan)] bg-[var(--cb-px-cyan)] text-[var(--cb-px-bg-deep)]'
              : 'bg-[var(--cb-px-bg-deep)]'
          "
        >
          <Check v-if="isSelected(opt.id)" class="h-3.5 w-3.5" :stroke-width="2.5" aria-hidden="true" />
        </span>
        <div class="flex-1 space-y-2">
          <span class="block leading-snug">{{ opt.text }}</span>
          <img
            v-if="resolveSafeOptionMedia(opt.media) && getMediaKind(opt.media!.type) === 'image'"
            :src="resolveSafeOptionMedia(opt.media)!.url"
            :alt="opt.media!.alt || opt.text"
            class="max-h-36 border border-[var(--cb-px-border-steel)] bg-[var(--cb-px-bg-deep)] object-contain"
          />
        </div>
      </button>
    </div>
  </fieldset>
</template>

