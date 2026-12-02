<script setup lang="ts">
import { Plus, Trash2 } from 'lucide-vue-next'
import { t } from '@/shared/i18n/vi'
import type { MatchingItem } from '@/shared/types/index'

defineProps<{
  leftItems: MatchingItem[]
  rightItems: MatchingItem[]
  pairs: Record<string, string>
}>()

const emit = defineEmits<{
  addLeft: []
  removeLeft: [leftId: string]
  addRight: []
  removeRight: [rightId: string]
  updateLeftText: [leftId: string, text: string]
  updateRightText: [rightId: string, text: string]
  updatePair: [leftId: string, rightId: string]
}>()
</script>

<template>
  <div class="cb-panel-muted grid gap-4 p-4 md:grid-cols-2">
    <div class="space-y-2.5">
      <div class="flex items-center justify-between">
        <span class="text-xs font-extrabold uppercase tracking-wider text-[var(--cb-px-cyan)]">
          {{ t('builder.leftItemsTitle') }}
        </span>
        <button type="button" class="cb-btn cb-btn-secondary min-h-9 px-2.5 text-xs" @click="emit('addLeft')">
          <Plus class="h-3.5 w-3.5" aria-hidden="true" />
          <span>{{ t('builder.addLeftItemBtn') }}</span>
        </button>
      </div>

      <div v-for="left in leftItems" :key="left.id" class="cb-card space-y-2 p-2.5">
        <div class="flex items-center gap-2">
          <input
            :value="left.text"
            type="text"
            class="cb-input min-w-0 flex-1"
            @input="emit('updateLeftText', left.id, ($event.target as HTMLInputElement).value)"
          />
          <button
            type="button"
            :data-test="`remove-left-item-${left.id}`"
            :disabled="leftItems.length <= 1"
            :aria-label="t('builder.removeOptionBtn')"
            class="cb-btn cb-btn-danger min-h-9 min-w-9 shrink-0 px-2"
            @click="emit('removeLeft', left.id)"
          >
            <Trash2 class="h-3.5 w-3.5" aria-hidden="true" />
          </button>
        </div>
        <div class="flex items-center gap-2 text-xs">
          <span class="shrink-0 font-semibold text-[var(--cb-px-muted)]">{{ t('builder.correctRightLabel') }}</span>
          <select
            :value="pairs[left.id]"
            class="cb-select min-w-0 flex-1 text-xs"
            @change="emit('updatePair', left.id, ($event.target as HTMLSelectElement).value)"
          >
            <option v-for="r in rightItems" :key="r.id" :value="r.id">
              {{ r.id }} · {{ r.text }}
            </option>
          </select>
        </div>
      </div>
    </div>

    <div class="space-y-2.5">
      <div class="flex items-center justify-between">
        <span class="text-xs font-extrabold uppercase tracking-wider text-[var(--cb-px-amber)]">
          {{ t('builder.rightItemsTitle') }}
        </span>
        <button type="button" class="cb-btn cb-btn-secondary min-h-9 px-2.5 text-xs" @click="emit('addRight')">
          <Plus class="h-3.5 w-3.5" aria-hidden="true" />
          <span>{{ t('builder.addRightItemBtn') }}</span>
        </button>
      </div>

      <div v-for="right in rightItems" :key="right.id" class="flex items-center gap-2">
        <span class="cb-badge cb-badge-neutral w-10 justify-center">{{ right.id }}</span>
        <input
          :value="right.text"
          type="text"
          class="cb-input min-w-0 flex-1"
          @input="emit('updateRightText', right.id, ($event.target as HTMLInputElement).value)"
        />
        <button
          type="button"
          :data-test="`remove-right-item-${right.id}`"
          :disabled="rightItems.length <= 1"
          :aria-label="t('builder.removeOptionBtn')"
          class="cb-btn cb-btn-danger min-h-9 min-w-9 shrink-0 px-2"
          @click="emit('removeRight', right.id)"
        >
          <Trash2 class="h-3.5 w-3.5" aria-hidden="true" />
        </button>
      </div>
    </div>
  </div>
</template>
