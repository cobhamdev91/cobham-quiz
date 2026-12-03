<script setup lang="ts">
import { ref } from 'vue'
import { Button } from '@cobham/ui-vue'
import { FolderPlus, Trash2 } from 'lucide-vue-next'
import { t } from '@/shared/i18n/vi'
import type { TopicInput, TopicItem } from '@/shared/types/index'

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
  if (!title) return
  emit('create', { title, description: '' })
  newTitle.value = ''
}
</script>

<template>
  <section class="cb-panel min-w-0 shrink-0 space-y-3 p-4">
    <h2 class="text-xs font-extrabold uppercase tracking-wider text-[var(--cb-info-fg)]">
      {{ t('builder.topicsTitle') }}
    </h2>

    <form data-test="topic-form" class="flex flex-wrap gap-2" @submit.prevent="handleAdd">
      <input
        v-model="newTitle"
        type="text"
        data-test="topic-title-input"
        :disabled="disabled"
        :placeholder="t('builder.topicTitlePlaceholder')"
        class="cb-input min-w-0 flex-1 text-xs"
      />
      <Button
        type="submit"
        data-test="add-topic-btn"
        variant="primary"
        size="xs"
        :disabled="disabled || !newTitle.trim()"
        class="min-h-10 shrink-0 px-3 text-xs"
      >
        <FolderPlus class="h-3.5 w-3.5" aria-hidden="true" />
        <span>{{ t('builder.addTopicBtn') }}</span>
      </Button>
    </form>

    <ul v-if="topics.length > 0" class="cb-scroll flex max-h-32 flex-wrap gap-2 overflow-y-auto pr-1">
      <li
        v-for="tp in topics"
        :key="tp.id"
        class="inline-flex min-h-9 max-w-full items-center gap-1.5 border border-[var(--cb-border-steel)] bg-[var(--cb-bg-card)] pl-2.5 pr-1 text-xs font-bold text-[var(--cb-text)]"
      >
        <span class="min-w-0 truncate">{{ tp.title }}</span>
        <button
          type="button"
          class="inline-flex min-h-8 min-w-8 shrink-0 items-center justify-center text-[var(--cb-muted)] hover:text-[var(--cb-danger-fg)]"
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
