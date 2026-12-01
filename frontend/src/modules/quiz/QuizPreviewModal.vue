<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Check, ChevronLeft, ChevronRight, X } from 'lucide-vue-next'
import QuestionRenderer from '@/modules/question/QuestionRenderer.vue'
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
const currentIndex = ref(0)
const submissions = ref<Record<string, QuestionSubmission>>({})
const evaluations = ref<Record<string, PreviewEvaluationResult>>({})
const checking = ref(false)
const errorBanner = ref<string | null>(null)

const currentQuestion = computed(() => props.questions[currentIndex.value] ?? null)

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
  } catch {
    errorBanner.value = quizStore.errorMessage
  } finally {
    checking.value = false
  }
}

function go(delta: -1 | 1): void {
  const next = currentIndex.value + delta
  if (next >= 0 && next < props.questions.length) {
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
    class="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4"
  >
    <div class="max-h-[90vh] w-full max-w-3xl space-y-5 overflow-y-auto rounded-2xl border border-slate-200 bg-white p-6 shadow-xl">
      <div class="flex items-center justify-between gap-4 border-b border-slate-100 pb-3">
        <div>
          <h2 class="text-lg font-bold text-slate-900">{{ t('builder.previewModalTitle') }}</h2>
          <p v-if="questions.length > 0" class="text-xs font-medium text-slate-500">
            {{ currentIndex + 1 }} / {{ questions.length }} · {{ t(`question.type.${currentQuestion?.type ?? 'single_choice'}`) }}
          </p>
        </div>
        <button
          type="button"
          class="rounded-lg p-1.5 text-slate-500 hover:bg-slate-100"
          :aria-label="t('builder.closeModal')"
          @click="emit('close')"
        >
          <X class="h-5 w-5" aria-hidden="true" />
        </button>
      </div>

      <div
        v-if="errorBanner"
        role="alert"
        class="rounded-xl border border-rose-200 bg-rose-50 px-4 py-2.5 text-sm text-rose-900"
      >
        {{ errorBanner }}
      </div>

      <p v-if="!currentQuestion" class="rounded-xl border border-dashed border-slate-200 p-6 text-center text-sm text-slate-500">
        {{ t('builder.previewEmpty') }}
      </p>

      <QuestionRenderer
        v-else
        v-model="currentSubmission"
        :question="currentQuestion"
        :result="currentResult?.evaluation ?? null"
        :explanation="currentResult?.explanation"
      />

      <div class="flex flex-wrap items-center justify-between gap-3 border-t border-slate-100 pt-3">
        <div class="flex items-center gap-2">
          <button
            type="button"
            :disabled="currentIndex === 0"
            class="inline-flex min-h-10 items-center gap-1 rounded-xl border border-slate-300 bg-white px-3.5 py-2 text-xs font-semibold text-slate-800 hover:bg-slate-50 disabled:opacity-40"
            @click="go(-1)"
          >
            <ChevronLeft class="h-4 w-4" aria-hidden="true" />
            <span>{{ t('builder.previewPrevBtn') }}</span>
          </button>
          <button
            type="button"
            :disabled="currentIndex >= questions.length - 1"
            class="inline-flex min-h-10 items-center gap-1 rounded-xl border border-slate-300 bg-white px-3.5 py-2 text-xs font-semibold text-slate-800 hover:bg-slate-50 disabled:opacity-40"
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
          class="inline-flex min-h-10 items-center gap-2 rounded-xl bg-teal-700 px-5 py-2 text-xs font-semibold text-white hover:bg-teal-800 disabled:opacity-50"
          @click="handleCheckAnswer"
        >
          <Check class="h-4 w-4" aria-hidden="true" />
          <span>{{ t('builder.previewCheckBtn') }}</span>
        </button>
      </div>
    </div>
  </div>
</template>

