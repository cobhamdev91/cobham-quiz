<script setup lang="ts">
import { ref, watch } from 'vue'
import { Download, FileUp, Upload, X } from 'lucide-vue-next'
import { useQuizStore } from '@/shared/stores/quizStore'
import { t } from '@/shared/i18n/vi'
import type { EditorQuizDetail } from '@/shared/types/api'

const props = defineProps<{
  open: boolean
  quizId?: string | null
  quizTitle?: string
}>()

const emit = defineEmits<{
  close: []
  imported: [quiz: EditorQuizDetail]
}>()

const quizStore = useQuizStore()
const rawJson = ref('')
const localError = ref<string | null>(null)
const importing = ref(false)
const exporting = ref(false)

watch(
  () => props.open,
  (isOpen) => {
    if (isOpen) {
      localError.value = null
    }
  },
)

async function onFileChange(event: Event): Promise<void> {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  if (!file) {
    return
  }
  localError.value = null
  rawJson.value = await file.text()
}

async function handleImport(): Promise<void> {
  localError.value = null
  let parsed: unknown
  try {
    parsed = JSON.parse(rawJson.value)
  } catch {
    localError.value = t('ERR_VALIDATION')
    return
  }

  importing.value = true
  try {
    const imported = await quizStore.importQuiz(parsed)
    rawJson.value = ''
    emit('imported', imported)
    emit('close')
  } catch {
    localError.value = quizStore.errorMessage
  } finally {
    importing.value = false
  }
}

async function handleExport(): Promise<void> {
  if (!props.quizId) {
    return
  }
  localError.value = null
  exporting.value = true
  try {
    const payload = await quizStore.exportQuiz(props.quizId)
    const blob = new Blob([JSON.stringify(payload, null, 2)], { type: 'application/json' })
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = `${(props.quizTitle || 'quiz').trim().toLowerCase().replace(/[^a-z0-9]+/gi, '-') || 'quiz'}.json`
    link.click()
    URL.revokeObjectURL(url)
  } catch {
    localError.value = quizStore.errorMessage
  } finally {
    exporting.value = false
  }
}
</script>

<template>
  <div
    v-if="open"
    role="dialog"
    aria-modal="true"
    class="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4"
  >
    <div class="w-full max-w-2xl space-y-4 rounded-2xl border border-slate-200 bg-white p-6 shadow-xl">
      <div class="flex items-center justify-between gap-4 border-b border-slate-100 pb-3">
        <h2 class="text-lg font-bold text-slate-900">{{ t('builder.importModalTitle') }}</h2>
        <button
          type="button"
          class="rounded-lg p-1.5 text-slate-500 hover:bg-slate-100 hover:text-slate-800"
          :aria-label="t('builder.closeModal')"
          @click="emit('close')"
        >
          <X class="h-5 w-5" aria-hidden="true" />
        </button>
      </div>

      <div
        v-if="localError"
        role="alert"
        class="rounded-xl border border-rose-200 bg-rose-50 px-4 py-2.5 text-sm text-rose-900"
      >
        {{ localError }}
      </div>

      <div class="space-y-3">
        <label class="block text-xs font-semibold text-slate-700">{{ t('builder.importFileLabel') }}</label>
        <label class="inline-flex min-h-10 cursor-pointer items-center gap-2 rounded-xl border border-slate-300 bg-slate-50 px-4 py-2 text-xs font-semibold text-slate-800 hover:bg-slate-100">
          <FileUp class="h-4 w-4 text-teal-700" aria-hidden="true" />
          <span>{{ t('builder.importChooseFileBtn') }}</span>
          <input type="file" accept=".json,application/json" class="sr-only" @change="onFileChange" />
        </label>

        <div>
          <label for="import-json-box" class="mb-1 block text-xs font-semibold text-slate-700">
            {{ t('builder.importPasteLabel') }}
          </label>
          <textarea
            id="import-json-box"
            v-model="rawJson"
            data-test="import-json-textarea"
            rows="8"
            class="w-full rounded-xl border border-slate-300 bg-white p-3 font-mono text-xs text-slate-900 focus:border-teal-600 focus:outline-none focus:ring-2 focus:ring-teal-100"
          />
        </div>
      </div>

      <div class="flex flex-wrap items-center justify-between gap-3 border-t border-slate-100 pt-3">
        <button
          v-if="quizId"
          type="button"
          data-test="export-download-btn"
          :disabled="exporting"
          class="inline-flex min-h-10 items-center gap-2 rounded-xl border border-slate-300 bg-white px-4 py-2 text-xs font-semibold text-slate-800 hover:bg-slate-50 disabled:opacity-50"
          @click="handleExport"
        >
          <Download class="h-4 w-4 text-teal-700" aria-hidden="true" />
          <span>{{ t('builder.exportDownloadBtn') }}</span>
        </button>

        <div class="ml-auto flex items-center gap-2">
          <button
            type="button"
            class="min-h-10 rounded-xl border border-slate-300 bg-white px-4 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50"
            @click="emit('close')"
          >
            {{ t('builder.closeModal') }}
          </button>
          <button
            type="button"
            data-test="import-submit-btn"
            :disabled="importing || !rawJson.trim()"
            class="inline-flex min-h-10 items-center gap-2 rounded-xl bg-teal-700 px-5 py-2 text-xs font-semibold text-white hover:bg-teal-800 disabled:opacity-50"
            @click="handleImport"
          >
            <Upload class="h-4 w-4" aria-hidden="true" />
            <span>{{ importing ? t('builder.importingBtn') : t('builder.importBtn') }}</span>
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

