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
  <div class="space-y-3 border-[3px] border-dashed border-[#1E293B] bg-[#FFFDF5] p-3.5">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <span class="inline-flex items-center gap-1.5 font-pixel text-base font-bold text-[#1E293B]">
        <ImagePlus class="h-4 w-4 text-[#2563EB]" :stroke-width="2.25" aria-hidden="true" />
        <span>{{ t('builder.mediaUploadLabel') }}</span>
      </span>

      <label class="gba-btn gba-btn-secondary gba-btn-compact cursor-pointer px-3 py-1.5">
        <Upload class="h-4 w-4 text-[#2563EB]" :stroke-width="2.25" aria-hidden="true" />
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
        class="gba-panel-muted flex items-center gap-2 p-1.5"
      >
        <img
          v-if="item.type.startsWith('image/')"
          :src="item.url"
          :alt="item.alt || ''"
          class="h-12 w-12 border-2 border-[#1E293B] bg-[#FFFDF5] object-cover"
        />
        <span class="max-w-36 truncate font-mono text-xs font-medium text-[#1E293B]">{{ item.alt || item.url }}</span>
        <button
          type="button"
          class="inline-flex min-h-11 min-w-11 items-center justify-center text-[#475569] hover:text-[#DC2626]"
          :aria-label="t('builder.mediaRemoveBtn')"
          @click="removeMedia(idx)"
        >
          <Trash2 class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
        </button>
      </div>
    </div>
  </div>
</template>

