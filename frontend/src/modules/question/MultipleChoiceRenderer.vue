<script setup lang="ts">
import { computed } from 'vue'
import { Check } from 'lucide-vue-next'
import PixelIcon from '@/shared/components/PixelIcon.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { t } from '@/shared/i18n/vi'
import type { ChoiceQuestionContent, PublicQuestionItem, QuestionSubmission } from '@/shared/types/api'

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
    <legend class="font-sans text-base font-semibold leading-relaxed text-[#1E293B] sm:text-lg">
      {{ content.text }}
    </legend>
    <p class="text-xs font-semibold text-[#1D4ED8]">{{ t('question.renderer.multipleHint') }}</p>

    <div class="grid gap-3 sm:grid-cols-2">
      <button
        v-for="opt in content.options"
        :key="opt.id"
        type="button"
        role="checkbox"
        :aria-checked="isSelected(opt.id)"
        :disabled="disabled"
        class="flex min-h-11 w-full items-start gap-3 border-[3px] px-4 py-3 text-left text-sm transition-transform duration-75 disabled:cursor-not-allowed disabled:opacity-75"
        :class="
          isSelected(opt.id)
            ? 'border-[#2563EB] bg-[#DBEAFE] font-semibold text-[#1E293B] shadow-[3px_3px_0_#1E293B]'
            : 'border-[#1E293B] bg-[#FFFDF5] text-[#1E293B] shadow-[2px_2px_0_#1E293B] hover:bg-[#FEF9E7]'
        "
        @click="toggleOption(opt.id)"
      >
        <PixelIcon
          v-if="isSelected(opt.id)"
          name="cursor"
          size="sm"
          data-pixel-cursor="true"
          class="gba-cursor-blink mt-1 text-[#2563EB]"
        />
        <span
          class="mt-0.5 inline-flex h-5 w-5 shrink-0 items-center justify-center border-2 border-[#1E293B]"
          :class="isSelected(opt.id) ? 'bg-[#2563EB] text-white' : 'bg-[#FFFDF5]'"
        >
          <Check v-if="isSelected(opt.id)" class="h-3.5 w-3.5" :stroke-width="2.5" aria-hidden="true" />
        </span>
        <div class="flex-1 space-y-2">
          <span class="block leading-snug">{{ opt.text }}</span>
          <img
            v-if="opt.media?.url && opt.media.type.startsWith('image/')"
            :src="opt.media.url"
            :alt="opt.media.alt || opt.text"
            class="max-h-36 border-2 border-[#1E293B] bg-[#FFFDF5] object-contain"
          />
        </div>
      </button>
    </div>
  </fieldset>
</template>
