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
  <section class="space-y-3 rounded-2xl border border-slate-200 bg-white p-4">
    <h2 class="text-sm font-bold text-slate-900">{{ t('builder.topicsTitle') }}</h2>

    <form data-test="topic-form" class="flex gap-2" @submit.prevent="handleAdd">
      <input
        v-model="newTitle"
        type="text"
        data-test="topic-title-input"
        :disabled="disabled"
        :placeholder="t('builder.topicTitlePlaceholder')"
        class="min-h-10 flex-1 rounded-xl border border-slate-300 bg-white px-3 text-sm text-slate-900 focus:border-teal-600 focus:outline-none focus:ring-2 focus:ring-teal-100 disabled:bg-slate-100"
      />
      <button
        type="submit"
        data-test="add-topic-btn"
        :disabled="disabled || !newTitle.trim()"
        class="inline-flex min-h-10 items-center gap-1.5 rounded-xl bg-teal-700 px-3.5 text-xs font-semibold text-white hover:bg-teal-800 disabled:opacity-50"
      >
        <FolderPlus class="h-4 w-4" aria-hidden="true" />
        <span>{{ t('builder.addTopicBtn') }}</span>
      </button>
    </form>

    <ul v-if="topics.length > 0" class="flex flex-wrap gap-2">
      <li
        v-for="tp in topics"
        :key="tp.id"
        class="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-slate-50 px-2.5 py-1 text-xs font-medium text-slate-800"
      >
        <span>{{ tp.title }}</span>
        <button
          type="button"
          class="rounded p-0.5 text-slate-400 hover:text-rose-700"
          :disabled="disabled"
          :aria-label="t('builder.deleteTopicBtn')"
          @click="emit('delete', tp.id)"
        >
          <Trash2 class="h-3.5 w-3.5" aria-hidden="true" />
        </button>
      </li>
    </ul>
  </section>
</template>
