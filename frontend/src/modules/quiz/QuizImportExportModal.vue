<script setup lang="ts">
import { ref, watch } from 'vue'
import { Download, FileUp, Upload, X } from 'lucide-vue-next'
import PixelIcon from '@/shared/components/PixelIcon.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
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
const { playSuccess, playError, playNav } = useRetroSfx()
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
    playError()
    localError.value = t('ERR_VALIDATION')
    return
  }

  importing.value = true
  try {
    const imported = await quizStore.importQuiz(parsed)
    rawJson.value = ''
    playSuccess()
    emit('imported', imported)
    emit('close')
  } catch {
    playError()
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
    playSuccess()
  } catch {
    playError()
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
    class="fixed inset-0 z-50 flex items-center justify-center bg-[#1E293B]/65 p-4"
  >
    <div class="gba-dialog flex max-h-[90vh] w-full max-w-2xl flex-col overflow-hidden">
      <div class="flex items-center justify-between gap-4 border-b-[3px] border-[#1E293B] bg-[#E7DEC0] px-6 py-4">
        <div class="flex items-center gap-2.5">
          <PixelIcon name="scroll" size="md" />
          <h2 class="font-pixel text-2xl font-bold tracking-[0.02em] text-[#1E293B]">{{ t('builder.importModalTitle') }}</h2>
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

      <div class="space-y-4 overflow-y-auto p-6">
        <div
          v-if="localError"
          role="alert"
          class="gba-alert-error px-4 py-2.5 text-sm font-medium"
        >
          {{ localError }}
        </div>

        <div class="space-y-3">
          <label class="block text-xs font-bold text-[#1E293B]">{{ t('builder.importFileLabel') }}</label>
          <label class="gba-btn gba-btn-secondary gba-btn-compact inline-flex cursor-pointer px-4 py-2">
            <FileUp class="h-4 w-4 text-[#2563EB]" :stroke-width="2.25" aria-hidden="true" />
            <span>{{ t('builder.importChooseFileBtn') }}</span>
            <input type="file" accept=".json,application/json" class="sr-only" @change="onFileChange" />
          </label>

          <div>
            <label for="import-json-box" class="mb-1.5 block text-xs font-bold text-[#1E293B]">
              {{ t('builder.importPasteLabel') }}
            </label>
            <textarea
              id="import-json-box"
              v-model="rawJson"
              data-test="import-json-textarea"
              rows="8"
              class="gba-textarea font-mono text-xs"
            />
          </div>
        </div>

        <div class="flex flex-wrap items-center justify-between gap-3 border-t-2 border-[#E7DEC0] pt-4">
          <button
            v-if="quizId"
            type="button"
            data-test="export-download-btn"
            :disabled="exporting"
            class="gba-btn gba-btn-gold gba-btn-compact px-4 py-2"
            @click="handleExport"
          >
            <Download class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
            <span>{{ t('builder.exportDownloadBtn') }}</span>
          </button>

          <div class="ml-auto flex items-center gap-2">
            <button
              type="button"
              class="gba-btn gba-btn-secondary gba-btn-compact px-4 py-2"
              @click="emit('close'); playNav()"
            >
              {{ t('builder.closeModal') }}
            </button>
            <button
              type="button"
              data-test="import-submit-btn"
              :disabled="importing || !rawJson.trim()"
              class="gba-btn gba-btn-primary px-5 py-2"
              @click="handleImport"
            >
              <Upload class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
              <span>{{ importing ? t('builder.importingBtn') : t('builder.importBtn') }}</span>
            </button>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

