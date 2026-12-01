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
  <aside class="gba-panel space-y-3 p-4">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h2 class="font-pixel text-xl font-bold tracking-[0.02em] text-[#1E293B]">
        {{ t('builder.questionsListTitle', { count: questions.length }) }}
      </h2>
      <button
        type="button"
        data-test="add-question-btn"
        :disabled="disabled"
        class="gba-btn gba-btn-primary px-3 py-1.5 text-sm"
        @click="emit('add')"
      >
        <Plus class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
        <span>{{ t('builder.addQuestionBtn') }}</span>
      </button>
    </div>

    <p v-if="questions.length === 0" class="gba-panel-muted p-4 text-xs font-medium text-[#475569]">
      {{ t('builder.emptyQuestionsNotice') }}
    </p>

    <ul ref="listEl" class="space-y-2">
      <li
        v-for="(q, idx) in questions"
        :key="q.id"
        :data-question-id="q.id"
        class="flex items-center gap-2 border-2 p-2 transition-colors"
        :class="
          selectedId === q.id
            ? 'border-[#2563EB] border-l-[6px] bg-[#DBEAFE]'
            : 'border-[#1E293B] bg-[#FFFDF5] hover:bg-[#FEF9E7]'
        "
      >
        <span class="drag-handle cursor-grab p-1 text-[#475569] hover:text-[#1E293B]" aria-hidden="true">
          <GripVertical class="h-4 w-4" :stroke-width="2.25" />
        </span>

        <button
          type="button"
          class="min-h-11 min-w-0 flex-1 text-left"
          @click="emit('select', q.id)"
        >
          <span class="block font-pixel text-sm font-bold uppercase tracking-[0.02em] text-[#1D4ED8]">
            #{{ idx + 1 }} · {{ t(`question.type.${q.type}`) }}
          </span>
          <span class="mt-0.5 block truncate text-xs font-semibold text-[#1E293B]">
            {{ questionPreviewLabel(q) }}
          </span>
        </button>

        <div class="flex shrink-0 items-center gap-1">
          <button
            type="button"
            :data-test="`move-up-btn-${idx}`"
            :disabled="disabled || idx === 0"
            :aria-label="t('builder.moveUp')"
            class="gba-btn gba-btn-ghost min-w-11 px-0"
            @click="moveItem(idx, -1)"
          >
            <ArrowUp class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
          </button>
          <button
            type="button"
            :data-test="`move-down-btn-${idx}`"
            :disabled="disabled || idx === questions.length - 1"
            :aria-label="t('builder.moveDown')"
            class="gba-btn gba-btn-ghost min-w-11 px-0"
            @click="moveItem(idx, 1)"
          >
            <ArrowDown class="h-4 w-4" :stroke-width="2.25" aria-hidden="true" />
          </button>
        </div>
      </li>
    </ul>
  </aside>
</template>

