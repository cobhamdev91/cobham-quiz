<script setup lang="ts">
import { computed, type Component } from 'vue'
import PixelIcon from '@/shared/components/PixelIcon.vue'
import SingleChoiceRenderer from './SingleChoiceRenderer.vue'
import MultipleChoiceRenderer from './MultipleChoiceRenderer.vue'
import TrueFalseRenderer from './TrueFalseRenderer.vue'
import ShortAnswerRenderer from './ShortAnswerRenderer.vue'
import FillBlankRenderer from './FillBlankRenderer.vue'
import MatchingRenderer from './MatchingRenderer.vue'
import { t } from '@/shared/i18n/vi'
import type {
  EvaluationResult,
  MediaRef,
  PublicQuestionItem,
  QuestionSubmission,
  QuestionType,
} from '@/shared/types/api'

const props = defineProps<{
  question: PublicQuestionItem
  modelValue?: QuestionSubmission
  disabled?: boolean
  result?: EvaluationResult | null
  explanation?: string
}>()

const emit = defineEmits<{
  'update:modelValue': [value: QuestionSubmission]
}>()

const RENDERER_REGISTRY: Record<QuestionType, Component> = {
  single_choice: SingleChoiceRenderer,
  multiple_choice: MultipleChoiceRenderer,
  true_false: TrueFalseRenderer,
  short_answer: ShortAnswerRenderer,
  fill_blank: FillBlankRenderer,
  matching: MatchingRenderer,
}

const activeRenderer = computed<Component | null>(() => RENDERER_REGISTRY[props.question.type] ?? null)

const stemMedia = computed<MediaRef[]>(() => {
  const raw = (props.question.content as { media?: MediaRef[] }).media
  return Array.isArray(raw) ? raw : []
})

const ratioPercent = computed(() => Math.round((props.result?.correctnessRatio ?? 0) * 100))

function forwardUpdate(value: QuestionSubmission): void {
  emit('update:modelValue', value)
}
</script>

<template>
  <div class="space-y-4">
    <div v-if="stemMedia.length > 0" class="flex flex-wrap gap-3">
      <template v-for="(item, idx) in stemMedia" :key="item.mediaId || item.url || idx">
        <img
          v-if="item.type.startsWith('image/')"
          :src="item.url"
          :alt="item.alt || ''"
          class="max-h-64 border-[3px] border-[#1E293B] bg-[#FFFDF5] object-contain shadow-[3px_3px_0_#1E293B]"
        />
        <audio v-else-if="item.type.startsWith('audio/')" controls :src="item.url" class="w-full max-w-md" />
        <video
          v-else-if="item.type.startsWith('video/')"
          controls
          :src="item.url"
          class="max-h-72 border-[3px] border-[#1E293B] bg-black shadow-[3px_3px_0_#1E293B]"
        />
      </template>
    </div>

    <component
      :is="activeRenderer"
      v-if="activeRenderer"
      :question="question"
      :model-value="modelValue"
      :disabled="disabled"
      @update:model-value="forwardUpdate"
    />

    <div
      v-else
      class="gba-alert-warn px-4 py-3 text-sm font-medium"
    >
      {{ t('question.renderer.unsupported', { type: question.type }) }}
    </div>

    <div
      v-if="result"
      data-test="question-feedback"
      role="status"
      class="space-y-1.5 px-4 py-3 text-sm"
      :class="
        result.isCorrect
          ? 'gba-alert-success'
          : result.correctnessRatio > 0
            ? 'gba-alert-warn'
            : 'gba-alert-error'
      "
    >
      <div class="flex items-center gap-2 font-bold">
        <PixelIcon v-if="result.isCorrect" name="coin" size="sm" />
        <PixelIcon v-else-if="result.correctnessRatio > 0" name="star" size="sm" />
        <PixelIcon v-else name="heart" size="sm" />
        <span>
          {{
            result.isCorrect
              ? t('builder.previewCorrect', { percent: ratioPercent })
              : result.correctnessRatio > 0
                ? t('builder.previewPartial', { percent: ratioPercent })
                : t('builder.previewIncorrect')
          }}
        </span>
      </div>
      <p v-if="explanation" class="text-xs leading-relaxed">{{ explanation }}</p>
    </div>
  </div>
</template>
