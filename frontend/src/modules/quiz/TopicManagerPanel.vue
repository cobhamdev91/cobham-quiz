<script setup lang="ts">
import { ref } from 'vue'
import { FolderPlus, Trash2 } from 'lucide-vue-next'
import { t } from '@/shared/i18n/vi'
import type { TopicInput, TopicItem } from '@/shared/types/api'

defineProps<{
  topics: TopicItem[]
  disabled?: boolean
}>()

const emit = defineEmits<{
  create: [input: TopicInput]
  delete: [topicId: string]
}>()

const newTitle = ref('')

function handleAdd(): void {
  const title = newTitle.value.trim()
  if (!title) {
    return
  }
  emit('create', { title, description: '' })
  newTitle.value = ''
}
</script>

<template>
  <section class="gba-panel space-y-3 p-4">
    <h2 class="font-pixel text-xl font-bold tracking-[0.02em] text-[#1E293B]">{{ t('builder.topicsTitle') }}</h2>

    <form data-test="topic-form" class="flex flex-wrap gap-2" @submit.prevent="handleAdd">
      <input
        v-model="newTitle"
        type="text"
        data-test="topic-title-input"
        :disabled="disabled"
        :placeholder="t('builder.topicTitlePlaceholder')"
        class="gba-input flex-1"
      />
      <button
        type="submit"
        data-test="add-topic-btn"
        :disabled="disabled || !newTitle.trim()"
        class="gba-btn gba-btn-primary px-4 py-2 text-sm"
      >
        <FolderPlus class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
        <span>{{ t('builder.addTopicBtn') }}</span>
      </button>
    </form>

    <ul v-if="topics.length > 0" class="flex flex-wrap gap-2">
      <li
        v-for="tp in topics"
        :key="tp.id"
        class="inline-flex min-h-11 items-center gap-1.5 border-2 border-[#1E293B] bg-[#E7DEC0] pl-3 pr-1 text-xs font-bold text-[#1E293B]"
      >
        <span>{{ tp.title }}</span>
        <button
          type="button"
          class="inline-flex min-h-11 min-w-11 items-center justify-center text-[#475569] hover:text-[#DC2626]"
          :disabled="disabled"
          :aria-label="t('builder.deleteTopicBtn')"
          @click="emit('delete', tp.id)"
        >
          <Trash2 class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
        </button>
      </li>
    </ul>
  </section>
</template>
