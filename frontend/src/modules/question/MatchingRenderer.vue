<script setup lang="ts">
import { computed, ref } from 'vue'
import { Link2, X } from 'lucide-vue-next'
import { t } from '@/shared/i18n/vi'
import type { MatchingContent, PublicQuestionItem, QuestionSubmission } from '@/shared/types/api'

const props = defineProps<{
  question: PublicQuestionItem
  modelValue?: QuestionSubmission
  disabled?: boolean
}>()

const emit = defineEmits<{
  'update:modelValue': [value: QuestionSubmission]
}>()

const content = computed(() => props.question.content as MatchingContent)
const activeLeftId = ref<string | null>(null)

const currentPairs = computed<Record<string, string>>(() => {
  if (props.modelValue && 'pairs' in props.modelValue) {
    return props.modelValue.pairs
  }
  return {}
})

const rightTitleById = computed<Record<string, string>>(() => {
  const map: Record<string, string> = {}
  for (const item of content.value.rightItems) {
    map[item.id] = item.text
  }
  return map
})

function selectLeft(leftId: string): void {
  if (props.disabled) {
    return
  }
  activeLeftId.value = activeLeftId.value === leftId ? null : leftId
}

function pairWithRight(rightId: string): void {
  if (props.disabled) {
    return
  }
  let targetLeft = activeLeftId.value
  if (!targetLeft) {
    const firstUnpaired = content.value.leftItems.find((item) => !currentPairs.value[item.id])
    targetLeft = firstUnpaired?.id ?? content.value.leftItems[0]?.id ?? null
  }
  if (!targetLeft) {
    return
  }

  const nextPairs: Record<string, string> = { ...currentPairs.value }
  // Maintain unambiguous 1-to-1 assignments by clearing any prior left item pointing to rightId.
  for (const [k, v] of Object.entries(nextPairs)) {
    if (v === rightId) {
      delete nextPairs[k]
    }
  }
  nextPairs[targetLeft] = rightId
  emit('update:modelValue', { pairs: nextPairs })

  const nextUnpaired = content.value.leftItems.find((item) => item.id !== targetLeft && !nextPairs[item.id])
  activeLeftId.value = nextUnpaired?.id ?? null
}

function clearPair(leftId: string): void {
  if (props.disabled) {
    return
  }
  const nextPairs = { ...currentPairs.value }
  delete nextPairs[leftId]
  emit('update:modelValue', { pairs: nextPairs })
  activeLeftId.value = leftId
}
</script>

<template>
  <div class="space-y-4">
    <p class="text-base font-semibold leading-relaxed text-slate-900">{{ content.text }}</p>

    <div class="grid gap-4 md:grid-cols-2">
      <div class="space-y-2">
        <div
          v-for="left in content.leftItems"
          :key="left.id"
          class="flex items-center gap-2"
        >
          <button
            type="button"
            :data-left-id="left.id"
            :aria-pressed="activeLeftId === left.id"
            :disabled="disabled"
            class="flex min-h-11 flex-1 items-center justify-between gap-2 rounded-xl border px-3.5 py-2.5 text-left text-sm transition-colors disabled:cursor-not-allowed disabled:opacity-75"
            :class="
              activeLeftId === left.id
                ? 'border-teal-700 bg-teal-50 font-semibold text-teal-950 ring-2 ring-teal-200'
                : currentPairs[left.id]
                  ? 'border-teal-300 bg-teal-50/40 text-slate-900'
                  : 'border-slate-200 bg-white text-slate-800 hover:border-teal-400'
            "
            @click="selectLeft(left.id)"
          >
            <span>{{ left.text }}</span>
            <span
              v-if="currentPairs[left.id]"
              class="inline-flex items-center gap-1 rounded-md bg-teal-100 px-2 py-0.5 text-xs font-medium text-teal-900"
            >
              <Link2 class="h-3 w-3" aria-hidden="true" />
              {{ rightTitleById[currentPairs[left.id]!] || currentPairs[left.id] }}
            </span>
          </button>

          <button
            v-if="currentPairs[left.id] && !disabled"
            type="button"
            :aria-label="t('question.renderer.clearPair')"
            class="inline-flex min-h-11 min-w-11 items-center justify-center rounded-xl border border-slate-200 bg-white text-slate-500 hover:text-rose-700"
            @click="clearPair(left.id)"
          >
            <X class="h-4 w-4" aria-hidden="true" />
          </button>
        </div>
      </div>

      <div class="space-y-2">
        <button
          v-for="right in content.rightItems"
          :key="right.id"
          type="button"
          :data-right-id="right.id"
          :disabled="disabled"
          class="flex min-h-11 w-full items-center justify-between rounded-xl border px-3.5 py-2.5 text-left text-sm transition-colors disabled:cursor-not-allowed disabled:opacity-75"
          :class="
            Object.values(currentPairs).includes(right.id)
              ? 'border-amber-300 bg-amber-50/60 font-medium text-slate-900'
              : 'border-slate-200 bg-white text-slate-800 hover:border-teal-500 hover:bg-teal-50/30'
          "
          @click="pairWithRight(right.id)"
        >
          <span>{{ right.text }}</span>
        </button>
      </div>
    </div>
  </div>
</template>

