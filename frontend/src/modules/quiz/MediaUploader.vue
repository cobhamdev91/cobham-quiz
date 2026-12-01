<script setup lang="ts">
import { ref } from 'vue'
import { ImagePlus, Trash2, Upload } from 'lucide-vue-next'
import { useQuizStore } from '@/shared/stores/quizStore'
import { t } from '@/shared/i18n/vi'
import type { MediaRef } from '@/shared/types/api'

const props = defineProps<{
  modelValue: MediaRef[]
  disabled?: boolean
}>()

const emit = defineEmits<{
  'update:modelValue': [value: MediaRef[]]
}>()

const quizStore = useQuizStore()
const uploading = ref(false)
const fileInput = ref<HTMLInputElement | null>(null)

async function onFileSelected(event: Event): Promise<void> {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  if (!file) {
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
    // Error is formatted cleanly into quizStore.errorMessage and rendered in parent alert banner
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
  <div class="space-y-2.5 rounded-xl border border-slate-200 bg-slate-50/70 p-3">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <span class="inline-flex items-center gap-1.5 text-xs font-semibold text-slate-700">
        <ImagePlus class="h-4 w-4 text-teal-700" aria-hidden="true" />
        <span>{{ t('builder.mediaUploadLabel') }}</span>
      </span>

      <label class="inline-flex min-h-9 cursor-pointer items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-semibold text-slate-800 hover:bg-slate-50">
        <Upload class="h-3.5 w-3.5 text-teal-700" aria-hidden="true" />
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

    <div v-if="modelValue.length > 0" class="flex flex-wrap gap-3">
      <div
        v-for="(item, idx) in modelValue"
        :key="item.mediaId || item.url || idx"
        class="flex items-center gap-2 rounded-lg border border-slate-200 bg-white p-2"
      >
        <img
          v-if="item.type.startsWith('image/')"
          :src="item.url"
          :alt="item.alt || ''"
          class="h-12 w-12 rounded object-cover"
        />
        <span class="max-w-36 truncate font-mono text-xs text-slate-600">{{ item.alt || item.url }}</span>
        <button
          type="button"
          class="rounded p-1 text-slate-500 hover:text-rose-700"
          :aria-label="t('builder.mediaRemoveBtn')"
          @click="removeMedia(idx)"
        >
          <Trash2 class="h-4 w-4" aria-hidden="true" />
        </button>
      </div>
    </div>
  </div>
</template>

