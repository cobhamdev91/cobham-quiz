<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { Button } from '@cobham/ui-vue'
import Sortable from 'sortablejs'
import { ArrowDown, ArrowUp, GripVertical, Plus } from 'lucide-vue-next'
import { t } from '@/shared/i18n/vi'
import type { EditorQuestionItem } from '@/shared/types/index'

const props = defineProps<{
  questions: EditorQuestionItem[]
  selectedId: string | null
  disabled?: boolean
}>()

const emit = defineEmits<{
  select: [id: string]
  add: []
  reorder: [questionIds: string[]]
}>()

const listEl = ref<HTMLElement | null>(null)
let sortableInstance: Sortable | null = null

function questionPreviewLabel(q: EditorQuestionItem): string {
  const c = q.content as { text?: string; template?: string }
  return c.text || c.template || t('builder.newQuestionDefaultTitle')
}

function moveItem(index: number, delta: -1 | 1): void {
  const target = index + delta
  if (target < 0 || target >= props.questions.length) {
    return
  }
  const ids = props.questions.map((q) => q.id)
  const [moved] = ids.splice(index, 1)
  if (moved) {
    ids.splice(target, 0, moved)
    emit('reorder', ids)
  }
}

onMounted(() => {
  if (!listEl.value) return
  sortableInstance = Sortable.create(listEl.value, {
    handle: '.drag-handle',
    animation: 150,
    onEnd: (evt) => {
      if (evt.oldIndex === undefined || evt.newIndex === undefined || evt.oldIndex === evt.newIndex) {
        return
      }
      const parent = evt.from
      const item = evt.item
      const referenceNode = parent.children[evt.oldIndex] ?? null
      if (evt.oldIndex < evt.newIndex) {
        parent.insertBefore(item, referenceNode)
      } else {
        parent.insertBefore(item, parent.children[evt.oldIndex + 1] ?? null)
      }
      const ids = props.questions.map((q) => q.id)
      const [moved] = ids.splice(evt.oldIndex, 1)
      if (moved) {
        ids.splice(evt.newIndex, 0, moved)
        emit('reorder', ids)
      }
    },
  })
})

onBeforeUnmount(() => {
  sortableInstance?.destroy()
  sortableInstance = null
})
</script>

<template>
  <aside class="cb-panel flex min-h-0 min-w-0 flex-1 flex-col gap-3 p-4">
    <div class="flex shrink-0 flex-wrap items-center justify-between gap-2">
      <h2 class="text-xs font-extrabold uppercase tracking-wider text-[var(--cb-info-fg)]">
        {{ t('builder.questionsListTitle', { count: questions.length }) }}
      </h2>
      <Button
        data-test="add-question-btn"
        variant="primary"
        size="xs"
        :disabled="disabled"
        class="min-h-9 px-3 text-xs"
        @click="emit('add')"
      >
        <Plus class="h-3.5 w-3.5" aria-hidden="true" />
        <span>{{ t('builder.addQuestionBtn') }}</span>
      </Button>
    </div>

    <p v-if="questions.length === 0" class="cb-panel-recessed p-4 text-xs font-medium text-[var(--cb-muted)]">
      {{ t('builder.emptyQuestionsNotice') }}
    </p>

    <ul
      ref="listEl"
      data-testid="builder-question-list"
      class="cb-scroll min-h-0 max-h-80 flex-1 space-y-2 overflow-y-auto pr-1 lg:max-h-none"
    >
      <li
        v-for="(q, idx) in questions"
        :key="q.id"
        :data-question-id="q.id"
        class="flex items-center gap-1.5 border-2 p-2 transition-colors"
        :class="
          selectedId === q.id
            ? 'border-[var(--cb-info-border)] border-l-4 bg-[var(--cb-info-bg)]'
            : 'border-[var(--cb-border-steel)] bg-[var(--cb-bg-card)] hover:bg-[var(--cb-bg-hover)]'
        "
      >
        <span class="drag-handle cursor-grab p-1 text-[var(--cb-muted)] hover:text-[var(--cb-text)]" aria-hidden="true">
          <GripVertical class="h-4 w-4" />
        </span>

        <button
          type="button"
          class="min-h-10 min-w-0 flex-1 text-left"
          @click="emit('select', q.id)"
        >
          <span class="cb-mono block text-[11px] font-bold uppercase text-[var(--cb-info-fg)]">
            #{{ idx + 1 }} · {{ t(`question.type.${q.type}`) }}
          </span>
          <span class="mt-0.5 block truncate text-xs font-semibold text-[var(--cb-text)]">
            {{ questionPreviewLabel(q) }}
          </span>
        </button>

        <div class="flex shrink-0 items-center gap-1">
          <Button
            :data-test="`move-up-btn-${idx}`"
            variant="ghost"
            size="xs"
            :disabled="disabled || idx === 0"
            :aria-label="t('builder.moveUp')"
            class="min-h-9 min-w-9 px-0"
            @click="moveItem(idx, -1)"
          >
            <ArrowUp class="h-3.5 w-3.5" aria-hidden="true" />
          </Button>
          <Button
            :data-test="`move-down-btn-${idx}`"
            variant="ghost"
            size="xs"
            :disabled="disabled || idx === questions.length - 1"
            :aria-label="t('builder.moveDown')"
            class="min-h-9 min-w-9 px-0"
            @click="moveItem(idx, 1)"
          >
            <ArrowDown class="h-3.5 w-3.5" aria-hidden="true" />
          </Button>
        </div>
      </li>
    </ul>
  </aside>
</template>
