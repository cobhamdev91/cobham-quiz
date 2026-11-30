<script setup lang="ts">
import { computed, type Component } from 'vue'
import { CheckCircle2, XCircle } from 'lucide-vue-next'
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
          class="max-h-64 rounded-xl border border-slate-200 bg-white object-contain"
        />
        <audio v-else-if="item.type.startsWith('audio/')" controls :src="item.url" class="w-full max-w-md" />
        <video
          v-else-if="item.type.startsWith('video/')"
          controls
          :src="item.url"
          class="max-h-72 rounded-xl border border-slate-200 bg-black"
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
      class="rounded-xl border border-amber-300 bg-amber-50 px-4 py-3 text-sm text-amber-900"
    >
      {{ t('question.renderer.unsupported', { type: question.type }) }}
    </div>

    <div
      v-if="result"
      data-test="question-feedback"
      role="status"
      class="space-y-1.5 rounded-xl border px-4 py-3 text-sm"
      :class="
        result.isCorrect
          ? 'border-emerald-300 bg-emerald-50 text-emerald-950'
          : result.correctnessRatio > 0
            ? 'border-amber-300 bg-amber-50 text-amber-950'
            : 'border-rose-300 bg-rose-50 text-rose-950'
      "
    >
      <div class="flex items-center gap-2 font-semibold">
        <CheckCircle2 v-if="result.isCorrect" class="h-4 w-4 shrink-0 text-emerald-700" aria-hidden="true" />
        <XCircle v-else class="h-4 w-4 shrink-0 text-rose-700" aria-hidden="true" />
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
      <p v-if="explanation" class="text-xs leading-relaxed opacity-90">{{ explanation }}</p>
    </div>
  </div>
</template>

