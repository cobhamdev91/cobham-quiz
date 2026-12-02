<script setup lang="ts">
import { t } from '@/shared/i18n/vi'

defineProps<{
  blankIds: string[]
  answersText: Record<string, string>
  caseSensitiveMap: Record<string, boolean>
}>()

const emit = defineEmits<{
  updateAnswer: [blankId: string, value: string]
  updateCaseSensitive: [blankId: string, checked: boolean]
}>()
</script>

<template>
  <div class="cb-panel-muted space-y-3 p-4">
    <div
      v-for="bid in blankIds"
      :key="bid"
      class="cb-card space-y-2 p-3"
    >
      <div class="flex items-center justify-between gap-2">
        <span class="cb-badge cb-badge-amber cb-hud">{{ bid }}</span>
        <label class="flex min-h-9 items-center gap-1.5 text-xs font-semibold text-[var(--cb-px-text)]">
          <input
            type="checkbox"
            :checked="Boolean(caseSensitiveMap[bid])"
            class="h-4 w-4 accent-[var(--cb-px-cyan)]"
            @change="emit('updateCaseSensitive', bid, ($event.target as HTMLInputElement).checked)"
          />
          <span>{{ t('builder.caseSensitiveLabel') }}</span>
        </label>
      </div>
      <textarea
        :value="answersText[bid] ?? ''"
        :data-blank-id="bid"
        :data-test="`fill-blank-answer-${bid}`"
        rows="2"
        :placeholder="t('builder.acceptedAnswersLabel')"
        class="cb-textarea"
        @input="emit('updateAnswer', bid, ($event.target as HTMLTextAreaElement).value)"
      />
    </div>
  </div>
</template>
