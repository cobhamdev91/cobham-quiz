<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Check, ChevronLeft, ChevronRight } from 'lucide-vue-next'
import CyberModal from '@/shared/components/CyberModal.vue'
import QuestionRenderer from '@/shared/components/question/QuestionRenderer.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { useQuizStore } from '@/shared/stores/quizStore'
import { t } from '@/shared/i18n/vi'
import type { EditorQuestionItem, PreviewEvaluationResult, QuestionSubmission } from '@/shared/types/index'

const props = defineProps<{
  open: boolean
  quizId: string
  questions: EditorQuestionItem[]
}>()

const emit = defineEmits<{
  close: []
}>()

const quizStore = useQuizStore()
const { playSelect, playSuccess, playError, playNav } = useRetroSfx()
const currentIndex = ref(0)
const submissions = ref<Record<string, QuestionSubmission>>({})
const evaluations = ref<Record<string, PreviewEvaluationResult>>({})
const checking = ref(false)
const errorBanner = ref<string | null>(null)

const currentQuestion = computed(() => props.questions[currentIndex.value] ?? null)
const progressPercent = computed(() =>
  props.questions.length > 0 ? Math.round(((currentIndex.value + 1) / props.questions.length) * 100) : 0,
)

const modalSubtitle = computed(() => {
  if (!props.questions.length || !currentQuestion.value) return undefined
  return `${currentIndex.value + 1} / ${props.questions.length} · ${t(`question.type.${currentQuestion.value.type}`)}`
})

const currentSubmission = computed<QuestionSubmission | undefined>({
  get() {
    if (!currentQuestion.value) return undefined
    return submissions.value[currentQuestion.value.id]
  },
  set(val) {
    if (!currentQuestion.value || !val) return
    submissions.value[currentQuestion.value.id] = val
  },
})

const currentResult = computed(() => {
  if (!currentQuestion.value) return null
  return evaluations.value[currentQuestion.value.id] ?? null
})

async function handleCheckAnswer(): Promise<void> {
  if (!currentQuestion.value || !currentSubmission.value) return
  checking.value = true
  errorBanner.value = null
  try {
    const res = await quizStore.evaluatePreview(props.quizId, currentQuestion.value.id, currentSubmission.value)
    evaluations.value[currentQuestion.value.id] = res
    if (res.evaluation.isCorrect) playSuccess()
    else playError()
  } catch {
    playError()
    errorBanner.value = quizStore.errorMessage
  } finally {
    checking.value = false
  }
}

function go(delta: -1 | 1): void {
  const next = currentIndex.value + delta
  if (next >= 0 && next < props.questions.length) {
    playSelect()
    currentIndex.value = next
    errorBanner.value = null
  }
}

watch(
  () => props.open,
  (opened) => {
    if (opened) {
      currentIndex.value = 0
      submissions.value = {}
      evaluations.value = {}
      errorBanner.value = null
    }
  },
)
</script>

<template>
  <CyberModal
    :open="open"
    :title="t('builder.previewModalTitle')"
    :description="modalSubtitle"
    :close-label="t('builder.closeModal')"
    max-width="xl"
    @update:open="(val) => { if (!val) { emit('close'); playNav() } }"
  >
    <div class="space-y-5">
      <div
        v-if="questions.length > 0"
        role="progressbar"
        aria-valuemin="0"
        aria-valuemax="100"
        :aria-valuenow="progressPercent"
        class="cb-progress-track"
      >
        <div
          data-test="preview-progress"
          class="cb-progress-fill"
          :style="{ width: `${progressPercent}%` }"
        />
      </div>

      <div v-if="errorBanner" role="alert" class="cb-alert-error px-4 py-2.5 text-sm font-medium">
        {{ errorBanner }}
      </div>

      <p v-if="!currentQuestion" class="cb-panel-muted p-6 text-center text-sm font-medium text-[var(--cb-px-muted)]">
        {{ t('builder.previewEmpty') }}
      </p>

      <QuestionRenderer
        v-else
        v-model="currentSubmission"
        :question="currentQuestion"
        :result="currentResult?.evaluation ?? null"
        :explanation="currentResult?.explanation"
      />
    </div>

    <template #footer>
      <div class="flex w-full flex-wrap items-center justify-between gap-2">
        <div class="flex items-center gap-2">
          <button
            type="button"
            :disabled="currentIndex === 0"
            class="cb-btn cb-btn-secondary text-xs"
            @click="go(-1)"
          >
            <ChevronLeft class="h-4 w-4" aria-hidden="true" />
            <span>{{ t('builder.previewPrevBtn') }}</span>
          </button>
          <button
            type="button"
            :disabled="currentIndex >= questions.length - 1"
            class="cb-btn cb-btn-secondary text-xs"
            @click="go(1)"
          >
            <span>{{ t('builder.previewNextBtn') }}</span>
            <ChevronRight class="h-4 w-4" aria-hidden="true" />
          </button>
        </div>

        <button
          v-if="currentQuestion"
          type="button"
          data-test="preview-check-btn"
          :disabled="checking || !currentSubmission"
          class="cb-btn cb-btn-primary text-xs"
          @click="handleCheckAnswer"
        >
          <Check class="h-4 w-4" aria-hidden="true" />
          <span>{{ t('builder.previewCheckBtn') }}</span>
        </button>
      </div>
    </template>
  </CyberModal>
</template>
