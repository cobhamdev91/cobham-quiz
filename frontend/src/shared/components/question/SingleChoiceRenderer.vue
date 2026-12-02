<script setup lang="ts">
import { computed } from 'vue'
import { CheckCircle2 } from 'lucide-vue-next'
import PixelIcon from '@/shared/components/PixelIcon.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { getMediaKind, resolveSafeOptionMedia } from '@/shared/utils/media'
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
  playSelect()
  emit('update:modelValue', { selectedOptionId: optionId })
}
</script>

<template>
  <fieldset class="space-y-4">
    <legend class="text-base font-bold leading-relaxed text-[var(--cb-px-text)] sm:text-lg">
      {{ content.text }}
    </legend>

    <div class="grid gap-3 sm:grid-cols-2">
      <button
        v-for="opt in content.options"
        :key="opt.id"
        type="button"
        role="radio"
        :aria-checked="selectedId === opt.id"
        :disabled="disabled"
        class="flex min-h-12 w-full items-start gap-3 border-2 px-4 py-3 text-left text-sm transition-colors duration-75 disabled:cursor-not-allowed disabled:opacity-70"
        :class="
          selectedId === opt.id
            ? 'border-[var(--cb-px-cyan)] bg-[var(--cb-px-cyan-bg)] font-semibold text-[var(--cb-px-text)] shadow-[inset_0_1px_0_var(--cb-px-cyan),3px_3px_0_var(--cb-px-border-lo)]'
            : 'border-[var(--cb-px-border-steel)] bg-[var(--cb-px-bg-card)] text-[var(--cb-px-text)] shadow-[2px_2px_0_var(--cb-px-border-lo)] hover:border-[var(--cb-px-border-hi)] hover:bg-[var(--cb-px-bg-hover)]'
        "
        @click="selectOption(opt.id)"
      >
        <PixelIcon
          v-if="selectedId === opt.id"
          name="cursor"
          size="sm"
          data-pixel-cursor="true"
          class="cb-cursor-blink mt-1 text-[var(--cb-px-cyan)]"
        />
        <span
          class="cb-hud mt-0.5 inline-flex h-6 w-6 shrink-0 items-center justify-center border border-[var(--cb-px-border-steel)] text-xs font-extrabold uppercase"
          :class="
            selectedId === opt.id
              ? 'border-[var(--cb-px-cyan)] bg-[var(--cb-px-cyan)] text-[var(--cb-px-bg-deep)]'
              : 'bg-[var(--cb-px-bg-header)] text-[var(--cb-px-muted)]'
          "
        >
          {{ opt.id }}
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
        <CheckCircle2
          v-if="selectedId === opt.id"
          class="mt-0.5 h-4 w-4 shrink-0 text-[var(--cb-px-cyan)]"
          :stroke-width="2.25"
          aria-hidden="true"
        />
      </button>
    </div>
  </fieldset>
</template>

