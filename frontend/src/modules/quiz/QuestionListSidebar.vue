<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import Sortable from 'sortablejs'
import { ArrowDown, ArrowUp, GripVertical, Plus } from 'lucide-vue-next'
import { t } from '@/shared/i18n/vi'
import type { EditorQuestionItem } from '@/shared/types/api'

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
  if (!listEl.value) {
    return
  }
  sortableInstance = Sortable.create(listEl.value, {
    handle: '.drag-handle',
    animation: 150,
    onEnd: (evt) => {
      if (evt.oldIndex === undefined || evt.newIndex === undefined || evt.oldIndex === evt.newIndex) {
        return
      }
      // Restore DOM back to Vue's v-for order before emitting reorder so failed API calls never desync DOM and state.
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
  <aside class="space-y-3 rounded-2xl border border-slate-200 bg-white p-4">
    <div class="flex items-center justify-between gap-2">
      <h2 class="text-sm font-bold text-slate-900">
        {{ t('builder.questionsListTitle', { count: questions.length }) }}
      </h2>
      <button
        type="button"
        data-test="add-question-btn"
        :disabled="disabled"
        class="inline-flex min-h-9 items-center gap-1 rounded-xl bg-teal-700 px-3 py-1.5 text-xs font-semibold text-white hover:bg-teal-800 disabled:opacity-50"
        @click="emit('add')"
      >
        <Plus class="h-3.5 w-3.5" aria-hidden="true" />
        <span>{{ t('builder.addQuestionBtn') }}</span>
      </button>
    </div>

    <p v-if="questions.length === 0" class="rounded-xl border border-dashed border-slate-200 p-4 text-xs text-slate-500">
      {{ t('builder.emptyQuestionsNotice') }}
    </p>

    <ul ref="listEl" class="space-y-2">
      <li
        v-for="(q, idx) in questions"
        :key="q.id"
        :data-question-id="q.id"
        class="flex items-center gap-2 rounded-xl border p-2.5 transition-colors"
        :class="selectedId === q.id ? 'border-teal-700 bg-teal-50' : 'border-slate-200 bg-white hover:border-teal-300'"
      >
        <span class="drag-handle cursor-grab text-slate-400 hover:text-slate-600" aria-hidden="true">
          <GripVertical class="h-4 w-4" />
        </span>

        <button
          type="button"
          class="min-w-0 flex-1 text-left"
          @click="emit('select', q.id)"
        >
          <span class="block text-[11px] font-semibold uppercase tracking-wide text-teal-800">
            #{{ idx + 1 }} · {{ t(`question.type.${q.type}`) }}
          </span>
          <span class="mt-0.5 block truncate text-xs font-medium text-slate-900">
            {{ questionPreviewLabel(q) }}
          </span>
        </button>

        <div class="flex shrink-0 items-center gap-1">
          <button
            type="button"
            :data-test="`move-up-btn-${idx}`"
            :disabled="disabled || idx === 0"
            :aria-label="t('builder.moveUp')"
            class="rounded border border-slate-200 p-1 text-slate-600 hover:bg-slate-100 disabled:opacity-30"
            @click="moveItem(idx, -1)"
          >
            <ArrowUp class="h-3.5 w-3.5" aria-hidden="true" />
          </button>
          <button
            type="button"
            :data-test="`move-down-btn-${idx}`"
            :disabled="disabled || idx === questions.length - 1"
            :aria-label="t('builder.moveDown')"
            class="rounded border border-slate-200 p-1 text-slate-600 hover:bg-slate-100 disabled:opacity-30"
            @click="moveItem(idx, 1)"
          >
            <ArrowDown class="h-3.5 w-3.5" aria-hidden="true" />
          </button>
        </div>
      </li>
    </ul>
  </aside>
</template>

