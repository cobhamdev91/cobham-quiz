<script setup lang="ts">
import { ref, watch } from 'vue'
import { Download, FileUp, Upload } from 'lucide-vue-next'
import CyberModal from '@/shared/components/CyberModal.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { useQuizStore } from '@/shared/stores/quizStore'
import { downloadJsonFile } from '@/shared/utils/download'
import { t } from '@/shared/i18n/vi'
import type { EditorQuizDetail } from '@/shared/types/index'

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
  if (!file) return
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
  if (!props.quizId) return
  localError.value = null
  exporting.value = true
  try {
    const payload = await quizStore.exportQuiz(props.quizId)
    const safeName = (props.quizTitle || 'quiz').trim().toLowerCase().replace(/[^a-z0-9]+/gi, '-') || 'quiz'
    downloadJsonFile(`${safeName}.json`, payload)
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
  <CyberModal
    :open="open"
    :title="t('builder.importModalTitle')"
    :description="t('builder.importFileLabel')"
    :close-label="t('builder.closeModal')"
    max-width="lg"
    @update:open="(val) => { if (!val) { emit('close'); playNav() } }"
  >
    <div class="space-y-4">
      <div v-if="localError" role="alert" class="cb-alert-error px-4 py-2.5 text-sm font-medium">
        {{ localError }}
      </div>

      <div class="space-y-3">
        <label class="block text-xs font-bold text-[var(--cb-px-muted)]">{{ t('builder.importFileLabel') }}</label>
        <label class="cb-btn cb-btn-secondary min-h-10 cursor-pointer text-xs">
          <FileUp class="h-4 w-4 text-[var(--cb-px-cyan)]" aria-hidden="true" />
          <span>{{ t('builder.importChooseFileBtn') }}</span>
          <input type="file" accept=".json,application/json" class="sr-only" @change="onFileChange" />
        </label>

        <div>
          <label for="import-json-box" class="mb-1.5 block text-xs font-bold text-[var(--cb-px-muted)]">
            {{ t('builder.importPasteLabel') }}
          </label>
          <textarea
            id="import-json-box"
            v-model="rawJson"
            data-test="import-json-textarea"
            rows="8"
            class="cb-textarea cb-hud text-xs"
          />
        </div>
      </div>
    </div>

    <template #footer>
      <button
        v-if="quizId"
        type="button"
        data-test="export-download-btn"
        :disabled="exporting"
        class="cb-btn cb-btn-amber mr-auto text-xs"
        @click="handleExport"
      >
        <Download class="h-4 w-4" aria-hidden="true" />
        <span>{{ t('builder.exportDownloadBtn') }}</span>
      </button>

      <button type="button" class="cb-btn cb-btn-ghost text-xs" @click="emit('close'); playNav()">
        {{ t('builder.closeModal') }}
      </button>
      <button
        type="button"
        data-test="import-submit-btn"
        :disabled="importing || !rawJson.trim()"
        class="cb-btn cb-btn-primary text-xs"
        @click="handleImport"
      >
        <Upload class="h-4 w-4" aria-hidden="true" />
        <span>{{ importing ? t('builder.importingBtn') : t('builder.importBtn') }}</span>
      </button>
    </template>
  </CyberModal>
</template>
