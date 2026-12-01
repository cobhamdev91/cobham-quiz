<script setup lang="ts">
import { computed } from 'vue'
import { CheckCircle2 } from 'lucide-vue-next'
import PixelIcon from '@/shared/components/PixelIcon.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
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
    <legend class="font-sans text-base font-semibold leading-relaxed text-[#1E293B] sm:text-lg">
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
        class="flex min-h-11 w-full items-start gap-3 border-[3px] px-4 py-3 text-left text-sm transition-transform duration-75 disabled:cursor-not-allowed disabled:opacity-75"
        :class="
          selectedId === opt.id
            ? 'border-[#2563EB] bg-[#DBEAFE] font-semibold text-[#1E293B] shadow-[3px_3px_0_#1E293B]'
            : 'border-[#1E293B] bg-[#FFFDF5] text-[#1E293B] shadow-[2px_2px_0_#1E293B] hover:bg-[#FEF9E7]'
        "
        @click="selectOption(opt.id)"
      >
        <PixelIcon
          v-if="selectedId === opt.id"
          name="cursor"
          size="sm"
          data-pixel-cursor="true"
          class="gba-cursor-blink mt-1 text-[#2563EB]"
        />
        <span
          class="mt-0.5 inline-flex h-6 w-6 shrink-0 items-center justify-center border-2 border-[#1E293B] font-pixel text-sm font-bold uppercase"
          :class="selectedId === opt.id ? 'bg-[#2563EB] text-white' : 'bg-[#E7DEC0] text-[#1E293B]'"
        >
          {{ opt.id }}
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
        <CheckCircle2 v-if="selectedId === opt.id" class="mt-0.5 h-4 w-4 shrink-0 text-[#2563EB]" :stroke-width="2.25" aria-hidden="true" />
      </button>
    </div>
  </fieldset>
</template>
