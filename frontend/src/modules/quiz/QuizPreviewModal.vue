<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Check, ChevronLeft, ChevronRight, X } from 'lucide-vue-next'
import PixelIcon from '@/shared/components/PixelIcon.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import QuestionRenderer from '@/shared/components/question/QuestionRenderer.vue'
import { useQuizStore } from '@/shared/stores/quizStore'
import { t } from '@/shared/i18n/vi'
import type { EditorQuestionItem, PreviewEvaluationResult, QuestionSubmission } from '@/shared/types/api'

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

const currentSubmission = computed<QuestionSubmission | undefined>({
  get() {
    if (!currentQuestion.value) {
      return undefined
    }
    return submissions.value[currentQuestion.value.id]
  },
  set(val) {
    if (!currentQuestion.value || !val) {
      return
    }
    submissions.value[currentQuestion.value.id] = val
  },
})

const currentResult = computed(() => {
  if (!currentQuestion.value) {
    return null
  }
  return evaluations.value[currentQuestion.value.id] ?? null
})

async function handleCheckAnswer(): Promise<void> {
  if (!currentQuestion.value || !currentSubmission.value) {
    return
  }
  checking.value = true
  errorBanner.value = null
  try {
    const res = await quizStore.evaluatePreview(props.quizId, currentQuestion.value.id, currentSubmission.value)
    evaluations.value[currentQuestion.value.id] = res
    if (res.evaluation.isCorrect) {
      playSuccess()
    } else {
      playError()
    }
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
  <div
    v-if="open"
    role="dialog"
    aria-modal="true"
    class="fixed inset-0 z-50 flex items-center justify-center bg-[#1E293B]/65 p-4"
  >
    <div class="gba-dialog flex max-h-[90vh] w-full max-w-3xl flex-col overflow-hidden">
      <div class="space-y-3 border-b-[3px] border-[#1E293B] bg-[#E7DEC0] px-6 py-4">
        <div class="flex items-center justify-between gap-4">
          <div class="flex items-center gap-2.5">
            <PixelIcon name="trophy" size="md" />
            <div>
              <h2 class="font-pixel text-2xl font-bold tracking-[0.02em] text-[#1E293B]">{{ t('builder.previewModalTitle') }}</h2>
              <p v-if="questions.length > 0" class="font-pixel text-sm font-bold text-[#475569]">
                {{ currentIndex + 1 }} / {{ questions.length }} · {{ t(`question.type.${currentQuestion?.type ?? 'single_choice'}`) }}
              </p>
            </div>
          </div>
          <button
            type="button"
            class="gba-btn gba-btn-ghost min-w-11 px-0"
            :aria-label="t('builder.closeModal')"
            @click="emit('close'); playNav()"
          >
            <X class="h-5 w-5" :stroke-width="2.25" aria-hidden="true" />
          </button>
        </div>

        <div
          v-if="questions.length > 0"
          role="progressbar"
          aria-valuemin="0"
          aria-valuemax="100"
          :aria-valuenow="progressPercent"
          class="gba-progress-track"
        >
          <div
            data-test="preview-progress"
            class="gba-progress-fill"
            :style="{ width: `${progressPercent}%` }"
          />
        </div>
      </div>

      <div class="space-y-5 overflow-y-auto p-6">
        <div
          v-if="errorBanner"
          role="alert"
          class="gba-alert-error px-4 py-2.5 text-sm font-medium"
        >
          {{ errorBanner }}
        </div>

        <p v-if="!currentQuestion" class="gba-panel-muted p-6 text-center text-sm font-medium text-[#475569]">
          {{ t('builder.previewEmpty') }}
        </p>

        <QuestionRenderer
          v-else
          v-model="currentSubmission"
          :question="currentQuestion"
          :result="currentResult?.evaluation ?? null"
          :explanation="currentResult?.explanation"
        />

        <div class="flex flex-wrap items-center justify-between gap-3 border-t-2 border-[#E7DEC0] pt-4">
          <div class="flex items-center gap-2">
            <button
              type="button"
              :disabled="currentIndex === 0"
              class="gba-btn gba-btn-secondary gba-btn-compact px-3.5 py-2"
              @click="go(-1)"
            >
              <ChevronLeft class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
              <span>{{ t('builder.previewPrevBtn') }}</span>
            </button>
            <button
              type="button"
              :disabled="currentIndex >= questions.length - 1"
              class="gba-btn gba-btn-secondary gba-btn-compact px-3.5 py-2"
              @click="go(1)"
            >
              <span>{{ t('builder.previewNextBtn') }}</span>
              <ChevronRight class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
            </button>
          </div>

          <button
            v-if="currentQuestion"
            type="button"
            data-test="preview-check-btn"
            :disabled="checking || !currentSubmission"
            class="gba-btn gba-btn-primary px-5 py-2"
            @click="handleCheckAnswer"
          >
            <Check class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
            <span>{{ t('builder.previewCheckBtn') }}</span>
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

