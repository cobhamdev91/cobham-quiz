<script setup lang="ts">
import { Badge, Card } from '@cobham/ui-vue'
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
  <div class="cb-panel-recessed space-y-3 p-4">
    <Card
      v-for="bid in blankIds"
      :key="bid"
      flush
    >
      <div class="space-y-2 p-3">
        <div class="flex items-center justify-between gap-2">
          <Badge variant="warn" class="cb-mono">{{ bid }}</Badge>
          <label class="flex min-h-9 items-center gap-1.5 text-xs font-semibold text-[var(--cb-text)]">
            <input
              type="checkbox"
              :checked="Boolean(caseSensitiveMap[bid])"
              class="h-4 w-4 accent-[var(--cb-info-solid)]"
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
    </Card>
  </div>
</template>
