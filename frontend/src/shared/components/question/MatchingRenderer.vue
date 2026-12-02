<script setup lang="ts">
import { computed, ref } from 'vue'
import { Link2, X } from 'lucide-vue-next'
import PixelIcon from '@/shared/components/PixelIcon.vue'
import { useRetroSfx } from '@/shared/audio/useRetroSfx'
import { t } from '@/shared/i18n/vi'
import type { MatchingContent, PublicQuestionItem, QuestionSubmission } from '@/shared/types/index'

const props = defineProps<{
  question: PublicQuestionItem
  modelValue?: QuestionSubmission
  disabled?: boolean
}>()

const emit = defineEmits<{
  'update:modelValue': [value: QuestionSubmission]
}>()

const { playSelect } = useRetroSfx()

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
  playSelect()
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

  playSelect()
  const nextPairs: Record<string, string> = { ...currentPairs.value }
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
  playSelect()
  const nextPairs = { ...currentPairs.value }
  delete nextPairs[leftId]
  emit('update:modelValue', { pairs: nextPairs })
  activeLeftId.value = leftId
}
</script>

<template>
  <div class="space-y-4">
    <p class="text-base font-bold leading-relaxed text-[var(--cb-px-text)] sm:text-lg">{{ content.text }}</p>

    <div class="grid gap-4 md:grid-cols-2">
      <div class="space-y-2.5">
        <div
          v-for="(left, leftIdx) in content.leftItems"
          :key="left.id"
          class="flex items-center gap-2"
        >
          <button
            type="button"
            :data-left-id="left.id"
            :aria-pressed="activeLeftId === left.id"
            :disabled="disabled"
            class="flex min-h-11 flex-1 items-center justify-between gap-2 border-2 px-3.5 py-2.5 text-left text-sm transition-colors duration-75 disabled:cursor-not-allowed disabled:opacity-70"
            :class="
              activeLeftId === left.id
                ? 'border-[var(--cb-px-cyan)] bg-[var(--cb-px-cyan-bg)] font-semibold text-[var(--cb-px-text)] shadow-[3px_3px_0_var(--cb-px-border-lo)]'
                : currentPairs[left.id]
                  ? 'border-[var(--cb-px-amber-border)] bg-[var(--cb-px-amber-bg)] text-[var(--cb-px-text)] shadow-[2px_2px_0_var(--cb-px-border-lo)]'
                  : 'border-[var(--cb-px-border-steel)] bg-[var(--cb-px-bg-card)] text-[var(--cb-px-text)] shadow-[2px_2px_0_var(--cb-px-border-lo)] hover:bg-[var(--cb-px-bg-hover)]'
            "
            @click="selectLeft(left.id)"
          >
            <span class="flex items-center gap-2">
              <PixelIcon
                v-if="activeLeftId === left.id"
                name="cursor"
                size="sm"
                class="cb-cursor-blink text-[var(--cb-px-cyan)]"
              />
              <span class="cb-badge cb-badge-neutral px-1.5">{{ leftIdx + 1 }}</span>
              <span>{{ left.text }}</span>
            </span>
            <span v-if="currentPairs[left.id]" class="cb-badge cb-badge-cyan text-xs">
              <Link2 class="h-3 w-3" :stroke-width="2.25" aria-hidden="true" />
              {{ rightTitleById[currentPairs[left.id]!] || currentPairs[left.id] }}
            </span>
          </button>

          <button
            v-if="currentPairs[left.id] && !disabled"
            type="button"
            :aria-label="t('question.renderer.clearPair')"
            class="cb-btn cb-btn-ghost min-w-11 px-0"
            @click="clearPair(left.id)"
          >
            <X class="h-4 w-4 text-[var(--cb-px-crimson)]" :stroke-width="2.25" aria-hidden="true" />
          </button>
        </div>
      </div>

      <div class="space-y-2.5">
        <button
          v-for="right in content.rightItems"
          :key="right.id"
          type="button"
          :data-right-id="right.id"
          :disabled="disabled"
          class="flex min-h-11 w-full items-center justify-between border-2 px-3.5 py-2.5 text-left text-sm transition-colors duration-75 disabled:cursor-not-allowed disabled:opacity-70"
          :class="
            Object.values(currentPairs).includes(right.id)
              ? 'border-[var(--cb-px-amber-border)] bg-[var(--cb-px-amber-bg)] font-semibold text-[var(--cb-px-amber)] shadow-[2px_2px_0_var(--cb-px-border-lo)]'
              : 'border-[var(--cb-px-border-steel)] bg-[var(--cb-px-bg-card)] text-[var(--cb-px-text)] shadow-[2px_2px_0_var(--cb-px-border-lo)] hover:bg-[var(--cb-px-bg-hover)]'
          "
          @click="pairWithRight(right.id)"
        >
          <span>{{ right.text }}</span>
        </button>
      </div>
    </div>
  </div>
</template>

