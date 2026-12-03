<script setup lang="ts">
import { computed, type Component } from 'vue'
import { Alert, PixelIcon } from '@cobham/ui-vue'
import SingleChoiceRenderer from './SingleChoiceRenderer.vue'
import MultipleChoiceRenderer from './MultipleChoiceRenderer.vue'
import TrueFalseRenderer from './TrueFalseRenderer.vue'
import ShortAnswerRenderer from './ShortAnswerRenderer.vue'
import FillBlankRenderer from './FillBlankRenderer.vue'
import MatchingRenderer from './MatchingRenderer.vue'
import { extractStemMedia, getMediaKind } from '@/shared/utils/media'
import { t } from '@/shared/i18n/vi'
import type {
  EvaluationResult,
  MediaRef,
  PublicQuestionItem,
  QuestionSubmission,
  QuestionType,
} from '@/shared/types/index'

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
const stemMedia = computed<MediaRef[]>(() => extractStemMedia(props.question.content))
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
          v-if="getMediaKind(item.type) === 'image'"
          :src="item.url"
          :alt="item.alt || ''"
          class="max-h-64 border-2 border-[var(--cb-border-steel)] bg-[var(--cb-bg-deep)] object-contain shadow-[3px_3px_0_var(--cb-border-lo)]"
        />
        <audio v-else-if="getMediaKind(item.type) === 'audio'" controls :src="item.url" class="w-full max-w-md" />
        <video
          v-else-if="getMediaKind(item.type) === 'video'"
          controls
          :src="item.url"
          class="max-h-72 border-2 border-[var(--cb-border-steel)] bg-[var(--cb-border-lo)] shadow-[3px_3px_0_var(--cb-border-lo)]"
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

    <Alert v-else tone="warn" class="text-sm font-medium">
      {{ t('question.renderer.unsupported', { type: question.type }) }}
    </Alert>

    <Alert
      v-if="result"
      data-test="question-feedback"
      :tone="result.isCorrect ? 'success' : result.correctnessRatio > 0 ? 'warn' : 'danger'"
      class="space-y-1.5 text-sm"
    >
      <div class="flex items-center gap-2 font-bold">
        <PixelIcon v-if="result.isCorrect" name="coin" :size="16" />
        <PixelIcon v-else-if="result.correctnessRatio > 0" name="star" :size="16" />
        <PixelIcon v-else name="heart" :size="16" />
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
    </Alert>
  </div>
</template>

