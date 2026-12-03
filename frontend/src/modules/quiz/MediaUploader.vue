<script setup lang="ts">
import { ref } from 'vue'
import { Alert, Button } from '@cobham/ui-vue'
import { ImagePlus, Trash2, Upload } from 'lucide-vue-next'
import { useQuizStore } from '@/shared/stores/quizStore'
import { getMediaKind, sanitizeMediaUrl } from '@/shared/utils/media'
import { t } from '@/shared/i18n/vi'
import type { MediaRef } from '@/shared/types/index'

const MAX_FILE_SIZE_BYTES = 10 * 1024 * 1024
const ALLOWED_MEDIA_TYPES = new Set([
  'image/png',
  'image/jpeg',
  'image/webp',
  'image/gif',
  'audio/mpeg',
  'audio/ogg',
  'video/mp4',
  'video/webm',
])

const props = defineProps<{
  modelValue: MediaRef[]
  disabled?: boolean
}>()

const emit = defineEmits<{
  'update:modelValue': [value: MediaRef[]]
}>()

const quizStore = useQuizStore()
const uploading = ref(false)
const localError = ref<string | null>(null)
const fileInput = ref<HTMLInputElement | null>(null)

async function onFileSelected(event: Event): Promise<void> {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  if (!file) {
    return
  }

  localError.value = null
  if (!ALLOWED_MEDIA_TYPES.has(file.type)) {
    localError.value = t('ERR_MEDIA_UNSUPPORTED_TYPE')
    if (fileInput.value) fileInput.value.value = ''
    return
  }
  if (file.size > MAX_FILE_SIZE_BYTES) {
    localError.value = t('ERR_MEDIA_TOO_LARGE')
    if (fileInput.value) fileInput.value.value = ''
    return
  }

  uploading.value = true
  try {
    const asset = await quizStore.uploadMedia(file)
    emit('update:modelValue', [
      ...props.modelValue,
      {
        mediaId: asset.id,
        type: asset.contentType,
        url: asset.url,
        alt: file.name,
      },
    ])
  } catch {
    localError.value = quizStore.errorMessage
  } finally {
    uploading.value = false
    if (fileInput.value) {
      fileInput.value.value = ''
    }
  }
}

function removeMedia(idx: number): void {
  const next = [...props.modelValue]
  next.splice(idx, 1)
  emit('update:modelValue', next)
}
</script>

<template>
  <div class="cb-panel-recessed space-y-3 border-dashed p-3.5">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <span class="inline-flex items-center gap-1.5 text-xs font-extrabold uppercase tracking-wider text-[var(--cb-muted)]">
        <ImagePlus class="h-4 w-4 text-[var(--cb-info-solid)]" aria-hidden="true" />
        <span>{{ t('builder.mediaUploadLabel') }}</span>
      </span>

      <label class="cb-btn cb-btn-secondary min-h-9 cursor-pointer px-3 text-xs">
        <Upload class="h-3.5 w-3.5 text-[var(--cb-info-solid)]" aria-hidden="true" />
        <span>{{ uploading ? t('builder.mediaUploading') : t('builder.mediaUploadBtn') }}</span>
        <input
          ref="fileInput"
          type="file"
          class="sr-only"
          :disabled="disabled || uploading"
          accept="image/png,image/jpeg,image/webp,image/gif,audio/mpeg,audio/ogg,video/mp4,video/webm"
          @change="onFileSelected"
        />
      </label>
    </div>

    <Alert v-if="localError" tone="danger" class="text-xs font-semibold">
      {{ localError }}
    </Alert>

    <div v-if="modelValue.length > 0" class="flex flex-wrap gap-3">
      <div
        v-for="(item, idx) in modelValue"
        :key="item.mediaId || item.url || idx"
        class="cb-card flex items-center gap-2 p-1.5"
      >
        <img
          v-if="getMediaKind(item.type) === 'image' && sanitizeMediaUrl(item.url)"
          :src="sanitizeMediaUrl(item.url)!"
          :alt="item.alt || ''"
          class="h-12 w-12 border border-[var(--cb-border-steel)] bg-[var(--cb-bg-deep)] object-cover"
        />
        <span class="cb-mono max-w-36 truncate text-xs text-[var(--cb-text)]">{{ item.alt || item.url }}</span>
        <Button
          variant="danger"
          size="xs"
          class="min-h-9 min-w-9 px-2"
          :aria-label="t('builder.mediaRemoveBtn')"
          @click="removeMedia(idx)"
        >
          <Trash2 class="h-3.5 w-3.5" aria-hidden="true" />
        </Button>
      </div>
    </div>
  </div>
</template>
