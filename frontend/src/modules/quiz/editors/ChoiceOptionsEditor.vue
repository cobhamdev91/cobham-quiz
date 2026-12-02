<script setup lang="ts">
import { Plus } from 'lucide-vue-next'
import { t } from '@/shared/i18n/vi'
import type { ChoiceOption } from '@/shared/types/index'

const props = defineProps<{
  isMultiple: boolean
  options: ChoiceOption[]
  correctOptionId: string
  correctOptionIds: string[]
}>()

const emit = defineEmits<{
  'update:correctOptionId': [id: string]
  toggleMulti: [id: string]
  updateOptionText: [optionId: string, text: string]
  add: []
  remove: [index: number]
}>()
</script>

<template>
  <div class="cb-panel-muted space-y-3 p-4">
    <div class="flex items-center justify-between gap-2">
      <span class="text-xs font-extrabold uppercase tracking-wider text-[var(--cb-px-cyan)]">
        {{ t('builder.optionsTitle') }}
      </span>
      <button type="button" class="cb-btn cb-btn-secondary min-h-9 px-3 text-xs" @click="emit('add')">
        <Plus class="h-3.5 w-3.5" aria-hidden="true" />
        <span>{{ t('builder.addOptionBtn') }}</span>
      </button>
    </div>

    <div
      v-for="(opt, idx) in props.options"
      :key="opt.id"
      class="flex flex-wrap items-center gap-2 sm:flex-nowrap"
    >
      <input
        v-if="!props.isMultiple"
        type="radio"
        name="singleCorrect"
        :value="opt.id"
        :checked="props.correctOptionId === opt.id"
        class="h-5 w-5 accent-[var(--cb-px-cyan)]"
        @change="emit('update:correctOptionId', opt.id)"
      />
      <input
        v-else
        type="checkbox"
        :checked="props.correctOptionIds.includes(opt.id)"
        class="h-5 w-5 accent-[var(--cb-px-cyan)]"
        @change="emit('toggleMulti', opt.id)"
      />
      <span class="cb-badge cb-badge-neutral w-9 justify-center uppercase">
        {{ opt.id }}
      </span>
      <input
        :value="opt.text"
        type="text"
        class="cb-input min-w-0 flex-1"
        @input="emit('updateOptionText', opt.id, ($event.target as HTMLInputElement).value)"
      />
      <button
        type="button"
        :disabled="props.options.length <= 2"
        class="cb-btn cb-btn-danger min-h-9 px-3 text-xs"
        @click="emit('remove', idx)"
      >
        {{ t('builder.removeOptionBtn') }}
      </button>
    </div>
  </div>
</template>
