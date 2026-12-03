<script setup lang="ts">
import { t } from '@/shared/i18n/vi'

defineProps<{
  placeholder: string
  acceptedText: string
  caseSensitive: boolean
  trimWhitespace: boolean
  matchMode: 'exact' | 'contains'
}>()

const emit = defineEmits<{
  'update:placeholder': [value: string]
  'update:acceptedText': [value: string]
  'update:caseSensitive': [value: boolean]
  'update:trimWhitespace': [value: boolean]
  'update:matchMode': [value: 'exact' | 'contains']
}>()
</script>

<template>
  <div class="cb-panel-recessed space-y-3 p-4">
    <div>
      <label for="sa-placeholder" class="mb-1 block text-xs font-bold text-[var(--cb-muted)]">
        {{ t('builder.questionPlaceholderLabel') }}
      </label>
      <input
        id="sa-placeholder"
        :value="placeholder"
        type="text"
        class="cb-input"
        @input="emit('update:placeholder', ($event.target as HTMLInputElement).value)"
      />
    </div>

    <div>
      <label for="sa-accepted" class="mb-1 block text-xs font-bold text-[var(--cb-muted)]">
        {{ t('builder.acceptedAnswersLabel') }}
      </label>
      <textarea
        id="sa-accepted"
        :value="acceptedText"
        rows="3"
        class="cb-textarea"
        @input="emit('update:acceptedText', ($event.target as HTMLTextAreaElement).value)"
      />
    </div>

    <div class="flex flex-wrap items-center gap-4 text-xs font-semibold text-[var(--cb-text)]">
      <label class="flex min-h-10 items-center gap-2">
        <input
          type="checkbox"
          :checked="caseSensitive"
          class="h-4 w-4 accent-[var(--cb-info-solid)]"
          @change="emit('update:caseSensitive', ($event.target as HTMLInputElement).checked)"
        />
        <span>{{ t('builder.caseSensitiveLabel') }}</span>
      </label>
      <label class="flex min-h-10 items-center gap-2">
        <input
          type="checkbox"
          :checked="trimWhitespace"
          class="h-4 w-4 accent-[var(--cb-info-solid)]"
          @change="emit('update:trimWhitespace', ($event.target as HTMLInputElement).checked)"
        />
        <span>{{ t('builder.trimWhitespaceLabel') }}</span>
      </label>
      <select
        :value="matchMode"
        class="cb-select w-auto min-w-44 text-xs"
        @change="emit('update:matchMode', ($event.target as HTMLSelectElement).value as 'exact' | 'contains')"
      >
        <option value="exact">{{ t('builder.matchMode.exact') }}</option>
        <option value="contains">{{ t('builder.matchMode.contains') }}</option>
      </select>
    </div>
  </div>
</template>

